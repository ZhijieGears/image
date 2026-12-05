package main

import (
	"bytes"
	"image"

	"golang.org/x/image/bmp"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Source()} }, func(m *image.RGBA) {
		_, _ = bmp.Decode(bytes.NewReader(inputs.BMP(m)))
	})
}
