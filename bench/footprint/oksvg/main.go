package main

import (
	"bytes"
	"image"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() [][]byte {
		doc, _ := inputs.Rects(1200, 800, 2000)
		return [][]byte{doc}
	}, func(doc []byte) {
		icon, err := oksvg.ReadIconStream(bytes.NewReader(doc), oksvg.IgnoreErrorMode)
		if err != nil {
			return
		}
		m := image.NewRGBA(image.Rect(0, 0, 1200, 800))
		icon.SetTarget(0, 0, 1200, 800)
		icon.Draw(rasterx.NewDasher(1200, 800, rasterx.NewScannerGV(1200, 800, m, m.Bounds())), 1)
	})
}
