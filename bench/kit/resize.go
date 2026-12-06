package kit

import (
	"image"

	"github.com/ZhijieGears/image/ops"
)

type ResizeJob struct {
	Src    *image.RGBA
	W, H   int
	Filter string
}

func PrepareResize(k map[string]any) any {
	src := Source(k)
	if src == nil {
		return nil
	}
	r := Map(Params(k)["resize"])
	fit, _ := r["fit"].(string)
	if fit == "" {
		fit = "contain"
	}
	enlarge, _ := r["enlarge"].(bool)
	w, h, _, _ := ops.Fit(src.Rect.Dx(), src.Rect.Dy(), int(Num(r["width"])), int(Num(r["height"])), fit, enlarge)
	filter, _ := r["filter"].(string)
	if filter == "" {
		filter = "lanczos3"
	}
	return ResizeJob{src, w, h, filter}
}

func Resizer(f func(ResizeJob) image.Image) func(any) any {
	return func(in any) any {
		j, ok := in.(ResizeJob)
		if !ok {
			return nil
		}
		if j.W == j.Src.Rect.Dx() && j.H == j.Src.Rect.Dy() {
			return j.Src
		}
		return f(j)
	}
}
