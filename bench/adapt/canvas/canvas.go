// Package canvas runs tdewolff/canvas v0.0.0-20261118111642-891200a8cf2b's SVG parser and rasterizer.
package canvas

import (
	"bytes"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"

	"github.com/ZhijieGears/image/bench/kit"
)

var Prepare = kit.PrepareSVG

func Run(in any) (out any) {
	j, ok := in.(kit.SVGJob)
	if !ok {
		return nil
	}
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	c, err := canvas.ParseSVG(bytes.NewReader(j.Doc))
	if err != nil || c.W == 0 {
		return nil
	}
	return rasterizer.Draw(c, canvas.DPMM(float64(j.W)/c.W), canvas.SRGBColorSpace{})
}
