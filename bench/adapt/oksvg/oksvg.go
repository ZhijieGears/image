// Package oksvg runs srwiley/oksvg v0.0.0-20261205032132-34f653cf59c4 with rasterx.
package oksvg

import (
	"bytes"
	"image"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"

	"github.com/ZhijieGears/image/bench/kit"
)

var Prepare = kit.PrepareSVG

func Run(in any) any {
	j, ok := in.(kit.SVGJob)
	if !ok {
		return nil
	}
	icon, err := oksvg.ReadIconStream(bytes.NewReader(j.Doc), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil
	}
	m := image.NewRGBA(image.Rect(0, 0, j.W, j.H))
	icon.SetTarget(0, 0, float64(j.W), float64(j.H))
	icon.Draw(rasterx.NewDasher(j.W, j.H, rasterx.NewScannerGV(j.W, j.H, m, m.Bounds())), 1)
	return m
}
