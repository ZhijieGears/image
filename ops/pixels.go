package ops

import (
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
)

func RGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	switch s := src.(type) {
	case *image.RGBA:
		for y := range b.Dy() {
			copy(dst.Pix[y*dst.Stride:y*dst.Stride+4*b.Dx()], s.Pix[s.PixOffset(b.Min.X, b.Min.Y+y):])
		}
	case *image.NRGBA:
		for y := range b.Dy() {
			sp := s.Pix[s.PixOffset(b.Min.X, b.Min.Y+y):]
			dp := dst.Pix[y*dst.Stride:]
			for x := 0; x < 4*b.Dx(); x += 4 {
				a := uint32(sp[x+3])
				switch a {
				case 0xFF:
					dp[x], dp[x+1], dp[x+2], dp[x+3] = sp[x], sp[x+1], sp[x+2], 0xFF
				case 0:
					dp[x], dp[x+1], dp[x+2], dp[x+3] = 0, 0, 0, 0
				default:
					dp[x] = uint8((uint32(sp[x])*a + 127) / 255)     //nolint:gosec // a channel times an alpha over 255 is at most 255
					dp[x+1] = uint8((uint32(sp[x+1])*a + 127) / 255) //nolint:gosec // a channel times an alpha over 255 is at most 255
					dp[x+2] = uint8((uint32(sp[x+2])*a + 127) / 255) //nolint:gosec // a channel times an alpha over 255 is at most 255
					dp[x+3] = sp[x+3]
				}
			}
		}
	case *image.Gray:
		for y := range b.Dy() {
			sp := s.Pix[s.PixOffset(b.Min.X, b.Min.Y+y):]
			dp := dst.Pix[y*dst.Stride:]
			for x := range b.Dx() {
				v := sp[x]
				dp[4*x], dp[4*x+1], dp[4*x+2], dp[4*x+3] = v, v, v, 0xFF
			}
		}
	case *image.YCbCr:
		draw.Draw(dst, dst.Rect, src, b.Min, draw.Src)
	default:
		for y := range b.Dy() {
			dp := dst.Pix[y*dst.Stride:]
			for x := range b.Dx() {
				c, _ := color.RGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
				dp[4*x], dp[4*x+1], dp[4*x+2], dp[4*x+3] = c.R, c.G, c.B, c.A
			}
		}
	}
	return dst
}

func Opaque(m *image.RGBA) bool {
	for y := range m.Rect.Dy() {
		row := m.Pix[y*m.Stride : y*m.Stride+4*m.Rect.Dx()]
		for x := 3; x < len(row); x += 4 {
			if row[x] != 0xFF {
				return false
			}
		}
	}
	return true
}

func Flatten(m *image.RGBA, bg color.RGBA) {
	for y := range m.Rect.Dy() {
		row := m.Pix[y*m.Stride : y*m.Stride+4*m.Rect.Dx()]
		for x := 0; x < len(row); x += 4 {
			ia := 255 - uint32(row[x+3])
			if ia == 0 {
				continue
			}
			row[x] = uint8(uint32(row[x]) + (uint32(bg.R)*ia+127)/255)     //nolint:gosec // premultiplied: the colour is at most the alpha, plus the background over 255 − alpha
			row[x+1] = uint8(uint32(row[x+1]) + (uint32(bg.G)*ia+127)/255) //nolint:gosec // premultiplied: the colour is at most the alpha, plus the background over 255 − alpha
			row[x+2] = uint8(uint32(row[x+2]) + (uint32(bg.B)*ia+127)/255) //nolint:gosec // premultiplied: the colour is at most the alpha, plus the background over 255 − alpha
			row[x+3] = 0xFF
		}
	}
}

// Orient applies an EXIF orientation (Exif 3.0 table 4, tag 274: 1 as stored, 2 mirrored, 3 turned 180°, 4 flipped,
// 5 transposed, 6 turned 90° clockwise, 7 transversed, 8 turned 90° counter-clockwise) and gives the image as it is
// meant to be seen.
func Orient(m *image.RGBA, o int) *image.RGBA {
	if o <= 1 || o > 8 {
		return m
	}
	w, h := m.Rect.Dx(), m.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	sw := m.Stride / 4
	var base, bx, by int
	switch o {
	case 2:
		base, bx, by = w-1, -1, sw
	case 3:
		base, bx, by = (h-1)*sw+w-1, -1, -sw
	case 4:
		base, bx, by = (h-1)*sw, 1, -sw
	case 5:
		base, bx, by = 0, sw, 1
	case 6:
		base, bx, by = (h-1)*sw, -sw, 1
	case 7:
		base, bx, by = (h-1)*sw+w-1, -sw, -1
	case 8:
		base, bx, by = w-1, sw, -1
	}
	base += m.PixOffset(m.Rect.Min.X, m.Rect.Min.Y) / 4
	sp, dp := m.Pix, dst.Pix
	if bx == 1 {
		for dy := range dh {
			s := 4 * (base + dy*by)
			copy(dp[dy*dst.Stride:(dy+1)*dst.Stride], sp[s:s+4*dw])
		}
		return dst
	}
	const tile = 128
	for ty := 0; ty < dh; ty += tile {
		ey := min(ty+tile, dh)
		for tx := 0; tx < dw; tx += tile {
			ex := min(tx+tile, dw)
			for dy := ty; dy < ey; dy++ {
				s := base + tx*bx + dy*by
				row := dp[dy*dst.Stride+4*tx : dy*dst.Stride+4*ex]
				for d := 0; d+4 <= len(row); d += 4 {
					binary.LittleEndian.PutUint32(row[d:], binary.LittleEndian.Uint32(sp[4*s:]))
					s += bx
				}
			}
		}
	}
	return dst
}

func Crop(m *image.RGBA, r image.Rectangle) (*image.RGBA, bool) {
	if !r.In(m.Rect) || r.Empty() {
		return nil, false
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := range r.Dy() {
		copy(dst.Pix[y*dst.Stride:y*dst.Stride+4*r.Dx()], m.Pix[m.PixOffset(r.Min.X, r.Min.Y+y):])
	}
	return dst, true
}
