package compare

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"math"
	"strings"

	"github.com/anthonynsimon/bild/transform"
	"github.com/disintegration/imaging"
	"github.com/gen2brain/jpegn"
	vpxwebp "github.com/gen2brain/vpx/webp"
	xdraw "golang.org/x/image/draw"
	xwebp "golang.org/x/image/webp"

	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/imagecheck"
	"github.com/ZhijieGears/image/ops"
)

func init() {
	Parts = append(Parts, jpegDecode, webpDecode, resize)
}

func data(k map[string]any) []byte {
	if b, ok := k["bytes"].([]byte); ok {
		return b
	}
	s, _ := k["value"].(string)
	b, _ := base64.StdEncoding.DecodeString(s)
	return b
}

func want(k map[string]any) map[string]any {
	if w, ok := k["image"].(map[string]any); ok {
		return w
	}
	if ws, ok := k["images"].([]any); ok && len(ws) > 0 {
		w, _ := ws[0].(map[string]any)
		return w
	}
	return nil
}

func pixels(got any, k map[string]any) bool {
	img, ok := got.(image.Image)
	return ok && img != nil && len(imagecheck.Pixels(img, want(k))) == 0
}

func note(prefix string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		n, _ := c["note"].(string)
		return strings.HasPrefix(n, prefix)
	}
}

func decodeWith(f func([]byte) (image.Image, error)) func(map[string]any) any {
	return func(k map[string]any) any {
		img, err := f(data(k))
		if err != nil {
			return nil
		}
		return img
	}
}

func large(b []byte) []map[string]any {
	return []map[string]any{{"bytes": b, "image": map[string]any{"ref": inputs.PNG(inputs.Source()), "min_psnr": 30.0}}}
}

func JPEGn(b []byte) (image.Image, error) {
	return jpegn.Decode(bytes.NewReader(b), &jpegn.Options{ToRGBA: true, UpsampleMethod: jpegn.CatmullRom})
}

func StdJPEG(b []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(b)) }

func VPX(b []byte) (image.Image, error) {
	lossy := !bytes.Contains(b[:min(len(b), 64)], []byte("VP8L"))
	return vpxwebp.Decode(bytes.NewReader(b), vpxwebp.Options{ToRGBA: lossy})
}

func XWebP(b []byte) (image.Image, error) { return xwebp.Decode(bytes.NewReader(b)) }

var jpegDecode = Part{
	Name:     "JPEG 解码",
	File:     "convert.json",
	Select:   note("jpeg to png"),
	Input:    []string{"value"},
	Generate: func() []map[string]any { return large(inputs.JPEG()) },
	Check:    pixels,
	Candidates: []Candidate{
		{Name: "gen2brain/jpegn", Footprint: "jpegn", Run: decodeWith(JPEGn)},
		{Name: "image/jpeg", Footprint: "stdjpeg", Run: decodeWith(StdJPEG)},
	},
}

var webpDecode = Part{
	Name: "WebP 解码",
	File: "convert.json",
	Select: func(c map[string]any) bool {
		return note("lossy webp")(c) || note("lossless webp to png")(c)
	},
	Input:    []string{"value"},
	Generate: func() []map[string]any { return large(inputs.WebP()) },
	Check:    pixels,
	Candidates: []Candidate{
		{Name: "gen2brain/vpx", Footprint: "vpx", Run: decodeWith(VPX)},
		{Name: "golang.org/x/image/webp", Footprint: "xwebp", Run: decodeWith(XWebP)},
	},
}

// The resize cases without cropping: each candidate gets the size ops.Fit gives and the source as decoded.
var resize = Part{
	Name: "缩放",
	File: "transform.json",
	Select: func(c map[string]any) bool {
		p, _ := c["params"].(map[string]any)
		r, ok := p["resize"].(map[string]any)
		_, crop := p["crop"]
		return ok && !crop && r["fit"] != "cover" && c["input"] == "png"
	},
	Input: []string{"value"},
	Generate: func() []map[string]any {
		return []map[string]any{{
			"rgba":   inputs.Photo(2400, 1600),
			"params": map[string]any{"resize": map[string]any{"width": 600.0, "height": 400.0, "fit": "fill"}},
			"image":  map[string]any{"ref": inputs.PNG(inputs.Photo(600, 400)), "min_psnr": 30.0},
		}}
	},
	Check: pixels,
	Candidates: []Candidate{
		{Name: Own, Footprint: "own-resize", Run: resizeWith(OwnResize)},
		{Name: "golang.org/x/image/draw", Footprint: "xdraw", Run: resizeWith(XDraw), Same: true},
		{Name: "disintegration/imaging", Footprint: "imaging", Run: resizeWith(Imaging), Same: true},
		{Name: "anthonynsimon/bild", Footprint: "bild", Run: resizeWith(Bild), Same: true},
	},
}

type resizeJob struct {
	src    *image.RGBA
	w, h   int
	filter string
}

func job(k map[string]any) (resizeJob, bool) {
	src, ok := k["rgba"].(*image.RGBA)
	if !ok {
		s, err := ops.Open(data(k), ops.DefaultLimits())
		if err != nil {
			return resizeJob{}, false
		}
		m, p := s.Page(0)
		if p != nil {
			return resizeJob{}, false
		}
		src = ops.RGBA(m)
	}
	p, _ := k["params"].(map[string]any)
	r, _ := p["resize"].(map[string]any)
	num := func(key string) int { f, _ := r[key].(float64); return int(f) }
	fit, _ := r["fit"].(string)
	if fit == "" {
		fit = "contain"
	}
	enlarge, _ := r["enlarge"].(bool)
	w, h, _, _ := ops.Fit(src.Rect.Dx(), src.Rect.Dy(), num("width"), num("height"), fit, enlarge)
	filter, _ := r["filter"].(string)
	if filter == "" {
		filter = "lanczos3"
	}
	return resizeJob{src, w, h, filter}, true
}

func resizeWith(f func(resizeJob) image.Image) func(map[string]any) any {
	return func(k map[string]any) any {
		j, ok := job(k)
		if !ok {
			return nil
		}
		if j.w == j.src.Rect.Dx() && j.h == j.src.Rect.Dy() {
			return j.src
		}
		return f(j)
	}
}

func OwnResize(j resizeJob) image.Image {
	return ops.Resize(j.src, j.w, j.h, ops.FilterOf(gen.NewOptResizeFilter(gen.ResizeFilter(j.filter))))
}

// Lanczos with a = 3: sinc(t)·sinc(t/3) for |t| < 3 (Duchon, Lanczos filtering in one and two dimensions (1979)).
func lanczos3(t float64) float64 {
	t = math.Abs(t)
	if t == 0 {
		return 1
	}
	if t >= 3 {
		return 0
	}
	pt := math.Pi * t
	return 3 * math.Sin(pt) * math.Sin(pt/3) / (pt * pt)
}

func XDraw(j resizeJob) image.Image {
	var k xdraw.Interpolator
	switch j.filter {
	case "nearest":
		k = xdraw.NearestNeighbor
	case "linear":
		k = xdraw.BiLinear
	case "catmull-rom":
		k = xdraw.CatmullRom
	default:
		k = &xdraw.Kernel{Support: 3, At: lanczos3}
	}
	dst := image.NewRGBA(image.Rect(0, 0, j.w, j.h))
	k.Scale(dst, dst.Rect, j.src, j.src.Rect, xdraw.Src, nil)
	return dst
}

func Imaging(j resizeJob) image.Image {
	f := imaging.Lanczos
	switch j.filter {
	case "nearest":
		f = imaging.NearestNeighbor
	case "linear":
		f = imaging.Linear
	case "catmull-rom":
		f = imaging.CatmullRom
	}
	return imaging.Resize(j.src, j.w, j.h, f)
}

func Bild(j resizeJob) image.Image {
	f := transform.Lanczos
	switch j.filter {
	case "nearest":
		f = transform.NearestNeighbor
	case "linear":
		f = transform.Linear
	case "catmull-rom":
		f = transform.CatmullRom
	}
	return transform.Resize(j.src, j.w, j.h, f)
}
