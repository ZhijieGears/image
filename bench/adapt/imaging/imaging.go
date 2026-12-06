// Package imaging runs disintegration/imaging v1.6.2's Resize.
package imaging

import (
	"image"

	"github.com/disintegration/imaging"

	"github.com/ZhijieGears/image/bench/kit"
)

var Prepare = kit.PrepareResize

var Run = kit.Resizer(func(j kit.ResizeJob) image.Image {
	f := imaging.Lanczos
	switch j.Filter {
	case "nearest":
		f = imaging.NearestNeighbor
	case "linear":
		f = imaging.Linear
	case "catmull-rom":
		f = imaging.CatmullRom
	}
	return imaging.Resize(j.Src, j.W, j.H, f)
})
