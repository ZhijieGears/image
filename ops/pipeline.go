package ops

import (
	"encoding/base64"
	"encoding/hex"
	"image"
	"image/color"
	"slices"
	"strings"

	"github.com/ZhijieGears/image/gen"
)

// Load decodes the base64 of one image and opens it.
func Load(b64 string, l Limits) (*Source, *Problem) {
	if len(b64) > base64.StdEncoding.EncodedLen(l.FileBytes) {
		return nil, problem(ProblemBytes, "the file is over limits.file_bytes")
	}
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, problem(ProblemCorrupt, "not base64")
	}
	return Open(b, l)
}

// Oriented decodes page i as RGBA with the EXIF orientation applied when orient is true.
func (s *Source) Oriented(i int, orient bool) (*image.RGBA, *Problem) {
	img, p := s.Page(i)
	if p != nil {
		return nil, p
	}
	m := RGBA(img)
	if orient {
		m = Orient(m, s.Orientation())
	}
	return m, nil
}

// DefaultOutput is the output format for an input format: the same where it can be written, jpeg for raw, png for
// svg.
func DefaultOutput(f gen.InputFormat) gen.OutputFormat {
	switch f {
	case InRaw:
		return gen.OutputFormatJpeg
	case InSVG:
		return gen.OutputFormatPNG
	}
	return gen.OutputFormat(f)
}

// ParseColor reads #RRGGBB or #RRGGBBAA (the contract's pattern has checked the form) as premultiplied RGBA.
func ParseColor(c gen.OptColor, def color.RGBA) color.RGBA {
	if !c.Set {
		return def
	}
	b, _ := hex.DecodeString(strings.TrimPrefix(string(c.Value), "#"))
	if len(b) == 3 {
		return color.RGBA{b[0], b[1], b[2], 0xFF}
	}
	a := uint32(b[3])
	return color.RGBA{uint8(uint32(b[0]) * a / 255), uint8(uint32(b[1]) * a / 255), uint8(uint32(b[2]) * a / 255), b[3]} //nolint:gosec // a channel times an alpha over 255 is at most 255
}

var white = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}

// OutOf resolves the request's output options for a source.
func OutOf(o gen.OptOutput, s *Source, bg gen.OptColor, oriented bool) Out {
	out := Out{Format: DefaultOutput(s.Format), Background: ParseColor(bg, white)}
	keep := false
	if v, ok := o.Get(); ok {
		if f, ok := v.Format.Get(); ok {
			out.Format = f
		}
		out.Quality = v.Quality.Or(0)
		out.Lossless = v.Lossless.Or(false)
		keep = v.KeepMetadata.Or(false)
	}
	out.Embed = carried(s, out.Format, keep, oriented)
	return out
}

// carried is the metadata an output keeps: the ICC profile where the format holds one, and with keep the EXIF
// (descriptive tags only, orientation 1 once applied, no thumbnail) and XMP where the format holds them.
func carried(s *Source, f gen.OutputFormat, keep, oriented bool) Embed {
	var e Embed
	holdsICC := f != gen.OutputFormatAvif && f != gen.OutputFormatBmp
	if holdsICC {
		e.ICC = s.Meta.ICC
	}
	if !keep {
		return e
	}
	if f == gen.OutputFormatJpeg || f == gen.OutputFormatPNG || f == gen.OutputFormatWEBP || f == gen.OutputFormatHeic {
		if x := s.Exif(); x != nil {
			e.Exif = descriptiveExif(x, oriented)
		}
	}
	if f != gen.OutputFormatAvif && f != gen.OutputFormatBmp {
		e.XMP = s.Meta.XMP
	}
	return e
}

// descriptiveIFD0 lists the IFD0 tags that describe the picture rather than lay out a TIFF file's image data
// (TIFF 6.0 section 8, Exif 3.0 table 4); only these are carried into another file.
var descriptiveIFD0 = [...]uint16{
	0x010E, 0x010F, 0x0110, 0x0112, 0x011A, 0x011B, 0x0128, 0x0131, 0x0132, 0x013B,
	0x013C, 0x8298,
}

func descriptiveExif(x *Exif, oriented bool) []byte {
	c := *x
	c.IFDs[ifd0] = slices.DeleteFunc(slices.Clone(x.IFDs[ifd0]), func(e Entry) bool {
		return !slices.Contains(descriptiveIFD0[:], e.Tag)
	})
	if oriented {
		c.Set(ifd0, tagOrient, tShort, 1, c.Order.AppendUint16(nil, 1))
	}
	c.IFDs[ifd1], c.Thumb = nil, nil
	return c.Encode()
}

// OutImage describes an encoded file for a result.
func OutImage(b []byte, f gen.OutputFormat, pages []*image.RGBA) gen.OutImage {
	o := gen.OutImage{
		Data: base64.StdEncoding.EncodeToString(b), Format: f, Width: pages[0].Rect.Dx(),
		Height: pages[0].Rect.Dy(), Bytes: len(b),
	}
	if len(pages) > 1 {
		o.Pages = gen.NewOptInt(len(pages))
	}
	return o
}

// Problems gives the problem list of a result.
func ProblemList(p *Problem) []gen.ValueProblem {
	if p == nil {
		return []gen.ValueProblem{}
	}
	return []gen.ValueProblem{p.Value}
}

func encodeB64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
