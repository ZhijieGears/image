// Package pngn runs gen2brain/pngn v0.1.3 with its default options.
package pngn

import (
	"bytes"
	"image"

	"github.com/gen2brain/pngn"

	"github.com/ZhijieGears/image/bench/kit"
)

func decode(b []byte) (image.Image, error) { return pngn.Decode(bytes.NewReader(b)) }

func encode(m image.Image, _ int, _ bool) ([]byte, error) {
	var b bytes.Buffer
	err := pngn.Encode(&b, m)
	return b.Bytes(), err
}

var Prepare, Run = kit.Codec("png", kit.Stored, decode, encode)
