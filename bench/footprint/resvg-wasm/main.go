package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/datadir"
	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/resvg"
)

func main() {
	dir, err := datadir.Install()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "resvg.wasm"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var r *resvg.Renderer
	bench.Footprint(func() [][]byte {
		doc, _ := inputs.Rects(1200, 800, 2000)
		return [][]byte{doc}
	}, func(doc []byte) {
		if r == nil {
			if r, err = resvg.New(wasm, goregular.TTF, runtime.GOMAXPROCS(0)); err != nil {
				return
			}
		}
		_, _ = r.Render(context.Background(), doc, 1200, 800)
	})
}
