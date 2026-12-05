package main

import (
	"bytes"
	"image/png"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []struct{} { return []struct{}{{}} }, func(struct{}) {
		var b bytes.Buffer
		if png.Encode(&b, inputs.Source()) != nil {
			return
		}
		_, _ = png.Decode(bytes.NewReader(b.Bytes()))
	})
}
