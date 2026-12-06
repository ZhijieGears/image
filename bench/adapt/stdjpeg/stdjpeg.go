// Package stdjpeg runs Go 1.27.4's image/jpeg.
package stdjpeg

import (
	"bytes"
	"image"
	"image/jpeg"

	"github.com/ZhijieGears/image/bench/kit"
)

func decode(b []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(b)) }

func encode(m image.Image, q int, _ bool) ([]byte, error) {
	var b bytes.Buffer
	err := jpeg.Encode(&b, m, &jpeg.Options{Quality: q})
	return b.Bytes(), err
}

var (
	PrepareDecode, Decode = kit.Codec("jpeg", kit.Opaque, decode, nil)
	PrepareEncode, Encode = kit.Codec("jpeg", kit.Opaque, nil, encode)
)
