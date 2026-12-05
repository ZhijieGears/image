package main

import (
	"image"

	"github.com/ZhijieGears/image/ops"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Source()} }, func(m *image.RGBA) {
		_, _ = ops.Crop(ops.Orient(m, 6), image.Rect(100, 50, 1100, 850))
	})
}
