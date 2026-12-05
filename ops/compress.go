package ops

import (
	"errors"
	"image"
	"math"

	"github.com/ZhijieGears/image/gen"
)

// fitQuality finds the highest quality in [lo, hi] whose file is at most max bytes, by bisection; ok is false when
// even lo is too large.
func fitQuality(m *image.RGBA, out Out, lo, hi, maxBytes int) (b []byte, q int, ok bool, err error) {
	try := func(q int) ([]byte, error) {
		o := out
		o.Quality = q
		b, p, err := Encode([]*image.RGBA{m}, o)
		if err == nil && p != nil {
			err = p
		}
		return b, err
	}
	if b, err = try(hi); err != nil || len(b) <= maxBytes {
		return b, hi, err == nil, err
	}
	best, bestQ := []byte(nil), 0
	for lo <= hi-1 {
		mid := (lo + hi - 1) / 2
		c, err := try(mid)
		if err != nil {
			return nil, 0, false, err
		}
		if len(c) <= maxBytes {
			best, bestQ = c, mid
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return best, bestQ, best != nil, nil
}

// Compress re-encodes one image to at most max_bytes.
func Compress(req *gen.CompressRequest, b64 string, l Limits) (gen.CompressResult, error) {
	res := gen.CompressResult{Problems: []gen.ValueProblem{}}
	s, p := Load(b64, l)
	if p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	res.Input = gen.NewOptInputFormat(s.Format)
	m, p := s.Oriented(0, true)
	if p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	f := gen.OutputFormat(req.Format.Or(gen.CompressRequestFormatJpeg))
	out := Out{
		Format: f, Background: ParseColor(req.Background, white),
		Embed: carried(s, f, req.KeepMetadata.Or(false), s.Orientation() != 1),
	}
	lo, hi := req.MinQuality.Or(30), req.MaxQuality.Or(90)
	if lo > hi {
		return res, &RequestError{Detail: "min_quality is above max_quality"}
	}
	minSide := req.MinSide.Or(320)
	orig := m
	for step := 1; ; step++ {
		b, q, ok, err := fitQuality(m, out, lo, hi, req.MaxBytes)
		if err != nil {
			if pr := (*Problem)(nil); errors.As(err, &pr) {
				res.Problems = ProblemList(pr)
				return res, nil
			}
			return res, err
		}
		if ok {
			res.Valid = true
			res.Image = gen.NewOptOutImage(OutImage(b, f, []*image.RGBA{m}))
			res.Quality = gen.NewOptInt(q)
			return res, nil
		}
		f := math.Pow(math.Sqrt2, float64(step))
		nw, nh := int(math.Round(float64(orig.Rect.Dx())/f)), int(math.Round(float64(orig.Rect.Dy())/f))
		if !req.Downscale.Or(true) || max(nw, nh) < minSide || nw < 1 || nh < 1 {
			res.Problems = ProblemList(problem(ProblemTarget, "max_bytes cannot be reached"))
			return res, nil
		}
		k := Lanczos3()
		m = Resize(orig, nw, nh, &k)
	}
}
