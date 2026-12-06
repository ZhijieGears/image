// Package libavif runs gen2brain/avif v0.6.0, libavif with dav1d and libaom built for WebAssembly: the candidate
// libavif@wasm of the part AVIF 编解码.
package libavif

import (
	"bytes"
	"errors"
	"image"
	"io"
	"sync"

	libavif "github.com/gen2brain/avif"
	"github.com/gen2brain/gav1d/avif"

	"github.com/ZhijieGears/image/bench/kit"
)

// gen2brain/avif v0.6.0 prefers an installed libavif.so to its WASM build, and only the WASM build is the candidate
// (avif_dynamic.go, Dynamic).
var errShared = errors.New("gen2brain/avif loaded the shared libavif, not its WASM build")

func decode(b []byte) (image.Image, error) {
	if libavif.Dynamic() == nil {
		return nil, errShared
	}
	return libavif.Decode(bytes.NewReader(b), libavif.Options{AutoRotate: true})
}

func encode(m image.Image, q int, l bool) ([]byte, error) {
	if libavif.Dynamic() == nil {
		return nil, errShared
	}
	var b bytes.Buffer
	err := libavif.Encode(&b, m, libavif.Options{Quality: q, QualityAlpha: q, Speed: avif.DefaultSpeed, ChromaSubsampling: image.YCbCrSubsampleRatio420, Lossless: l})
	return b.Bytes(), err
}

var prepare, Run = kit.Codec("avif", kit.Stored, decode, encode)

// gen2brain/avif v0.6.0 compiles its WASM module on the first encode or decode (avif_wazero.go, initOnce); one
// encode of a 1×1 image here does it outside the timing.
var load = sync.OnceFunc(func() {
	_ = libavif.Encode(io.Discard, image.NewRGBA(image.Rect(0, 0, 1, 1)))
})

func Prepare(k map[string]any) any {
	load()
	return prepare(k)
}
