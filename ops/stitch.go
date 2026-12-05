package ops

import (
	"image"
	"image/draw"
	"math"

	"github.com/ZhijieGears/image/gen"
)

// Stitch joins the images of one group into one.
func Stitch(req *gen.StitchRequest, images []string, l Limits) (gen.StitchResult, error) {
	res := gen.StitchResult{Problems: []gen.ValueProblem{}}
	var srcs []*Source
	var pics []*image.RGBA
	for i, b64 := range images {
		s, p := Load(b64, l)
		var m *image.RGBA
		if p == nil {
			m, p = s.Oriented(0, true)
		}
		if p != nil {
			res.Problems = ProblemList(p)
			res.At = gen.NewOptInt(i + 1)
			return res, nil
		}
		srcs = append(srcs, s)
		pics = append(pics, m)
	}
	dir := req.Direction.Or(gen.StitchRequestDirectionVertical)
	cols := req.Columns.Or(2)
	switch dir {
	case gen.StitchRequestDirectionVertical:
		cols = 1
	case gen.StitchRequestDirectionHorizontal:
		cols = len(pics)
	case gen.StitchRequestDirectionGrid:
	}
	match := req.Match.Or(true)
	if match {
		fw, fh := pics[0].Rect.Dx(), pics[0].Rect.Dy()
		k := Lanczos3()
		for i, m := range pics[1:] {
			w, h := m.Rect.Dx(), m.Rect.Dy()
			var nw, nh int
			switch dir {
			case gen.StitchRequestDirectionVertical:
				nw, nh = fw, max(1, int(math.Round(float64(h)*float64(fw)/float64(w))))
			case gen.StitchRequestDirectionHorizontal:
				nw, nh = max(1, int(math.Round(float64(w)*float64(fh)/float64(h)))), fh
			case gen.StitchRequestDirectionGrid:
				nw, nh = fw, fh
			}
			if p := l.Size(nw, nh); p != nil {
				res.Problems = ProblemList(p)
				res.At = gen.NewOptInt(i + 2)
				return res, nil
			}
			pics[i+1] = Resize(m, nw, nh, &k)
		}
	}
	rows := (len(pics) + cols - 1) / cols
	colW := make([]int, cols)
	rowH := make([]int, rows)
	for i, m := range pics {
		colW[i%cols] = max(colW[i%cols], m.Rect.Dx())
		rowH[i/cols] = max(rowH[i/cols], m.Rect.Dy())
	}
	gap, margin := req.Gap.Or(0), req.Margin.Or(0)
	total := func(sizes []int) int {
		t := 2*margin + gap*(len(sizes)-1)
		for _, s := range sizes {
			t += s
		}
		return t
	}
	W, H := total(colW), total(rowH)
	if p := l.Size(W, H); p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, W, H))
	bg := ParseColor(req.Background, white)
	draw.Draw(dst, dst.Rect, &image.Uniform{C: bg}, image.Point{}, draw.Src)
	align := req.Align.Or(gen.StitchRequestAlignCenter)
	place := func(cell, size int) int {
		switch align {
		case gen.StitchRequestAlignStart:
			return 0
		case gen.StitchRequestAlignEnd:
			return cell - size
		case gen.StitchRequestAlignCenter:
		}
		return (cell - size) / 2
	}
	y := margin
	for r := range rows {
		x := margin
		for c := range cols {
			i := r*cols + c
			if i >= len(pics) {
				break
			}
			m := pics[i]
			px, py := x+place(colW[c], m.Rect.Dx()), y+place(rowH[r], m.Rect.Dy())
			draw.Draw(dst, image.Rect(px, py, px+m.Rect.Dx(), py+m.Rect.Dy()), m, image.Point{}, draw.Over)
			x += colW[c] + gap
		}
		y += rowH[r] + gap
	}
	out := OutOf(req.Output, srcs[0], req.Background, srcs[0].Orientation() != 1)
	ir, err := encodeResult(gen.ImageResult{Problems: []gen.ValueProblem{}}, []*image.RGBA{dst}, out)
	res.Valid, res.Problems, res.Image = ir.Valid, ir.Problems, ir.Image
	return res, err
}
