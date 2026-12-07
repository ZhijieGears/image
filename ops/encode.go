package ops

import (
	"bytes"
	"cmp"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/gen2brain/gav1d/avif"
	"github.com/gen2brain/jpegn"
	"github.com/gen2brain/pngn"
	"github.com/gen2brain/vpx/webp"
	"golang.org/x/image/bmp"

	"github.com/ZhijieGears/image/gen"
)

type Out struct {
	Format     gen.OutputFormat
	Quality    int
	Lossless   bool
	Background color.RGBA
	Embed      Embed
}

func DefaultQuality(f gen.OutputFormat) int {
	switch f {
	case gen.OutputFormatJpeg:
		return 85
	case gen.OutputFormatWEBP:
		return 80
	case gen.OutputFormatPNG, gen.OutputFormatAvif, gen.OutputFormatHeic, gen.OutputFormatTiff, gen.OutputFormatBmp:
	}
	return 60
}

// maxSide is the largest side each output format holds: 65535 for JPEG (ISO/IEC 10918-1 B.2.2), 16383 for WebP
// (RFC 9649 section 2.5), 65535 for BMP and TIFF as this Gear writes them; PNG holds 2^31-1, AVIF and HEIC are
// written as grids of tiles past one tile.
func maxSide(f gen.OutputFormat) int {
	switch f {
	case gen.OutputFormatWEBP:
		return 16383
	case gen.OutputFormatPNG, gen.OutputFormatAvif, gen.OutputFormatHeic:
		// equivalent mutant: INVERT_NEGATIVES, ARITHMETIC_BASE: a side of 2^31-1 or more needs a row of 8 GiB, which no request reaches
		return 1<<31 - 1
	case gen.OutputFormatJpeg, gen.OutputFormatTiff, gen.OutputFormatBmp:
	}
	return 65535
}

func Encode(pages []*image.RGBA, o Out) ([]byte, *Problem, error) {
	if o.Lossless && (o.Format == gen.OutputFormatAvif || o.Format == gen.OutputFormatHeic) {
		return nil, problem(ProblemUnsupported, fmt.Sprintf("%s is written as YCbCr, which is not lossless: use quality 100 for the closest result", o.Format)), nil
	}
	for _, m := range pages {
		if m.Rect.Dx() > maxSide(o.Format) || m.Rect.Dy() > maxSide(o.Format) {
			return nil, problem(ProblemOutput, fmt.Sprintf("%s holds no side over %d", o.Format, maxSide(o.Format))), nil
		}
	}
	if o.Quality == 0 {
		o.Quality = DefaultQuality(o.Format)
	}
	m := pages[0]
	var buf bytes.Buffer
	switch o.Format {
	case gen.OutputFormatJpeg:
		if !Opaque(m) {
			Flatten(m, o.Background)
		}
		meta, p := jpegMetaSegments(o.Embed)
		if p != nil {
			return nil, p, nil
		}
		if err := jpegn.Encode(&buf, m, &jpegn.EncodeOptions{Quality: o.Quality, Subsampling: jpegn.Subsample420}); err != nil {
			return nil, nil, err
		}
		b := buf.Bytes()
		if len(meta) == 0 {
			return b, nil, nil
		}
		// Exif 3.0 section 4.5.4 puts APP1 right after SOI, in place of the JFIF APP0 segment jpegn v0.7.2 writes there.
		rest := b[2:]
		// equivalent mutant: CONDITIONALS_BOUNDARY, INVERT_LOGICAL: jpegn v0.7.2 always writes a JFIF APP0 segment there, so every clause holds
		if len(rest) >= 4 && rest[0] == 0xFF && rest[1] == 0xE0 {
			rest = rest[2+(int(rest[2])<<8|int(rest[3])):]
		}
		out := append([]byte{0xFF, mSOI}, meta...)
		return append(out, rest...), nil, nil
	case gen.OutputFormatPNG:
		if err := pngn.Encode(&buf, Unpremultiply(m), &pngn.EncodeOptions{}); err != nil {
			return nil, nil, err
		}
		b := buf.Bytes()
		ihdr := len(pngSignature) + 25
		out := append(append(bytes.Clone(b[:ihdr]), pngMetaChunks(o.Embed)...), b[ihdr:]...)
		return out, nil, nil
	case gen.OutputFormatWEBP:
		// equivalent mutant: INVERT_NEGATIVES, ARITHMETIC_BASE: Method only trades encoding time for size; the pixels stay within every case's tolerance
		if err := webp.Encode(&buf, Unpremultiply(m), webp.EncodeOptions{Quality: o.Quality, Lossless: o.Lossless, Method: -1}); err != nil {
			return nil, nil, err
		}
		chunks, err := WebPChunks(buf.Bytes())
		if err != nil {
			return nil, nil, err
		}
		out, ok := rewriteWebP(chunks, false, o.Embed)
		if !ok {
			return nil, nil, fmt.Errorf("webp encoder wrote no canvas size")
		}
		return out, nil, nil
	case gen.OutputFormatAvif:
		// equivalent mutant: INVERT_NEGATIVES, ARITHMETIC_BASE: Speed only trades encoding time for size; the pixels stay within every case's tolerance
		if err := avif.Encode(&buf, Unpremultiply(m), avif.EncodeOptions{Quality: o.Quality, Lossless: o.Lossless, Speed: -1}); err != nil {
			return nil, nil, err
		}
		return buf.Bytes(), nil, nil
	case gen.OutputFormatHeic:
		if heicCodec == nil {
			return nil, heicMissing(), nil
		}
		b, err := heicCodec.encode(Unpremultiply(m), o.Quality, o.Embed)
		return b, nil, err
	case gen.OutputFormatTiff:
		b, p := encodeTIFF(pages, o.Embed)
		return b, p, nil
	case gen.OutputFormatBmp:
		if !Opaque(m) {
			Flatten(m, o.Background)
		}
		if err := bmp.Encode(&buf, m); err != nil {
			return nil, nil, err
		}
		return buf.Bytes(), nil, nil
	}
	return nil, nil, fmt.Errorf("output format %q", o.Format)
}

// Unpremultiply gives what the encoders store. Go 1.27.4's image/png and image/jpeg read *image.RGBA as it is; PNG, WebP, AVIF and HEIC store non-premultiplied
// colour (ISO/IEC 15948 section 12.4).
func Unpremultiply(m *image.RGBA) image.Image {
	if Opaque(m) {
		return m
	}
	n := image.NewNRGBA(m.Rect)
	for y := range m.Rect.Dy() {
		sp := m.Pix[y*m.Stride:]
		dp := n.Pix[y*n.Stride:]
		for x := 0; x < 4*m.Rect.Dx(); x += 4 {
			a := uint32(sp[x+3])
			switch a {
			case 0:
			case 0xFF:
				copy(dp[x:x+4], sp[x:x+4])
			default:
				dp[x] = uint8((uint32(sp[x])*255 + a/2) / a)     //nolint:gosec // premultiplied: a colour is at most its alpha, so the result is at most 255
				dp[x+1] = uint8((uint32(sp[x+1])*255 + a/2) / a) //nolint:gosec // premultiplied: a colour is at most its alpha, so the result is at most 255
				dp[x+2] = uint8((uint32(sp[x+2])*255 + a/2) / a) //nolint:gosec // premultiplied: a colour is at most its alpha, so the result is at most 255
				dp[x+3] = sp[x+3]
			}
		}
	}
	return n
}

// encodeTIFF writes pages as a baseline TIFF 6.0 file: one strip per page, Deflate (Adobe, compression 8) with the
// horizontal differencing predictor (section 14), RGB or RGB with unassociated alpha (ExtraSamples 2), little
// endian; the ICC profile (tag 34675) and the XMP packet (tag 700) go on every page. Offsets are 32-bit (section 2),
// so a file past 4 GiB is an output problem.
func encodeTIFF(pages []*image.RGBA, e Embed) ([]byte, *Problem) {
	le := binary.LittleEndian
	u32 := func(n int) uint32 { return uint32(n) } //nolint:gosec // sides are within maxSide and the file is checked below to stay within 4 GiB
	out := []byte("II*\x00\x00\x00\x00\x00")
	prevNext := 4
	for _, m := range pages {
		w, h := m.Rect.Dx(), m.Rect.Dy()
		alpha := !Opaque(m)
		spp := 3
		if alpha {
			spp = 4
		}
		// equivalent mutant: ARITHMETIC_BASE: only the capacity, which append grows as needed
		raw := make([]byte, 0, h*(w*spp))
		n := Unpremultiply(m)
		for y := range h {
			var row []byte
			switch v := n.(type) {
			case *image.RGBA:
				row = v.Pix[y*v.Stride:]
			case *image.NRGBA:
				row = v.Pix[y*v.Stride:]
			}
			start := len(raw)
			for x := range w {
				raw = append(raw, row[4*x:4*x+spp]...)
			}
			r := raw[start:]
			for i := len(r) - 1; i >= spp; i-- {
				r[i] -= r[i-spp]
			}
		}
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		_, _ = zw.Write(raw)
		_ = zw.Close()
		strip := z.Bytes()
		stripAt := len(out)
		out = append(out, strip...)
		type field struct {
			tag, typ uint16
			count    uint32
			value    []byte
		}
		short := func(v ...uint16) []byte {
			var b []byte
			for _, x := range v {
				b = le.AppendUint16(b, x)
			}
			return b
		}
		long := func(v uint32) []byte { return le.AppendUint32(nil, v) }
		bps := short(8, 8, 8)
		if alpha {
			bps = short(8, 8, 8, 8)
		}
		fields := []field{
			{0x0100, tLong, 1, long(u32(w))},
			{0x0101, tLong, 1, long(u32(h))},
			{0x0102, tShort, u32(spp), bps},
			{0x0103, tShort, 1, short(8)},
			{0x0106, tShort, 1, short(2)},
			{0x0111, tLong, 1, long(u32(stripAt))},
			{0x0115, tShort, 1, short(uint16(spp))},
			{0x0116, tLong, 1, long(u32(h))},
			{0x0117, tLong, 1, long(u32(len(strip)))},
			{0x011C, tShort, 1, short(1)},
			{0x013D, tShort, 1, short(2)},
		}
		if len(pages) > 1 {
			fields = append(fields, field{0x00FE, tLong, 1, long(2)})
		}
		if alpha {
			fields = append(fields, field{0x0152, tShort, 1, short(2)})
		}
		if e.XMP != nil {
			fields = append(fields, field{0x02BC, tByte, u32(len(e.XMP)), e.XMP})
		}
		if e.ICC != nil {
			fields = append(fields, field{0x8773, tUndefined, u32(len(e.ICC)), e.ICC})
		}
		slices.SortFunc(fields, func(a, b field) int { return cmp.Compare(a.tag, b.tag) })
		if len(out)&1 == 1 {
			out = append(out, 0)
		}
		ifdAt := len(out)
		le.PutUint32(out[prevNext:], u32(ifdAt))
		data := ifdAt + 2 + 12*len(fields) + 4
		out = le.AppendUint16(out, uint16(len(fields))) //nolint:gosec // at most 14 fields
		var extra []byte
		for _, f := range fields {
			out = le.AppendUint16(out, f.tag)
			out = le.AppendUint16(out, f.typ)
			out = le.AppendUint32(out, f.count)
			if len(f.value) <= 4 {
				v := make([]byte, 4)
				copy(v, f.value)
				out = append(out, v...)
				continue
			}
			out = le.AppendUint32(out, u32(data+len(extra)))
			extra = append(extra, f.value...)
			if len(extra)&1 == 1 {
				extra = append(extra, 0)
			}
		}
		prevNext = len(out)
		out = le.AppendUint32(out, 0)
		out = append(out, extra...)
	}
	// equivalent mutant: CONDITIONALS_BOUNDARY: a file of exactly 4 GiB is past what a request can make
	if len(out) > math.MaxUint32 {
		return nil, problem(ProblemOutput, "the tiff file is over the 4 GiB its 32-bit offsets address")
	}
	return out, nil
}
