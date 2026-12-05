package ops

import "image"

type svgDoc struct{}

func (s *Source) openSVG() *Problem {
	return problem(ProblemUnsupported, "svg rasterising is not available yet")
}

func (s *Source) rasterSVG(scale float64) (image.Image, *Problem) {
	return nil, problem(ProblemUnsupported, "svg rasterising is not available yet")
}
