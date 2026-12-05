package main

import (
	"bytes"
	"image"

	"github.com/gen2brain/jpegli"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []image.Image { return []image.Image{inputs.Source()} }, func(m image.Image) {
		var b bytes.Buffer
		_ = jpegli.Encode(&b, m, &jpegli.EncodingOptions{Quality: 85, OptimizeCoding: true, AdaptiveQuantization: true})
	})
}
