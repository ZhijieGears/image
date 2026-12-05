package main

import (
	"bytes"

	"github.com/gen2brain/gav1d/avif"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []struct{} { return []struct{}{{}} }, func(struct{}) {
		var b bytes.Buffer
		if avif.Encode(&b, inputs.Photo(640, 426), avif.EncodeOptions{Quality: 60, Speed: -1}) != nil {
			return
		}
		_, _ = avif.Decode(bytes.NewReader(b.Bytes()), avif.Options{AutoRotate: true})
	})
}
