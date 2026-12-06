package compare

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"slices"

	"github.com/ZhijieGears/image/bench/adapt/bild"
	"github.com/ZhijieGears/image/bench/adapt/canvas"
	"github.com/ZhijieGears/image/bench/adapt/gav1d"
	"github.com/ZhijieGears/image/bench/adapt/h265"
	"github.com/ZhijieGears/image/bench/adapt/imaging"
	"github.com/ZhijieGears/image/bench/adapt/jpegli"
	"github.com/ZhijieGears/image/bench/adapt/jpegn"
	"github.com/ZhijieGears/image/bench/adapt/lcms"
	"github.com/ZhijieGears/image/bench/adapt/libavif"
	"github.com/ZhijieGears/image/bench/adapt/libjpegturbo"
	"github.com/ZhijieGears/image/bench/adapt/littleexif"
	"github.com/ZhijieGears/image/bench/adapt/moxcms"
	"github.com/ZhijieGears/image/bench/adapt/nativewebp"
	"github.com/ZhijieGears/image/bench/adapt/oksvg"
	"github.com/ZhijieGears/image/bench/adapt/own"
	"github.com/ZhijieGears/image/bench/adapt/pngn"
	"github.com/ZhijieGears/image/bench/adapt/resvg"
	"github.com/ZhijieGears/image/bench/adapt/stdjpeg"
	"github.com/ZhijieGears/image/bench/adapt/stdpng"
	"github.com/ZhijieGears/image/bench/adapt/vpx"
	"github.com/ZhijieGears/image/bench/adapt/xbmp"
	"github.com/ZhijieGears/image/bench/adapt/xdraw"
	"github.com/ZhijieGears/image/bench/adapt/xtiff"
	"github.com/ZhijieGears/image/bench/adapt/xwebp"
	"github.com/ZhijieGears/image/bench/kit"
	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/imagecheck"
	"github.com/ZhijieGears/image/ops"
)

var input = []string{"value"}

var Parts = []Part{
	{Name: "JPEG 解码", Input: input, Check: pixels, Candidates: []Candidate{
		{Name: "gen2brain/jpegn", Footprint: "jpegn", Prepare: jpegn.PrepareDecode, Run: jpegn.Decode},
		{Name: "image/jpeg", Footprint: "stdjpeg", Prepare: stdjpeg.PrepareDecode, Run: stdjpeg.Decode},
	}},
	{Name: "JPEG 编码", Input: input, Check: decodedOrFile, Candidates: []Candidate{
		{Name: "image/jpeg", Footprint: "stdjpeg-enc", Prepare: stdjpeg.PrepareEncode, Run: stdjpeg.Encode},
		{Name: "gen2brain/jpegn", Footprint: "jpegn-enc", Prepare: jpegn.PrepareEncode, Run: jpegn.Encode},
		{Name: "gen2brain/jpegli", Footprint: "jpegli", Prepare: jpegli.PrepareEncode, Run: jpegli.Encode},
		{Name: "libjpeg-turbo@wasm", Footprint: "libjpeg-turbo-wasm", Prepare: libjpegturbo.PrepareEncode, Run: libjpegturbo.Encode},
	}},
	{Name: "PNG 编解码", Input: input, Check: decodedOrFile, Candidates: []Candidate{
		{Name: "image/png", Footprint: "stdpng", Prepare: stdpng.Prepare, Run: stdpng.Run},
		{Name: "gen2brain/pngn", Footprint: "pngn", Prepare: pngn.Prepare, Run: pngn.Run},
	}},
	{Name: "WebP 解码", Input: input, Check: pixels, Candidates: []Candidate{
		{Name: "gen2brain/vpx", Footprint: "vpx", Prepare: vpx.PrepareDecode, Run: vpx.Decode},
		{Name: "golang.org/x/image/webp", Footprint: "xwebp", Prepare: xwebp.PrepareDecode, Run: xwebp.Decode},
	}},
	{Name: "WebP 编码", Input: input, Check: decodedOrFile, Candidates: []Candidate{
		{Name: "gen2brain/vpx", Footprint: "vpx-enc", Prepare: vpx.PrepareEncode, Run: vpx.Encode},
		{Name: "HugoSmits86/nativewebp", Footprint: "nativewebp", Prepare: nativewebp.PrepareEncode, Run: nativewebp.Encode},
	}},
	{Name: "AVIF 编解码", Input: input, Check: decodedOrFile, Candidates: []Candidate{
		{Name: "gen2brain/gav1d", Footprint: "gav1d", Prepare: gav1d.Prepare, Run: gav1d.Run},
		{Name: "libavif@wasm", Footprint: "libavif-wasm", Prepare: libavif.Prepare, Run: libavif.Run},
	}},
	{Name: "HEIC/HEIF 编解码", Input: input, Check: heicCheck, Candidates: []Candidate{
		{Name: "gen2brain/h265", Footprint: "h265", Prepare: h265.Prepare, Run: h265.Run},
	}},
	{Name: "TIFF 编解码", Input: input, Check: pageCheck, Candidates: []Candidate{
		{Name: Own, Footprint: "own-tiff", Prepare: own.PrepareTIFF, Run: own.TIFF},
		{Name: "golang.org/x/image/tiff", Footprint: "xtiff", Prepare: xtiff.Prepare, Run: xtiff.Run, Same: true},
	}},
	{Name: "BMP 编解码", Input: input, Check: pageCheck, Candidates: []Candidate{
		{Name: "golang.org/x/image/bmp", Footprint: "xbmp", Prepare: xbmp.Prepare, Run: xbmp.Run},
	}},
	{Name: "SVG 栅格化", Input: input, Check: pixels, Candidates: []Candidate{
		{Name: "resvg@wasm", Footprint: "resvg-wasm", Prepare: resvg.Prepare, Run: resvg.Run},
		{Name: "srwiley/oksvg", Footprint: "oksvg", Prepare: oksvg.Prepare, Run: oksvg.Run},
		{Name: "tdewolff/canvas", Footprint: "canvas", Prepare: canvas.Prepare, Run: canvas.Run},
	}},
	{Name: "缩放", Input: input, Check: pixels, Candidates: []Candidate{
		{Name: Own, Footprint: "own-resize", Prepare: own.PrepareResize, Run: own.Resize},
		{Name: "golang.org/x/image/draw", Footprint: "xdraw", Prepare: xdraw.Prepare, Run: xdraw.Run, Same: true},
		{Name: "disintegration/imaging", Footprint: "imaging", Prepare: imaging.Prepare, Run: imaging.Run, Same: true},
		{Name: "anthonynsimon/bild", Footprint: "bild", Prepare: bild.Prepare, Run: bild.Run, Same: true},
	}},
	{Name: "裁剪与方向", Input: input, Check: pixels, Candidates: []Candidate{
		{Name: Own, Footprint: "own-orient", Prepare: own.PrepareOrient, Run: own.Orient},
	}},
	{Name: "ICC 转换", Input: input, Check: pixels, Candidates: []Candidate{
		{Name: "Little CMS@wasm", Footprint: "lcms-wasm", Prepare: lcms.Prepare, Run: lcms.Run},
		{Name: "moxcms@wasm", Footprint: "moxcms-wasm", Prepare: moxcms.Prepare, Run: moxcms.Run},
	}},
	{Name: "EXIF 读写", Input: input, Check: exifSame, Candidates: []Candidate{
		{Name: Own, Footprint: "own-exif", Prepare: own.PrepareExif, Run: own.Exif},
		{Name: "little_exif@wasm", Footprint: "little-exif-wasm", Prepare: littleexif.Prepare, Run: littleexif.Run},
	}},
	{Name: "文字与图片水印", Input: input, Check: pixels, Candidates: []Candidate{
		{Name: Own, Footprint: "own-watermark", Prepare: own.PrepareWatermark, Run: own.Watermark},
	}},
}

func want(k map[string]any) map[string]any {
	if w := kit.Map(k["image"]); w != nil {
		return w
	}
	if ws, ok := k["images"].([]any); ok && len(ws) > 0 {
		return kit.Map(ws[0])
	}
	return nil
}

func pixels(got any, k map[string]any) bool {
	img, ok := got.(image.Image)
	return ok && img != nil && len(imagecheck.Pixels(img, want(k))) == 0
}

func decodedOrFile(got any, k map[string]any) bool {
	if b, ok := got.([]byte); ok {
		s, p := kit.Open(b)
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

func heicCheck(got any, k map[string]any) bool {
	if b, ok := got.([]byte); ok {
		got = h265.Run(h265.Prepare(map[string]any{"bytes": b}))
	}
	return pixels(got, k)
}

func pageCheck(got any, k map[string]any) bool {
	ws, _ := k["images"].([]any)
	if w, ok := k["image"]; ok {
		ws = []any{w}
	}
	switch g := got.(type) {
	case []image.Image:
		if len(g) != len(ws) {
			return false
		}
		for i, m := range g {
			if !pixels(m, map[string]any{"image": ws[i]}) {
				return false
			}
		}
		return true
	case []byte:
		s, p := kit.Open(g)
		if p != nil || len(ws) == 0 {
			return false
		}
		w := kit.Map(ws[0])
		if n, ok := w["pages"]; ok && int(kit.Num(n)) != s.Pages {
			return false
		}
		m, p := s.Page(0)
		return p == nil && pixels(m, map[string]any{"image": w})
	}
	return false
}

func exifKeys(tags []gen.ExifTag) []string {
	out := make([]string, len(tags))
	for i, t := range tags {
		out[i] = fmt.Sprintf("%s %d %s %s", t.Ifd, t.Tag, t.Type, t.Value)
	}
	slices.Sort(out)
	return out
}

func exifSame(got any, k map[string]any) bool {
	var tags []gen.ExifTag
	switch g := got.(type) {
	case []gen.ExifTag:
		tags = g
	case string:
		b, err := base64.StdEncoding.DecodeString(g)
		if err != nil {
			return false
		}
		return exifSame(b, k)
	case []byte:
		s, p := kit.Open(g)
		if p != nil || s.Exif() == nil {
			return false
		}
		tags = ops.ExifTags(s.Exif())
	default:
		return false
	}
	b, err := json.Marshal(k["exif"])
	if err != nil {
		return false
	}
	var want []gen.ExifTag
	if err := json.Unmarshal(b, &want); err != nil {
		return false
	}
	return slices.Equal(exifKeys(tags), exifKeys(want))
}
