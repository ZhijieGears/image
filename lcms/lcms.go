// Package lcms runs lcms2.wasm, Little CMS 2.20 built for WebAssembly by data/lcms2/build.sh, through gearkit's
// wasmpool.
package lcms

import (
	"context"
	"errors"
	"fmt"

	"github.com/ZhijieGears/gearkit/go/wasmpool"
)

const (
	RGBA  = 0
	CMYK  = 1
	GrayA = 2
)

const (
	SRGB      = 0
	DisplayP3 = 1
	AdobeRGB  = 2
	Gray      = 3
)

// Flags of lcms2.h (Little CMS 2.20).
const (
	BlackPointCompensation = 0x2000
	CopyAlpha              = 0x04000000
)

var (
	ErrSource = errors.New("the source ICC profile cannot be read")
	ErrTarget = errors.New("the target ICC profile cannot be read")
	ErrPair   = errors.New("no transform between these profiles")
)

type Engine struct{ pool *wasmpool.Pool }

func New(wasm []byte, instances int) (*Engine, error) {
	p, err := wasmpool.New(wasm, wasmpool.Config{
		Name: "lcms2.wasm", Alloc: "lc_alloc", Free: "lc_free",
		Exports: []string{"lc_builtin", "lc_space", "lc_transform"}, Instances: instances,
	})
	if err != nil {
		return nil, err
	}
	return &Engine{pool: p}, nil
}

func (e *Engine) Close(ctx context.Context) error { return e.pool.Close(ctx) }

func known(err error) bool {
	return errors.Is(err, ErrSource) || errors.Is(err, ErrTarget) || errors.Is(err, ErrPair)
}

func (e *Engine) Builtin(ctx context.Context, kind int) ([]byte, error) {
	var out []byte
	err := e.pool.With(ctx, known, func(in *wasmpool.Instance) error {
		size := 4096
		for {
			p, err := in.Put(ctx, nil, size)
			if err != nil {
				return err
			}
			res, err := in.Func("lc_builtin").Call(ctx, arg(kind), arg(p.P), arg(size))
			if err != nil {
				return err
			}
			n := int32(uint32(res[0])) //nolint:gosec // lc_builtin returns an i32
			if n < 0 {
				in.Release(ctx, p)
				size = int(-n)
				continue
			}
			if n == 0 {
				in.Release(ctx, p)
				return fmt.Errorf("lcms: built-in profile %d", kind)
			}
			out, err = in.Read(p, uint32(n))
			in.Release(ctx, p)
			return err
		}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Space gives the data colour space signature of a profile (ICC.1:2022 table 19, for example "RGB ", "CMYK", "GRAY"),
// or "" when the profile cannot be read.
func (e *Engine) Space(ctx context.Context, profile []byte) (string, error) {
	var out string
	err := e.pool.With(ctx, known, func(in *wasmpool.Instance) error {
		p, err := in.Put(ctx, profile, 0)
		if err != nil {
			return err
		}
		defer in.Release(ctx, p)
		res, err := in.Func("lc_space").Call(ctx, arg(p.P), arg(len(profile)))
		if err != nil {
			return err
		}
		if s := uint32(res[0]); s != 0 { //nolint:gosec // lc_space returns a u32 signature
			out = string([]byte{byte(s >> 24), byte(s >> 16), byte(s >> 8), byte(s)}) //nolint:gosec // the four bytes of the signature
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return out, nil
}

func (e *Engine) Transform(ctx context.Context, src, dst []byte, inLayout, outLayout int, in []byte, n, intent int, flags uint32) ([]byte, error) {
	outSize := map[int]int{RGBA: 4, CMYK: 4, GrayA: 2}[outLayout] * n
	var out []byte
	err := e.pool.With(ctx, known, func(m *wasmpool.Instance) error {
		var bufs []wasmpool.Buf
		defer func() { m.Release(ctx, bufs...) }()
		for _, b := range [][]byte{src, dst, in} {
			p, err := m.Put(ctx, b, 0)
			if err != nil {
				return err
			}
			bufs = append(bufs, p)
		}
		po, err := m.Put(ctx, nil, outSize)
		if err != nil {
			return err
		}
		bufs = append(bufs, po)
		res, err := m.Func("lc_transform").Call(ctx, arg(bufs[0].P), arg(len(src)), arg(bufs[1].P), arg(len(dst)),
			arg(inLayout), arg(outLayout), arg(intent), arg(flags), arg(bufs[2].P), arg(po.P), arg(n))
		if err != nil {
			return err
		}
		switch res[0] {
		case 1:
			return ErrSource
		case 2:
			return ErrTarget
		case 3:
			return ErrPair
		}
		out, err = m.Read(po, po.N)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func arg[T ~int | ~uint32](n T) uint64 { return uint64(n) }
