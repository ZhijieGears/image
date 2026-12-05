package image

import (
	"bytes"
	"encoding/base64"
	"fmt"
	goimage "image"
	"image/png"
	"math"

	"github.com/ZhijieGears/image/ops"
)

// compareImage checks an output image of a result against a case's expectation: format, size and pages exactly;
// the visible pixels against the reference PNG (ref) within max_diff per channel or above min_psnr dB; max_bytes and
// smaller_than as bounds; same_scans that a JPEG's entropy-coded data equals the input's; changed that pixels differ
// from ref only inside a rectangle, and somewhere inside it.
func compareImage(got any, want map[string]any, input string) []string {
	g, ok := got.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("no image, want %v", want["format"])}
	}
	var msgs []string
	for _, k := range []string{"format", "width", "height", "pages"} {
		if w, ok := want[k]; ok && g[k] != w {
			msgs = append(msgs, fmt.Sprintf("%s %v, want %v", k, g[k], w))
		}
	}
	gd, _ := g["data"].(string)
	data, err := base64.StdEncoding.DecodeString(gd)
	if err != nil {
		return append(msgs, "data is not base64")
	}
	if float64(len(data)) != num(g["bytes"]) {
		msgs = append(msgs, fmt.Sprintf("bytes %v, the data has %d", g["bytes"], len(data)))
	}
	if mb, ok := want["max_bytes"].(float64); ok && float64(len(data)) > mb {
		msgs = append(msgs, fmt.Sprintf("%d bytes, over %v", len(data), mb))
	}
	if st, ok := want["smaller_than"].([]any); ok && (num(g["width"]) >= num(st[0]) || num(g["height"]) >= num(st[1])) {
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
	ref, ok := want["ref"].(string)
	if !ok || len(msgs) > 0 {
		return msgs
	}
	s, p := ops.Open(data, ops.DefaultLimits())
	if p != nil {
		return append(msgs, "the output cannot be read: "+p.Error())
	}
	img, p := s.Page(0)
	if p != nil {
		return append(msgs, "the output cannot be decoded: "+p.Error())
	}
	gotPix := visible(img)
	rb, _ := base64.StdEncoding.DecodeString(ref)
	ri, err := png.Decode(bytes.NewReader(rb))
	if err != nil {
		return append(msgs, "ref: "+err.Error())
	}
	refPix := visible(ri)
	if gotPix.Rect != refPix.Rect {
		return append(msgs, fmt.Sprintf("decoded size %v, ref %v", gotPix.Rect, refPix.Rect))
	}
	if ch, ok := want["changed"].([]any); ok {
		r := goimage.Rect(int(num(ch[0])), int(num(ch[1])), int(num(ch[2])), int(num(ch[3])))
		inside := false
		for y := range gotPix.Rect.Dy() {
			for x := range gotPix.Rect.Dx() {
				i := gotPix.PixOffset(x, y)
				same := bytes.Equal(gotPix.Pix[i:i+4], refPix.Pix[i:i+4])
				in := goimage.Pt(x, y).In(r)
				if !same && !in {
					return append(msgs, fmt.Sprintf("pixel %d,%d outside %v changed", x, y, r))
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
	if md, ok := want["max_diff"].(float64); ok && float64(maxDiff) > md {
		msgs = append(msgs, fmt.Sprintf("a channel differs by %d, more than %v", maxDiff, md))
	}
	if mp, ok := want["min_psnr"].(float64); ok {
		mse := sum / float64(len(gotPix.Pix)/4*3)
		if psnr := 10 * math.Log10(255*255/mse); mse > 0 && psnr < mp {
			msgs = append(msgs, fmt.Sprintf("PSNR %.1f dB, under %v", psnr, mp))
		}
	}
	return msgs
}

// visible gives premultiplied 8-bit RGBA: what a pixel looks like over black. Comparing it rather than the
// non-premultiplied values keeps the rounding of nearly transparent pixels, which the eye cannot see, from counting.
func visible(img goimage.Image) *goimage.RGBA { return ops.RGBA(img) }

// num reads a JSON number; anything else is 0, which no expectation holds.
func num(v any) float64 {
	f, _ := v.(float64)
	return f
}
