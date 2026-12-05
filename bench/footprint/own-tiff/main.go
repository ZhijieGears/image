package main

import (
	"image"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Source()} }, func(m *image.RGBA) {
		b, p, err := ops.Encode([]*image.RGBA{m}, ops.Out{Format: gen.OutputFormatTiff})
		if p != nil || err != nil {
			return
		}
		if s, p := ops.Open(b, ops.Env{Limits: ops.DefaultLimits()}); p == nil {
			_, _ = s.Page(0)
		}
	})
}
