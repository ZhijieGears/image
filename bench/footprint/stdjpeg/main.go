package main

import (
	"bytes"
	"image/jpeg"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() [][]byte { return [][]byte{inputs.JPEG()} }, func(b []byte) { _, _ = jpeg.Decode(bytes.NewReader(b)) })
}
