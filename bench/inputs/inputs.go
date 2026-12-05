package inputs

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"math"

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
