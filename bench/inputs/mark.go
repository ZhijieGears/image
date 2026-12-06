package inputs

import (
	"image"
	"image/color"
)

func Mark(w, h int) *image.NRGBA {
	p := Photo(w, h)
	m := image.NewNRGBA(p.Rect)
	for y := range h {
		for x := range w {
			c := p.RGBAAt(x, y)
			m.SetNRGBA(x, y, color.NRGBA{c.G, c.B, c.R, uint8(255 - 191*x/max(1, w-1))})
		}
	}
	return m
}
