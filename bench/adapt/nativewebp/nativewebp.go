// Package nativewebp runs HugoSmits86/nativewebp v1.3.0, which writes lossless WebP only.
package nativewebp

import (
	"bytes"
	"errors"
	"image"

	"github.com/HugoSmits86/nativewebp"

	"github.com/ZhijieGears/image/bench/kit"
)

var errLossy = errors.New("nativewebp v1.3.0 writes lossless WebP only")

func encode(m image.Image, _ int, l bool) ([]byte, error) {
	if !l {
		return nil, errLossy
	}
	var b bytes.Buffer
	err := nativewebp.Encode(&b, m, nil)
	return b.Bytes(), err
}

var PrepareEncode, Encode = kit.Codec("webp", kit.Stored, nil, encode)
