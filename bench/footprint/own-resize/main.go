package main

import (
	"image"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Photo(2400, 1600)} }, func(m *image.RGBA) {
		_ = ops.Resize(m, 600, 400, ops.FilterOf(gen.NewOptResizeFilter(gen.ResizeFilterLanczos3)))
	})
}
