package compare

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"

	"github.com/HugoSmits86/nativewebp"
	libavif "github.com/gen2brain/avif"
	"github.com/gen2brain/gav1d/avif"
	"github.com/gen2brain/h265/heic"
	"github.com/gen2brain/jpegli"
	"github.com/gen2brain/jpegn"
	"github.com/gen2brain/pngn"
	vpxwebp "github.com/gen2brain/vpx/webp"

	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/bench/jpegwasm"
	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"
)

func init() {
	Parts = append(Parts, jpegEncode, pngCodec, webpEncode, avifCodec, heicCodec)
}

type codec struct {
	dec func([]byte) (image.Image, error)
	enc func(m image.Image, quality int, lossless bool) ([]byte, error)
}

func source(k map[string]any) *image.RGBA {
	if m, ok := k["rgba"].(*image.RGBA); ok {
		return m
	}
	s, p := ops.Open(data(k), ops.Env{Limits: ops.DefaultLimits()})
	if p != nil {
		return nil
	}
	m, p := s.Page(0)
	if p != nil {
		return nil
	}
	rgba := ops.RGBA(m)
	k["rgba"] = rgba
	return rgba
}

func opaque(k map[string]any) image.Image {
	m := source(k)
	if m == nil || ops.Opaque(m) {
		return m
	}
	p, _ := k["params"].(map[string]any)
	bg, set := p["background"].(string)
	c := image.NewRGBA(m.Rect)
	copy(c.Pix, m.Pix)
	ops.Flatten(c, ops.ParseColor(gen.OptColor{Value: gen.Color(bg), Set: set}, color.RGBA{255, 255, 255, 255}))
	return c
}

func stored(k map[string]any) image.Image {
	m := source(k)
	if m == nil {
		return nil
	}
	return ops.Unpremultiply(m)
}

func outputOf(k map[string]any) (quality int, lossless bool) {
	p, _ := k["params"].(map[string]any)
	o, _ := p["output"].(map[string]any)
	q, _ := o["quality"].(float64)
	l, _ := o["lossless"].(bool)
	return int(q), l
}

func codecRun(format string, prep func(map[string]any) image.Image, c codec) func(map[string]any) any {
	return func(k map[string]any) any {
		if k["input"] == format || k["encoded"] == true {
			if c.dec == nil {
				return nil
			}
			img, err := c.dec(data(k))
			if err != nil {
				return nil
			}
			return img
		}
		if c.enc == nil {
			return nil
		}
		m := prep(k)
		if m == nil {
			return nil
		}
		q, l := outputOf(k)
		b, err := c.enc(m, q, l)
		if err != nil {
			return nil
		}
		return b
	}
}

func decodedOrFile(got any, k map[string]any) bool {
	if b, ok := got.([]byte); ok {
		s, p := ops.Open(b, ops.Env{Limits: ops.DefaultLimits()})
		if p != nil {
			return false
		}
		m, p := s.Page(0)
		if p != nil {
			return false
		}
		return pixels(m, k)
	}
	return pixels(got, k)
}

func outputIs(format string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		p, _ := c["params"].(map[string]any)
		o, _ := p["output"].(map[string]any)
		_, resize := p["resize"]
		return o["format"] == format && c["input"] != format && c["valid"] == true && !resize && p["pages"] == nil
	}
}

func encodeCase(quality int, lossless bool) map[string]any {
	src := inputs.Source()
	return map[string]any{
		"rgba":   src,
		"params": map[string]any{"output": map[string]any{"quality": float64(quality), "lossless": lossless}},
		"image":  map[string]any{"ref": inputs.PNG(src), "min_psnr": 30.0},
	}
}

func decodeCase(b []byte) map[string]any {
	return map[string]any{"bytes": b, "encoded": true, "image": map[string]any{"ref": inputs.PNG(inputs.Source()), "min_psnr": 30.0}}
}

func codecCandidates(format string, prep func(map[string]any) image.Image, cs []struct {
	name, footprint string
	c               codec
},
) []Candidate {
	out := make([]Candidate, len(cs))
	for i, c := range cs {
		out[i] = Candidate{Name: c.name, Footprint: c.footprint, Run: codecRun(format, prep, c.c)}
	}
	return out
}

func encodeWith(f func(*bytes.Buffer, image.Image, int, bool) error) func(image.Image, int, bool) ([]byte, error) {
	return func(m image.Image, q int, l bool) ([]byte, error) {
		var b bytes.Buffer
		err := f(&b, m, q, l)
		return b.Bytes(), err
	}
}

var jpegEncode = Part{
	Name:     "JPEG 编码",
	File:     "convert.json",
	Select:   outputIs("jpeg"),
	Input:    []string{"value"},
	Generate: func() []map[string]any { return []map[string]any{encodeCase(85, false)} },
	Check:    decodedOrFile,
	Candidates: codecCandidates("jpeg", opaque, []struct {
		name, footprint string
		c               codec
	}{
		{"image/jpeg", "stdjpeg-enc", codec{enc: encodeWith(func(b *bytes.Buffer, m image.Image, q int, _ bool) error {
			return jpeg.Encode(b, m, &jpeg.Options{Quality: q})
		})}},
		{"gen2brain/jpegn", "jpegn-enc", codec{enc: encodeWith(func(b *bytes.Buffer, m image.Image, q int, _ bool) error {
			return jpegn.Encode(b, m, &jpegn.EncodeOptions{Quality: q, Subsampling: jpegn.Subsample420})
		})}},
		{"gen2brain/jpegli", "jpegli", codec{enc: encodeWith(func(b *bytes.Buffer, m image.Image, q int, _ bool) error {
			return jpegli.Encode(b, m, &jpegli.EncodingOptions{Quality: q, OptimizeCoding: true, AdaptiveQuantization: true})
		})}},
		{"libjpeg-turbo@wasm", "libjpeg-turbo-wasm", codec{enc: func(m image.Image, q int, _ bool) ([]byte, error) {
			return jpegwasm.Encode(ops.RGBA(m), q)
		}}},
	}),
}

var pngCodec = Part{
	Name:   "PNG 编解码",
	File:   "transform.json",
	Select: note("png with EXIF orientation 1"),
	Input:  []string{"value"},
	Generate: func() []map[string]any {
		b, err := base64.StdEncoding.DecodeString(inputs.PNG(inputs.Source()))
		if err != nil {
			panic(err)
		}
		exact := func(c map[string]any) map[string]any {
			w, _ := c["image"].(map[string]any)
			delete(w, "min_psnr")
			w["max_diff"] = 0.0
			return c
		}
		return []map[string]any{exact(encodeCase(0, true)), exact(decodeCase(b))}
	},
	Check: decodedOrFile,
	Candidates: codecCandidates("png", stored, []struct {
		name, footprint string
		c               codec
	}{
		{"image/png", "stdpng", codec{
			dec: func(b []byte) (image.Image, error) { return png.Decode(bytes.NewReader(b)) },
			enc: encodeWith(func(b *bytes.Buffer, m image.Image, _ int, _ bool) error { return png.Encode(b, m) }),
		}},
		{"gen2brain/pngn", "pngn", codec{
			dec: func(b []byte) (image.Image, error) { return pngn.Decode(bytes.NewReader(b)) },
			enc: encodeWith(func(b *bytes.Buffer, m image.Image, _ int, _ bool) error { return pngn.Encode(b, m) }),
		}},
	}),
}

var webpEncode = Part{
	Name:   "WebP 编码",
	File:   "convert.json",
	Select: outputIs("webp"),
	Input:  []string{"value"},
	Generate: func() []map[string]any {
		lossless := encodeCase(0, true)
		w, _ := lossless["image"].(map[string]any)
		delete(w, "min_psnr")
		w["max_diff"] = 0.0
		return []map[string]any{encodeCase(80, false), lossless}
	},
	Check: decodedOrFile,
	Candidates: codecCandidates("webp", stored, []struct {
		name, footprint string
		c               codec
	}{
		{"gen2brain/vpx", "vpx-enc", codec{enc: encodeWith(func(b *bytes.Buffer, m image.Image, q int, l bool) error {
			return vpxwebp.Encode(b, m, vpxwebp.EncodeOptions{Quality: q, Lossless: l, Method: -1})
		})}},
		{"HugoSmits86/nativewebp", "nativewebp", codec{enc: encodeWith(func(b *bytes.Buffer, m image.Image, _ int, l bool) error {
			if !l {
				return errLossyOnly
			}
			return nativewebp.Encode(b, m, nil)
		})}},
	}),
}

// errLibavifShared: gen2brain/avif v0.6.0 prefers an installed libavif.so to its WASM build, and only the WASM build
// is the candidate (avif_dynamic.go, Dynamic).
var errLibavifShared = errors.New("gen2brain/avif loaded the shared libavif, not its WASM build")

var avifCodec = Part{
	Name: "AVIF 编解码",
	File: "convert.json",
	Select: func(c map[string]any) bool {
		return c["valid"] == true && (c["input"] == "avif" || outputIs("avif")(c))
	},
	Input: []string{"value"},
	Generate: func() []map[string]any {
		return []map[string]any{encodeCase(60, false), decodeCase(inputs.AVIF())}
	},
	Check: decodedOrFile,
	Candidates: codecCandidates("avif", stored, []struct {
		name, footprint string
		c               codec
	}{
		{"gen2brain/gav1d", "gav1d", codec{
			dec: func(b []byte) (image.Image, error) {
				return avif.Decode(bytes.NewReader(b), avif.Options{AutoRotate: true})
			},
			enc: encodeWith(func(b *bytes.Buffer, m image.Image, q int, l bool) error {
				return avif.Encode(b, m, avif.EncodeOptions{Quality: q, Lossless: l, Speed: -1})
			}),
		}},
		{"libavif@wasm", "libavif-wasm", codec{
			dec: func(b []byte) (image.Image, error) {
				if libavif.Dynamic() == nil {
					return nil, errLibavifShared
				}
				return libavif.Decode(bytes.NewReader(b), libavif.Options{AutoRotate: true})
			},
			enc: encodeWith(func(b *bytes.Buffer, m image.Image, q int, l bool) error {
				if libavif.Dynamic() == nil {
					return errLibavifShared
				}
				return libavif.Encode(b, m, libavif.Options{Quality: q, QualityAlpha: q, Speed: avif.DefaultSpeed, ChromaSubsampling: image.YCbCrSubsampleRatio420, Lossless: l})
			}),
		}},
	}),
}

var heicCodec = Part{
	Name: "HEIC/HEIF 编解码",
	File: "convert.json",
	Select: func(c map[string]any) bool {
		return c["valid"] == true && (c["input"] == "heic" || outputIs("heic")(c))
	},
	Input: []string{"value"},
	Generate: func() []map[string]any {
		return []map[string]any{encodeCase(60, false), decodeCase(inputs.HEIC())}
	},
	Check: decodedOrFile,
	Candidates: codecCandidates("heic", stored, []struct {
		name, footprint string
		c               codec
	}{
		{"gen2brain/h265", "h265", codec{
			dec: func(b []byte) (image.Image, error) {
				return heic.Decode(bytes.NewReader(b), heic.Options{AutoRotate: true})
			},
			enc: encodeWith(func(b *bytes.Buffer, m image.Image, q int, l bool) error {
				return heic.Encode(b, m, heic.EncodeOptions{Quality: q, Lossless: l})
			}),
		}},
	}),
}

var errLossyOnly = errors.New("lossless only")
