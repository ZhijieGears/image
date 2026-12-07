package cases

import (
	"image"
	"strings"

	"github.com/ZhijieGears/image/bench/adapt/lcms"
	"github.com/ZhijieGears/image/bench/adapt/own"
	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/bench/kit"
	"github.com/ZhijieGears/image/internal/casejson"
	"github.com/ZhijieGears/image/ops"
)

func init() {
	// The HEIC candidates call gen2brain/h265 themselves, so the bench has HEIC whatever the Gear's build tags.
	casejson.Built["heic"] = true
	Sources = map[string]Source{
		"JPEG 解码": {File: "convert.json", Select: note("jpeg to png"), Generate: func() []map[string]any { return large(inputs.JPEG()) }},
		"JPEG 编码": {File: "convert.json", Select: outputIs("jpeg"), Generate: func() []map[string]any { return []map[string]any{encodeCase(85, false)} }},
		"PNG 编解码": {File: "transform.json", Select: note("png with EXIF orientation 1"), Generate: func() []map[string]any {
			return []map[string]any{exact(encodeCase(0, true)), exact(decodeCase(kit.Data(map[string]any{"value": inputs.PNG(inputs.Source())})))}
		}},
		"WebP 解码": {File: "convert.json", Select: func(c map[string]any) bool {
			return note("lossy webp")(c) || note("lossless webp to png")(c)
		}, Generate: func() []map[string]any { return large(inputs.WebP()) }},
		"WebP 编码": {File: "convert.json", Select: outputIs("webp"), Generate: func() []map[string]any {
			return []map[string]any{encodeCase(80, false), exact(encodeCase(0, true))}
		}},
		"AVIF 编解码": {File: "convert.json", Select: codecCases("avif"), Generate: func() []map[string]any {
			return []map[string]any{encodeCase(60, false), decodeCase(inputs.AVIF())}
		}},
		"HEIC/HEIF 编解码": {File: "convert.json", Select: codecCases("heic"), Generate: func() []map[string]any {
			return []map[string]any{encodeCase(60, false), decodeCase(inputs.HEIC())}
		}},
		"TIFF 编解码": {File: "convert.json", Select: formatCases("tiff"), Generate: func() []map[string]any {
			return bigCodecCases("tiff", inputs.TIFF(inputs.Source()))
		}},
		"BMP 编解码": {File: "convert.json", Select: formatCases("bmp"), Generate: func() []map[string]any {
			return bigCodecCases("bmp", inputs.BMP(inputs.Source()))
		}},
		"SVG 栅格化": {File: "convert.json", Select: func(c map[string]any) bool { return c["input"] == "svg" && c["valid"] == true }, Generate: func() []map[string]any {
			doc, ref := inputs.Rects(1200, 800, 2000)
			return []map[string]any{{"bytes": doc, "image": map[string]any{"ref": ref, "width": 1200.0, "height": 800.0, "max_diff": 0.0}}}
		}},
		"缩放": {File: "transform.json", Select: func(c map[string]any) bool {
			p := kit.Params(c)
			r := kit.Map(p["resize"])
			_, crop := p["crop"]
			return r != nil && !crop && r["fit"] != "cover" && c["input"] == "png"
		}, Generate: func() []map[string]any {
			return []map[string]any{{
				"rgba":   inputs.Photo(2400, 1600),
				"params": map[string]any{"resize": map[string]any{"width": 600.0, "height": 400.0, "fit": "fill"}},
				"image":  map[string]any{"ref": inputs.PNG(inputs.Photo(600, 400)), "min_psnr": 30.0},
			}}
		}},
		"裁剪与方向": {File: "transform.json", Select: func(c map[string]any) bool {
			_, resize := kit.Params(c)["resize"]
			return c["valid"] == true && !resize
		}, Generate: func() []map[string]any {
			src := inputs.Source()
			ref, _ := ops.Crop(inputs.Rotated(src), image.Rect(100, 50, 1100, 850))
			return []map[string]any{{
				"rgba": src, "orientation": 6.0,
				"params": map[string]any{"crop": map[string]any{"left": 100.0, "top": 50.0, "width": 1000.0, "height": 800.0}},
				"image":  map[string]any{"ref": inputs.PNG(ref), "max_diff": 0.0},
			}}
		}},
		"ICC 转换": {File: "convertColor.json", Select: func(c map[string]any) bool {
			_, known := lcms.To(c)
			return known && c["input"] == "png" && c["valid"] == true
		}, Generate: func() []map[string]any {
			src := inputs.Source()
			var out []map[string]any
			for _, to := range []string{"display-p3", "adobe-rgb", "gray"} {
				diff := 2.0
				if to == "gray" {
					diff = 4
				}
				out = append(out, map[string]any{"rgba": src, "to": to, "image": map[string]any{"ref": inputs.ColorRef(src, to), "max_diff": diff}})
			}
			return out
		}},
		"EXIF 读写": {File: "readMetadata.json", Select: func(c map[string]any) bool {
			_, ok := c["exif"]
			return ok && c["valid"] == true && c["input"] != "heic"
		}, Generate: func() []map[string]any {
			b := inputs.ExifJPEG()
			return []map[string]any{
				{"bytes": b, "exif": inputs.TagList(inputs.ExifTags)},
				{"bytes": b, "edits": true, "exif": inputs.TagList(inputs.ExifWritten())},
			}
		}},
		"文字与图片水印": {File: "watermark.json", Select: func(c map[string]any) bool { return c["valid"] == true }, Generate: WatermarkCases},
	}
}

func note(prefix string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		n, _ := c["note"].(string)
		return strings.HasPrefix(n, prefix)
	}
}

func outputIs(format string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		p := kit.Params(c)
		f, _, _ := kit.Output(c)
		_, resize := p["resize"]
		return f == format && c["input"] != format && c["valid"] == true && !resize && p["pages"] == nil
	}
}

func codecCases(format string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		return c["valid"] == true && (c["input"] == format || outputIs(format)(c))
	}
}

func formatCases(format string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		f, _, _ := kit.Output(c)
		return c["valid"] == true && (c["input"] == format || f == format)
	}
}

func large(b []byte) []map[string]any {
	return []map[string]any{{"bytes": b, "image": map[string]any{"ref": inputs.PNG(inputs.Source()), "min_psnr": 30.0}}}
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
	return map[string]any{"bytes": b, "image": map[string]any{"ref": inputs.PNG(inputs.Source()), "min_psnr": 30.0}}
}

func exact(c map[string]any) map[string]any {
	w := kit.Map(c["image"])
	delete(w, "min_psnr")
	w["max_diff"] = 0.0
	return c
}

func bigCodecCases(format string, file []byte) []map[string]any {
	ref := map[string]any{"ref": inputs.PNG(inputs.Source()), "max_diff": 0.0}
	return []map[string]any{
		{"bytes": file, "image": ref},
		{"rgba": inputs.Source(), "params": map[string]any{"output": map[string]any{"format": format}}, "image": ref},
	}
}

// WatermarkCases lay marks on the 1920×1280 photo: an image mark at its own size (no resampling, so every candidate
// can match the Gear's blend within 2), centred text whose box the Gear's result gives, and rotated outlined text
// tiled over the whole photo.
func WatermarkCases() []map[string]any {
	src := inputs.Source()
	mark := map[string]any{"mark": inputs.PNG(inputs.Mark(480, 240)), "position": "bottom-right"}
	centre := map[string]any{"text": map[string]any{"content": "Gear"}, "position": "center", "size": 0.5}
	tile := map[string]any{"text": map[string]any{"content": "Gear", "color": "#ff0000", "outline": "#000000"}, "position": "tile", "angle": 30.0, "size": 0.2}
	out := []map[string]any{}
	for _, p := range []map[string]any{mark, centre, tile} {
		k := map[string]any{"rgba": src, "params": p}
		m, _ := own.Watermark(own.PrepareWatermark(k)).(*image.RGBA)
		w := map[string]any{"width": 1920.0, "height": 1280.0}
		switch {
		case p["mark"] != nil:
			w["ref"], w["max_diff"] = inputs.PNG(m), 2.0
		case p["position"] == "center":
			r := changedBox(src, m)
			pad := 0.03 * 1920
			w["changed"], w["max_diff"] = []any{float64(r.Min.X) - pad, float64(r.Min.Y) - pad, float64(r.Max.X) + pad, float64(r.Max.Y) + pad}, 0.0
			w["ref"] = inputs.PNG(src)
		default:
			w["changed"], w["max_diff"], w["ref"] = []any{0.0, 0.0, 1920.0, 1280.0}, 0.0, inputs.PNG(src)
		}
		out = append(out, map[string]any{"rgba": src, "params": p, "image": w})
	}
	return out
}

func changedBox(a, b *image.RGBA) image.Rectangle {
	var r image.Rectangle
	for y := range a.Rect.Dy() {
		for x := range a.Rect.Dx() {
			i := y*a.Stride + 4*x
			if [4]byte(a.Pix[i:i+4]) != [4]byte(b.Pix[i:i+4]) {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}
