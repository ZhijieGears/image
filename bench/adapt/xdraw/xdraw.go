// Package xdraw runs golang.org/x/image/draw v0.48.0's interpolators.
package xdraw

import (
	"image"
	"math"

	"golang.org/x/image/draw"

	"github.com/ZhijieGears/image/bench/kit"
)

// Lanczos with a = 3: sinc(t)·sinc(t/3) for |t| < 3 (Duchon, Lanczos filtering in one and two dimensions (1979)).
func lanczos3(t float64) float64 {
	t = math.Abs(t)
	if t == 0 {
		return 1
	}
	if t >= 3 {
		return 0
	}
	pt := math.Pi * t
	return 3 * math.Sin(pt) * math.Sin(pt/3) / (pt * pt)
}

var Prepare = kit.PrepareResize

var Run = kit.Resizer(func(j kit.ResizeJob) image.Image {
	var k draw.Interpolator
	switch j.Filter {
	case "nearest":
		k = draw.NearestNeighbor
	case "linear":
		k = draw.BiLinear
	case "catmull-rom":
		k = draw.CatmullRom
	default:
		k = &draw.Kernel{Support: 3, At: lanczos3}
	}
	dst := image.NewRGBA(image.Rect(0, 0, j.W, j.H))
	k.Scale(dst, dst.Rect, j.Src, j.Src.Rect, draw.Src, nil)
	return dst
})
