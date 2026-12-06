package ops

import (
	"image"
	"io"
)

// HEVC, the codec inside HEIC, is licensed through patent pools (https://accessadvance.com/licensing-programs/hevc-advance/, https://www.via-la.com/licensing-programs/hevc-vvc/), so the HEIC codec is
// compiled in only with the build tag heic (heic_on.go); without it heicCodec is nil and HEIC reads and writes report
// unsupported.
type heifCodec struct {
	decodeConfig func(io.Reader) (image.Config, error)
	decode       func(r io.Reader, pixels int) (image.Image, error)
	encode       func(w io.Writer, m image.Image, quality int, e Embed) error
	rawExif      func(io.Reader) ([]byte, error)
	rawXMP       func(io.Reader) ([]byte, error)
	unsupported  error
}

func heicMissing() *Problem {
	return problem(ProblemUnsupported, "HEIC is not built into this Gear: build it with -tags heic")
}
