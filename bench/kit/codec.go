package kit

import (
	"image"
	"image/color"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"
)

type Decoder func(b []byte) (image.Image, error)

type Encoder func(m image.Image, quality int, lossless bool) ([]byte, error)

type decodeJob struct{ b []byte }

type encodeJob struct {
	m        image.Image
	quality  int
	lossless bool
}

func Opaque(k map[string]any) image.Image {
	m := Source(k)
	if m == nil {
		return nil
	}
	if ops.Opaque(m) {
		return m
	}
	bg, set := Params(k)["background"].(string)
	c := image.NewRGBA(m.Rect)
	copy(c.Pix, m.Pix)
	ops.Flatten(c, ops.ParseColor(gen.OptColor{Value: gen.Color(bg), Set: set}, color.RGBA{255, 255, 255, 255}))
	return c
}

func Stored(k map[string]any) image.Image {
	m := Source(k)
	if m == nil {
		return nil
	}
	return ops.Unpremultiply(m)
}

func Codec(format string, prep func(map[string]any) image.Image, dec Decoder, enc Encoder) (func(map[string]any) any, func(any) any) {
	prepare := func(k map[string]any) any {
		if Decodes(k, format) {
			if dec == nil {
				return nil
			}
			return decodeJob{Data(k)}
		}
		m := prep(k)
		if enc == nil || m == nil {
			return nil
		}
		_, q, l := Output(k)
		return encodeJob{m, q, l}
	}
	run := func(in any) any {
		switch j := in.(type) {
		case decodeJob:
			if m, err := dec(j.b); err == nil {
				return m
			}
		case encodeJob:
			if b, err := enc(j.m, j.quality, j.lossless); err == nil {
				return b
			}
		}
		return nil
	}
	return prepare, run
}

type pageJob struct {
	data   []byte
	sel    []int
	pages  []image.Image
	encode bool
}

type PageDecoder func(b []byte, sel []int) []image.Image

type PageEncoder func(pages []*image.RGBA) []byte

func selected(k map[string]any) []int {
	ps, ok := Params(k)["pages"].([]any)
	if !ok {
		return nil
	}
	out := make([]int, len(ps))
	for i, v := range ps {
		out[i] = int(Num(v)) - 1
	}
	return out
}

func OwnPages(b []byte, sel []int) []image.Image {
	s, p := Open(b)
	if p != nil {
		return nil
	}
	if sel == nil {
		for i := range s.Pages {
			sel = append(sel, i)
		}
	}
	out := make([]image.Image, 0, len(sel))
	for _, i := range sel {
		m, p := s.Page(i)
		if p != nil {
			return nil
		}
		out = append(out, m)
	}
	return out
}

func Pages(format string, dec PageDecoder, enc PageEncoder) (func(map[string]any) any, func(any) any) {
	prepare := func(k map[string]any) any {
		out, _, _ := Output(k)
		j := pageJob{encode: out == format, sel: selected(k)}
		switch m, ok := k["rgba"].(*image.RGBA); {
		case ok:
			j.pages = []image.Image{m}
		case Decodes(k, format):
			j.data = Data(k)
		default:
			if j.pages = OwnPages(Data(k), j.sel); j.pages == nil {
				return nil
			}
		}
		return j
	}
	run := func(in any) any {
		j, ok := in.(pageJob)
		if !ok {
			return nil
		}
		pages := j.pages
		if j.data != nil {
			if pages = dec(j.data, j.sel); pages == nil {
				return nil
			}
		}
		if !j.encode {
			return pages
		}
		rgba := make([]*image.RGBA, len(pages))
		for i, m := range pages {
			rgba[i] = ops.RGBA(m)
		}
		if b := enc(rgba); b != nil {
			return b
		}
		return nil
	}
	return prepare, run
}
