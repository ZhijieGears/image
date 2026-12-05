package main

import (
	"bytes"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() [][]byte {
		doc, _ := inputs.Rects(1200, 800, 2000)
		return [][]byte{doc}
	}, func(doc []byte) {
		c, err := canvas.ParseSVG(bytes.NewReader(doc))
		if err != nil || c.W == 0 {
			return
		}
		_ = rasterizer.Draw(c, canvas.DPMM(1200/c.W), canvas.SRGBColorSpace{})
	})
}
