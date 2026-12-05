package main

import (
	"bytes"
	"image"

	"github.com/HugoSmits86/nativewebp"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []image.Image { return []image.Image{inputs.Source()} }, func(m image.Image) {
		var b bytes.Buffer
		_ = nativewebp.Encode(&b, m, nil)
	})
}
