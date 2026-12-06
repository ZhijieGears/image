// Package libjpegturbo runs jpeg.wasm, libjpeg-turbo 3.2.1 built for WebAssembly by wasm/build.sh, through the Gear's wasmpool:
// the candidate libjpeg-turbo@wasm of the part JPEG 编码.
package libjpegturbo

import (
	"context"
	_ "embed"
	"encoding/binary"
	"image"
	"runtime"
	"sync"

	"github.com/ZhijieGears/image/bench/kit"
	"github.com/ZhijieGears/image/ops"
	"github.com/ZhijieGears/image/wasmpool"
)

//go:embed jpeg.wasm
var wasm []byte

var pool = sync.OnceValues(func() (*wasmpool.Pool, error) {
	return wasmpool.New(wasm, wasmpool.Config{
		Name: "jpeg.wasm", Alloc: "lj_alloc", Free: "lj_free", Exports: []string{"lj_encode"},
		Instances: runtime.GOMAXPROCS(0),
	})
})

type job struct {
	p       *wasmpool.Pool
	m       *image.RGBA
	quality int
}

func PrepareEncode(k map[string]any) any {
	p, err := pool()
	m := kit.Opaque(k)
	if err != nil || m == nil {
		return nil
	}
	_, q, _ := kit.Output(k)
	return job{p, ops.RGBA(m), q}
}

func Encode(in any) any {
	j, ok := in.(job)
	if !ok {
		return nil
	}
	if b, err := encode(j.p, j.m, j.quality); err == nil {
		return b
	}
	return nil
}

func encode(p *wasmpool.Pool, m *image.RGBA, quality int) ([]byte, error) {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	pix := m.Pix
	if m.Stride != 4*w {
		pix = make([]byte, 0, 4*w*h)
		for y := range h {
			pix = append(pix, m.Pix[y*m.Stride:y*m.Stride+4*w]...)
		}
	}
	var out []byte
	var err error
	err = p.With(context.Background(), nil, func(in *wasmpool.Instance) error {
		src, err := in.Put(context.Background(), pix, 0)
		if err != nil {
			return err
		}
		res, err := in.Put(context.Background(), nil, 8)
		if err != nil {
			in.Release(context.Background(), src)
			return err
		}
		defer in.Release(context.Background(), src, res)
		if _, err := in.Func("lj_encode").Call(context.Background(), uint64(src.P), uint64(w), uint64(h), uint64(quality), uint64(res.P)); err != nil {
			return err
		}
		ptr, err := in.Read(res, 8)
		if err != nil {
			return err
		}
		stream := wasmpool.Buf{P: binary.LittleEndian.Uint32(ptr), N: binary.LittleEndian.Uint32(ptr[4:])}
		defer in.Release(context.Background(), stream)
		out, err = in.Read(stream, stream.N)
		return err
	})
	return out, err
}
