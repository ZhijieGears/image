// Package jpegli runs gen2brain/jpegli v0.4.2 with adaptive quantisation and optimised Huffman tables.
package jpegli

import (
	"bytes"
	"image"

	"github.com/gen2brain/jpegli"

	"github.com/ZhijieGears/image/bench/kit"
)

func encode(m image.Image, q int, _ bool) ([]byte, error) {
	var b bytes.Buffer
	err := jpegli.Encode(&b, m, &jpegli.EncodingOptions{Quality: q, OptimizeCoding: true, AdaptiveQuantization: true})
	return b.Bytes(), err
}

var PrepareEncode, Encode = kit.Codec("jpeg", kit.Opaque, nil, encode)
