package ops

import (
	"image"

	"github.com/ZhijieGears/image/gen"
)

// FilterOf gives the kernel of a filter name; nil is nearest neighbour.
func FilterOf(f gen.OptResizeFilter) *Filter {
	var k Filter
	switch f.Or(gen.ResizeFilterLanczos3) {
	case gen.ResizeFilterNearest:
		return nil
	case gen.ResizeFilterLinear:
		k = Linear()
	case gen.ResizeFilterCatmullRom:
		k = CatmullRom()
	case gen.ResizeFilterLanczos3:
		k = Lanczos3()
	}
	return &k
}

// cutBox places a box of w×h inside an image of iw×ih at a position.
func cutBox(iw, ih, w, h int, pos gen.ResizePosition) image.Rectangle {
	x, y := (iw-w)/2, (ih-h)/2
	switch pos {
	case gen.ResizePositionLeft, gen.ResizePositionTopLeft, gen.ResizePositionBottomLeft:
		x = 0
	case gen.ResizePositionRight, gen.ResizePositionTopRight, gen.ResizePositionBottomRight:
		x = iw - w
	case gen.ResizePositionCenter, gen.ResizePositionTop, gen.ResizePositionBottom:
	}
	switch pos {
	case gen.ResizePositionTop, gen.ResizePositionTopLeft, gen.ResizePositionTopRight:
		y = 0
	case gen.ResizePositionBottom, gen.ResizePositionBottomLeft, gen.ResizePositionBottomRight:
		y = ih - h
	case gen.ResizePositionCenter, gen.ResizePositionLeft, gen.ResizePositionRight:
	}
	return image.Rect(x, y, x+w, y+h)
}

// ApplyResize resizes an image for the Resize options.
func ApplyResize(m *image.RGBA, r gen.Resize) *image.RGBA {
	bw, bh := r.Width.Or(0), r.Height.Or(0)
	if bw == 0 && bh == 0 {
		return m
	}
	fit := string(r.Fit.Or(gen.ResizeFitContain))
	w, h, boxW, boxH := Fit(m.Rect.Dx(), m.Rect.Dy(), bw, bh, fit, r.Enlarge.Or(false))
	m = Resize(m, w, h, FilterOf(r.Filter))
	if boxW != w || boxH != h {
		m, _ = Crop(m, cutBox(w, h, boxW, boxH, r.Position.Or(gen.ResizePositionCenter)))
	}
	return m
}

// Transform orients, crops and resizes one image.
func Transform(req *gen.TransformRequest, b64 string, l Limits) (gen.ImageResult, error) {
	res := gen.ImageResult{Problems: []gen.ValueProblem{}}
	s, p := Load(b64, l)
	if p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	res.Input = gen.NewOptInputFormat(s.Format)
	orient := req.AutoOrient.Or(true)
	m, p := s.Oriented(0, orient)
	if p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	if c, ok := req.Crop.Get(); ok {
		var in bool
		if m, in = Crop(m, image.Rect(c.Left, c.Top, c.Left+c.Width, c.Top+c.Height)); !in {
			res.Problems = ProblemList(problem(ProblemCrop, "the crop rectangle lies outside the image"))
			return res, nil
		}
	}
	if r, ok := req.Resize.Get(); ok {
		w, h, _, _ := Fit(m.Rect.Dx(), m.Rect.Dy(), r.Width.Or(0), r.Height.Or(0), string(r.Fit.Or(gen.ResizeFitContain)), r.Enlarge.Or(false))
		if p := l.Size(w, h); p != nil {
			res.Problems = ProblemList(p)
			return res, nil
		}
		m = ApplyResize(m, r)
	}
	return encodeResult(res, []*image.RGBA{m}, OutOf(req.Output, s, req.Background, orient && s.Orientation() != 1))
}

func encodeResult(res gen.ImageResult, pages []*image.RGBA, out Out) (gen.ImageResult, error) {
	b, p, err := Encode(pages, out)
	if err != nil {
		return res, err
	}
	if p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	res.Image = gen.NewOptOutImage(OutImage(b, out.Format, pages))
	res.Valid = true
	return res, nil
}
