package main

import (
	"bytes"
	"image"

	"github.com/gen2brain/jpegn"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []image.Image { return []image.Image{inputs.Source()} }, func(m image.Image) {
		var b bytes.Buffer
		_ = jpegn.Encode(&b, m, &jpegn.EncodeOptions{Quality: 85, Subsampling: jpegn.Subsample420})
	})
}
