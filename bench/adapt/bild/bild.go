// Package bild runs anthonynsimon/bild v0.17.1's transform.Resize.
package bild

import (
	"image"

	"github.com/anthonynsimon/bild/transform"

	"github.com/ZhijieGears/image/bench/kit"
)

var Prepare = kit.PrepareResize

var Run = kit.Resizer(func(j kit.ResizeJob) image.Image {
	f := transform.Lanczos
	switch j.Filter {
	case "nearest":
		f = transform.NearestNeighbor
	case "linear":
		f = transform.Linear
	case "catmull-rom":
		f = transform.CatmullRom
	}
	return transform.Resize(j.Src, j.W, j.H, f)
})
