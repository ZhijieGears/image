package main

import (
	"bytes"

	vpxwebp "github.com/gen2brain/vpx/webp"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() [][]byte { return [][]byte{inputs.WebP()} }, func(b []byte) { _, _ = vpxwebp.Decode(bytes.NewReader(b), vpxwebp.Options{ToRGBA: true}) })
}
