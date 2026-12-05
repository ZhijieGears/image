package ops

import (
	"image"

	"github.com/ZhijieGears/image/gen"
)

// Convert writes each asked page of one image in the output format.
func Convert(req *gen.ConvertRequest, b64 string, l Limits) (gen.ImagesResult, error) {
	res := gen.ImagesResult{Problems: []gen.ValueProblem{}, Images: []gen.OutImage{}}
	s, p := Load(b64, l)
	if p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	res.Input = gen.NewOptInputFormat(s.Format)
	orient := req.AutoOrient.Or(true)
	pages := req.Pages
	if len(pages) == 0 {
		for i := range s.Pages {
			pages = append(pages, i+1)
		}
	}
	out := OutOf(gen.NewOptOutput(req.Output), s, req.Background, orient && s.Orientation() != 1)
	var decoded []*image.RGBA
	for _, n := range pages {
		var m *image.RGBA
		if s.Format == InSVG {
			img, p := s.rasterSVG(req.Scale.Or(1))
			if p != nil {
				res.Problems = ProblemList(p)
				return res, nil
			}
			m = RGBA(img)
		} else {
			m, p = s.Oriented(n-1, orient)
			if p != nil {
				res.Problems = ProblemList(p)
				return res, nil
			}
		}
		decoded = append(decoded, m)
	}
	groups := [][]*image.RGBA{decoded}
	if out.Format != gen.OutputFormatTiff {
		groups = groups[:0]
		for _, m := range decoded {
			groups = append(groups, []*image.RGBA{m})
		}
	}
	for _, g := range groups {
		b, p, err := Encode(g, out)
		if err != nil {
			return res, err
		}
		if p != nil {
			res.Problems = ProblemList(p)
			res.Images = []gen.OutImage{}
			return res, nil
		}
		res.Images = append(res.Images, OutImage(b, out.Format, g))
	}
	res.Valid = true
	return res, nil
}
