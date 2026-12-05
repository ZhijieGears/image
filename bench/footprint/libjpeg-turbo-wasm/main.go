package main

import (
	"image"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/bench/jpegwasm"
)

func main() {
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Source()} }, func(m *image.RGBA) {
		_, _ = jpegwasm.Encode(m, 85)
	})
}
