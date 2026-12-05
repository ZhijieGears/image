package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ZhijieGears/image/lcms"
	"github.com/ZhijieGears/image/ops"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/datadir"
	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	dir, err := datadir.Install()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "lcms2.wasm"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var c *ops.Color
	bench.Footprint(func() []*image.RGBA { return []*image.RGBA{inputs.Source()} }, func(m *image.RGBA) {
		if c == nil {
			if c, err = ops.NewColor(wasm, runtime.GOMAXPROCS(0)); err != nil {
				return
			}
		}
		n := m.Rect.Dx() * m.Rect.Dy()
		_, _ = c.Engine.Transform(context.Background(), c.Builtins[lcms.SRGB], c.Builtins[lcms.DisplayP3], lcms.RGBA, lcms.RGBA, m.Pix, n, 1, lcms.CopyAlpha|lcms.BlackPointCompensation)
	})
}
