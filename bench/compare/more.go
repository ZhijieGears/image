package compare

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"

	"github.com/ZhijieGears/image/bench/datadir"
	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/bench/moxwasm"
	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/lcms"
	"github.com/ZhijieGears/image/ops"
)

func init() {
	Parts = append(Parts, orientCrop, tiffCodec, bmpCodec, iccConvert)
}

func params(k map[string]any) map[string]any {
	p, _ := k["params"].(map[string]any)
	return p
}

var orientCrop = Part{
	Name: "裁剪与方向",
	File: "transform.json",
	Select: func(c map[string]any) bool {
		_, resize := params(c)["resize"]
		return c["valid"] == true && !resize
	},
	Input: []string{"value"},
	Generate: func() []map[string]any {
		src := inputs.Source()
		ref, _ := ops.Crop(inputs.Rotated(src), image.Rect(100, 50, 1100, 850))
		return []map[string]any{{
			"rgba": src, "orientation": 6.0,
			"params": map[string]any{"crop": map[string]any{"left": 100.0, "top": 50.0, "width": 1000.0, "height": 800.0}},
			"image":  map[string]any{"ref": inputs.PNG(ref), "max_diff": 0.0},
		}}
	},
	Check:      pixels,
	Candidates: []Candidate{{Name: Own, Footprint: "own-orient", Run: OwnOrient}},
}

func OwnOrient(k map[string]any) any {
	var m *image.RGBA
	if src, ok := k["rgba"].(*image.RGBA); ok {
		m = ops.Orient(src, int(num(k["orientation"])))
	} else {
		s, p := ops.Open(data(k), ops.Env{Limits: ops.DefaultLimits()})
		if p != nil {
			return nil
		}
		if m, p = s.Oriented(0, true); p != nil {
			return nil
		}
	}
	if c, ok := params(k)["crop"].(map[string]any); ok {
		l, t := int(num(c["left"])), int(num(c["top"]))
		var in bool
		if m, in = ops.Crop(m, image.Rect(l, t, l+int(num(c["width"])), t+int(num(c["height"])))); !in {
			return nil
		}
	}
	return m
}

func pagesOf(k map[string]any) []image.Image {
	s, p := ops.Open(data(k), ops.Env{Limits: ops.DefaultLimits()})
	if p != nil {
		return nil
	}
	idx := []int{}
	if ps, ok := params(k)["pages"].([]any); ok {
		for _, v := range ps {
			idx = append(idx, int(num(v))-1)
		}
	} else {
		for i := range s.Pages {
			idx = append(idx, i)
		}
	}
	out := make([]image.Image, 0, len(idx))
	for _, i := range idx {
		m, p := s.Page(i)
		if p != nil {
			return nil
		}
		out = append(out, m)
	}
	return out
}

func outputFormat(k map[string]any) string {
	o, _ := params(k)["output"].(map[string]any)
	f, _ := o["format"].(string)
	return f
}

func pageCheck(got any, k map[string]any) bool {
	ws, _ := k["images"].([]any)
	if w, ok := k["image"]; ok {
		ws = []any{w}
	}
	switch g := got.(type) {
	case []image.Image:
		if len(g) != len(ws) {
			return false
		}
		for i, m := range g {
			w, _ := ws[i].(map[string]any)
			if !pixels(m, map[string]any{"image": w}) {
				return false
			}
		}
		return true
	case []byte:
		s, p := ops.Open(g, ops.Env{Limits: ops.DefaultLimits()})
		if p != nil || len(ws) == 0 {
			return false
		}
		w, _ := ws[0].(map[string]any)
		if n, ok := w["pages"].(float64); ok && int(n) != s.Pages {
			return false
		}
		m, p := s.Page(0)
		return p == nil && pixels(m, map[string]any{"image": w})
	}
	return false
}

func pageRun(format string, dec func(k map[string]any) []image.Image, enc func([]*image.RGBA) []byte) func(map[string]any) any {
	return func(k map[string]any) any {
		var pages []image.Image
		if m, ok := k["rgba"].(*image.RGBA); ok {
			pages = []image.Image{m}
		} else if pages = dec(k); pages == nil {
			return nil
		}
		if outputFormat(k) != format {
			return pages
		}
		rgba := make([]*image.RGBA, len(pages))
		for i, m := range pages {
			rgba[i] = ops.RGBA(m)
		}
		if b := enc(rgba); b != nil {
			return b
		}
		return nil
	}
}

func ownEncode(f gen.OutputFormat) func([]*image.RGBA) []byte {
	return func(pages []*image.RGBA) []byte {
		b, p, err := ops.Encode(pages, ops.Out{Format: f})
		if p != nil || err != nil {
			return nil
		}
		return b
	}
}

func formatCases(format string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		return c["valid"] == true && (c["input"] == format || outputFormat(c) == format)
	}
}

func bigCodecCases(format string, file []byte) []map[string]any {
	ref := map[string]any{"ref": inputs.PNG(inputs.Source()), "max_diff": 0.0}
	return []map[string]any{
		{"bytes": file, "image": ref},
		{"rgba": inputs.Source(), "params": map[string]any{"output": map[string]any{"format": format}}, "image": ref},
	}
}

var tiffCodec = Part{
	Name:     "TIFF 编解码",
	File:     "convert.json",
	Select:   formatCases("tiff"),
	Input:    []string{"value"},
	Generate: func() []map[string]any { return bigCodecCases("tiff", inputs.TIFF(inputs.Source())) },
	Check:    pageCheck,
	Candidates: []Candidate{
		{Name: Own, Footprint: "own-tiff", Run: pageRun("tiff", pagesOf, ownEncode(gen.OutputFormatTiff))},
		{Name: "golang.org/x/image/tiff", Footprint: "xtiff", Run: pageRun("tiff", XTIFF, func(p []*image.RGBA) []byte {
			if len(p) != 1 {
				return nil
			}
			return inputs.TIFF(p[0])
		}), Same: true},
	},
}

func XTIFF(k map[string]any) []image.Image {
	if k["input"] != "tiff" && k["bytes"] == nil {
		return pagesOf(k)
	}
	if _, ok := params(k)["pages"]; ok {
		return nil
	}
	m, err := tiff.Decode(bytes.NewReader(data(k)))
	if err != nil {
		return nil
	}
	return []image.Image{m}
}

var bmpCodec = Part{
	Name:     "BMP 编解码",
	File:     "convert.json",
	Select:   formatCases("bmp"),
	Input:    []string{"value"},
	Generate: func() []map[string]any { return bigCodecCases("bmp", inputs.BMP(inputs.Source())) },
	Check:    pageCheck,
	Candidates: []Candidate{
		{Name: "golang.org/x/image/bmp", Footprint: "xbmp", Run: pageRun("bmp", func(k map[string]any) []image.Image {
			if k["input"] != "bmp" && k["bytes"] == nil {
				return pagesOf(k)
			}
			m, err := bmp.Decode(bytes.NewReader(data(k)))
			if err != nil {
				return nil
			}
			return []image.Image{m}
		}, func(p []*image.RGBA) []byte {
			if len(p) != 1 {
				return nil
			}
			if !ops.Opaque(p[0]) {
				ops.Flatten(p[0], color.RGBA{255, 255, 255, 255})
			}
			return inputs.BMP(p[0])
		})},
	},
}

var colorEngine = sync.OnceValues(func() (*ops.Color, error) {
	dir, err := datadir.Install()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "lcms2.wasm"))
	if err != nil {
		return nil, err
	}
	return ops.NewColor(b, runtime.GOMAXPROCS(0))
})

var targets = map[string]int{"display-p3": lcms.DisplayP3, "adobe-rgb": lcms.AdobeRGB, "gray": lcms.Gray}

var iccConvert = Part{
	Name: "ICC 转换",
	File: "convertColor.json",
	Select: func(c map[string]any) bool {
		_, ok := targets[toOf(c)]
		return ok && c["input"] == "png" && c["valid"] == true
	},
	Input: []string{"value"},
	Generate: func() []map[string]any {
		src := inputs.Source()
		var out []map[string]any
		for _, to := range []string{"display-p3", "adobe-rgb", "gray"} {
			diff := 2.0
			if to == "gray" {
				diff = 4
			}
			out = append(out, map[string]any{"rgba": src, "to": to, "image": map[string]any{"ref": inputs.ColorRef(src, to), "max_diff": diff}})
		}
		return out
	},
	Check: pixels,
	Candidates: []Candidate{
		{Name: "Little CMS@wasm", Footprint: "lcms-wasm", Run: LCMS},
		{Name: "moxcms@wasm", Footprint: "moxcms-wasm", Run: MoxcmsWasm},
	},
}

func toOf(k map[string]any) string {
	if to, ok := k["to"].(string); ok {
		return to
	}
	to, _ := params(k)["to"].(string)
	return to
}

func LCMS(k map[string]any) any {
	c, err := colorEngine()
	if err != nil {
		return nil
	}
	src := source(k)
	to := toOf(k)
	if src == nil {
		return nil
	}
	gray := to == "gray"
	out := lcms.RGBA
	if gray {
		out = lcms.GrayA
	}
	n := src.Rect.Dx() * src.Rect.Dy()
	px, err := c.Engine.Transform(context.Background(), c.Builtins[lcms.SRGB], c.Builtins[targets[to]], lcms.RGBA, out, src.Pix, n, 1, lcms.CopyAlpha|lcms.BlackPointCompensation)
	if err != nil {
		return nil
	}
	m := image.NewRGBA(src.Rect)
	for i := range n {
		if gray {
			m.Pix[4*i], m.Pix[4*i+1], m.Pix[4*i+2], m.Pix[4*i+3] = px[2*i], px[2*i], px[2*i], px[2*i+1]
		} else {
			copy(m.Pix[4*i:4*i+4], px[4*i:4*i+4])
		}
	}
	return m
}

func MoxcmsWasm(k map[string]any) any {
	c, err := colorEngine()
	if err != nil {
		return nil
	}
	src := source(k)
	if src == nil {
		return nil
	}
	to := toOf(k)
	gray := to == "gray"
	px, err := moxwasm.Transform(c.Builtins[lcms.SRGB], c.Builtins[targets[to]], src.Pix, gray)
	if err != nil {
		return nil
	}
	m := image.NewRGBA(src.Rect)
	for i := range src.Rect.Dx() * src.Rect.Dy() {
		if gray {
			m.Pix[4*i], m.Pix[4*i+1], m.Pix[4*i+2], m.Pix[4*i+3] = px[2*i], px[2*i], px[2*i], px[2*i+1]
		} else {
			copy(m.Pix[4*i:4*i+4], px[4*i:4*i+4])
		}
	}
	return m
}
