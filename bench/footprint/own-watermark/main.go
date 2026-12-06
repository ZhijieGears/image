package main

import (
	"fmt"
	"image"
	"image/draw"
	"os"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	f, err := ops.LoadFont()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	req := &gen.WatermarkRequest{
		Text:     gen.NewOptWatermarkText(gen.WatermarkText{Content: "Gear", Outline: gen.NewOptColor("#000000")}),
		Position: gen.NewOptWatermarkRequestPosition(gen.WatermarkRequestPositionTile), Angle: gen.NewOptFloat64(30), Size: gen.NewOptFloat64(0.2),
	}
	mark, err := ops.NewMark(req, f, ops.Env{Limits: ops.DefaultLimits()})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Source()} }, func(src *image.RGBA) {
		m := image.NewRGBA(src.Rect)
		draw.Draw(m, m.Rect, src, image.Point{}, draw.Src)
		ops.ApplyWatermark(m, req, mark)
	})
}
