package imagecheck

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	goimage "image"
	"image/png"
	"math"

	"github.com/ZhijieGears/image/internal/casejson"
	"github.com/ZhijieGears/image/ops"
)

func Image(got any, want map[string]any, input string) []string {
	g, ok := got.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("no image, want %v", want["format"])}
	}
	var msgs []string
	for _, k := range []string{"format", "width", "height", "pages"} {
		if w, ok := want[k]; ok && !casejson.Same(g[k], w) {
			msgs = append(msgs, fmt.Sprintf("%s %v, want %v", k, g[k], w))
		}
	}
	gd, _ := g["data"].(string)
	data, err := base64.StdEncoding.DecodeString(gd)
	if err != nil {
		return append(msgs, "data is not base64")
	}
	if float64(len(data)) != Num(g["bytes"]) {
		msgs = append(msgs, fmt.Sprintf("bytes %v, the data has %d", g["bytes"], len(data)))
	}
	if mb, ok := Number(want["max_bytes"]); ok && float64(len(data)) > mb {
		msgs = append(msgs, fmt.Sprintf("%d bytes, over %v", len(data), mb))
	}
	if st, ok := want["smaller_than"].([]any); ok && (Num(g["width"]) >= Num(st[0]) || Num(g["height"]) >= Num(st[1])) {
		msgs = append(msgs, fmt.Sprintf("%vx%v is not smaller than %v", g["width"], g["height"], st))
	}
	if want["same_scans"] == true {
		in, _ := base64.StdEncoding.DecodeString(input)
		_, a, err1 := ops.JPEGSegments(in)
		_, b, err2 := ops.JPEGSegments(data)
		if err1 != nil || err2 != nil || !bytes.Equal(a, b) {
			msgs = append(msgs, "the JPEG scans changed")
		}
	}
	if _, ok := want["ref"].(string); !ok || len(msgs) > 0 {
		return msgs
	}
	s, p := ops.Open(context.Background(), data, ops.Env{Limits: ops.DefaultLimits()})
	if p != nil {
		return append(msgs, "the output cannot be read: "+p.Error())
	}
	img, p := s.Page(0)
	if p != nil {
		return append(msgs, "the output cannot be decoded: "+p.Error())
	}
	return append(msgs, Pixels(img, want)...)
}

func Pixels(img goimage.Image, want map[string]any) []string {
	var msgs []string
	ref, _ := want["ref"].(string)
	gotPix := visible(img)
	rb, _ := base64.StdEncoding.DecodeString(ref)
	ri, err := png.Decode(bytes.NewReader(rb))
	if err != nil {
		return []string{"ref: " + err.Error()}
	}
	refPix := visible(ri)
	if gotPix.Rect != refPix.Rect {
		return []string{fmt.Sprintf("decoded size %v, ref %v", gotPix.Rect, refPix.Rect)}
	}
	if ch, ok := want["changed"].([]any); ok {
		r := goimage.Rect(int(Num(ch[0])), int(Num(ch[1])), int(Num(ch[2])), int(Num(ch[3])))
		inside := false
		for y := range gotPix.Rect.Dy() {
			for x := range gotPix.Rect.Dx() {
				i := gotPix.PixOffset(x, y)
				same := bytes.Equal(gotPix.Pix[i:i+4], refPix.Pix[i:i+4])
				in := goimage.Pt(x, y).In(r)
				if !same && !in {
					return []string{fmt.Sprintf("pixel %d,%d outside %v changed", x, y, r)}
				}
				inside = inside || (!same && in)
			}
		}
		if !inside {
			msgs = append(msgs, "nothing changed")
		}
		return msgs
	}
	maxDiff, sum := 0, 0.0
	for i := range gotPix.Pix {
		d := int(gotPix.Pix[i]) - int(refPix.Pix[i])
		d = max(d, -d)
		maxDiff = max(maxDiff, d)
		if i%4 != 3 {
			sum += float64(d * d)
		}
	}
	if md, ok := Number(want["max_diff"]); ok && float64(maxDiff) > md {
		msgs = append(msgs, fmt.Sprintf("a channel differs by %d, more than %v", maxDiff, md))
	}
	if mp, ok := Number(want["min_psnr"]); ok {
		mse := sum / float64(len(gotPix.Pix)/4*3)
		if psnr := 10 * math.Log10(255*255/mse); mse > 0 && psnr < mp {
			msgs = append(msgs, fmt.Sprintf("PSNR %.1f dB, under %v", psnr, mp))
		}
	}
	return msgs
}

// Comparing premultiplied values keeps the rounding of nearly transparent pixels, invisible over any background
// (Porter and Duff, Compositing Digital Images (1984)), from counting.
func visible(img goimage.Image) *goimage.RGBA { return ops.RGBA(img) }

func Number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func Num(v any) float64 {
	f, _ := Number(v)
	return f
}
