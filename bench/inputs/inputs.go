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
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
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

// Rotated is m turned 90° clockwise, EXIF orientation 6 (CIPA DC-008 Exif 3.0, Orientation tag 0x0112).
func Rotated(m *image.RGBA) *image.RGBA {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			copy(out.Pix[out.PixOffset(h-1-y, x):][:4], m.Pix[m.PixOffset(x, y):][:4])
		}
	}
	return out
}

func TIFF(m image.Image) []byte {
	var b bytes.Buffer
	if err := tiff.Encode(&b, m, &tiff.Options{Compression: tiff.Deflate, Predictor: true}); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func BMP(m image.Image) []byte {
	var b bytes.Buffer
	if err := bmp.Encode(&b, m); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// The primaries and curves of IEC 61966-2-1 (sRGB), SMPTE EG 432-1 (Display P3, sRGB curve) and Adobe RGB (1998)
// (gamma 563/256), all with the D65 white, as tests/gen/make_cases.py computes them.
var (
	srgbPrimaries  = [3][2]float64{{0.64, 0.33}, {0.30, 0.60}, {0.15, 0.06}}
	p3Primaries    = [3][2]float64{{0.680, 0.320}, {0.265, 0.690}, {0.150, 0.060}}
	adobePrimaries = [3][2]float64{{0.64, 0.33}, {0.21, 0.71}, {0.15, 0.06}}
)

func rgbMatrix(p [3][2]float64) [3][3]float64 {
	xyz := func(x, y float64) [3]float64 { return [3]float64{x / y, 1, (1 - x - y) / y} }
	var m [3][3]float64
	for j := range 3 {
		c := xyz(p[j][0], p[j][1])
		for i := range 3 {
			m[i][j] = c[i]
		}
	}
	s := mulVec(inverse(m), xyz(0.3127, 0.3290))
	for i := range 3 {
		for j := range 3 {
			m[i][j] *= s[j]
		}
	}
	return m
}

func inverse(m [3][3]float64) [3][3]float64 {
	det := m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
	var r [3][3]float64
	for i := range 3 {
		for j := range 3 {
			a, b := (j+1)%3, (j+2)%3
			c, d := (i+1)%3, (i+2)%3
			r[i][j] = (m[a][c]*m[b][d] - m[a][d]*m[b][c]) / det
		}
	}
	return r
}

func mulVec(m [3][3]float64, v [3]float64) [3]float64 {
	var r [3]float64
	for i := range 3 {
		r[i] = m[i][0]*v[0] + m[i][1]*v[1] + m[i][2]*v[2]
	}
	return r
}

func srgbLinear(c uint8) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func srgbEncode(v float64) uint8 {
	v = math.Max(0, math.Min(1, v))
	if v <= 0.0031308 {
		return clamp(255 * 12.92 * v)
	}
	return clamp(255 * (1.055*math.Pow(v, 1/2.4) - 0.055))
}

// ColorRef is the opaque m converted to "display-p3", "adobe-rgb" or "gray", as a PNG in base64.
func ColorRef(m *image.RGBA, to string) string {
	toXYZ := rgbMatrix(srgbPrimaries)
	out := image.NewRGBA(m.Rect)
	var from [3][3]float64
	switch to {
	case "display-p3":
		from = inverse(rgbMatrix(p3Primaries))
	case "adobe-rgb":
		from = inverse(rgbMatrix(adobePrimaries))
	}
	for i := 0; i < len(m.Pix); i += 4 {
		xyz := mulVec(toXYZ, [3]float64{srgbLinear(m.Pix[i]), srgbLinear(m.Pix[i+1]), srgbLinear(m.Pix[i+2])})
		var c [3]uint8
		switch to {
		case "gray":
			g := srgbEncode(xyz[1])
			c = [3]uint8{g, g, g}
		case "display-p3":
			l := mulVec(from, xyz)
			c = [3]uint8{srgbEncode(l[0]), srgbEncode(l[1]), srgbEncode(l[2])}
		default:
			l := mulVec(from, xyz)
			for j := range 3 {
				c[j] = clamp(255 * math.Pow(math.Max(0, math.Min(1, l[j])), 256.0/563))
			}
		}
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = c[0], c[1], c[2], 255
	}
	return PNG(out)
}
