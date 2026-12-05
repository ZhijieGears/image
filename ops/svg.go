package ops

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"image"
	"math"
	"strings"

	"github.com/ZhijieGears/image/resvg"
)

// svgRoot reads a document up to its root element: whether the root is svg, and whether a document type declaration
// comes before it (XML 1.0 section 2.8).
func svgRoot(b []byte) (svg, doctype bool) {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = true
	for {
		t, err := d.RawToken()
		if err != nil {
			return false, doctype
		}
		switch t := t.(type) {
		case xml.Directive:
			if strings.HasPrefix(strings.TrimSpace(string(t)), "DOCTYPE") {
				doctype = true
			}
		case xml.StartElement:
			return t.Name.Local == "svg", doctype
		case xml.CharData:
			if len(bytes.TrimSpace(t)) > 0 {
				return false, doctype
			}
		}
	}
}

func isSVG(b []byte) bool {
	head := bytes.TrimLeft(bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF")), " \t\r\n")
	if !bytes.HasPrefix(head, []byte("<")) {
		return false
	}
	svg, _ := svgRoot(head)
	return svg
}

func (s *Source) openSVG() *Problem {
	if _, doctype := svgRoot(s.Data); doctype {
		return problem(ProblemUnsafe, "the SVG document has a document type declaration")
	}
	if s.limits.SVG == nil {
		return problem(ProblemUnsupported, "svg needs the data file resvg.wasm, which is not installed")
	}
	r, err := s.limits.SVG()
	if err != nil {
		return problem(ProblemUnsupported, "svg needs the data file resvg.wasm: "+err.Error())
	}
	w, h, err := r.Size(context.Background(), s.Data)
	if errors.Is(err, resvg.ErrDocument) || (err == nil && (w <= 0 || h <= 0)) {
		return problem(ProblemCorrupt, "the SVG document cannot be read")
	}
	if err != nil {
		return problem(ProblemCorrupt, err.Error())
	}
	s.svg, s.svgW, s.svgH = r, w, h
	return s.Scale(1)
}

func (s *Source) Scale(k float64) *Problem {
	if s.Format != InSVG {
		return nil
	}
	w, h := math.Ceil(s.svgW*k), math.Ceil(s.svgH*k)
	if w > float64(s.limits.Side) || h > float64(s.limits.Side) {
		return problem(ProblemPixels, "the raster size is over limits.side")
	}
	if p := s.limits.Size(max(1, int(w)), max(1, int(h))); p != nil {
		return p
	}
	s.Width, s.Height = max(1, int(w)), max(1, int(h))
	return nil
}

func (s *Source) rasterSVG() (image.Image, *Problem) {
	pix, err := s.svg.Render(context.Background(), s.Data, s.Width, s.Height)
	if err != nil {
		return nil, problem(ProblemCorrupt, err.Error())
	}
	return &image.RGBA{Pix: pix, Stride: 4 * s.Width, Rect: image.Rect(0, 0, s.Width, s.Height)}, nil
}
