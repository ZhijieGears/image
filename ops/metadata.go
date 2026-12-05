package ops

import (
	"encoding/binary"
	"fmt"
	"image"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/ZhijieGears/image/gen"
)

// ReadMetadata gives what one image's headers and metadata say.
func ReadMetadata(b64 string, l Limits) gen.MetadataResult {
	res := gen.MetadataResult{Problems: []gen.ValueProblem{}}
	s, p := Load(b64, l)
	if p != nil {
		res.Problems = ProblemList(p)
		return res
	}
	res.Valid = true
	res.Input = gen.NewOptInputFormat(s.Format)
	res.Width, res.Height, res.Pages = gen.NewOptInt(s.Width), gen.NewOptInt(s.Height), gen.NewOptInt(s.Pages)
	res.Orientation = gen.NewOptInt(s.Orientation())
	if x := s.Exif(); x != nil {
		res.Exif = ExifTags(x)
		if lat, lon, alt, ok := x.GPS(); ok {
			g := gen.GPS{Latitude: lat, Longitude: lon}
			if alt != nil {
				g.Altitude = gen.NewOptFloat64(*alt)
			}
			res.Gps = gen.NewOptGPS(g)
		}
	}
	if s.Meta.XMP != nil {
		res.Xmp = gen.NewOptString(strings.ToValidUTF8(string(s.Meta.XMP), "�"))
	}
	if info, ok := ICCInfo(s.Meta.ICC); ok {
		res.Icc = gen.NewOptICCInfo(info)
	}
	return res
}

// ExifTags lists the tags of every IFD but the pointers between them.
func ExifTags(x *Exif) []gen.ExifTag {
	out := []gen.ExifTag{}
	for i, es := range x.IFDs {
		for _, e := range es {
			if isPointer(i, e.Tag) || typeName(e.Type) == "" {
				continue
			}
			t := gen.ExifTag{Ifd: gen.ExifTagIfd(ifdNames[i]), Tag: int(e.Tag), Type: gen.ExifTagType(typeName(e.Type)), Value: x.Value(e)}
			if n, ok := lookupTag(i, e.Tag); ok {
				t.Name = gen.NewOptString(n.Name)
			}
			out = append(out, t)
		}
	}
	return out
}

// ICCInfo reads the header and description of an ICC profile (ICC.1:2022 sections 7.2 and 9.2.41, and the
// textDescriptionType of ICC.1:2001-04 for version 2 profiles).
func ICCInfo(p []byte) (gen.ICCInfo, bool) {
	if len(p) < 132 || string(p[36:40]) != "acsp" {
		return gen.ICCInfo{}, false
	}
	be := binary.BigEndian
	info := gen.ICCInfo{
		ColorSpace:  strings.TrimRight(string(p[16:20]), " "),
		DeviceClass: strings.TrimRight(string(p[12:16]), " "),
		Version:     fmt.Sprintf("%d.%d.%d", p[8], p[9]>>4, p[9]&0xF),
		Bytes:       len(p),
	}
	n := int(be.Uint32(p[128:]))
	for i := range min(n, (len(p)-132)/12) {
		e := p[132+12*i:]
		if string(e[:4]) != "desc" {
			continue
		}
		off, size := int(be.Uint32(e[4:])), int(be.Uint32(e[8:]))
		if off < 0 || size < 12 || off+size > len(p) {
			break
		}
		info.Description = iccText(p[off : off+size])
	}
	return info, true
}

func iccText(t []byte) string {
	be := binary.BigEndian
	switch string(t[:4]) {
	case "desc":
		n := int(be.Uint32(t[8:]))
		if 12+n <= len(t) {
			return strings.TrimRight(string(t[12:12+n]), "\x00")
		}
	case "mluc":
		if len(t) < 28 {
			return ""
		}
		size, off := int(be.Uint32(t[20:])), int(be.Uint32(t[24:]))
		if off+size <= len(t) && size%2 == 0 {
			u := make([]uint16, size/2)
			for i := range u {
				u[i] = be.Uint16(t[off+2*i:])
			}
			return strings.TrimRight(string(utf16.Decode(u)), "\x00")
		}
	}
	return ""
}

// ExifEdit is one resolved tag change of writeMetadata.
type ExifEdit struct {
	IFD   int
	Tag   uint16
	Type  uint16
	Value *string
}

// ExifEdits resolves the exif changes of a request; a tag it cannot resolve makes the whole request invalid.
func ExifEdits(sets []gen.ExifSet) ([]ExifEdit, error) {
	var out []ExifEdit
	for _, s := range sets {
		ifd := ifd0
		switch s.Ifd.Or(gen.ExifSetIfdIfd0) {
		case gen.ExifSetIfdExif:
			ifd = ifdExif
		case gen.ExifSetIfdGps:
			ifd = ifdGPS
		}
		t, ok := tagByName(ifd, s.Tag)
		if !ok {
			n, err := strconv.ParseUint(s.Tag, 0, 16)
			if err != nil {
				return nil, &RequestError{Detail: fmt.Sprintf("exif tag %q is not a name of Exif 3.0 or TIFF 6.0 in %s, nor a number", s.Tag, ifdNames[ifd])}
			}
			if t, ok = lookupTag(ifd, uint16(n)); !ok {
				return nil, &RequestError{Detail: fmt.Sprintf("exif tag %s has no type in Exif 3.0 or TIFF 6.0; it cannot be written", s.Tag)}
			}
		}
		if isPointer(ifd, t.Tag) || (ifd == ifd0 && t.Tag < 0x010E) || (ifd == ifd0 && t.Tag >= 0x0111 && t.Tag <= 0x0117 && t.Tag != 0x0112) {
			return nil, &RequestError{Detail: fmt.Sprintf("exif tag %s describes the file's layout and cannot be written", t.Name)}
		}
		e := ExifEdit{IFD: ifd, Tag: t.Tag, Type: t.Type}
		if v, ok := s.Value.Get(); ok {
			if _, _, err := EncodeValue(t.Type, v, binary.BigEndian); err != nil {
				return nil, &RequestError{Detail: fmt.Sprintf("exif %s: %v", t.Name, err)}
			}
			e.Value = &v
		}
		out = append(out, e)
	}
	return out, nil
}

// WriteMetadata sets EXIF tags and the XMP packet of one jpeg, png or webp file without touching its pixels.
func WriteMetadata(edits []ExifEdit, xmp gen.OptString, b64 string, l Limits) gen.ImageResult {
	res := gen.ImageResult{Problems: []gen.ValueProblem{}}
	s, p := Load(b64, l)
	if p != nil {
		res.Problems = ProblemList(p)
		return res
	}
	res.Input = gen.NewOptInputFormat(s.Format)
	if s.Format != InJPEG && s.Format != InPNG && s.Format != InWebP {
		res.Problems = ProblemList(problem(ProblemMetadata, "metadata is written into jpeg, png and webp files"))
		return res
	}
	e := Embed{ICC: s.Meta.ICC, Exif: s.Meta.Exif, XMP: s.Meta.XMP}
	if len(edits) > 0 {
		x := s.Exif()
		if x == nil {
			x = &Exif{Order: binary.BigEndian}
		}
		for _, ed := range edits {
			var v []byte
			var n uint32
			if ed.Value != nil {
				v, n, _ = EncodeValue(ed.Type, *ed.Value, x.Order)
			}
			x.Set(ed.IFD, ed.Tag, ed.Type, n, v)
		}
		e.Exif = x.Encode()
		if len(x.IFDs[ifd0]) == 0 && len(x.IFDs[ifdExif]) == 0 && len(x.IFDs[ifdGPS]) == 0 && len(x.IFDs[ifd1]) == 0 {
			e.Exif = nil
		}
	}
	if v, ok := xmp.Get(); ok {
		e.XMP = []byte(v)
		if v == "" {
			e.XMP = nil
		}
	}
	if e.Exif != nil && len(e.Exif)+len(exifID) > 65533 && s.Format == InJPEG {
		res.Problems = ProblemList(problem(ProblemMetadata, "the EXIF is over the 64 KiB of one APP1 segment"))
		return res
	}
	b, ok := rewriteMeta(s, func(Segment) bool { return true }, true, e)
	if !ok {
		res.Problems = ProblemList(problem(ProblemCorrupt, "the file structure is damaged"))
		return res
	}
	res.Image = gen.NewOptOutImage(gen.OutImage{Data: b64enc(b), Format: gen.OutputFormat(s.Format), Width: s.Width, Height: s.Height, Bytes: len(b)})
	res.Valid = true
	return res
}

// rewriteMeta rewrites a jpeg, png or webp file: the metadata the Embed replaces goes, of the rest what keep
// accepts stays, and the Embed is written.
func rewriteMeta(s *Source, keep func(Segment) bool, keepOther bool, e Embed) ([]byte, bool) {
	switch s.Format {
	case InJPEG:
		segs, scans, err := JPEGSegments(s.Data)
		if err != nil {
			return nil, false
		}
		return rewriteJPEG(segs, scans, func(g Segment) bool { return !jpegMetaSegment(g) && keep(g) }, e), true
	case InPNG:
		chunks, err := PNGChunks(s.Data)
		if err != nil {
			return nil, false
		}
		return rewritePNG(chunks, func(c Segment) bool { return !pngMetaChunk(c) && keep(c) }, e), true
	case InWebP:
		chunks, err := WebPChunks(s.Data)
		if err != nil {
			return nil, false
		}
		return rewriteWebP(chunks, keepOther, e)
	}
	return nil, false
}

// StripMetadata removes the metadata of one image.
func StripMetadata(req *gen.StripMetadataRequest, b64 string, l Limits) (gen.StripResult, error) {
	res := gen.StripResult{Problems: []gen.ValueProblem{}, Removed: []string{}}
	s, p := Load(b64, l)
	if p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	res.Input = gen.NewOptInputFormat(s.Format)
	keepICC, keepOrient := req.KeepIcc.Or(true), req.KeepOrientation.Or(true)
	x := s.Exif()
	gps := x != nil && len(x.IFDs[ifdGPS]) > 0
	thumb := x != nil && x.Thumb != nil
	var e Embed
	if keepICC {
		e.ICC = s.Meta.ICC
	}
	switch s.Format {
	case InJPEG, InPNG, InWebP:
		if o := x.Orientation(); keepOrient && o != 1 {
			c := &Exif{Order: x.Order}
			c.Set(ifd0, tagOrient, tShort, 1, x.Order.AppendUint16(nil, uint16(o)))
			e.Exif = c.Encode()
		}
		keep := func(g Segment) bool { return jpegStructure(g) }
		switch s.Format {
		case InPNG:
			keep = func(g Segment) bool { return pngStructure(g, e.ICC != nil) }
		case InWebP:
			keep = func(Segment) bool { return false }
		}
		b, ok := rewriteMeta(s, keep, false, e)
		if !ok {
			res.Problems = ProblemList(problem(ProblemCorrupt, "the file structure is damaged"))
			return res, nil
		}
		res.Image = gen.NewOptOutImage(gen.OutImage{Data: b64enc(b), Format: gen.OutputFormat(s.Format), Width: s.Width, Height: s.Height, Bytes: len(b)})
	default:
		m, p := s.Oriented(0, true)
		if p != nil {
			res.Problems = ProblemList(p)
			return res, nil
		}
		out := Out{Format: DefaultOutput(s.Format), Background: white, Embed: Embed{ICC: e.ICC}}
		if out.Format == gen.OutputFormatJpeg {
			out.Format = gen.OutputFormatPNG
		}
		if out.Format == gen.OutputFormatTiff && s.Pages > 1 {
			pages := []*image.RGBA{m}
			for i := 1; i < s.Pages; i++ {
				pg, p := s.Oriented(i, true)
				if p != nil {
					res.Problems = ProblemList(p)
					return res, nil
				}
				pages = append(pages, pg)
			}
			ir, err := encodeResult(gen.ImageResult{Problems: []gen.ValueProblem{}}, pages, out)
			if err != nil || !ir.Valid {
				res.Problems = ir.Problems
				return res, err
			}
			res.Image = ir.Image
		} else {
			ir, err := encodeResult(gen.ImageResult{Problems: []gen.ValueProblem{}}, []*image.RGBA{m}, out)
			if err != nil || !ir.Valid {
				res.Problems = ir.Problems
				return res, err
			}
			res.Image = ir.Image
		}
	}
	res.Removed = removedKinds(s.Meta, keepICC, gps, thumb)
	res.Valid = true
	return res, nil
}

func b64enc(b []byte) string { return encodeB64(b) }
