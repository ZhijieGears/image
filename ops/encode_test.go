package ops

import (
	"bytes"
	"image"
	"testing"

	"github.com/ZhijieGears/image/gen"
)

// Exif 3.0 section 4.5.4: with metadata the APP1 segment follows SOI directly, and no JFIF APP0 is left behind it.
func TestJPEGWithMetadataStartsWithAPP1(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := range m.Pix {
		m.Pix[i] = 0xFF
	}
	xmp := []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"/>`)
	b, p, err := Encode([]*image.RGBA{m}, Out{Format: gen.OutputFormatJpeg, Quality: 90, Embed: Embed{XMP: xmp}})
	if err != nil || p != nil {
		t.Fatal(err, p)
	}
	segs, _, err := JPEGSegments(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) == 0 || segs[0].Kind != string([]byte{mAPP1}) {
		t.Fatalf("first segment %q, want APP1", segs[0].Kind)
	}
	for _, s := range segs {
		if s.Kind == string([]byte{mAPP0}) {
			t.Fatal("a JFIF APP0 segment is left in the file")
		}
	}
}

// RFC 9649 section 2.5: a WebP side is at most 16383 pixels, either side on its own.
func TestEncodeRefusesSidesTheFormatCannotHold(t *testing.T) {
	for _, c := range []struct {
		w, h int
		ok   bool
	}{{16383, 1, true}, {1, 16383, true}, {16384, 1, false}, {1, 16384, false}} {
		_, p, err := Encode([]*image.RGBA{image.NewRGBA(image.Rect(0, 0, c.w, c.h))}, Out{Format: gen.OutputFormatWEBP, Lossless: true})
		if err != nil || (p == nil) != c.ok || (p != nil && p.Value != ProblemOutput) {
			t.Errorf("%d×%d: problem %v, error %v; want accepted %v", c.w, c.h, p, err, c.ok)
		}
	}
}

func TestEncodeTakesTheFormatsDefaultQuality(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for i := range m.Pix {
		m.Pix[i] = uint8(i * 7)
	}
	for i := 3; i < len(m.Pix); i += 4 {
		m.Pix[i] = 0xFF
	}
	enc := func(q int) []byte {
		b, p, err := Encode([]*image.RGBA{m}, Out{Format: gen.OutputFormatJpeg, Quality: q})
		if err != nil || p != nil {
			t.Fatal(err, p)
		}
		return b
	}
	if def, q85, q40 := enc(0), enc(85), enc(40); !bytes.Equal(def, q85) || bytes.Equal(q40, q85) {
		t.Errorf("quality 0 gives the JPEG of quality 85: %v; quality 40 differs from it: %v", bytes.Equal(def, q85), !bytes.Equal(q40, q85))
	}
}

// TIFF 6.0 section 2: an IFD and every value it points to begin on a word boundary; section 8: NewSubfileType bit 1
// marks a page of a multi-page image.
func TestTIFFLayout(t *testing.T) {
	page := func(w, h int, alpha uint8) *image.RGBA {
		m := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range m.Pix {
			m.Pix[i] = min(uint8(i*13), alpha)
		}
		for i := 3; i < len(m.Pix); i += 4 {
			m.Pix[i] = alpha
		}
		return m
	}
	for _, c := range []struct {
		name  string
		pages []*image.RGBA
		xmp   []byte
	}{
		{"one page", []*image.RGBA{page(3, 1, 0xFF)}, nil},
		{"three pages, odd XMP", []*image.RGBA{page(3, 1, 0xFF), page(5, 3, 0x80), page(7, 2, 0xFF)}, []byte("<x:xmpmeta xmlns:x='adobe:ns:meta/'/>")},
		{"two pages, even XMP", []*image.RGBA{page(2, 2, 0x80), page(9, 1, 0xFF)}, []byte("<x:xmpmeta xmlns:x='adobe:ns:meta/' />")},
	} {
		b, p := encodeTIFF(c.pages, Embed{XMP: c.xmp})
		if p != nil {
			t.Fatal(p)
		}
		tf, err := ParseTIFF(b)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for off := tf.First; off != 0; n++ {
			if off&1 == 1 {
				t.Errorf("%s: IFD %d at odd offset %d", c.name, n, off)
			}
			d, err := tf.IFD(off)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range d.Entries {
				if e.Offset&1 == 1 {
					t.Errorf("%s: IFD %d tag %#x has its value at odd offset %d", c.name, n, e.Tag, e.Offset)
				}
			}
			v, ok := tf.Uint(d, 0x00FE)
			if multi := len(c.pages) > 1; ok != multi || (multi && v != 2) {
				t.Errorf("%s: IFD %d NewSubfileType %d (present %v)", c.name, n, v, ok)
			}
			off = d.Next
		}
		if n != len(c.pages) {
			t.Errorf("%s: %d IFDs for %d pages", c.name, n, len(c.pages))
		}
	}
}
