// Package xbmp runs golang.org/x/image/bmp v0.48.0; BMP holds no alpha, so a transparent page is laid on white first
// as the Gear does.
package xbmp

import (
	"bytes"
	"image"
	"image/color"

	"golang.org/x/image/bmp"

	"github.com/ZhijieGears/image/bench/kit"
	"github.com/ZhijieGears/image/ops"
)

func decode(b []byte, sel []int) []image.Image {
	if sel != nil {
		return nil
	}
	m, err := bmp.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return []image.Image{m}
}

func encode(pages []*image.RGBA) []byte {
	if len(pages) != 1 {
		return nil
	}
	m := pages[0]
	if !ops.Opaque(m) {
		m = image.NewRGBA(pages[0].Rect)
		copy(m.Pix, pages[0].Pix)
		ops.Flatten(m, color.RGBA{255, 255, 255, 255})
	}
	var b bytes.Buffer
	if bmp.Encode(&b, m) != nil {
		return nil
	}
	return b.Bytes()
}

var Prepare, Run = kit.Pages("bmp", decode, encode)
