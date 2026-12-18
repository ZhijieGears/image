package ops

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"

	"github.com/gen2brain/gav1d/avif"
	"github.com/gen2brain/jpegn"
	"github.com/gen2brain/pngn"
	vpxwebp "github.com/gen2brain/vpx/webp"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/resvg"
)

type Source struct {
	ctx       context.Context
	Format    gen.InputFormat
	Data      []byte
	Width     int
	Height    int
	Pages     int
	Meta      Meta
	tiffPages []uint32
	preview   []byte
	limits    Env
	svg       *resvg.Renderer
	svgW      float64
	svgH      float64
}

// Open reads one input of a request. The WebAssembly calls of the source (SVG) return when ctx ends (gearkit/go v0.9.0
// wasmpool, README section WebAssembly) and then give a Problem, so a caller checks ctx.Err() before taking a Problem
// as the input's: once the request's time budget is spent, the whole request fails with it (gear.timeout).
func Open(ctx context.Context, b []byte, l Env) (*Source, *Problem) {
	if len(b) > l.FileBytes {
		return nil, problem(ProblemBytes, fmt.Sprintf("%d bytes is over the limit %d", len(b), l.FileBytes))
	}
	f, ok := Sniff(b)
	if !ok {
		return nil, problem(ProblemFormat, "not an image format this Gear reads")
	}
	s := &Source{ctx: ctx, Format: f, Data: b, Pages: 1, limits: l}
	if p := s.open(); p != nil {
		return nil, p
	}
	if s.Pages > l.Pages {
		return nil, problem(ProblemPages, fmt.Sprintf("%d pages is over the limit %d", s.Pages, l.Pages))
	}
	if p := l.Size(s.Width, s.Height); p != nil {
		return nil, p
	}
	return s, nil
}

func corrupt(err error) *Problem { return problem(ProblemCorrupt, err.Error()) }

func (s *Source) open() *Problem {
	r := bytes.NewReader(s.Data)
	var cfg image.Config
	var err error
	switch s.Format {
	case InJPEG:
		cfg, err = jpeg.DecodeConfig(r)
	case InPNG:
		cfg, err = png.DecodeConfig(r)
	case InWebP:
		cfg, err = webp.DecodeConfig(r)
	case InBMP:
		cfg, err = bmp.DecodeConfig(r)
		if errors.Is(err, bmp.ErrUnsupported) {
			return problem(ProblemUnsupported, err.Error())
		}
	case InAVIF:
		cfg, err = avif.DecodeConfig(r)
	case InHEIC:
		if heicCodec == nil {
			return heicMissing()
		}
		cfg, err = heicCodec.decodeConfig(r)
	case InTIFF:
		return s.openTIFF()
	case InRaw:
		return s.openRaw()
	case InSVG:
		return s.openSVG()
	}
	if err != nil {
		return corrupt(err)
	}
	s.Width, s.Height = cfg.Width, cfg.Height
	s.Meta = readMeta(s.Format, s.Data)
	return nil
}

func heifMeta(f gen.InputFormat, b []byte) Meta {
	var m Meta
	if f == InHEIC {
		m.Exif, _ = heicCodec.rawExif(bytes.NewReader(b))
		m.XMP, _ = heicCodec.rawXMP(bytes.NewReader(b))
	} else {
		m.Exif, _ = avif.RawExif(bytes.NewReader(b))
		m.XMP, _ = avif.RawXMP(bytes.NewReader(b))
	}
	m.ICC = heifColr(b)
	return m
}

// Offsets in a TIFF file count from its start (TIFF 6.0 section 2), so pointing the header at another IFD makes that
// page the first one a decoder reads.
type pageReader struct {
	head [8]byte
	data []byte
	off  int64
}

func newPageReader(b []byte, order binary.ByteOrder, ifd uint32) *pageReader {
	p := &pageReader{data: b}
	copy(p.head[:], b[:8])
	order.PutUint32(p.head[4:], ifd)
	return p
}

func (p *pageReader) ReadAt(out []byte, off int64) (int, error) {
	n := copy(out, p.data[min(off, int64(len(p.data))):])
	copy(out[:n], p.head[min(off, 8):])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}

func (p *pageReader) Read(out []byte) (int, error) {
	n, err := p.ReadAt(out, p.off)
	p.off += int64(n)
	return n, err
}

func (s *Source) openTIFF() *Problem {
	t, err := ParseTIFF(s.Data)
	if err != nil {
		return corrupt(err)
	}
	off := t.First
	// equivalent mutant: INVERT_LOGICAL: IFD(0) fails and ends the loop, and past the limit the count only grows, so Open answers the same; the bound saves work
	for off != 0 && len(s.tiffPages) <= s.limits.Pages {
		d, err := t.IFD(off)
		if err != nil {
			if len(s.tiffPages) == 0 {
				return corrupt(err)
			}
			break
		}
		// Reduced-resolution images (NewSubfileType bit 0, TIFF 6.0 section 8) are previews, not pages.
		if v, _ := t.Uint(d, 0x00FE); v&1 == 0 {
			s.tiffPages = append(s.tiffPages, off)
		}
		off = d.Next
	}
	s.Pages = len(s.tiffPages)
	if s.Pages == 0 {
		return problem(ProblemCorrupt, "no page")
	}
	if s.Pages > s.limits.Pages {
		return nil
	}
	for i, off := range s.tiffPages {
		cfg, err := tiff.DecodeConfig(newPageReader(s.Data, t.Order, off))
		if err != nil {
			return pageProblem(err)
		}
		if p := s.limits.Size(cfg.Width, cfg.Height); p != nil {
			return p
		}
		if i == 0 {
			s.Width, s.Height = cfg.Width, cfg.Height
		}
	}
	s.Meta = tiffMeta(s.Data)
	return nil
}

func pageProblem(err error) *Problem {
	var u tiff.UnsupportedError
	if errors.As(err, &u) {
		return problem(ProblemUnsupported, err.Error())
	}
	return corrupt(err)
}

// Panasonic RW2 keeps its preview in the JpgFromRaw tag 0x002E (https://exiftool.org/TagNames/PanasonicRaw.html).
func (s *Source) openRaw() *Problem {
	t, err := ParseTIFF(s.Data)
	if err != nil {
		return corrupt(err)
	}
	best, bestPixels := []byte(nil), 0
	consider := func(j []byte) {
		if !bytes.HasPrefix(j, []byte{0xFF, 0xD8}) {
			return
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(j))
		if err != nil {
			return
		}
		if px := cfg.Width * cfg.Height; px > bestPixels {
			best, bestPixels = j, px
		}
	}
	slice := func(off, n uint64) []byte {
		// equivalent mutant: CONDITIONALS_BOUNDARY: at off == len(s.Data), n > 0 fails the clause before and n == 0 the first
		if n == 0 || off+n > uint64(len(s.Data)) || off > uint64(len(s.Data)) {
			return nil
		}
		return s.Data[off : off+n]
	}
	for _, d := range t.allIFDs(64) {
		if off, ok := t.Uint(d, tagThumbOff); ok {
			if n, ok := t.Uint(d, tagThumbLen); ok {
				consider(slice(off, n))
			}
		}
		if c, _ := t.Uint(d, 0x0103); c == 6 || c == 7 {
			p, _ := t.Uint(d, 0x0106)
			so, ok1 := d.Find(0x0111)
			sc, ok2 := d.Find(0x0117)
			if p != 32803 && p != 34892 && ok1 && ok2 {
				if o, n := t.Uints(so), t.Uints(sc); len(o) == 1 && len(n) == 1 {
					consider(slice(o[0], n[0]))
				}
			}
		}
		if e, ok := d.Find(0x002E); ok {
			consider(e.Value)
		}
	}
	if best == nil {
		return problem(ProblemUnsupported, "the raw file has no embedded JPEG preview")
	}
	cfg, _ := jpeg.DecodeConfig(bytes.NewReader(best))
	s.preview, s.Width, s.Height = best, cfg.Width, cfg.Height
	s.Meta = tiffMeta(s.Data)
	s.Meta.ICC = jpegMetaOf(best).ICC
	return nil
}

func jpegMetaOf(b []byte) Meta {
	segs, _, err := JPEGSegments(b)
	if err != nil {
		return Meta{}
	}
	return jpegMeta(segs)
}

func (s *Source) Exif() *Exif {
	if s.Meta.Exif == nil {
		return nil
	}
	x, err := ParseExif(s.Meta.Exif)
	if err != nil {
		return nil
	}
	return x
}

// Orientation is the EXIF orientation to apply to the decoded pixels. HEIF and AVIF decoders apply the irot and imir
// transforms themselves, and ISO/IEC 23008-12 section 6.5.10 says the Exif orientation must then be ignored.
func (s *Source) Orientation() int {
	switch s.Format {
	case InHEIC, InAVIF, InSVG:
		return 1
	}
	return s.Exif().Orientation()
}

func (s *Source) Page(i int) (image.Image, *Problem) {
	if i < 0 || i >= s.Pages {
		// equivalent mutant: ARITHMETIC_BASE: the detail stays inside the Gear; an item's result carries only the problem code
		return nil, problem(ProblemPage, fmt.Sprintf("page %d of %d", i+1, s.Pages))
	}
	r := bytes.NewReader(s.Data)
	var img image.Image
	var err error
	if s.Format == InSVG {
		return s.rasterSVG()
	}
	switch s.Format {
	case InJPEG:
		img, err = decodeJPEG(s.Data)
	case InPNG:
		img, err = pngn.Decode(r, &pngn.Options{PixelLimit: -1})
	case InWebP:
		// A lossless (VP8L) image decodes to NRGBA as stored; a lossy one is YUV 4:2:0, which vpx v0.4.1 upsamples
		// itself when asked for RGBA.
		img, err = vpxwebp.Decode(r, vpxwebp.Options{
			ToRGBA:         !bytes.Contains(s.Data[:min(len(s.Data), 64)], []byte("VP8L")),
			FrameSizeLimit: s.limits.Pixels,
		})
	case InBMP:
		img, err = bmp.Decode(r)
	case InAVIF:
		img, err = avif.Decode(r, avif.Options{AutoRotate: true, FrameSizeLimit: s.limits.Pixels})
	case InHEIC:
		img, err = heicCodec.decode(r, s.limits.Pixels)
	case InTIFF:
		t, _ := ParseTIFF(s.Data)
		img, err = tiff.Decode(newPageReader(s.Data, t.Order, s.tiffPages[i]))
		if err != nil {
			return nil, pageProblem(err)
		}
	case InRaw:
		img, err = decodeJPEG(s.preview)
	}
	if err != nil {
		if errors.Is(err, avif.ErrUnsupported) || (heicCodec != nil && errors.Is(err, heicCodec.unsupported)) {
			return nil, problem(ProblemUnsupported, err.Error())
		}
		return nil, corrupt(err)
	}
	return img, nil
}

func decodeJPEG(b []byte) (image.Image, error) {
	cfg, err := jpegn.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if cfg.ColorModel == color.CMYKModel {
		return jpegn.Decode(bytes.NewReader(b))
	}
	return jpegn.Decode(bytes.NewReader(b), &jpegn.Options{ToRGBA: true, UpsampleMethod: jpegn.CatmullRom})
}
