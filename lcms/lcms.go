// Package lcms runs lcms2.wasm, Little CMS 2.20 built for WebAssembly by data/lcms2/build.sh, in wazero v1.12.0
// (https://github.com/tetratelabs/wazero/tree/v1.12.0).
package lcms

import (
	"context"
	"errors"
	"fmt"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// Layouts of pixels, as data/lcms2/glue.c numbers them: 8 bits a sample, interleaved.
const (
	RGBA  = 0
	CMYK  = 1
	GrayA = 2
)

// Built-in profiles, as data/lcms2/glue.c numbers them.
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

type Engine struct {
	rt       wazero.Runtime
	compiled wazero.CompiledModule
	idle     chan *instance
	slots    chan struct{}
}

type instance struct {
	mod                                    api.Module
	alloc, free, builtin, space, transform api.Function
}

// New compiles lcms2.wasm; instances, at most instances of them, are made as calls need them.
func New(wasm []byte, instances int) (*Engine, error) {
	if instances < 1 {
		return nil, fmt.Errorf("lcms: %d instances", instances)
	}
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2))
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		return nil, err
	}
	compiled, err := rt.CompileModule(ctx, wasm)
	if err != nil {
		return nil, err
	}
	return &Engine{rt: rt, compiled: compiled, idle: make(chan *instance, instances), slots: make(chan struct{}, instances)}, nil
}

func (e *Engine) newInstance() (*instance, error) {
	mod, err := e.rt.InstantiateModule(context.Background(), e.compiled,
		wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize"))
	if err != nil {
		return nil, err
	}
	in := &instance{
		mod: mod, alloc: mod.ExportedFunction("lc_alloc"), free: mod.ExportedFunction("lc_free"),
		builtin: mod.ExportedFunction("lc_builtin"), space: mod.ExportedFunction("lc_space"),
		transform: mod.ExportedFunction("lc_transform"),
	}
	if in.alloc == nil || in.free == nil || in.builtin == nil || in.space == nil || in.transform == nil {
		_ = mod.Close(context.Background())
		return nil, errors.New("lcms2.wasm lacks an lc_ function")
	}
	return in, nil
}

// with runs f on an idle instance; an instance whose call fails (traps) is dropped.
func (e *Engine) with(ctx context.Context, f func(in *instance) error) error {
	var in *instance
	select {
	case in = <-e.idle:
	default:
		select {
		case in = <-e.idle:
		case e.slots <- struct{}{}:
			var err error
			if in, err = e.newInstance(); err != nil {
				<-e.slots
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := f(in); err != nil {
		var known bool
		for _, k := range []error{ErrSource, ErrTarget, ErrPair} {
			known = known || errors.Is(err, k)
		}
		if !known {
			_ = in.mod.Close(context.Background())
			<-e.slots
			return err
		}
		e.idle <- in
		return err
	}
	e.idle <- in
	return nil
}

func (in *instance) put(ctx context.Context, b []byte) (uint32, error) {
	res, err := in.alloc.Call(ctx, uint64(max(len(b), 1)))
	if err != nil {
		return 0, err
	}
	p := uint32(res[0]) //nolint:gosec // a wasm32 pointer
	if p == 0 {
		return 0, errors.New("lcms2.wasm is out of memory")
	}
	if !in.mod.Memory().Write(p, b) {
		return 0, errors.New("buffer outside the module's memory")
	}
	return p, nil
}

func (in *instance) release(ctx context.Context, ps ...uint32) {
	for _, p := range ps {
		if p != 0 {
			_, _ = in.free.Call(ctx, uint64(p))
		}
	}
}

// Builtin gives a built-in profile as ICC bytes.
func (e *Engine) Builtin(ctx context.Context, kind int) ([]byte, error) {
	var out []byte
	err := e.with(ctx, func(in *instance) error {
		size := 4096
		for {
			p, err := in.put(ctx, make([]byte, size))
			if err != nil {
				return err
			}
			res, err := in.builtin.Call(ctx, arg(kind), arg(p), arg(size))
			if err != nil {
				return err
			}
			n := int32(uint32(res[0])) //nolint:gosec // lc_builtin returns an i32
			if n < 0 {
				in.release(ctx, p)
				size = int(-n)
				continue
			}
			if n == 0 {
				in.release(ctx, p)
				return fmt.Errorf("lcms: built-in profile %d", kind)
			}
			b, ok := in.mod.Memory().Read(p, uint32(n))
			if !ok {
				return errors.New("profile outside the module's memory")
			}
			out = append([]byte(nil), b...)
			in.release(ctx, p)
			return nil
		}
	})
	return out, err
}

// Space gives the data colour space signature of a profile (ICC.1:2022 table 19, for example "RGB ", "CMYK", "GRAY"),
// or "" when the profile cannot be read.
func (e *Engine) Space(ctx context.Context, profile []byte) (string, error) {
	var out string
	err := e.with(ctx, func(in *instance) error {
		p, err := in.put(ctx, profile)
		if err != nil {
			return err
		}
		defer in.release(ctx, p)
		res, err := in.space.Call(ctx, uint64(p), uint64(len(profile)))
		if err != nil {
			return err
		}
		if s := uint32(res[0]); s != 0 { //nolint:gosec // lc_space returns a u32 signature
			out = string([]byte{byte(s >> 24), byte(s >> 16), byte(s >> 8), byte(s)}) //nolint:gosec // the four bytes of the signature
		}
		return nil
	})
	return out, err
}

// Transform converts n pixels of in, laid out as inLayout in profile src, to outLayout in profile dst.
func (e *Engine) Transform(ctx context.Context, src, dst []byte, inLayout, outLayout int, in []byte, n, intent int, flags uint32) ([]byte, error) {
	outSize := map[int]int{RGBA: 4, CMYK: 4, GrayA: 2}[outLayout] * n
	var out []byte
	err := e.with(ctx, func(m *instance) error {
		ps, err := m.put(ctx, src)
		if err != nil {
			return err
		}
		pd, err := m.put(ctx, dst)
		if err != nil {
			m.release(ctx, ps)
			return err
		}
		pi, err := m.put(ctx, in)
		if err != nil {
			m.release(ctx, ps, pd)
			return err
		}
		po, err := m.put(ctx, make([]byte, outSize))
		defer m.release(ctx, ps, pd, pi, po)
		if err != nil {
			return err
		}
		res, err := m.transform.Call(ctx, arg(ps), arg(len(src)), arg(pd), arg(len(dst)),
			arg(inLayout), arg(outLayout), arg(intent), arg(flags), arg(pi), arg(po), arg(n))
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
		b, ok := m.mod.Memory().Read(po, uint32(outSize)) //nolint:gosec // at most the image's pixels
		if !ok {
			return errors.New("pixels outside the module's memory")
		}
		out = append([]byte(nil), b...)
		return nil
	})
	return out, err
}

// arg passes a size, pointer, layout or flag set, never negative, as a WebAssembly argument.
func arg[T ~int | ~uint32](n T) uint64 { return uint64(n) }
