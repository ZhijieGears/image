//go:build heic

package ops

import (
	"image"
	"io"

	"github.com/gen2brain/h265/heic"
)

var heicCodec = &heifCodec{
	decodeConfig: heic.DecodeConfig,
	decode: func(r io.Reader, pixels int) (image.Image, error) {
		return heic.Decode(r, heic.Options{AutoRotate: true, FrameSizeLimit: pixels})
	},
	encode: func(w io.Writer, m image.Image, quality int, e Embed) error {
		return heic.Encode(w, m, heic.EncodeOptions{Quality: quality, ICC: e.ICC, Exif: e.Exif, XMP: e.XMP})
	},
	rawExif:     heic.RawExif,
	rawXMP:      heic.RawXMP,
	unsupported: heic.ErrUnsupported,
}
