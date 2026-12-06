// Package stdpng runs Go 1.27.4's image/png.
package stdpng

import (
	"bytes"
	"image"
	"image/png"

	"github.com/ZhijieGears/image/bench/kit"
)

func decode(b []byte) (image.Image, error) { return png.Decode(bytes.NewReader(b)) }

func encode(m image.Image, _ int, _ bool) ([]byte, error) {
	var b bytes.Buffer
	err := png.Encode(&b, m)
	return b.Bytes(), err
}

var Prepare, Run = kit.Codec("png", kit.Stored, decode, encode)
