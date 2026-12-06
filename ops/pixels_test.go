package ops

import (
	"image"
	"testing"
)

func labelled(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			i := m.PixOffset(x, y)
			m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = byte(x), byte(y), byte(x>>8), byte(y>>8)
		}
	}
	return m
}

func label(m *image.RGBA, x, y int) [2]int {
	i := m.PixOffset(x, y)
	return [2]int{int(m.Pix[i]) | int(m.Pix[i+2])<<8, int(m.Pix[i+1]) | int(m.Pix[i+3])<<8}
}

func TestOrientSmall(t *testing.T) {
	a, b, c, d, e, f := [2]int{0, 0}, [2]int{1, 0}, [2]int{2, 0}, [2]int{0, 1}, [2]int{1, 1}, [2]int{2, 1}
	want := map[int][][][2]int{
		1: {{a, b, c}, {d, e, f}},
		2: {{c, b, a}, {f, e, d}},
		3: {{f, e, d}, {c, b, a}},
		4: {{d, e, f}, {a, b, c}},
		5: {{a, d}, {b, e}, {c, f}},
		6: {{d, a}, {e, b}, {f, c}},
		7: {{f, c}, {e, b}, {d, a}},
		8: {{c, f}, {b, e}, {a, d}},
	}
	for o, rows := range want {
		got := Orient(labelled(3, 2), o)
		if got.Rect.Dx() != len(rows[0]) || got.Rect.Dy() != len(rows) {
			t.Fatalf("orientation %d: size %v", o, got.Rect)
		}
		for y, row := range rows {
			for x, p := range row {
				if l := label(got, x, y); l != p {
					t.Errorf("orientation %d at (%d,%d): got %v, want %v", o, x, y, l, p)
				}
			}
		}
	}
}

func TestOrientLarge(t *testing.T) {
	const w, h = 131, 67
	src := labelled(w, h)
	where := func(o, x, y int) (int, int) {
		switch o {
		case 2:
			return w - 1 - x, y
		case 3:
			return w - 1 - x, h - 1 - y
		case 4:
			return x, h - 1 - y
		case 5:
			return y, x
		case 6:
			return h - 1 - y, x
		case 7:
			return h - 1 - y, w - 1 - x
		case 8:
			return y, w - 1 - x
		}
		return x, y
	}
	for o := 2; o <= 8; o++ {
		got := Orient(src, o)
		for y := range h {
			for x := range w {
				dx, dy := where(o, x, y)
				if l := label(got, dx, dy); l != [2]int{x, y} {
					t.Fatalf("orientation %d: (%d,%d) holds %v, want (%d,%d)", o, dx, dy, l, x, y)
				}
			}
		}
	}
}
