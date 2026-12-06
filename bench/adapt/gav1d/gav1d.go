// Package gav1d runs the AVIF codec of gen2brain/gav1d v0.4.1.
package gav1d

import (
	"bytes"
	"image"

	"github.com/gen2brain/gav1d/avif"

	"github.com/ZhijieGears/image/bench/kit"
)

func decode(b []byte) (image.Image, error) {
	return avif.Decode(bytes.NewReader(b), avif.Options{AutoRotate: true})
}

func encode(m image.Image, q int, l bool) ([]byte, error) {
	var b bytes.Buffer
	err := avif.Encode(&b, m, avif.EncodeOptions{Quality: q, Lossless: l, Speed: -1})
	return b.Bytes(), err
}

var Prepare, Run = kit.Codec("avif", kit.Stored, decode, encode)
