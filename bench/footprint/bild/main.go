package main

import (
	"image"

	"github.com/anthonynsimon/bild/transform"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Photo(2400, 1600)} }, func(m *image.RGBA) {
		_ = transform.Resize(m, 600, 400, transform.Lanczos)
	})
}
