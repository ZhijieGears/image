// Package resvg runs resvg.wasm, resvg 0.50.0 built for WebAssembly by data/resvg/build.sh, through gearkit's wasmpool.
package resvg

import (
	"context"
	"encoding/binary"
	"errors"
	"math"

	"github.com/ZhijieGears/gearkit/go/wasmpool"
)

var ErrDocument = errors.New("the SVG document cannot be parsed")

type Renderer struct{ pool *wasmpool.Pool }

func New(wasm, font []byte, instances int) (*Renderer, error) {
	p, err := wasmpool.New(wasm, wasmpool.Config{
		Name: "resvg.wasm", Alloc: "rs_alloc", Free: "rs_free", FreeSized: true,
		Exports: []string{"rs_font", "rs_size", "rs_render"}, Instances: instances,
		Init: func(ctx context.Context, in *wasmpool.Instance) error {
			b, err := in.Put(ctx, font, 0)
			if err != nil {
				return err
			}
			defer in.Release(ctx, b)
			res, err := in.Func("rs_font").Call(ctx, uint64(b.P), uint64(b.N))
			if err != nil {
				return err
			}
			if res[0] == 0 {
				return errors.New("resvg.wasm read no face from the font")
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	return &Renderer{pool: p}, nil
}

func (r *Renderer) Close(ctx context.Context) error { return r.pool.Close(ctx) }

func known(err error) bool { return errors.Is(err, ErrDocument) }

func (r *Renderer) Size(ctx context.Context, doc []byte) (float64, float64, error) {
	var w, h float64
	err := r.pool.With(ctx, known, func(in *wasmpool.Instance) error {
		d, err := in.Put(ctx, doc, 0)
		if err != nil {
			return err
		}
		out, err := in.Put(ctx, nil, 8)
		if err != nil {
			in.Release(ctx, d)
			return err
		}
		defer in.Release(ctx, d, out)
		res, err := in.Func("rs_size").Call(ctx, uint64(d.P), uint64(len(doc)), uint64(out.P))
		if err != nil {
			return err
		}
		if res[0] != 0 {
			return ErrDocument
		}
		b, err := in.Read(out, 8)
		if err != nil {
			return err
		}
		w = float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
		h = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4:])))
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return w, h, nil
}

func (r *Renderer) Render(ctx context.Context, doc []byte, w, h int) ([]byte, error) {
	var pix []byte
	err := r.pool.With(ctx, known, func(in *wasmpool.Instance) error {
		d, err := in.Put(ctx, doc, 0)
		if err != nil {
			return err
		}
		out, err := in.Put(ctx, nil, w*h*4)
		if err != nil {
			in.Release(ctx, d)
			return err
		}
		defer in.Release(ctx, d, out)
		res, err := in.Func("rs_render").Call(ctx, uint64(d.P), uint64(len(doc)), uint64(w), uint64(h), uint64(out.P)) //nolint:gosec // lengths and sizes within the limits
		if err != nil {
			return err
		}
		if res[0] != 0 {
			return ErrDocument
		}
		pix, err = in.Read(out, out.N)
		return err
	})
	if err != nil {
		return nil, err
	}
	return pix, nil
}
