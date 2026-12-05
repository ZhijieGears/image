package main

import (
	"bytes"

	"github.com/gen2brain/jpegn"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() [][]byte { return [][]byte{inputs.JPEG()} }, func(b []byte) {
		_, _ = jpegn.Decode(bytes.NewReader(b), &jpegn.Options{ToRGBA: true, UpsampleMethod: jpegn.CatmullRom})
	})
}
