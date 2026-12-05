package compare

import (
	"encoding/json"
	"image"
	"image/draw"
	"sync"

	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"
)

func init() {
	Parts = append(Parts, watermarkPart)
}

var watermarkPart = Part{
	Name:       "文字与图片水印",
	File:       "watermark.json",
	Select:     func(c map[string]any) bool { return c["valid"] == true },
	Input:      []string{"value"},
	Generate:   WatermarkCases,
	Check:      pixels,
	Candidates: []Candidate{{Name: Own, Footprint: "own-watermark", Run: OwnWatermark}},
}

// WatermarkCases lay marks on the 1920×1280 photo: an image mark at its own size (no resampling, so every candidate
// can match the Gear's blend within 2), centred text whose box the Gear's result gives, and rotated outlined text
// tiled over the whole photo.
func WatermarkCases() []map[string]any {
	src := inputs.Source()
	mark := map[string]any{"mark": inputs.PNG(inputs.Mark(480, 240)), "position": "bottom-right"}
	centre := map[string]any{"text": map[string]any{"content": "Gear"}, "position": "center", "size": 0.5}
	tile := map[string]any{"text": map[string]any{"content": "Gear", "color": "#ff0000", "outline": "#000000"}, "position": "tile", "angle": 30.0, "size": 0.2}
	out := []map[string]any{}
	for _, p := range []map[string]any{mark, centre, tile} {
		k := map[string]any{"rgba": src, "params": p}
		m, _ := OwnWatermark(k).(*image.RGBA)
		w := map[string]any{"width": 1920.0, "height": 1280.0}
		switch {
		case p["mark"] != nil:
			w["ref"], w["max_diff"] = inputs.PNG(m), 2.0
		case p["position"] == "center":
			r := changedBox(src, m)
			pad := 0.03 * 1920
			w["changed"], w["max_diff"] = []any{float64(r.Min.X) - pad, float64(r.Min.Y) - pad, float64(r.Max.X) + pad, float64(r.Max.Y) + pad}, 0.0
			w["ref"] = inputs.PNG(src)
		default:
			w["changed"], w["max_diff"], w["ref"] = []any{0.0, 0.0, 1920.0, 1280.0}, 0.0, inputs.PNG(src)
		}
		out = append(out, map[string]any{"rgba": src, "params": p, "image": w})
	}
	return out
}

func changedBox(a, b *image.RGBA) image.Rectangle {
	var r image.Rectangle
	for y := range a.Rect.Dy() {
		for x := range a.Rect.Dx() {
			i := y*a.Stride + 4*x
			if [4]byte(a.Pix[i:i+4]) != [4]byte(b.Pix[i:i+4]) {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

var watermarkFont = sync.OnceValues(ops.LoadFont)

func watermarkRequest(k map[string]any) (*gen.WatermarkRequest, *ops.Mark) {
	if r, ok := k["request"].(*gen.WatermarkRequest); ok {
		m, _ := k["mark"].(*ops.Mark)
		return r, m
	}
	p := map[string]any{"images": []string{""}}
	for f, v := range params(k) {
		p[f] = v
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, nil
	}
	var req gen.WatermarkRequest
	if req.UnmarshalJSON(b) != nil {
		return nil, nil
	}
	f, err := watermarkFont()
	if err != nil {
		return nil, nil
	}
	m, err := ops.NewMark(&req, f, ops.Env{Limits: ops.DefaultLimits()})
	if err != nil {
		return nil, nil
	}
	k["request"], k["mark"] = &req, m
	return &req, m
}

func OwnWatermark(k map[string]any) any {
	req, mark := watermarkRequest(k)
	src := source(k)
	if req == nil || src == nil {
		return nil
	}
	m := image.NewRGBA(src.Rect)
	draw.Draw(m, m.Rect, src, src.Rect.Min, draw.Src)
	ops.ApplyWatermark(m, req, mark)
	return m
}
