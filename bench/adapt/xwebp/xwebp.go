// Package xwebp runs golang.org/x/image/webp v0.48.0 (decoding only).
package xwebp

import (
	"bytes"
	"image"

	"golang.org/x/image/webp"

	"github.com/ZhijieGears/image/bench/kit"
)

func decode(b []byte) (image.Image, error) { return webp.Decode(bytes.NewReader(b)) }

var PrepareDecode, Decode = kit.Codec("webp", kit.Stored, decode, nil)
