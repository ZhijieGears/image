package main

import (
	"image"
	"math"

	xdraw "golang.org/x/image/draw"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func lanczos3(t float64) float64 {
	t = math.Abs(t)
	if t == 0 {
		return 1
	}
	if t >= 3 {
		return 0
	}
	return 3 * math.Sin(math.Pi*t) * math.Sin(math.Pi*t/3) / (math.Pi * math.Pi * t * t)
}

func main() {
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Photo(2400, 1600)} }, func(m *image.RGBA) {
		dst := image.NewRGBA(image.Rect(0, 0, 600, 400))
		(&xdraw.Kernel{Support: 3, At: lanczos3}).Scale(dst, dst.Rect, m, m.Rect, xdraw.Src, nil)
	})
}
