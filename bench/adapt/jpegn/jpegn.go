// Package jpegn runs gen2brain/jpegn v0.7.2, decoding as the Gear does (Catmull-Rom chroma upsampling to RGBA) and
// writing baseline 4:2:0.
package jpegn

import (
	"bytes"
	"image"

	"github.com/gen2brain/jpegn"

	"github.com/ZhijieGears/image/bench/kit"
)

func decode(b []byte) (image.Image, error) {
	return jpegn.Decode(bytes.NewReader(b), &jpegn.Options{ToRGBA: true, UpsampleMethod: jpegn.CatmullRom})
}

func encode(m image.Image, q int, _ bool) ([]byte, error) {
	var b bytes.Buffer
	err := jpegn.Encode(&b, m, &jpegn.EncodeOptions{Quality: q, Subsampling: jpegn.Subsample420})
	return b.Bytes(), err
}

var (
	PrepareDecode, Decode = kit.Codec("jpeg", kit.Opaque, decode, nil)
	PrepareEncode, Encode = kit.Codec("jpeg", kit.Opaque, nil, encode)
)
