// Package lcms runs Little CMS 2.20 as the Gear does, lcms2.wasm through the Gear's lcms package: the candidate
// Little CMS@wasm of the part ICC 转换.
package lcms

import (
	"context"
	"encoding/base64"
	"image"
	"runtime"
	"sync"

	"github.com/ZhijieGears/image/bench/kit"
	"github.com/ZhijieGears/image/lcms"
	"github.com/ZhijieGears/image/ops"
)

var Engine = sync.OnceValues(func() (*ops.Color, error) {
	b, err := kit.DataFile("lcms2.wasm")
	if err != nil {
		return nil, err
	}
	return ops.NewColor(b, runtime.GOMAXPROCS(0))
})

var targets = map[string]int{"display-p3": lcms.DisplayP3, "adobe-rgb": lcms.AdobeRGB, "gray": lcms.Gray}

func To(k map[string]any) (string, bool) {
	to, ok := k["to"].(string)
	if !ok {
		to, _ = kit.Params(k)["to"].(string)
	}
	_, known := targets[to]
	return to, known || to == "profile"
}

type Job struct {
	Engine   *ops.Color
	Src, Dst []byte
	Gray     bool
	M        *image.RGBA
}

func PrepareJob(k map[string]any) (Job, bool) {
	c, err := Engine()
	to, known := To(k)
	m := kit.Source(k)
	if err != nil || !known || m == nil {
		return Job{}, false
	}
	dst := c.Builtins[targets[to]]
	if to == "profile" {
		p, _ := kit.Params(k)["profile"].(string)
		if dst, err = base64.StdEncoding.DecodeString(p); err != nil {
			return Job{}, false
		}
	}
	return Job{c, c.Builtins[lcms.SRGB], dst, to == "gray", m}, true
}

func Unpack(px []byte, j Job) *image.RGBA {
	m := image.NewRGBA(j.M.Rect)
	for i := range j.M.Rect.Dx() * j.M.Rect.Dy() {
		if j.Gray {
			m.Pix[4*i], m.Pix[4*i+1], m.Pix[4*i+2], m.Pix[4*i+3] = px[2*i], px[2*i], px[2*i], px[2*i+1]
		} else {
			copy(m.Pix[4*i:4*i+4], px[4*i:4*i+4])
		}
	}
	return m
}

func Prepare(k map[string]any) any {
	j, ok := PrepareJob(k)
	if !ok {
		return nil
	}
	return j
}

func Run(in any) any {
	j, ok := in.(Job)
	if !ok {
		return nil
	}
	out := lcms.RGBA
	if j.Gray {
		out = lcms.GrayA
	}
	px, err := j.Engine.Engine.Transform(context.Background(), j.Src, j.Dst, lcms.RGBA, out, j.M.Pix, j.M.Rect.Dx()*j.M.Rect.Dy(), 1, lcms.CopyAlpha|lcms.BlackPointCompensation)
	if err != nil {
		return nil
	}
	return Unpack(px, j)
}
