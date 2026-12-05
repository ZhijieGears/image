package main

import (
	"bytes"
	"image"
	"image/jpeg"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []image.Image { return []image.Image{inputs.Source()} }, func(m image.Image) {
		var b bytes.Buffer
		_ = jpeg.Encode(&b, m, &jpeg.Options{Quality: 85})
	})
}
