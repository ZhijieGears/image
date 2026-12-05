package main

import (
	"bytes"
	"image"

	"golang.org/x/image/tiff"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Source()} }, func(m *image.RGBA) {
		_, _ = tiff.Decode(bytes.NewReader(inputs.TIFF(m)))
	})
}
