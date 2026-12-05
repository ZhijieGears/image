package ops

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/ZhijieGears/image/gen"
)

// Mark is the watermark of a request: a text in a font, or an image.
type Mark struct {
	font    *font.Font
	text    []rune
	color   color.RGBA
	outline *color.RGBA
	image   *image.RGBA
}

type oneFace struct{ f *font.Face }

func (o oneFace) ResolveFace(rune) *font.Face { return o.f }

// NewMark checks and prepares the watermark of a request; what is wrong with it makes the whole request invalid.
func NewMark(req *gen.WatermarkRequest, def *font.Font, l Limits) (*Mark, error) {
	t, hasText := req.Text.Get()
	if hasText == req.Mark.Set {
		return nil, &RequestError{Detail: "give either text or mark"}
	}
	if req.Mark.Set {
		s, p := Load(req.Mark.Value, l)
		var m *image.RGBA
		if p == nil {
			m, p = s.Oriented(0, true)
		}
		if p != nil {
			return nil, &RequestError{Detail: "mark: " + p.Error()}
		}
		return &Mark{image: m}, nil
	}
	f := def
	if v, ok := t.Font.Get(); ok {
		b, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			return nil, &RequestError{Detail: "text.font is not base64"}
		}
		face, err := font.ParseTTF(bytes.NewReader(b))
		if err != nil {
			faces, errc := font.ParseTTC(bytes.NewReader(b))
			if errc != nil || len(faces) == 0 {
				return nil, &RequestError{Detail: "text.font is not a TrueType or OpenType font: " + err.Error()}
			}
			face = faces[0]
		}
		f = face.Font
	}
	m := &Mark{font: f, text: []rune(t.Content), color: ParseColor(t.Color, white)}
	face := font.NewFace(f)
	for _, r := range m.text {
		if r == ' ' || r == ' ' || r < 0x20 {
			continue
		}
		if _, ok := face.NominalGlyph(r); !ok {
			return nil, &RequestError{Detail: "the font has no glyph for " + string(r)}
		}
	}
	if o, ok := t.Outline.Get(); ok {
		c := ParseColor(gen.NewOptColor(o), white)
		m.outline = &c
	}
	return m, nil
}

// textRuns shapes the text at size pixels per em, split by direction and script, in visual order.
func (m *Mark) textRuns(size float64) []shaping.Output {
	face := font.NewFace(m.font)
	in := shaping.Input{
		Text: m.text, RunEnd: len(m.text), Direction: di.DirectionLTR, Face: face,
		Size: fixed.Int26_6(size * 64),
	}
	var seg shaping.Segmenter
	var sh shaping.HarfbuzzShaper
	var out []shaping.Output
	for _, r := range seg.Split(in, oneFace{face}) {
		out = append(out, sh.Shape(r))
	}
	ordered := make([]shaping.Output, len(out))
	copy(ordered, out)
	for i := range ordered {
		for j := i; j > 0 && ordered[j].VisualIndex < ordered[j-1].VisualIndex; j-- {
			ordered[j], ordered[j-1] = ordered[j-1], ordered[j]
		}
	}
	return ordered
}

func f26(v fixed.Int26_6) float64 { return float64(v) / 64 }

// rotation maps a point of a w×h box, turned by angle degrees counter-clockwise about its centre, into the box
// bounding the turned one, and gives that box's size.
type rotation struct {
	cos, sin       float64
	cx, cy, ox, oy float64
	w, h           int
}

func newRotation(w, h float64, angle float64) rotation {
	r := rotation{cos: math.Cos(angle * math.Pi / 180), sin: math.Sin(angle * math.Pi / 180), cx: w / 2, cy: h / 2}
	bw := math.Abs(w*r.cos) + math.Abs(h*r.sin)
	bh := math.Abs(w*r.sin) + math.Abs(h*r.cos)
	r.w, r.h = max(1, int(math.Ceil(bw))), max(1, int(math.Ceil(bh)))
	r.ox, r.oy = float64(r.w)/2, float64(r.h)/2
	return r
}

func (r rotation) apply(x, y float64) (float64, float64) {
	dx, dy := x-r.cx, y-r.cy
	return r.ox + dx*r.cos + dy*r.sin, r.oy - dx*r.sin + dy*r.cos
}

func (r rotation) invert(x, y float64) (float64, float64) {
	dx, dy := x-r.ox, y-r.oy
	return r.cx + dx*r.cos - dy*r.sin, r.cy + dx*r.sin + dy*r.cos
}

// textStamp draws the text, its width width pixels, turned by angle, as premultiplied RGBA.
func (m *Mark) textStamp(width, angle, opacity float64) *image.RGBA {
	const ref = 100.0
	runs := m.textRuns(ref)
	adv := 0.0
	for _, r := range runs {
		adv += f26(r.Advance)
	}
	if adv <= 0 {
		return nil
	}
	size := ref * width / adv
	runs = m.textRuns(size)
	ext, _ := font.NewFace(m.font).FontHExtents()
	upem := float64(m.font.Upem())
	scale := size / upem
	ascent, descent := float64(ext.Ascender)*scale, -float64(ext.Descender)*scale
	pad := 0.0
	if m.outline != nil {
		pad = math.Max(1, math.Round(size/20))
	}
	bw, bh := width+2*pad, ascent+descent+2*pad
	rot := newRotation(bw, bh, angle)
	ras := vector.NewRasterizer(rot.w, rot.h)
	pen := pad
	for _, r := range runs {
		face := r.Face
		for _, g := range r.Glyphs {
			gx, gy := pen+f26(g.XOffset), pad+ascent-f26(g.YOffset)
			pen += f26(g.Advance)
			o, ok := face.GlyphDataOutline(g.GlyphID)
			if !ok {
				continue
			}
			pt := func(x, y float32) (float32, float32) {
				px, py := rot.apply(gx+float64(x)*scale, gy-float64(y)*scale)
				return float32(px), float32(py)
			}
			for _, s := range o.Segments {
				a := s.Args
				switch s.Op {
				case opentype.SegmentOpMoveTo:
					ras.MoveTo(pt(a[0].X, a[0].Y))
				case opentype.SegmentOpLineTo:
					ras.LineTo(pt(a[0].X, a[0].Y))
				case opentype.SegmentOpQuadTo:
					x1, y1 := pt(a[0].X, a[0].Y)
					x2, y2 := pt(a[1].X, a[1].Y)
					ras.QuadTo(x1, y1, x2, y2)
				case opentype.SegmentOpCubeTo:
					x1, y1 := pt(a[0].X, a[0].Y)
					x2, y2 := pt(a[1].X, a[1].Y)
					x3, y3 := pt(a[2].X, a[2].Y)
					ras.CubeTo(x1, y1, x2, y2, x3, y3)
				}
			}
			ras.ClosePath()
		}
	}
	mask := image.NewAlpha(image.Rect(0, 0, rot.w, rot.h))
	ras.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	stamp := image.NewRGBA(mask.Rect)
	if m.outline != nil {
		paint(stamp, dilate(mask, int(pad)), *m.outline)
	}
	paint(stamp, mask, m.color)
	fade(stamp, opacity)
	return stamp
}

// paint lays colour c over dst through mask.
func paint(dst *image.RGBA, mask *image.Alpha, c color.RGBA) {
	draw.DrawMask(dst, dst.Rect, &image.Uniform{C: c}, image.Point{}, mask, image.Point{}, draw.Over)
}

// dilate widens a mask by r pixels: each pixel takes the largest value within r horizontally, then vertically.
func dilate(m *image.Alpha, r int) *image.Alpha {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	tmp := image.NewAlpha(m.Rect)
	for y := range h {
		for x := range w {
			v := uint8(0)
			for k := max(0, x-r); k <= min(w-1, x+r); k++ {
				v = max(v, m.Pix[y*m.Stride+k])
			}
			tmp.Pix[y*tmp.Stride+x] = v
		}
	}
	out := image.NewAlpha(m.Rect)
	for y := range h {
		for x := range w {
			v := uint8(0)
			for k := max(0, y-r); k <= min(h-1, y+r); k++ {
				v = max(v, tmp.Pix[k*tmp.Stride+x])
			}
			out.Pix[y*out.Stride+x] = v
		}
	}
	return out
}

// fade multiplies premultiplied RGBA by an opacity.
func fade(m *image.RGBA, opacity float64) {
	if opacity >= 1 {
		return
	}
	k := uint32(math.Round(opacity * 256))
	for i := range m.Pix {
		m.Pix[i] = uint8(uint32(m.Pix[i]) * k >> 8) //nolint:gosec // k is at most 256 for an opacity below 1
	}
}

// imageStamp scales the mark image to width pixels and turns it by angle, bilinear, premultiplied.
func (m *Mark) imageStamp(width, angle, opacity float64) *image.RGBA {
	w := max(1, int(math.Round(width)))
	h := max(1, int(math.Round(width*float64(m.image.Rect.Dy())/float64(m.image.Rect.Dx()))))
	k := Lanczos3()
	src := Resize(m.image, w, h, &k)
	if angle != 0 {
		src = rotate(src, angle)
	} else {
		src = RGBA(src)
	}
	fade(src, opacity)
	return src
}

func rotate(src *image.RGBA, angle float64) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	rot := newRotation(float64(w), float64(h), angle)
	dst := image.NewRGBA(image.Rect(0, 0, rot.w, rot.h))
	at := func(x, y int) [4]float64 {
		if x < 0 || y < 0 || x >= w || y >= h {
			return [4]float64{}
		}
		p := src.Pix[y*src.Stride+4*x:]
		return [4]float64{float64(p[0]), float64(p[1]), float64(p[2]), float64(p[3])}
	}
	for y := range rot.h {
		for x := range rot.w {
			sx, sy := rot.invert(float64(x)+0.5, float64(y)+0.5)
			sx, sy = sx-0.5, sy-0.5
			x0, y0 := int(math.Floor(sx)), int(math.Floor(sy))
			fx, fy := sx-float64(x0), sy-float64(y0)
			a, b, c, d := at(x0, y0), at(x0+1, y0), at(x0, y0+1), at(x0+1, y0+1)
			p := dst.Pix[y*dst.Stride+4*x:]
			for i := range 4 {
				v := (a[i]*(1-fx)+b[i]*fx)*(1-fy) + (c[i]*(1-fx)+d[i]*fx)*fy
				p[i] = uint8(math.Round(v))
			}
		}
	}
	return dst
}

// Watermark lays the mark over one image.
func Watermark(req *gen.WatermarkRequest, mark *Mark, b64 string, l Limits) (gen.ImageResult, error) {
	res := gen.ImageResult{Problems: []gen.ValueProblem{}}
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
	W, H := m.Rect.Dx(), m.Rect.Dy()
	width := req.Size.Or(0.25) * float64(W)
	angle, opacity := req.Angle.Or(0), req.Opacity.Or(0.5)
	var stamp *image.RGBA
	if mark.image != nil {
		stamp = mark.imageStamp(width, angle, opacity)
	} else {
		stamp = mark.textStamp(width, angle, opacity)
	}
	if stamp != nil {
		sw, sh := stamp.Rect.Dx(), stamp.Rect.Dy()
		margin := int(math.Round(req.Margin.Or(0.02) * float64(W)))
		pos := req.Position.Or(gen.WatermarkRequestPositionBottomRight)
		at := func(x, y int) {
			draw.Draw(m, image.Rect(x, y, x+sw, y+sh), stamp, image.Point{}, draw.Over)
		}
		if pos == gen.WatermarkRequestPositionTile {
			sp := req.Spacing.Or(1)
			stepX := max(1, int(math.Round(float64(sw)*(1+sp))))
			stepY := max(1, int(math.Round(float64(sh)*(1+sp))))
			for y := margin; y < H; y += stepY {
				for x := margin; x < W; x += stepX {
					at(x, y)
				}
			}
		} else {
			x, y := (W-sw)/2, (H-sh)/2
			switch pos {
			case gen.WatermarkRequestPositionLeft, gen.WatermarkRequestPositionTopLeft, gen.WatermarkRequestPositionBottomLeft:
				x = margin
			case gen.WatermarkRequestPositionRight, gen.WatermarkRequestPositionTopRight, gen.WatermarkRequestPositionBottomRight:
				x = W - sw - margin
			case gen.WatermarkRequestPositionCenter, gen.WatermarkRequestPositionTop, gen.WatermarkRequestPositionBottom, gen.WatermarkRequestPositionTile:
			}
			switch pos {
			case gen.WatermarkRequestPositionTop, gen.WatermarkRequestPositionTopLeft, gen.WatermarkRequestPositionTopRight:
				y = margin
			case gen.WatermarkRequestPositionBottom, gen.WatermarkRequestPositionBottomLeft, gen.WatermarkRequestPositionBottomRight:
				y = H - sh - margin
			case gen.WatermarkRequestPositionCenter, gen.WatermarkRequestPositionLeft, gen.WatermarkRequestPositionRight, gen.WatermarkRequestPositionTile:
			}
			at(x, y)
		}
	}
	return encodeResult(res, []*image.RGBA{m}, OutOf(req.Output, s, gen.OptColor{}, s.Orientation() != 1))
}
