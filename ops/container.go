package ops

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
)

// Segment is a piece of a file: a JPEG marker segment, a PNG chunk or a RIFF chunk of WebP, with its whole bytes
// (header included).
type Segment struct {
	Kind string
	Raw  []byte
	// Body is the payload without the header (and for PNG without the CRC).
	Body []byte
}

var (
	errJPEG = errors.New("JPEG marker structure is damaged")
	errPNG  = errors.New("PNG chunk structure is damaged")
	errWebP = errors.New("RIFF chunk structure is damaged")
)

// JPEG markers of ISO/IEC 10918-1 table B.1.
const (
	mSOI  = 0xD8
	mEOI  = 0xD9
	mSOS  = 0xDA
	mAPP0 = 0xE0
	mAPP1 = 0xE1
	mAPP2 = 0xE2
	mAPPD = 0xED
	mAPPE = 0xEE
	mCOM  = 0xFE
)

// JPEGSegments splits a JPEG file into the marker segments before the first SOS (Kind is the marker byte as a
// string) and the rest from SOS on.
func JPEGSegments(b []byte) ([]Segment, []byte, error) {
	if len(b) < 4 || b[0] != 0xFF || b[1] != mSOI {
		return nil, nil, errJPEG
	}
	var segs []Segment
	i := 2
	for {
		for i < len(b) && b[i] == 0xFF && i+1 < len(b) && b[i+1] == 0xFF {
			i++ // fill bytes, B.1.1.2
		}
		if i+4 > len(b) || b[i] != 0xFF {
			return nil, nil, errJPEG
		}
		m := b[i+1]
		if m == mSOS {
			return segs, b[i:], nil
		}
		if m == mEOI || (m >= 0xD0 && m <= 0xD7) || m == 0x01 {
			return nil, nil, errJPEG
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if n < 2 || i+2+n > len(b) {
			return nil, nil, errJPEG
		}
		segs = append(segs, Segment{Kind: string([]byte{m}), Raw: b[i : i+2+n], Body: b[i+4 : i+2+n]})
		i += 2 + n
	}
}

// maxSegment is the most body bytes of one jpeg marker segment: its 16-bit length counts itself (ITU-T T.81 section
// B.1.1.4).
const maxSegment = 65535 - 2

// jpegSegment writes a marker segment; callers keep body within maxSegment.
func jpegSegment(marker byte, body []byte) []byte {
	out := make([]byte, 4+len(body))
	out[0], out[1] = 0xFF, marker
	binary.BigEndian.PutUint16(out[2:], uint16(2+len(body))) //nolint:gosec // callers keep body within maxSegment
	copy(out[4:], body)
	return out
}

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// PNGChunks splits a PNG file into its chunks (ISO/IEC 15948 section 5.3), up to and including IEND.
func PNGChunks(b []byte) ([]Segment, error) {
	if !bytes.HasPrefix(b, pngSignature) {
		return nil, errPNG
	}
	var out []Segment
	for i := len(pngSignature); ; {
		if i+12 > len(b) {
			return nil, errPNG
		}
		n := int64(binary.BigEndian.Uint32(b[i:]))
		if n > int64(len(b)-i-12) {
			return nil, errPNG
		}
		end := i + 12 + int(n)
		s := Segment{Kind: string(b[i+4 : i+8]), Raw: b[i:end], Body: b[i+8 : i+8+int(n)]}
		out = append(out, s)
		i = end
		if s.Kind == "IEND" {
			return out, nil
		}
	}
}

func pngChunk(kind string, body []byte) []byte {
	out := make([]byte, 12+len(body))
	binary.BigEndian.PutUint32(out, uint32(len(body)))
	copy(out[4:], kind)
	copy(out[8:], body)
	binary.BigEndian.PutUint32(out[8+len(body):], crc32.ChecksumIEEE(out[4:8+len(body)]))
	return out
}

// WebPChunks splits a WebP file into its RIFF chunks (RFC 9649 section 2).
func WebPChunks(b []byte) ([]Segment, error) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return nil, errWebP
	}
	size := int64(binary.LittleEndian.Uint32(b[4:])) + 8
	if size > int64(len(b)) || size < 12 {
		return nil, errWebP
	}
	b = b[:size]
	var out []Segment
	for i := 12; i < len(b); {
		if i+8 > len(b) {
			return nil, errWebP
		}
		n := int64(binary.LittleEndian.Uint32(b[i+4:]))
		pad := n & 1
		if n+pad > int64(len(b)-i-8) && n > int64(len(b)-i-8) {
			return nil, errWebP
		}
		end := min(i+8+int(n+pad), len(b))
		out = append(out, Segment{Kind: string(b[i : i+4]), Raw: b[i:end], Body: b[i+8 : i+8+int(n)]})
		i = end
	}
	if len(out) == 0 {
		return nil, errWebP
	}
	return out, nil
}

func riffChunk(kind string, body []byte) []byte {
	n := len(body)
	out := make([]byte, 8+n+n&1)
	copy(out, kind)
	binary.LittleEndian.PutUint32(out[4:], uint32(n))
	copy(out[8:], body)
	return out
}

func riffFile(chunks [][]byte) []byte {
	n := 4
	for _, c := range chunks {
		n += len(c)
	}
	out := make([]byte, 8, 8+n)
	copy(out, "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(n))
	out = append(out, "WEBP"...)
	for _, c := range chunks {
		out = append(out, c...)
	}
	return out
}
