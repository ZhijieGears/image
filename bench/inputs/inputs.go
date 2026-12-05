package inputs

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"

	"github.com/gen2brain/gav1d/avif"
	"github.com/gen2brain/h265/heic"
	vpxwebp "github.com/gen2brain/vpx/webp"
)

func Photo(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	seed := uint32(1)
	for y := range h {
		for x := range w {
			fx, fy := (float64(x)+0.5)/float64(w), (float64(y)+0.5)/float64(h)
			seed = seed*1664525 + 1013904223
			n := float64(seed>>24)/255*12 - 6
			edge := 60 / (1 + math.Exp(-(fx-0.5-0.1*math.Sin(fy*9))*40))
			r := 40 + 150*fx + 25*math.Sin(fx*31+fy*7) + edge + n
			g := 60 + 120*fy + 20*math.Sin(fy*23-fx*5) + n
			b := 180 - 100*fx*fy + 30*math.Cos((fx+fy)*17) - edge/2 + n
			i := m.PixOffset(x, y)
			m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = clamp(r), clamp(g), clamp(b), 0xFF
		}
	}
	return m
}

func clamp(v float64) uint8 { return uint8(math.Max(0, math.Min(255, math.Round(v)))) }

func PNG(m image.Image) string {
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func JPEG() []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, Source(), &jpeg.Options{Quality: 90}); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func WebP() []byte {
	var b bytes.Buffer
	if err := vpxwebp.Encode(&b, Source(), vpxwebp.EncodeOptions{Quality: 80, Method: -1}); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func Source() *image.RGBA { return Photo(1920, 1280) }

func AVIF() []byte {
	var b bytes.Buffer
	if err := avif.Encode(&b, Source(), avif.EncodeOptions{Quality: 60, Speed: -1}); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func HEIC() []byte {
	var b bytes.Buffer
	if err := heic.Encode(&b, Source(), heic.EncodeOptions{Quality: 60}); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func Rects(width, height, n int) (doc []byte, ref string) {
	m := image.NewRGBA(image.Rect(0, 0, width, height))
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d">`, width, height)
	s := uint32(7)
	next := func(k int) int {
		s = s*1664525 + 1013904223
		return int(s>>8) % k
	}
	for range n {
		x, y := next(width-1), next(height-1)
		w, h := 1+next(width-x), 1+next(height-y)
		c := color.RGBA{uint8(next(256)), uint8(next(256)), uint8(next(256)), 255}
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="#%02x%02x%02x"/>`, x, y, w, h, c.R, c.G, c.B)
		draw.Draw(m, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
	}
	b.WriteString(`</svg>`)
	return b.Bytes(), PNG(m)
}
