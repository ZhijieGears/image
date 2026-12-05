package ops

import (
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/lcms"
)

// Color is the colour engine and its built-in profiles, the load unit lcms2.
type Color struct {
	Engine   *lcms.Engine
	Builtins map[int][]byte
}

// NewColor compiles lcms2.wasm and writes the built-in profiles.
func NewColor(wasm []byte, instances int) (*Color, error) {
	e, err := lcms.New(wasm, instances)
	if err != nil {
		return nil, err
	}
	c := &Color{Engine: e, Builtins: map[int][]byte{}}
	for _, k := range []int{lcms.SRGB, lcms.DisplayP3, lcms.AdobeRGB, lcms.Gray} {
		p, err := e.Builtin(context.Background(), k)
		if err != nil {
			return nil, err
		}
		c.Builtins[k] = p
	}
	return c, nil
}

// Target is the resolved target of convertColor.
type Target struct {
	Profile []byte
	Gray    bool
	Embed   bool
	Intent  int
	Flags   uint32
}

// ColorTarget resolves the target profile of a request; one that cannot be used makes the request invalid.
func ColorTarget(ctx context.Context, req *gen.ConvertColorRequest, c *Color) (Target, error) {
	t := Target{Embed: true, Flags: lcms.CopyAlpha}
	switch req.To {
	case gen.ConvertColorRequestToSrgb:
		t.Profile, t.Embed = c.Builtins[lcms.SRGB], req.EmbedSrgb.Or(false)
	case gen.ConvertColorRequestToDisplayP3:
		t.Profile = c.Builtins[lcms.DisplayP3]
	case gen.ConvertColorRequestToAdobeRgb:
		t.Profile = c.Builtins[lcms.AdobeRGB]
	case gen.ConvertColorRequestToGray:
		t.Profile, t.Gray = c.Builtins[lcms.Gray], true
	case gen.ConvertColorRequestToProfile:
		v, ok := req.Profile.Get()
		if !ok {
			return t, &RequestError{Detail: "to is profile but no profile is given"}
		}
		p, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			return t, &RequestError{Detail: "profile is not base64"}
		}
		space, err := c.Engine.Space(ctx, p)
		if err != nil {
			return t, err
		}
		switch space {
		case "RGB ":
		case "GRAY":
			t.Gray = true
		case "":
			return t, &RequestError{Detail: "profile is not an ICC profile Little CMS 2.20 reads"}
		default:
			return t, &RequestError{Detail: "the target profile must be RGB or gray, not " + space}
		}
		t.Profile = p
	}
	switch req.Intent.Or(gen.ConvertColorRequestIntentRelative) {
	case gen.ConvertColorRequestIntentPerceptual:
		t.Intent = 0
	case gen.ConvertColorRequestIntentRelative:
		t.Intent, t.Flags = 1, t.Flags|lcms.BlackPointCompensation
	case gen.ConvertColorRequestIntentSaturation:
		t.Intent = 2
	case gen.ConvertColorRequestIntentAbsolute:
		t.Intent = 3
	}
	return t, nil
}

// ConvertColor converts one image to the target profile.
func ConvertColor(ctx context.Context, req *gen.ConvertColorRequest, c *Color, t Target, b64 string, l Limits) (gen.ImageResult, error) {
	res := gen.ImageResult{Problems: []gen.ValueProblem{}}
	s, p := Load(b64, l)
	if p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	res.Input = gen.NewOptInputFormat(s.Format)
	img, p := s.Page(0)
	if p != nil {
		res.Problems = ProblemList(p)
		return res, nil
	}
	src := s.Meta.ICC
	space := ""
	if src != nil {
		var err error
		if space, err = c.Engine.Space(ctx, src); err != nil {
			return res, err
		}
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var in []byte
	layout := lcms.RGBA
	cmyk, isCMYK := img.(*image.CMYK)
	gray, isGray := img.(*image.Gray)
	switch {
	case isCMYK && space == "CMYK":
		layout, in = lcms.CMYK, packCMYK(cmyk)
	case isGray && space == "GRAY":
		layout, in = lcms.GrayA, packGray(gray)
	case space == "RGB " || space == "":
		if space == "" {
			src = c.Builtins[lcms.SRGB]
		}
		in = forEncoderPix(RGBA(img))
	case space == "GRAY":
		layout, in = lcms.GrayA, packGray(grayOf(RGBA(img)))
	default:
		res.Problems = ProblemList(problem(ProblemUnsupported, "the ICC profile's colour space "+space+" does not match the pixels"))
		return res, nil
	}
	outLayout := lcms.RGBA
	if t.Gray {
		outLayout = lcms.GrayA
	}
	px, err := c.Engine.Transform(ctx, src, t.Profile, layout, outLayout, in, w*h, t.Intent, t.Flags)
	if errors.Is(err, lcms.ErrSource) || errors.Is(err, lcms.ErrPair) {
		res.Problems = ProblemList(problem(ProblemUnsupported, err.Error()))
		return res, nil
	}
	if err != nil {
		return res, err
	}
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		var r, g, b, a uint8
		if t.Gray {
			r, a = px[2*i], px[2*i+1]
			g, b = r, r
		} else {
			r, g, b, a = px[4*i], px[4*i+1], px[4*i+2], px[4*i+3]
		}
		if layout == lcms.CMYK {
			a = 0xFF
		}
		c, _ := color.RGBAModel.Convert(color.NRGBA{r, g, b, a}).(color.RGBA)
		m.Pix[4*i], m.Pix[4*i+1], m.Pix[4*i+2], m.Pix[4*i+3] = c.R, c.G, c.B, c.A
	}
	m = Orient(m, s.Orientation())
	out := OutOf(req.Output, s, gen.OptColor{}, s.Orientation() != 1)
	out.Embed.ICC = nil
	if t.Embed && out.Format != gen.OutputFormatAvif && out.Format != gen.OutputFormatBmp {
		out.Embed.ICC = t.Profile
	}
	return encodeResult(res, []*image.RGBA{m}, out)
}

func packCMYK(m *image.CMYK) []byte {
	b := m.Rect
	out := make([]byte, 0, 4*b.Dx()*b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		out = append(out, m.Pix[m.PixOffset(b.Min.X, y):m.PixOffset(b.Max.X, y)]...)
	}
	return out
}

func packGray(m *image.Gray) []byte {
	b := m.Rect
	out := make([]byte, 0, 2*b.Dx()*b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for _, v := range m.Pix[m.PixOffset(b.Min.X, y):m.PixOffset(b.Max.X, y)] {
			out = append(out, v, 0xFF)
		}
	}
	return out
}

func grayOf(m *image.RGBA) *image.Gray {
	g := image.NewGray(m.Rect)
	for i := range m.Rect.Dx() * m.Rect.Dy() {
		g.Pix[i] = m.Pix[4*i]
	}
	return g
}

// forEncoderPix gives the non-premultiplied RGBA bytes of an image, row after row.
func forEncoderPix(m *image.RGBA) []byte {
	switch v := forEncoder(m).(type) {
	case *image.NRGBA:
		return v.Pix
	case *image.RGBA:
		return v.Pix
	}
	return nil
}
