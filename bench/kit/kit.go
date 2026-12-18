package kit

import (
	"context"
	"encoding/base64"
	"image"
	"os"
	"path/filepath"
	"sync"

	"github.com/ZhijieGears/gearkit/go/datapack"

	gear "github.com/ZhijieGears/image"
	"github.com/ZhijieGears/image/imagecheck"
	"github.com/ZhijieGears/image/ops"
)

var Num = imagecheck.Num

func Map(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func Params(k map[string]any) map[string]any { return Map(k["params"]) }

func Output(k map[string]any) (format string, quality int, lossless bool) {
	o := Map(Params(k)["output"])
	format, _ = o["format"].(string)
	lossless, _ = o["lossless"].(bool)
	return format, int(Num(o["quality"])), lossless
}

func Data(k map[string]any) []byte {
	if b, ok := k["bytes"].([]byte); ok {
		return b
	}
	s, _ := k["value"].(string)
	b, _ := base64.StdEncoding.DecodeString(s)
	return b
}

var env = ops.Env{Limits: ops.DefaultLimits()}

func Open(b []byte) (*ops.Source, *ops.Problem) { return ops.Open(context.Background(), b, env) }

func Source(k map[string]any) *image.RGBA {
	if m, ok := k["rgba"].(*image.RGBA); ok {
		return m
	}
	s, p := Open(Data(k))
	if p != nil {
		return nil
	}
	m, p := s.Page(0)
	if p != nil {
		return nil
	}
	return ops.RGBA(m)
}

func Decodes(k map[string]any, format string) bool {
	if _, ok := k["bytes"]; ok {
		return true
	}
	return k["input"] == format
}

var installed = sync.OnceValues(func() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "gears", "load", "image")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, datapack.Install(dir, gear.Manifest)
})

func DataFile(name string) ([]byte, error) {
	dir, err := installed()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, name))
}
