package ops

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// TIFF 6.0 section 2 field types, with the Exif 3.0 (CIPA DC-008-2023) UTF-8 type 129.
const (
	tByte      = 1
	tASCII     = 2
	tShort     = 3
	tLong      = 4
	tRational  = 5
	tSByte     = 6
	tUndefined = 7
	tSShort    = 8
	tSLong     = 9
	tSRational = 10
	tFloat     = 11
	tDouble    = 12
	tIFD       = 13
	tUTF8      = 129
)

func typeSize(t uint16) int {
	switch t {
	case tByte, tASCII, tSByte, tUndefined, tUTF8:
		return 1
	case tShort, tSShort:
		return 2
	case tLong, tSLong, tFloat, tIFD:
		return 4
	case tRational, tSRational, tDouble:
		return 8
	}
	return 0
}

// Entry is one IFD entry with its value bytes, in the byte order of its file.
type Entry struct {
	Tag   uint16
	Type  uint16
	Count uint32
	Value []byte
	// Offset is where the value lies in the file when it does not fit the entry; 0 otherwise.
	Offset uint32
}

// IFD is one image file directory.
type IFD struct {
	Entries []Entry
	Next    uint32
}

// TIFF reads the structure of a TIFF stream (TIFF 6.0 section 2): the header and IFDs, never more than the data
// holds, and never an IFD twice.
type TIFF struct {
	Data  []byte
	Order byteOrder
	First uint32
	seen  map[uint32]bool
}

var errTIFF = errors.New("not a TIFF structure")

func ParseTIFF(b []byte) (*TIFF, error) {
	if len(b) < 8 {
		return nil, errTIFF
	}
	var o byteOrder
	switch string(b[:2]) {
	case "II":
		o = binary.LittleEndian
	case "MM":
		o = binary.BigEndian
	default:
		return nil, errTIFF
	}
	// 42 is TIFF; 0x4F52 ("RO") and 0x5352 are Olympus ORF, 0x55 Panasonic RW2, which keep the TIFF layout.
	switch o.Uint16(b[2:]) {
	case 42, 0x4F52, 0x5352, 0x55:
	default:
		return nil, errTIFF
	}
	return &TIFF{Data: b, Order: o, First: o.Uint32(b[4:])}, nil
}

// maxEntries bounds one IFD; TIFF files in the wild have a few dozen entries, Exif IFDs under 100.
const maxEntries = 4096

func (t *TIFF) IFD(off uint32) (*IFD, error) {
	if t.seen == nil {
		t.seen = map[uint32]bool{}
	}
	if t.seen[off] {
		return nil, fmt.Errorf("IFD at %d is reached twice", off)
	}
	t.seen[off] = true
	b := t.Data
	if off < 8 || int64(off)+2 > int64(len(b)) {
		return nil, fmt.Errorf("IFD offset %d outside the data", off)
	}
	n := int(t.Order.Uint16(b[off:]))
	end := int64(off) + 2 + int64(n)*12 + 4
	if n > maxEntries || end > int64(len(b)) {
		return nil, fmt.Errorf("IFD at %d: %d entries do not fit", off, n)
	}
	ifd := &IFD{Entries: make([]Entry, 0, n), Next: t.Order.Uint32(b[end-4:])}
	for i := range n {
		e := b[int(off)+2+i*12:]
		en := Entry{Tag: t.Order.Uint16(e), Type: t.Order.Uint16(e[2:]), Count: t.Order.Uint32(e[4:])}
		size := int64(typeSize(en.Type)) * int64(en.Count)
		switch {
		case typeSize(en.Type) == 0:
			continue
		case size <= 4:
			en.Value = e[8 : 8+size]
		default:
			en.Offset = t.Order.Uint32(e[8:])
			if int64(en.Offset)+size > int64(len(b)) {
				continue
			}
			en.Value = b[en.Offset : int64(en.Offset)+size]
		}
		ifd.Entries = append(ifd.Entries, en)
	}
	return ifd, nil
}

func (d *IFD) Find(tag uint16) (Entry, bool) {
	for _, e := range d.Entries {
		if e.Tag == tag {
			return e, true
		}
	}
	return Entry{}, false
}

// Uints gives the integer values of a BYTE, SHORT, LONG or IFD entry.
func (t *TIFF) Uints(e Entry) []uint64 {
	n := int(e.Count)
	out := make([]uint64, 0, min(n, 1<<16))
	for i := range n {
		switch e.Type {
		case tByte, tUndefined:
			out = append(out, uint64(e.Value[i]))
		case tShort:
			out = append(out, uint64(t.Order.Uint16(e.Value[2*i:])))
		case tLong, tIFD:
			out = append(out, uint64(t.Order.Uint32(e.Value[4*i:])))
		default:
			return nil
		}
	}
	return out
}

// Uint gives the first integer value of the entry tag, or false.
func (t *TIFF) Uint(d *IFD, tag uint16) (uint64, bool) {
	e, ok := d.Find(tag)
	if !ok {
		return 0, false
	}
	v := t.Uints(e)
	if len(v) == 0 {
		return 0, false
	}
	return v[0], true
}

// Pages walks the chain of IFD0, IFD1, … up to limit+1 IFDs, so that a caller sees when there are too many.
func (t *TIFF) Pages(limit int) ([]*IFD, error) {
	var out []*IFD
	for off := t.First; off != 0 && len(out) <= limit; {
		d, err := t.IFD(off)
		if err != nil {
			if len(out) > 0 {
				return out, nil
			}
			return nil, err
		}
		out = append(out, d)
		off = d.Next
	}
	return out, nil
}

type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}
