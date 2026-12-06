package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"

	"github.com/ZhijieGears/image/lcms"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/datadir"
	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/bench/moxwasm"
)

type icc struct {
	m        *image.RGBA
	src, dst []byte
}

func main() {
	src, dst, err := profiles()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bench.Footprint(func() []icc { return []icc{{inputs.Source(), src, dst}} }, func(c icc) {
		_, _ = moxwasm.Transform(c.src, c.dst, c.m.Pix, false)
	})
}

func profiles() ([]byte, []byte, error) {
	dir, err := datadir.Install()
	if err != nil {
		return nil, nil, err
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "lcms2.wasm"))
	if err != nil {
		return nil, nil, err
	}
	e, err := lcms.New(wasm, 1)
	if err != nil {
		return nil, nil, err
	}
	src, err := e.Builtin(context.Background(), lcms.SRGB)
	if err != nil {
		return nil, nil, err
	}
	dst, err := e.Builtin(context.Background(), lcms.DisplayP3)
	return src, dst, err
}
