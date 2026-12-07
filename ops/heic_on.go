//go:build heic

package ops

import (
	"bytes"
	"image"
	"io"

	"github.com/gen2brain/h265/heic"
)

var heicCodec = &heifCodec{
	decodeConfig: heic.DecodeConfig,
	decode: func(r io.Reader, pixels int) (image.Image, error) {
		return heic.Decode(r, heic.Options{AutoRotate: true, FrameSizeLimit: pixels})
	},
	encode: func(m image.Image, quality int, e Embed) ([]byte, error) {
		var buf bytes.Buffer
		if err := heic.Encode(&buf, m, heic.EncodeOptions{Quality: quality, ICC: e.ICC, Exif: e.Exif, XMP: e.XMP}); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	},
	rawExif:     heic.RawExif,
	rawXMP:      heic.RawXMP,
	unsupported: heic.ErrUnsupported,
}
