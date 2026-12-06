// Package xtiff runs golang.org/x/image/tiff v0.48.0, which reads the first page only and writes one page.
package xtiff

import (
	"bytes"
	"image"

	"golang.org/x/image/tiff"

	"github.com/ZhijieGears/image/bench/kit"
)

func decode(b []byte, sel []int) []image.Image {
	if sel != nil {
		return nil
	}
	m, err := tiff.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return []image.Image{m}
}

func encode(pages []*image.RGBA) []byte {
	if len(pages) != 1 {
		return nil
	}
	var b bytes.Buffer
	if tiff.Encode(&b, pages[0], &tiff.Options{Compression: tiff.Deflate, Predictor: true}) != nil {
		return nil
	}
	return b.Bytes()
}

var Prepare, Run = kit.Pages("tiff", decode, encode)
