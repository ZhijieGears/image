// Package littleexif runs little_exif.wasm, little_exif 0.6.23 built for WebAssembly by wasm/build.sh, through
// gearkit's wasmpool: the candidate little_exif@wasm of the part EXIF 读写.
package littleexif

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/ZhijieGears/gearkit/go/wasmpool"
	"github.com/ZhijieGears/image/bench/kit"
	"github.com/ZhijieGears/image/gen"
)

//go:embed little_exif.wasm
var wasm []byte

var pool = sync.OnceValues(func() (*wasmpool.Pool, error) {
	return wasmpool.New(wasm, wasmpool.Config{
		Name: "little_exif.wasm", Alloc: "lx_alloc", Free: "lx_free", FreeSized: true, Exports: []string{"lx_run"},
		Instances: runtime.GOMAXPROCS(0),
	})
})

var errRefused = errors.New("little_exif refused the file")

type job struct {
	p    *wasmpool.Pool
	b    []byte
	b64  string
	fmt  uint64
	edit bool
}

func Prepare(k map[string]any) any {
	p, err := pool()
	if err != nil {
		return nil
	}
	f := map[any]uint64{"png": 1, "webp": 2}[k["input"]]
	if k["edits"] == true {
		return job{p: p, b64: base64.StdEncoding.EncodeToString(kit.Data(k)), fmt: f, edit: true}
	}
	return job{p: p, b: kit.Data(k), fmt: f}
}

func Run(in any) any {
	j, ok := in.(job)
	if !ok {
		return nil
	}
	if j.edit {
		b, err := base64.StdEncoding.DecodeString(j.b64)
		if err != nil {
			return nil
		}
		j.b = b
	}
	out, err := run(j)
	if err != nil {
		return nil
	}
	if j.edit {
		return base64.StdEncoding.EncodeToString(out)
	}
	return tags(string(out))
}

func run(j job) ([]byte, error) {
	var out []byte
	err := j.p.With(context.Background(), nil, func(in *wasmpool.Instance) error {
		ctx := context.Background()
		src, err := in.Put(ctx, j.b, 0)
		if err != nil {
			return err
		}
		n, err := in.Put(ctx, nil, 4)
		if err != nil {
			in.Release(ctx, src)
			return err
		}
		defer in.Release(ctx, src, n)
		edit := uint64(0)
		if j.edit {
			edit = 1
		}
		res, err := in.Func("lx_run").Call(ctx, uint64(src.P), uint64(len(j.b)), j.fmt, edit, uint64(n.P))
		if err != nil {
			return err
		}
		if res[0] == 0 {
			return errRefused
		}
		size, err := in.Read(n, 4)
		if err != nil {
			return err
		}
		buf := wasmpool.Buf{P: uint32(res[0]), N: binary.LittleEndian.Uint32(size)}
		defer in.Release(ctx, buf)
		out, err = in.Read(buf, buf.N)
		return err
	})
	return out, err
}

func tags(lines string) []gen.ExifTag {
	out := []gen.ExifTag{}
	for l := range strings.Lines(lines) {
		f := strings.SplitN(strings.TrimSuffix(l, "\n"), "\t", 4)
		if len(f) != 4 {
			return nil
		}
		tag, err := strconv.Atoi(f[1])
		if err != nil {
			return nil
		}
		out = append(out, gen.ExifTag{Ifd: gen.ExifTagIfd(f[0]), Tag: tag, Type: gen.ExifTagType(f[2]), Value: f[3]})
	}
	return out
}
