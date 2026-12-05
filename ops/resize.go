package ops

import (
	"image"
	"math"
)

// Filter is a resampling kernel: its support radius and weight function.
type Filter struct {
	Support float64
	Weight  func(x float64) float64
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	x *= math.Pi
	return math.Sin(x) / x
}

// The kernels of Pillow 12.1 (src/libImaging/Resample.c): lanczos3 sinc(x)·sinc(x/3) on [-3, 3], catmull-rom the
// cubic convolution with a = -0.5 on [-2, 2], linear the triangle on [-1, 1].
func Lanczos3() Filter {
	return Filter{3, func(x float64) float64 {
		if x > -3 && x < 3 {
			return sinc(x) * sinc(x/3)
		}
		return 0
	}}
}

func CatmullRom() Filter {
	return Filter{2, func(x float64) float64 {
		const a = -0.5
		x = math.Abs(x)
		switch {
		case x < 1:
			return ((a+2)*x-(a+3))*x*x + 1
		case x < 2:
			return (((x-5)*x+8)*x - 4) * a
		}
		return 0
	}}
}

func Linear() Filter {
	return Filter{1, func(x float64) float64 {
		x = math.Abs(x)
		if x < 1 {
			return 1 - x
		}
		return 0
	}}
}

// precision is the fixed-point scale of the weights: Pillow's PRECISION_BITS, 32 - 8 - 2.
const precision = 22

// coeffs computes, for each of out output positions over in input positions, the first input index and the
// fixed-point weights, the way Pillow's precompute_coeffs does: the kernel is widened by the scale when shrinking,
// each output pixel is centred at (x + 0.5) · scale, and the weights are normalised to sum to 1.
func coeffs(in, out int, f Filter) (bounds []int, kk []int32, ksize int) {
	scale := float64(in) / float64(out)
	fscale := max(scale, 1)
	support := f.Support * fscale
	ksize = int(math.Ceil(support))*2 + 1
	bounds = make([]int, 2*out)
	kk = make([]int32, out*ksize)
	w := make([]float64, ksize)
	for xx := range out {
		center := (float64(xx) + 0.5) * scale
		xmin := max(int(center-support+0.5), 0)
		xmax := min(int(center+support+0.5), in) - xmin
		sum := 0.0
		for x := range xmax {
			w[x] = f.Weight((float64(x+xmin) - center + 0.5) / fscale)
			sum += w[x]
		}
		for x := range xmax {
			v := w[x]
			if sum != 0 {
				v /= sum
			}
			if v < 0 {
				kk[xx*ksize+x] = int32(-0.5 + v*(1<<precision))
			} else {
				kk[xx*ksize+x] = int32(0.5 + v*(1<<precision))
			}
		}
		bounds[2*xx], bounds[2*xx+1] = xmin, xmax
	}
	return bounds, kk, ksize
}

func clip8(v int32) uint8 {
	v >>= precision
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// Resize resamples premultiplied RGBA to w×h: a horizontal pass over the rows the vertical pass needs, then the
// vertical pass, as Pillow's ImagingResample does, so the results match it pixel for pixel.
func Resize(m *image.RGBA, w, h int, f *Filter) *image.RGBA {
	out := resize(m, w, h, f)
	clampToAlpha(out)
	return out
}

// clampToAlpha keeps each colour sample of premultiplied RGBA at most its alpha: a kernel with negative lobes can
// overshoot in colour where alpha does not, which Pillow 12.1 clips when it converts RGBa back to RGBA.
func clampToAlpha(m *image.RGBA) {
	for i := 0; i < len(m.Pix); i += 4 {
		a := m.Pix[i+3]
		if a == 0xFF {
			continue
		}
		m.Pix[i] = min(m.Pix[i], a)
		m.Pix[i+1] = min(m.Pix[i+1], a)
		m.Pix[i+2] = min(m.Pix[i+2], a)
	}
}

func resize(m *image.RGBA, w, h int, f *Filter) *image.RGBA {
	sw, sh := m.Rect.Dx(), m.Rect.Dy()
	if f == nil {
		return resizeNearest(m, w, h)
	}
	if w == sw && h == sh {
		return m
	}
	src := m
	if w != sw {
		bh, kh, kszh := coeffs(sw, w, *f)
		y0, y1 := 0, sh
		if h != sh {
			bv, _, _ := coeffs(sh, h, *f)
			y0, y1 = bv[0], bv[2*h-2]+bv[2*h-1]
		}
		tmp := image.NewRGBA(image.Rect(0, 0, w, y1-y0))
		for y := range y1 - y0 {
			sp := m.Pix[(y+y0)*m.Stride:]
			dp := tmp.Pix[y*tmp.Stride:]
			for xx := range w {
				xmin, n := bh[2*xx], bh[2*xx+1]
				k := kh[xx*kszh:]
				r, g, b, a := int32(1<<(precision-1)), int32(1<<(precision-1)), int32(1<<(precision-1)), int32(1<<(precision-1))
				p := sp[4*xmin:]
				for x := range n {
					kv := k[x]
					r += int32(p[4*x]) * kv
					g += int32(p[4*x+1]) * kv
					b += int32(p[4*x+2]) * kv
					a += int32(p[4*x+3]) * kv
				}
				dp[4*xx], dp[4*xx+1], dp[4*xx+2], dp[4*xx+3] = clip8(r), clip8(g), clip8(b), clip8(a)
			}
		}
		src = tmp
		if h != sh {
			// The vertical bounds are relative to the full height; shift them to the rows kept.
			return resizeV(src, h, sh, y0, f)
		}
		return src
	}
	return resizeV(src, h, sh, 0, f)
}

func resizeV(src *image.RGBA, h, sh, y0 int, f *Filter) *image.RGBA {
	w := src.Rect.Dx()
	bv, kv, kszv := coeffs(sh, h, *f)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for yy := range h {
		ymin, n := bv[2*yy]-y0, bv[2*yy+1]
		k := kv[yy*kszv:]
		dp := dst.Pix[yy*dst.Stride:]
		for x := range w {
			r, g, b, a := int32(1<<(precision-1)), int32(1<<(precision-1)), int32(1<<(precision-1)), int32(1<<(precision-1))
			o := ymin*src.Stride + 4*x
			for y := range n {
				p := src.Pix[o+y*src.Stride:]
				kk := k[y]
				r += int32(p[0]) * kk
				g += int32(p[1]) * kk
				b += int32(p[2]) * kk
				a += int32(p[3]) * kk
			}
			dp[4*x], dp[4*x+1], dp[4*x+2], dp[4*x+3] = clip8(r), clip8(g), clip8(b), clip8(a)
		}
	}
	return dst
}

// resizeNearest takes for each output pixel the input pixel under its centre.
func resizeNearest(m *image.RGBA, w, h int) *image.RGBA {
	sw, sh := m.Rect.Dx(), m.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sy := min(int((float64(y)+0.5)*float64(sh)/float64(h)), sh-1)
		sp := m.Pix[sy*m.Stride:]
		dp := dst.Pix[y*dst.Stride:]
		for x := range w {
			sx := min(int((float64(x)+0.5)*float64(sw)/float64(w)), sw-1)
			copy(dp[4*x:4*x+4], sp[4*sx:4*sx+4])
		}
	}
	return dst
}

// Fit computes the size an image of sw×sh is resized to for a box of bw×bh (0 for a side that follows the aspect
// ratio). Without enlarge no side grows: contain and cover keep the scale at most 1, fill takes each side at most
// the image's. For cover the caller then cuts the box out of the result (smaller where the image is smaller).
func Fit(sw, sh, bw, bh int, fit string, enlarge bool) (w, h, boxW, boxH int) {
	if bw == 0 {
		bw = max(1, int(math.Round(float64(sw)*float64(bh)/float64(sh))))
	}
	if bh == 0 {
		bh = max(1, int(math.Round(float64(sh)*float64(bw)/float64(sw))))
	}
	sx, sy := float64(bw)/float64(sw), float64(bh)/float64(sh)
	switch fit {
	case "fill":
		if !enlarge {
			bw, bh = min(bw, sw), min(bh, sh)
		}
		return bw, bh, bw, bh
	case "cover":
		s := max(sx, sy)
		if !enlarge {
			s = min(s, 1)
		}
		w, h = max(1, int(math.Round(float64(sw)*s))), max(1, int(math.Round(float64(sh)*s)))
		return w, h, min(bw, w), min(bh, h)
	}
	s := min(sx, sy)
	if !enlarge {
		s = min(s, 1)
	}
	w, h = max(1, int(math.Round(float64(sw)*s))), max(1, int(math.Round(float64(sh)*s)))
	return w, h, w, h
}
