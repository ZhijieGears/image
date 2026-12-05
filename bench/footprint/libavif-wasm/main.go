package main

import (
	"bytes"
	"image"

	"github.com/gen2brain/avif"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []struct{} { return []struct{}{{}} }, func(struct{}) {
		if avif.Dynamic() == nil {
			return
		}
		var b bytes.Buffer
		if avif.Encode(&b, inputs.Photo(640, 426), avif.Options{Quality: 60, QualityAlpha: 60, Speed: 6, ChromaSubsampling: image.YCbCrSubsampleRatio420}) != nil {
			return
		}
		_, _ = avif.Decode(bytes.NewReader(b.Bytes()), avif.Options{AutoRotate: true})
	})
}
