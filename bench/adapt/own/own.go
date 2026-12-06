package own

import (
	"encoding/base64"
	"encoding/json"
	"image"
	"image/draw"
	"sync"

	"github.com/ZhijieGears/image/bench/kit"
	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"
)

var PrepareResize = kit.PrepareResize

var Resize = kit.Resizer(func(j kit.ResizeJob) image.Image {
	return ops.Resize(j.Src, j.W, j.H, ops.FilterOf(gen.NewOptResizeFilter(gen.ResizeFilter(j.Filter))))
})

type orientJob struct {
	m           *image.RGBA
	orientation int
	crop        *image.Rectangle
}

func PrepareOrient(k map[string]any) any {
	j := orientJob{}
	if m, ok := k["rgba"].(*image.RGBA); ok {
		j.m, j.orientation = m, int(kit.Num(k["orientation"]))
	} else {
		s, p := kit.Open(kit.Data(k))
		if p != nil {
			return nil
		}
		m, p := s.Page(0)
		if p != nil {
			return nil
		}
		j.m, j.orientation = ops.RGBA(m), s.Orientation()
	}
	if c := kit.Map(kit.Params(k)["crop"]); c != nil {
		l, t := int(kit.Num(c["left"])), int(kit.Num(c["top"]))
		r := image.Rect(l, t, l+int(kit.Num(c["width"])), t+int(kit.Num(c["height"])))
		j.crop = &r
	}
	return j
}

func Orient(in any) any {
	j, ok := in.(orientJob)
	if !ok {
		return nil
	}
	m := ops.Orient(j.m, j.orientation)
	if j.crop != nil {
		var inside bool
		if m, inside = ops.Crop(m, *j.crop); !inside {
			return nil
		}
	}
	return m
}

func encodeTIFF(pages []*image.RGBA) []byte {
	b, p, err := ops.Encode(pages, ops.Out{Format: gen.OutputFormatTiff})
	if p != nil || err != nil {
		return nil
	}
	return b
}

var PrepareTIFF, TIFF = kit.Pages("tiff", kit.OwnPages, encodeTIFF)

var exifEdits = sync.OnceValues(func() ([]ops.ExifEdit, error) {
	return ops.ExifEdits([]gen.ExifSet{
		{Tag: "Artist", Value: gen.NewOptNilString("Ada")},
		{Tag: "Make", Value: gen.OptNilString{Set: true, Null: true}},
	})
})

type exifRead struct{ b []byte }

type exifWrite struct {
	b64   string
	edits []ops.ExifEdit
}

func PrepareExif(k map[string]any) any {
	b := kit.Data(k)
	if k["edits"] != true {
		return exifRead{b}
	}
	e, err := exifEdits()
	if err != nil {
		return nil
	}
	return exifWrite{base64.StdEncoding.EncodeToString(b), e}
}

func Exif(in any) any {
	switch j := in.(type) {
	case exifRead:
		s, p := kit.Open(j.b)
		if p != nil || s.Exif() == nil {
			return nil
		}
		return ops.ExifTags(s.Exif())
	case exifWrite:
		r := ops.WriteMetadata(j.edits, gen.OptString{}, j.b64, ops.Env{Limits: ops.DefaultLimits()})
		img, ok := r.Image.Get()
		if !ok {
			return nil
		}
		b, err := base64.StdEncoding.DecodeString(img.Data)
		if err != nil {
			return nil
		}
		return b
	}
	return nil
}

var font = sync.OnceValues(ops.LoadFont)

type watermarkJob struct {
	req  *gen.WatermarkRequest
	mark *ops.Mark
	src  *image.RGBA
}

func PrepareWatermark(k map[string]any) any {
	p := map[string]any{"images": []string{""}}
	for f, v := range kit.Params(k) {
		p[f] = v
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	var req gen.WatermarkRequest
	if req.UnmarshalJSON(b) != nil {
		return nil
	}
	f, err := font()
	if err != nil {
		return nil
	}
	m, err := ops.NewMark(&req, f, ops.Env{Limits: ops.DefaultLimits()})
	src := kit.Source(k)
	if err != nil || src == nil {
		return nil
	}
	return watermarkJob{&req, m, src}
}

func Watermark(in any) any {
	j, ok := in.(watermarkJob)
	if !ok {
		return nil
	}
	m := image.NewRGBA(j.src.Rect)
	draw.Draw(m, m.Rect, j.src, j.src.Rect.Min, draw.Src)
	ops.ApplyWatermark(m, j.req, j.mark)
	return m
}
