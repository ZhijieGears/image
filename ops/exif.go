package ops

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The IFDs of an Exif payload, in the order ExifTag lists them.
const (
	ifd0 = iota
	ifdExif
	ifdGPS
	ifdInterop
	ifd1
)

var ifdNames = [...]string{"ifd0", "exif", "gps", "interop", "ifd1"}

// Pointer tags of TIFF 6.0 and Exif 3.0 section 4.6.3.
const (
	tagExifIFD    = 0x8769
	tagGPSIFD     = 0x8825
	tagInteropIFD = 0xA005
	tagOrient     = 0x0112
	tagThumbOff   = 0x0201
	tagThumbLen   = 0x0202
)

// Exif is the tree of an Exif payload (a TIFF structure: "II*\0" or "MM\0*" and IFDs), with the IFD1 thumbnail.
type Exif struct {
	Order byteOrder
	IFDs  [5][]Entry
	Thumb []byte
}

// ParseExif reads an Exif payload. A damaged sub-IFD is dropped, not fatal: cameras and editors write many.
func ParseExif(b []byte) (*Exif, error) {
	t, err := ParseTIFF(b)
	if err != nil {
		return nil, err
	}
	x := &Exif{Order: t.Order}
	d0, err := t.IFD(t.First)
	if err != nil {
		return nil, err
	}
	x.IFDs[ifd0] = d0.Entries
	sub := func(d []Entry, tag uint16, into int) {
		for _, e := range d {
			if e.Tag == tag {
				if v := t.Uints(e); len(v) > 0 {
					if s, err := t.IFD(uint32(v[0])); err == nil { //nolint:gosec // a SHORT, LONG or IFD value, 32 bits at most
						x.IFDs[into] = s.Entries
					}
				}
			}
		}
	}
	sub(x.IFDs[ifd0], tagExifIFD, ifdExif)
	sub(x.IFDs[ifd0], tagGPSIFD, ifdGPS)
	sub(x.IFDs[ifdExif], tagInteropIFD, ifdInterop)
	if d0.Next != 0 {
		if d1, err := t.IFD(d0.Next); err == nil {
			x.IFDs[ifd1] = d1.Entries
			off, ok1 := t.Uint(d1, tagThumbOff)
			n, ok2 := t.Uint(d1, tagThumbLen)
			if ok1 && ok2 && off+n <= uint64(len(b)) {
				x.Thumb = b[off : off+n]
			}
		}
	}
	return x, nil
}

func isPointer(ifd int, tag uint16) bool {
	return (ifd == ifd0 && (tag == tagExifIFD || tag == tagGPSIFD)) || (ifd == ifdExif && tag == tagInteropIFD) ||
		(ifd == ifd1 && (tag == tagThumbOff || tag == tagThumbLen))
}

// Orientation gives the IFD0 orientation (1 to 8), 1 when it is missing or out of range.
func (x *Exif) Orientation() int {
	if x == nil {
		return 1
	}
	for _, e := range x.IFDs[ifd0] {
		if e.Tag == tagOrient && e.Type == tShort && e.Count >= 1 {
			if v := int(x.Order.Uint16(e.Value)); v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 1
}

func lookupTag(ifd int, tag uint16) (tagName, bool) {
	tab := uint8(ifd) //nolint:gosec // one of the five IFD indexes
	if ifd == ifd1 {
		tab = 0
	}
	i, ok := slices.BinarySearchFunc(tagNames[:], tagName{IFD: tab, Tag: tag}, func(a, b tagName) int {
		if a.IFD != b.IFD {
			return int(a.IFD) - int(b.IFD)
		}
		return int(a.Tag) - int(b.Tag)
	})
	if !ok {
		return tagName{}, false
	}
	return tagNames[i], true
}

func tagByName(ifd int, name string) (tagName, bool) {
	for _, t := range tagNames {
		if int(t.IFD) == ifd && t.Name == name {
			return t, true
		}
	}
	return tagName{}, false
}

func typeName(t uint16) string {
	switch t {
	case tByte:
		return "byte"
	case tASCII:
		return "ascii"
	case tShort:
		return "short"
	case tLong:
		return "long"
	case tRational:
		return "rational"
	case tSByte:
		return "sbyte"
	case tUndefined:
		return "undefined"
	case tSShort:
		return "sshort"
	case tSLong:
		return "slong"
	case tSRational:
		return "srational"
	case tFloat:
		return "float"
	case tDouble:
		return "double"
	case tUTF8:
		return "utf8"
	}
	return ""
}

// Value writes the value of e in the notation of the contract's ExifTag.value.
func (x *Exif) Value(e Entry) string {
	o := x.Order
	switch e.Type {
	case tASCII, tUTF8:
		s := string(e.Value)
		if i := strings.IndexByte(s, 0); i >= 0 {
			s = s[:i]
		}
		return strings.ToValidUTF8(s, "�")
	case tByte, tSByte, tUndefined:
		return hex.EncodeToString(e.Value)
	}
	size := typeSize(e.Type)
	parts := make([]string, 0, e.Count)
	for i := range int(e.Count) {
		v := e.Value[i*size:]
		switch e.Type {
		case tShort:
			parts = append(parts, strconv.FormatUint(uint64(o.Uint16(v)), 10))
		case tSShort:
			parts = append(parts, strconv.FormatInt(int64(int16(o.Uint16(v))), 10)) //nolint:gosec // reinterprets the bits as the signed type (TIFF 6.0 section 2)
		case tLong, tIFD:
			parts = append(parts, strconv.FormatUint(uint64(o.Uint32(v)), 10))
		case tSLong:
			parts = append(parts, strconv.FormatInt(int64(int32(o.Uint32(v))), 10)) //nolint:gosec // reinterprets the bits as the signed type (TIFF 6.0 section 2)
		case tRational:
			parts = append(parts, fmt.Sprintf("%d/%d", o.Uint32(v), o.Uint32(v[4:])))
		case tSRational:
			parts = append(parts, fmt.Sprintf("%d/%d", int32(o.Uint32(v)), int32(o.Uint32(v[4:])))) //nolint:gosec // reinterprets the bits as the signed type (TIFF 6.0 section 2)
		case tFloat:
			parts = append(parts, strconv.FormatFloat(float64(math.Float32frombits(o.Uint32(v))), 'g', -1, 32))
		case tDouble:
			parts = append(parts, strconv.FormatFloat(math.Float64frombits(o.Uint64(v)), 'g', -1, 64))
		}
	}
	return strings.Join(parts, " ")
}

func (x *Exif) rationals(e Entry) []float64 {
	if e.Type != tRational {
		return nil
	}
	out := make([]float64, e.Count)
	for i := range out {
		n, d := x.Order.Uint32(e.Value[8*i:]), x.Order.Uint32(e.Value[8*i+4:])
		if d == 0 {
			return nil
		}
		out[i] = float64(n) / float64(d)
	}
	return out
}

// GPS gives the position in decimal degrees and the altitude in metres (Exif 3.0 section 4.6.6), ok false when the
// payload has no complete latitude and longitude.
func (x *Exif) GPS() (lat, lon float64, alt *float64, ok bool) {
	var latRef, lonRef string
	var latV, lonV []float64
	var altRef byte
	var altV []float64
	for _, e := range x.IFDs[ifdGPS] {
		switch e.Tag {
		case 1:
			latRef = x.Value(e)
		case 2:
			latV = x.rationals(e)
		case 3:
			lonRef = x.Value(e)
		case 4:
			lonV = x.rationals(e)
		case 5:
			if len(e.Value) > 0 {
				altRef = e.Value[0]
			}
		case 6:
			altV = x.rationals(e)
		}
	}
	if len(latV) != 3 || len(lonV) != 3 || (latRef != "N" && latRef != "S") || (lonRef != "E" && lonRef != "W") {
		return 0, 0, nil, false
	}
	lat = latV[0] + latV[1]/60 + latV[2]/3600
	lon = lonV[0] + lonV[1]/60 + lonV[2]/3600
	if latRef == "S" {
		lat = -lat
	}
	if lonRef == "W" {
		lon = -lon
	}
	if len(altV) == 1 {
		a := altV[0]
		if altRef == 1 {
			a = -a
		}
		alt = &a
	}
	return lat, lon, alt, true
}

// Set replaces or adds the value of a tag in an IFD; a nil value removes it.
func (x *Exif) Set(ifd int, tag, typ uint16, count uint32, value []byte) {
	es := slices.DeleteFunc(x.IFDs[ifd], func(e Entry) bool { return e.Tag == tag })
	if value != nil {
		es = append(es, Entry{Tag: tag, Type: typ, Count: count, Value: value})
	}
	x.IFDs[ifd] = es
}

// Encode writes the tree as an Exif payload in its byte order: IFD0, then the Exif, GPS and Interoperability IFDs
// with the pointers to them recomputed, then IFD1 with its thumbnail. Entries are sorted by tag (TIFF 6.0 section
// 2). Values are copied as they are, so offsets inside a MakerNote that point outside it no longer hold.
func (x *Exif) Encode() []byte {
	o := x.Order
	if o == nil {
		o = binary.BigEndian
	}
	var ifds [5][]Entry
	for i, es := range x.IFDs {
		ifds[i] = slices.DeleteFunc(slices.Clone(es), func(e Entry) bool { return isPointer(i, e.Tag) })
	}
	hasThumb := len(x.Thumb) > 0 && len(ifds[ifd1]) > 0
	if len(ifds[ifdInterop]) > 0 && len(ifds[ifdExif]) == 0 {
		ifds[ifdInterop] = nil
	}
	ptr := func(i int, tag uint16) {
		ifds[i] = append(ifds[i], Entry{Tag: tag, Type: tLong, Count: 1, Value: make([]byte, 4)})
	}
	if len(ifds[ifdExif]) > 0 {
		ptr(ifd0, tagExifIFD)
	}
	if len(ifds[ifdGPS]) > 0 {
		ptr(ifd0, tagGPSIFD)
	}
	if len(ifds[ifdInterop]) > 0 {
		ptr(ifdExif, tagInteropIFD)
	}
	if hasThumb {
		ptr(ifd1, tagThumbOff)
		ifds[ifd1] = append(ifds[ifd1], Entry{Tag: tagThumbLen, Type: tLong, Count: 1, Value: o.AppendUint32(nil, u32(len(x.Thumb)))})
	} else {
		ifds[ifd1] = nil
	}
	for i := range ifds {
		slices.SortStableFunc(ifds[i], func(a, b Entry) int { return int(a.Tag) - int(b.Tag) })
	}
	size := func(es []Entry) int {
		n := 2 + 12*len(es) + 4
		for _, e := range es {
			if len(e.Value) > 4 {
				n += len(e.Value) + len(e.Value)&1
			}
		}
		return n
	}
	var at [5]int
	pos := 8
	for _, i := range []int{ifd0, ifdExif, ifdGPS, ifdInterop, ifd1} {
		if i == ifd0 || len(ifds[i]) > 0 {
			at[i] = pos
			pos += size(ifds[i])
		}
	}
	thumbAt := pos
	out := make([]byte, 8, pos+len(x.Thumb))
	if o == binary.LittleEndian {
		copy(out, "II*\x00")
	} else {
		copy(out, "MM\x00*")
	}
	o.PutUint32(out[4:], 8)
	setPtr := func(i int, tag uint16, v int) {
		for j := range ifds[i] {
			if ifds[i][j].Tag == tag {
				ifds[i][j].Value = o.AppendUint32(nil, u32(v))
			}
		}
	}
	setPtr(ifd0, tagExifIFD, at[ifdExif])
	setPtr(ifd0, tagGPSIFD, at[ifdGPS])
	setPtr(ifdExif, tagInteropIFD, at[ifdInterop])
	setPtr(ifd1, tagThumbOff, thumbAt)
	for _, i := range []int{ifd0, ifdExif, ifdGPS, ifdInterop, ifd1} {
		if i != ifd0 && len(ifds[i]) == 0 {
			continue
		}
		es := ifds[i]
		out = o.AppendUint16(out, uint16(len(es))) //nolint:gosec // entries come from a file's 16-bit counts and the edits of one request
		data := at[i] + 2 + 12*len(es) + 4
		var extra []byte
		for _, e := range es {
			out = o.AppendUint16(out, e.Tag)
			out = o.AppendUint16(out, e.Type)
			out = o.AppendUint32(out, e.Count)
			if len(e.Value) <= 4 {
				v := make([]byte, 4)
				copy(v, e.Value)
				out = append(out, v...)
				continue
			}
			out = o.AppendUint32(out, u32(data+len(extra)))
			extra = append(extra, e.Value...)
			if len(e.Value)&1 == 1 {
				extra = append(extra, 0)
			}
		}
		next := 0
		if i == ifd0 && len(ifds[ifd1]) > 0 {
			next = at[ifd1]
		}
		out = o.AppendUint32(out, uint32(next))
		out = append(out, extra...)
	}
	if hasThumb {
		out = append(out, x.Thumb...)
	}
	return out
}

// convertOrder rewrites the values of an entry from one byte order to another, element by element.
func convertOrder(e Entry, from, to byteOrder) Entry {
	if from == to {
		return e
	}
	v := make([]byte, len(e.Value))
	copy(v, e.Value)
	switch typeSize(e.Type) {
	case 2:
		for i := 0; i+2 <= len(v); i += 2 {
			to.PutUint16(v[i:], from.Uint16(e.Value[i:]))
		}
	case 4:
		for i := 0; i+4 <= len(v); i += 4 {
			to.PutUint32(v[i:], from.Uint32(e.Value[i:]))
		}
	case 8:
		if e.Type == tDouble {
			for i := 0; i+8 <= len(v); i += 8 {
				to.PutUint64(v[i:], from.Uint64(e.Value[i:]))
			}
		} else {
			for i := 0; i+4 <= len(v); i += 4 {
				to.PutUint32(v[i:], from.Uint32(e.Value[i:]))
			}
		}
	}
	e.Value = v
	return e
}

// EncodeValue parses a value in the notation of ExifTag.value for a tag of type typ, in byte order o.
func EncodeValue(typ uint16, s string, o byteOrder) ([]byte, uint32, error) {
	switch typ {
	case tASCII, tUTF8:
		if typ == tASCII {
			for _, r := range s {
				if r > 0x7F || r == 0 {
					return nil, 0, fmt.Errorf("%q is not ASCII", s)
				}
			}
		}
		b := append([]byte(s), 0)
		return b, u32(len(b)), nil
	case tByte, tSByte, tUndefined:
		b, err := hex.DecodeString(s)
		if err != nil {
			return nil, 0, fmt.Errorf("%q is not hex", s)
		}
		return b, u32(len(b)), nil
	}
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return nil, 0, fmt.Errorf("empty value")
	}
	var out []byte
	for _, f := range fields {
		switch typ {
		case tShort, tSShort:
			v, err := strconv.ParseInt(f, 10, 32)
			if err != nil || (typ == tShort && (v < 0 || v > math.MaxUint16)) || (typ == tSShort && (v < math.MinInt16 || v > math.MaxInt16)) {
				return nil, 0, fmt.Errorf("%q is not a %s", f, typeName(typ))
			}
			out = o.AppendUint16(out, uint16(v)) //nolint:gosec // range checked above
		case tLong, tSLong:
			v, err := strconv.ParseInt(f, 10, 64)
			if err != nil || (typ == tLong && (v < 0 || v > math.MaxUint32)) || (typ == tSLong && (v < math.MinInt32 || v > math.MaxInt32)) {
				return nil, 0, fmt.Errorf("%q is not a %s", f, typeName(typ))
			}
			out = o.AppendUint32(out, uint32(v)) //nolint:gosec // range checked above
		case tRational, tSRational:
			n, d, ok := strings.Cut(f, "/")
			if !ok {
				d = "1"
			}
			nv, err1 := strconv.ParseInt(n, 10, 64)
			dv, err2 := strconv.ParseInt(d, 10, 64)
			lo, hi := int64(0), int64(math.MaxUint32)
			if typ == tSRational {
				lo, hi = math.MinInt32, math.MaxInt32
			}
			if err1 != nil || err2 != nil || nv < lo || nv > hi || dv < lo || dv > hi {
				return nil, 0, fmt.Errorf("%q is not a %s (n/d)", f, typeName(typ))
			}
			out = o.AppendUint32(out, uint32(nv)) //nolint:gosec // range checked above
			out = o.AppendUint32(out, uint32(dv)) //nolint:gosec // range checked above
		case tFloat:
			v, err := strconv.ParseFloat(f, 32)
			if err != nil {
				return nil, 0, fmt.Errorf("%q is not a float", f)
			}
			out = o.AppendUint32(out, math.Float32bits(float32(v)))
		case tDouble:
			v, err := strconv.ParseFloat(f, 64)
			if err != nil {
				return nil, 0, fmt.Errorf("%q is not a double", f)
			}
			out = o.AppendUint64(out, math.Float64bits(v))
		default:
			return nil, 0, fmt.Errorf("type %d cannot be written", typ)
		}
	}
	return out, u32(len(fields)), nil
}
