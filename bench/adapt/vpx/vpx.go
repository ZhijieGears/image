// Package vpx runs gen2brain/vpx v0.4.1's WebP codec: a lossy (VP8) image decodes to RGBA through its own chroma
// upsampling, a lossless (VP8L) one to NRGBA as stored.
package vpx

import (
	"bytes"
	"image"

	"github.com/gen2brain/vpx/webp"

	"github.com/ZhijieGears/image/bench/kit"
)

func decode(b []byte) (image.Image, error) {
	lossy := !bytes.Contains(b[:min(len(b), 64)], []byte("VP8L"))
	return webp.Decode(bytes.NewReader(b), webp.Options{ToRGBA: lossy})
}

func encode(m image.Image, q int, l bool) ([]byte, error) {
	var b bytes.Buffer
	err := webp.Encode(&b, m, webp.EncodeOptions{Quality: q, Lossless: l, Method: -1})
	return b.Bytes(), err
}

var (
	PrepareDecode, Decode = kit.Codec("webp", kit.Stored, decode, nil)
	PrepareEncode, Encode = kit.Codec("webp", kit.Stored, nil, encode)
)
