package main

import (
	"bytes"

	"github.com/gen2brain/pngn"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []struct{} { return []struct{}{{}} }, func(struct{}) {
		var b bytes.Buffer
		if pngn.Encode(&b, inputs.Source()) != nil {
			return
		}
		_, _ = pngn.Decode(bytes.NewReader(b.Bytes()))
	})
}
