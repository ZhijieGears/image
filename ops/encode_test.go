package ops

import (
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
