package ops

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"slices"

	"github.com/ZhijieGears/image/gen"
)

// Meta is the metadata of a file: the Exif payload (a TIFF structure), the XMP packet, the ICC profile and what else
// it carries.
type Meta struct {
	Exif    []byte
	XMP     []byte
	ICC     []byte
	IPTC    bool
	Comment bool
	Text    bool
	Other   bool
}

// Identifiers of the APP segments: Exif 3.0 section 4.5.4, XMP Specification Part 3 (2020) section 1.1.3, ICC.1:2022
// annex B.4, Adobe Photoshop File Formats Specification (2016) "Image resources" for APP13.
var (
	exifID      = []byte("Exif\x00\x00")
	xmpID       = []byte("http://ns.adobe.com/xap/1.0/\x00")
	xmpExtID    = []byte("http://ns.adobe.com/xmp/extension/\x00")
	iccID       = []byte("ICC_PROFILE\x00")
	photoshopID = []byte("Photoshop 3.0\x00")
	adobeID     = []byte("Adobe")
)

// maxMetaBytes bounds the decompressed size of a compressed metadata chunk (PNG iCCP, zTXt, iTXt): no ICC profile or
// XMP packet in practice nears it, and it stops a zip bomb hidden in a chunk.
const maxMetaBytes = 16 << 20

func inflate(b []byte) ([]byte, bool) {
	r, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, false
	}
	out, err := io.ReadAll(io.LimitReader(r, maxMetaBytes+1))
	if err != nil || len(out) > maxMetaBytes {
		return nil, false
	}
	return out, true
}

func jpegMeta(segs []Segment) Meta {
	var m Meta
	var icc [][]byte
	for _, s := range segs {
		switch s.Kind[0] {
		case mAPP1:
			switch {
			case bytes.HasPrefix(s.Body, exifID) && m.Exif == nil:
				m.Exif = s.Body[len(exifID):]
			case bytes.HasPrefix(s.Body, xmpID) && m.XMP == nil:
				m.XMP = s.Body[len(xmpID):]
			case bytes.HasPrefix(s.Body, xmpExtID):
				m.Other = true
			default:
				m.Other = true
			}
		case mAPP2:
			if bytes.HasPrefix(s.Body, iccID) && len(s.Body) > len(iccID)+2 {
				seq, n := int(s.Body[len(iccID)]), int(s.Body[len(iccID)+1])
				if len(icc) == 0 && n > 0 {
					icc = make([][]byte, n)
				}
				if seq >= 1 && seq <= len(icc) && n == len(icc) {
					icc[seq-1] = s.Body[len(iccID)+2:]
				}
			} else {
				m.Other = true
			}
		case mAPPD:
			m.IPTC = true
		case mCOM:
			m.Comment = true
		case mAPP0, mAPPE:
		default:
			if s.Kind[0] > mAPP0 && s.Kind[0] <= 0xEF {
				m.Other = true
			}
		}
	}
	if len(icc) > 0 && !slices.ContainsFunc(icc, func(b []byte) bool { return b == nil }) {
		m.ICC = bytes.Join(icc, nil)
	}
	return m
}

// pngITXt splits an iTXt chunk (ISO/IEC 15948 section 11.3.4.5) into its keyword and text.
func pngITXt(body []byte) (string, []byte, bool) {
	k, rest, ok := bytes.Cut(body, []byte{0})
	if !ok || len(rest) < 2 {
		return "", nil, false
	}
	compressed := rest[0] == 1
	rest = rest[2:]
	_, rest, ok1 := bytes.Cut(rest, []byte{0})
	_, text, ok2 := bytes.Cut(rest, []byte{0})
	if !ok1 || !ok2 {
		return "", nil, false
	}
	if compressed {
		var ok bool
		if text, ok = inflate(text); !ok {
			return "", nil, false
		}
	}
	return string(k), text, true
}

func pngMeta(chunks []Segment) Meta {
	var m Meta
	for _, c := range chunks {
		switch c.Kind {
		case "eXIf":
			if m.Exif == nil {
				m.Exif = c.Body
			}
		case "iCCP":
			if _, rest, ok := bytes.Cut(c.Body, []byte{0}); ok && len(rest) > 1 {
				if p, ok := inflate(rest[1:]); ok {
					m.ICC = p
				}
			}
		case "iTXt":
			if k, text, ok := pngITXt(c.Body); ok && k == "XML:com.adobe.xmp" {
				m.XMP = text
			} else {
				m.Text = true
			}
		case "tEXt", "zTXt":
			m.Text = true
		case "tIME":
			m.Other = true
		}
	}
	return m
}

func webpMeta(chunks []Segment) Meta {
	var m Meta
	for _, c := range chunks {
		switch c.Kind {
		case "EXIF":
			m.Exif = c.Body
			// Some writers keep the APP1 identifier (libwebp's webpmux does not; older Android does).
			m.Exif = bytes.TrimPrefix(m.Exif, exifID)
		case "XMP ":
			m.XMP = c.Body
		case "ICCP":
			m.ICC = c.Body
		}
	}
	return m
}

// tiffMeta reads the metadata tags of IFD0 of a TIFF file: the file is its own Exif payload; XMP is tag 700, the ICC
// profile tag 34675, IPTC tag 33723 (TIFF Technical Note 2, ICC.1:2022 annex B.6, XMP Part 3 section 1.1.4).
func tiffMeta(b []byte) Meta {
	m := Meta{Exif: b}
	t, err := ParseTIFF(b)
	if err != nil {
		return Meta{}
	}
	d, err := t.IFD(t.First)
	if err != nil {
		return Meta{}
	}
	for _, e := range d.Entries {
		switch e.Tag {
		case 0x02BC:
			m.XMP = e.Value
		case 0x8773:
			m.ICC = e.Value
		case 0x83BB, 0x8649:
			m.IPTC = true
		}
	}
	return m
}

// heifColr finds the ICC profile of a HEIF file: the first colr box of type prof or rICC in meta/iprp/ipco
// (ISO/IEC 23008-12 section 6.5.5, ISO/IEC 14496-12 section 12.1.5).
func heifColr(b []byte) []byte {
	var walk func(b []byte, path []string) []byte
	walk = func(b []byte, path []string) []byte {
		for len(b) >= 8 {
			n := uint64(binary.BigEndian.Uint32(b))
			kind := string(b[4:8])
			hdr := uint64(8)
			if n == 1 && len(b) >= 16 {
				n, hdr = binary.BigEndian.Uint64(b[8:]), 16
			} else if n == 0 {
				n = uint64(len(b))
			}
			if n < hdr || n > uint64(len(b)) {
				return nil
			}
			body := b[hdr:n]
			switch {
			case len(path) == 0 && kind == "meta" && len(body) >= 4:
				if r := walk(body[4:], []string{"meta"}); r != nil {
					return r
				}
			case len(path) == 1 && kind == "iprp", len(path) == 2 && kind == "ipco":
				if r := walk(body, append(path, kind)); r != nil {
					return r
				}
			case len(path) == 3 && kind == "colr" && len(body) >= 4:
				if t := string(body[:4]); t == "prof" || t == "rICC" {
					return body[4:]
				}
			}
			b = b[n:]
		}
		return nil
	}
	return walk(b, nil)
}

// removedKinds lists what a strip removes from m, in the order of the contract.
func removedKinds(m Meta, keepICC bool, gps bool, thumb bool) []string {
	var out []string
	if m.Exif != nil {
		out = append(out, RemovedExif)
	}
	if gps {
		out = append(out, RemovedGPS)
	}
	if m.XMP != nil {
		out = append(out, RemovedXMP)
	}
	if m.IPTC {
		out = append(out, RemovedIPTC)
	}
	if m.ICC != nil && !keepICC {
		out = append(out, RemovedICC)
	}
	if m.Comment {
		out = append(out, RemovedComment)
	}
	if m.Text {
		out = append(out, RemovedText)
	}
	if thumb {
		out = append(out, RemovedThumbnail)
	}
	if m.Other {
		out = append(out, RemovedOther)
	}
	return out
}

// Embed is metadata to write into a file: nil fields are left out.
type Embed struct {
	Exif []byte
	XMP  []byte
	ICC  []byte
}

// jpegStructure reports a segment that shapes the pixels: everything but application segments and comments, and
// the APP14 Adobe segment, which says how the components are coded (Adobe Technical Note 5116).
func jpegStructure(s Segment) bool {
	m := s.Kind[0]
	if m == mAPPE && bytes.HasPrefix(s.Body, adobeID) {
		return true
	}
	return (m < mAPP0 || m > 0xEF) && m != mCOM
}

// jpegMetaSegment reports the segments an Embed replaces: Exif, XMP (with its extension) and ICC.
func jpegMetaSegment(s Segment) bool {
	switch s.Kind[0] {
	case mAPP1:
		return bytes.HasPrefix(s.Body, exifID) || bytes.HasPrefix(s.Body, xmpID) || bytes.HasPrefix(s.Body, xmpExtID)
	case mAPP2:
		return bytes.HasPrefix(s.Body, iccID)
	}
	return false
}

// rewriteJPEG keeps the segments keep accepts and the scans as they are, and writes the Embed segments after SOI
// and a JFIF APP0 segment (JFIF 1.02 requires APP0 right after SOI; an Exif file has APP1 there instead, Exif 3.0
// section 4.5.4).
func rewriteJPEG(segs []Segment, scans []byte, keep func(Segment) bool, e Embed) ([]byte, *Problem) {
	meta, p := jpegMetaSegments(e)
	if p != nil {
		return nil, p
	}
	out := []byte{0xFF, mSOI}
	rest := segs
	if len(segs) > 0 && segs[0].Kind[0] == mAPP0 && bytes.HasPrefix(segs[0].Body, []byte("JFIF\x00")) {
		if e.Exif == nil && keep(segs[0]) {
			out = append(out, segs[0].Raw...)
		}
		rest = segs[1:]
	}
	out = append(out, meta...)
	for _, s := range rest {
		if keep(s) {
			out = append(out, s.Raw...)
		}
	}
	return append(out, scans...), nil
}

// iccChunk is the most profile bytes one APP2 segment holds: 65535 minus the length field, the identifier and the
// two sequence bytes (ICC.1:2022 annex B.4).
const iccChunk = maxSegment - 12 - 2

// jpegMetaSegments writes the EXIF and the XMP packet in one APP1 segment each and the profile in up to 255 APP2
// segments; what does not fit is a metadata problem (Exif 3.0 section 4.5.4, XMP part 3 section 1.1.3, ICC.1:2022
// annex B.4).
func jpegMetaSegments(e Embed) ([]byte, *Problem) {
	var out []byte
	if e.Exif != nil {
		if len(e.Exif)+len(exifID) > maxSegment {
			return nil, problem(ProblemMetadata, "the EXIF is over the 64 KiB of one jpeg APP1 segment")
		}
		out = append(out, jpegSegment(mAPP1, append(slices.Clone(exifID), e.Exif...))...)
	}
	if e.XMP != nil {
		if len(e.XMP)+len(xmpID) > maxSegment {
			return nil, problem(ProblemMetadata, "the XMP packet is over the 64 KiB of one jpeg APP1 segment")
		}
		out = append(out, jpegSegment(mAPP1, append(slices.Clone(xmpID), e.XMP...))...)
	}
	if e.ICC != nil {
		n := (len(e.ICC) + iccChunk - 1) / iccChunk
		if n > 255 {
			return nil, problem(ProblemMetadata, "the ICC profile is over the 255 APP2 segments a jpeg file holds")
		}
		for i := range n {
			part := e.ICC[i*iccChunk : min(len(e.ICC), (i+1)*iccChunk)]
			body := append(append(slices.Clone(iccID), byte(i+1), byte(n)), part...)
			out = append(out, jpegSegment(mAPP2, body)...)
		}
	}
	return out, nil
}

// pngStructure reports the chunks that shape the pixels (ISO/IEC 15948 section 11) and the animation chunks of
// APNG; colour chunks that an embedded profile would contradict count only without one.
func pngStructure(c Segment, withICC bool) bool {
	switch c.Kind {
	case "IHDR", "PLTE", "IDAT", "IEND", "tRNS", "acTL", "fcTL", "fdAT", "pHYs":
		return true
	case "gAMA", "cHRM", "sRGB", "cICP", "mDCv", "cLLi", "sBIT":
		return !withICC
	}
	return false
}

// pngMetaChunk reports the chunks an Embed replaces.
func pngMetaChunk(c Segment) bool {
	switch c.Kind {
	case "eXIf", "iCCP":
		return true
	case "iTXt":
		k, _, _ := bytes.Cut(c.Body, []byte{0})
		return string(k) == "XML:com.adobe.xmp"
	}
	return false
}

// rewritePNG keeps the chunks keep accepts and writes the Embed chunks after IHDR.
func rewritePNG(chunks []Segment, keep func(Segment) bool, e Embed) []byte {
	out := slices.Clone(pngSignature)
	for _, c := range chunks {
		if c.Kind != "IHDR" && !keep(c) {
			continue
		}
		out = append(out, c.Raw...)
		if c.Kind == "IHDR" {
			out = append(out, pngMetaChunks(e)...)
		}
	}
	return out
}

func pngMetaChunks(e Embed) []byte {
	var out []byte
	if e.ICC != nil {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		_, _ = w.Write(e.ICC)
		_ = w.Close()
		out = append(out, pngChunk("iCCP", append([]byte("icc\x00\x00"), z.Bytes()...))...)
	}
	if e.Exif != nil {
		out = append(out, pngChunk("eXIf", e.Exif)...)
	}
	if e.XMP != nil {
		out = append(out, pngChunk("iTXt", append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), e.XMP...))...)
	}
	return out
}

// webpCanvas gives the canvas size of a WebP file from VP8X, VP8 or VP8L (RFC 9649 sections 2.5, 2.6, 2.7).
func webpCanvas(chunks []Segment) (int, int, bool) {
	for _, c := range chunks {
		b := c.Body
		switch c.Kind {
		case "VP8X":
			if len(b) >= 10 {
				return 1 + int(b[4]) | int(b[5])<<8 | int(b[6])<<16, 1 + int(b[7]) | int(b[8])<<8 | int(b[9])<<16, true
			}
		case "VP8 ":
			if len(b) >= 10 && b[3] == 0x9D && b[4] == 0x01 && b[5] == 0x2A {
				return int(binary.LittleEndian.Uint16(b[6:]) & 0x3FFF), int(binary.LittleEndian.Uint16(b[8:]) & 0x3FFF), true
			}
		case "VP8L":
			if len(b) >= 5 && b[0] == 0x2F {
				v := binary.LittleEndian.Uint32(b[1:])
				return int(v&0x3FFF) + 1, int(v>>14&0x3FFF) + 1, true
			}
		}
	}
	return 0, 0, false
}

// rewriteWebP keeps the image chunks (VP8, VP8L, ALPH, ANIM, ANMF), and with keepOther the chunks it does not know,
// and writes the Embed chunks with a VP8X header whose flags say what the file holds (RFC 9649 section 2.7); a still
// image without metadata becomes a simple file.
func rewriteWebP(chunks []Segment, keepOther bool, e Embed) ([]byte, bool) {
	w, h, ok := webpCanvas(chunks)
	if !ok {
		return nil, false
	}
	var image [][]byte
	var flags byte
	for _, c := range chunks {
		switch c.Kind {
		case "VP8X":
			flags |= c.Body[0] & 0x12 // animation and alpha
		case "VP8 ", "VP8L", "ALPH", "ANIM", "ANMF":
			image = append(image, c.Raw)
			if c.Kind == "ALPH" {
				flags |= 0x10
			}
		case "ICCP", "EXIF", "XMP ":
		default:
			if keepOther {
				image = append(image, c.Raw)
			}
		}
	}
	if e.ICC == nil && e.Exif == nil && e.XMP == nil && flags == 0 && len(image) == 1 {
		return riffFile(image), true
	}
	for _, c := range chunks {
		if c.Kind == "VP8L" && len(c.Body) >= 5 && c.Body[4]&0x10 != 0 {
			flags |= 0x10 // alpha_is_used, RFC 9649 section 3.2
		}
	}
	var parts [][]byte
	if e.ICC != nil {
		flags |= 0x20
	}
	if e.Exif != nil {
		flags |= 0x08
	}
	if e.XMP != nil {
		flags |= 0x04
	}
	x := make([]byte, 10)
	x[0] = flags
	x[4], x[5], x[6] = byte(w-1), byte((w-1)>>8), byte((w-1)>>16) //nolint:gosec // the low three bytes of a 24-bit field
	x[7], x[8], x[9] = byte(h-1), byte((h-1)>>8), byte((h-1)>>16) //nolint:gosec // the low three bytes of a 24-bit field
	parts = append(parts, riffChunk("VP8X", x))
	if e.ICC != nil {
		parts = append(parts, riffChunk("ICCP", e.ICC))
	}
	parts = append(parts, image...)
	if e.Exif != nil {
		parts = append(parts, riffChunk("EXIF", e.Exif))
	}
	if e.XMP != nil {
		parts = append(parts, riffChunk("XMP ", e.XMP))
	}
	return riffFile(parts), true
}

// readMeta gives the metadata of a file of format f.
func readMeta(f gen.InputFormat, b []byte) Meta {
	switch f {
	case InJPEG:
		if segs, _, err := JPEGSegments(b); err == nil {
			return jpegMeta(segs)
		}
	case InPNG:
		if c, err := PNGChunks(b); err == nil {
			return pngMeta(c)
		}
	case InWebP:
		if c, err := WebPChunks(b); err == nil {
			return webpMeta(c)
		}
	case InTIFF, InRaw:
		return tiffMeta(b)
	case InHEIC, InAVIF:
		return heifMeta(f, b)
	}
	return Meta{}
}
