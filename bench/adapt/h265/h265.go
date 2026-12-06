// Package h265 runs the HEIC codec of gen2brain/h265 v0.3.2.
package h265

import (
	"bytes"
	"image"

	"github.com/gen2brain/h265/heic"

	"github.com/ZhijieGears/image/bench/kit"
)

func decode(b []byte) (image.Image, error) {
	return heic.Decode(bytes.NewReader(b), heic.Options{AutoRotate: true})
}

func encode(m image.Image, q int, l bool) ([]byte, error) {
	var b bytes.Buffer
	err := heic.Encode(&b, m, heic.EncodeOptions{Quality: q, Lossless: l})
	return b.Bytes(), err
}

var Prepare, Run = kit.Codec("heic", kit.Stored, decode, encode)
