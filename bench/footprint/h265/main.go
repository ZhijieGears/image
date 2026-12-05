package main

import (
	"bytes"

	"github.com/gen2brain/h265/heic"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []struct{} { return []struct{}{{}} }, func(struct{}) {
		var b bytes.Buffer
		if heic.Encode(&b, inputs.Photo(640, 426), heic.EncodeOptions{Quality: 60}) != nil {
			return
		}
		_, _ = heic.Decode(bytes.NewReader(b.Bytes()), heic.Options{AutoRotate: true})
	})
}
