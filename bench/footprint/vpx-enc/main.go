package main

import (
	"bytes"
	"image"

	vpxwebp "github.com/gen2brain/vpx/webp"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []image.Image { return []image.Image{inputs.Source()} }, func(m image.Image) {
		var b bytes.Buffer
		_ = vpxwebp.Encode(&b, m, vpxwebp.EncodeOptions{Quality: 80, Method: -1})
	})
}
