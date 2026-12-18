// Package resvg runs resvg 0.50.0 as the Gear does, resvg.wasm through ops.Open: the candidate resvg@wasm of the
// part SVG 栅格化.
package resvg

import (
	"context"
	"runtime"
	"sync"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/ZhijieGears/image/bench/kit"
	"github.com/ZhijieGears/image/ops"
	"github.com/ZhijieGears/image/resvg"
)

var renderer = sync.OnceValues(func() (*resvg.Renderer, error) {
	b, err := kit.DataFile("resvg.wasm")
	if err != nil {
		return nil, err
	}
	return resvg.New(b, goregular.TTF, runtime.GOMAXPROCS(0))
})

type job struct {
	doc   []byte
	scale float64
	env   ops.Env
}

func Prepare(k map[string]any) any {
	r, err := renderer()
	if err != nil {
		return nil
	}
	scale := 1.0
	if s, ok := kit.Params(k)["scale"]; ok {
		scale = kit.Num(s)
	}
	return job{kit.Data(k), scale, ops.Env{Limits: ops.DefaultLimits(), SVG: func() (*resvg.Renderer, error) { return r, nil }}}
}

func Run(in any) any {
	j, ok := in.(job)
	if !ok {
		return nil
	}
	s, p := ops.Open(context.Background(), j.doc, j.env)
	if p != nil {
		return nil
	}
	if p := s.Scale(j.scale); p != nil {
		return nil
	}
	m, p := s.Page(0)
	if p != nil {
		return nil
	}
	return m
}
