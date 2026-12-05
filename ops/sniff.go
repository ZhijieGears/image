package ops

import (
	"bytes"
	"encoding/binary"

	"github.com/ZhijieGears/image/gen"
)

// Sniff recognises the format of a file by its content: the signatures of each format's specification, and for
// TIFF-based camera raw files the CFA or linear raw image data (TIFF/EP, DNG 1.7 PhotometricInterpretation 32803 and
// 34892) or a maker's own header.
func Sniff(b []byte) (gen.InputFormat, bool) {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return InJPEG, true
	case bytes.HasPrefix(b, pngSignature):
		return InPNG, true
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return InWebP, true
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		return sniffHEIF(b)
	case len(b) >= 26 && string(b[:2]) == "BM":
		return InBMP, true
	case len(b) >= 8 && (string(b[:4]) == "II*\x00" || string(b[:4]) == "MM\x00*"):
		if isRaw(b) {
			return InRaw, true
		}
		return InTIFF, true
	case len(b) >= 8 && (string(b[:4]) == "IIRO" || string(b[:4]) == "IIRS" || string(b[:4]) == "IIU\x00"):
		return InRaw, true
	case isSVG(b):
		return InSVG, true
	}
	return "", false
}

// sniffHEIF reads the brands of the ftyp box (ISO/IEC 14496-12 section 4.3): AV1 Image File Format brands give avif,
// the HEVC brands of ISO/IEC 23008-12 annex B give heic; a file with only the generic mif1 or msf1 brands is told by
// its codec configuration box.
func sniffHEIF(b []byte) (gen.InputFormat, bool) {
	n := int(binary.BigEndian.Uint32(b))
	if n < 16 || n > len(b) || n > 4096 {
		return "", false
	}
	brands := [][]byte{b[8:12]}
	for i := 16; i+4 <= n; i += 4 {
		brands = append(brands, b[i:i+4])
	}
	generic := false
	for _, br := range brands {
		switch string(br) {
		case "avif", "avis":
			return InAVIF, true
		case "heic", "heix", "heim", "heis", "hevc", "hevx":
			return InHEIC, true
		case "mif1", "msf1":
			generic = true
		}
	}
	if generic {
		head := b[:min(len(b), 1<<20)]
		switch {
		case bytes.Contains(head, []byte("av1C")):
			return InAVIF, true
		case bytes.Contains(head, []byte("hvcC")):
			return InHEIC, true
		}
	}
	return "", false
}

// isRaw reports a TIFF structure holding camera raw data: Canon CR2 ("CR" after the header), or an IFD of the
// chain or one of their SubIFDs with CFA or linear raw photometric interpretation.
func isRaw(b []byte) bool {
	if len(b) >= 10 && string(b[8:10]) == "CR" {
		return true
	}
	t, err := ParseTIFF(b)
	if err != nil {
		return false
	}
	ifds := t.allIFDs(64)
	for _, d := range ifds {
		if _, ok := d.Find(0xC612); ok { // DNGVersion
			return true
		}
		if p, ok := t.Uint(d, 0x0106); ok && (p == 32803 || p == 34892) {
			return true
		}
	}
	return false
}

// allIFDs gives the IFD chain and the SubIFDs (TIFF Technical Note 1) and Exif IFD they point to, at most limit.
func (t *TIFF) allIFDs(limit int) []*IFD {
	var out []*IFD
	queue := []uint32{}
	for off := t.First; off != 0 && len(queue) < limit; {
		queue = append(queue, off)
		d, err := t.IFD(off)
		if err != nil {
			break
		}
		out = append(out, d)
		off = d.Next
	}
	for i := 0; i < len(out) && len(out) < limit; i++ {
		for _, tag := range []uint16{0x014A, tagExifIFD} {
			e, ok := out[i].Find(tag)
			if !ok {
				continue
			}
			for _, off := range t.Uints(e) {
				if d, err := t.IFD(uint32(off)); err == nil && len(out) < limit { //nolint:gosec // a LONG or IFD value, 32 bits at most
					out = append(out, d)
				}
			}
		}
	}
	return out
}

func isSVG(b []byte) bool {
	head := b[:min(len(b), 4096)]
	head = bytes.TrimPrefix(head, []byte("\xEF\xBB\xBF"))
	head = bytes.TrimLeft(head, " \t\r\n")
	if !bytes.HasPrefix(head, []byte("<")) {
		return false
	}
	return bytes.Contains(head, []byte("<svg"))
}
