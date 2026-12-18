// Package moxcms runs moxcms.wasm, moxcms 0.9.2 built for WebAssembly by wasm/build.sh, through gearkit's wasmpool:
// the candidate moxcms@wasm of the part ICC 转换.
package moxcms

import (
	"context"
	_ "embed"
	"errors"
	"runtime"
	"sync"

	"github.com/ZhijieGears/gearkit/go/wasmpool"
	"github.com/ZhijieGears/image/bench/adapt/lcms"
)

//go:embed moxcms.wasm
var wasm []byte

var pool = sync.OnceValues(func() (*wasmpool.Pool, error) {
	return wasmpool.New(wasm, wasmpool.Config{
		Name: "moxcms.wasm", Alloc: "mx_alloc", Free: "mx_free", FreeSized: true, Exports: []string{"mx_transform"},
		Instances: runtime.GOMAXPROCS(0),
	})
})

var errRefused = errors.New("moxcms refused the profiles")

type job struct {
	p *wasmpool.Pool
	lcms.Job
}

func Prepare(k map[string]any) any {
	p, err := pool()
	j, ok := lcms.PrepareJob(k)
	if err != nil || !ok {
		return nil
	}
	return job{p, j}
}

func Run(in any) any {
	j, ok := in.(job)
	if !ok {
		return nil
	}
	px, err := transform(j.p, j.Src, j.Dst, j.M.Pix, j.Gray)
	if err != nil {
		return nil
	}
	return lcms.Unpack(px, j.Job)
}

func transform(p *wasmpool.Pool, src, dst, rgba []byte, gray bool) ([]byte, error) {
	n := len(rgba) / 4
	channels, g := 4, uint64(0)
	if gray {
		channels, g = 2, 1
	}
	var out []byte
	err := p.With(context.Background(), nil, func(in *wasmpool.Instance) error {
		ctx := context.Background()
		var bufs []wasmpool.Buf
		defer func() { in.Release(ctx, bufs...) }()
		for _, b := range []struct {
			data []byte
			n    int
		}{{src, 0}, {dst, 0}, {rgba, 0}, {nil, channels * n}} {
			buf, err := in.Put(ctx, b.data, b.n)
			if err != nil {
				return err
			}
			bufs = append(bufs, buf)
		}
		res, err := in.Func("mx_transform").Call(ctx, uint64(bufs[0].P), uint64(len(src)), uint64(bufs[1].P), uint64(len(dst)),
			uint64(bufs[2].P), uint64(n), g, uint64(bufs[3].P))
		if err != nil {
			return err
		}
		if res[0] != 0 {
			return errRefused
		}
		out, err = in.Read(bufs[3], uint32(channels*n))
		return err
	})
	return out, err
}
