package compare

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/ZhijieGears/image/bench/datadir"
	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/ops"
	"github.com/ZhijieGears/image/resvg"
)

func init() {
	Parts = append(Parts, svgRaster)
}

var renderer = sync.OnceValues(func() (*resvg.Renderer, error) {
	dir, err := datadir.Install()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "resvg.wasm"))
	if err != nil {
		return nil, err
	}
	return resvg.New(b, goregular.TTF, runtime.GOMAXPROCS(0))
})

func scale(k map[string]any) float64 {
	p, _ := k["params"].(map[string]any)
	if s, ok := p["scale"].(float64); ok {
		return s
	}
	return 1
}

func Resvg(k map[string]any) any {
	s, p := ops.Open(data(k), ops.Env{Limits: ops.DefaultLimits(), SVG: renderer})
	if p != nil {
		return nil
	}
	if p := s.Scale(scale(k)); p != nil {
		return nil
	}
	m, p := s.Page(0)
	if p != nil {
		return nil
	}
	return m
}

func size(k map[string]any) (w, h int) {
	x := want(k)
	return int(num(x["width"])), int(num(x["height"]))
}

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}

func OkSVG(k map[string]any) any {
	icon, err := oksvg.ReadIconStream(bytes.NewReader(data(k)), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil
	}
	w, h := size(k)
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	icon.SetTarget(0, 0, float64(w), float64(h))
	icon.Draw(rasterx.NewDasher(w, h, rasterx.NewScannerGV(w, h, m, m.Bounds())), 1)
	return m
}

func Canvas(k map[string]any) (out any) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	c, err := canvas.ParseSVG(bytes.NewReader(data(k)))
	if err != nil || c.W == 0 {
		return nil
	}
	w, _ := size(k)
	return rasterizer.Draw(c, canvas.DPMM(float64(w)/c.W), canvas.SRGBColorSpace{})
}

var svgRaster = Part{
	Name:   "SVG 栅格化",
	File:   "convert.json",
	Select: func(c map[string]any) bool { return c["input"] == "svg" && c["valid"] == true },
	Input:  []string{"value"},
	Generate: func() []map[string]any {
		doc, ref := inputs.Rects(1200, 800, 2000)
		return []map[string]any{{"bytes": doc, "image": map[string]any{"ref": ref, "width": 1200.0, "height": 800.0, "max_diff": 0.0}}}
	},
	Check: pixels,
	Candidates: []Candidate{
		{Name: "resvg@wasm", Footprint: "resvg-wasm", Run: Resvg},
		{Name: "srwiley/oksvg", Footprint: "oksvg", Run: OkSVG},
		{Name: "tdewolff/canvas", Footprint: "canvas", Run: Canvas},
	},
}
