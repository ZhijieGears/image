package main

import (
	"bytes"

	"golang.org/x/image/webp"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() [][]byte { return [][]byte{inputs.WebP()} }, func(b []byte) { _, _ = webp.Decode(bytes.NewReader(b)) })
}
