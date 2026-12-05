package main

import (
	"encoding/base64"
	"fmt"
	"os"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	b := inputs.ExifJPEG()
	b64 := base64.StdEncoding.EncodeToString(b)
	env := ops.Env{Limits: ops.DefaultLimits()}
	edits, err := ops.ExifEdits([]gen.ExifSet{{Tag: "Artist", Value: gen.NewOptNilString("Ada")}, {Tag: "Make", Value: gen.OptNilString{Set: true, Null: true}}})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bench.Footprint(func() []struct{} { return []struct{}{{}} }, func(struct{}) {
		if s, p := ops.Open(b, env); p == nil && s.Exif() != nil {
			_ = ops.ExifTags(s.Exif())
		}
		_ = ops.WriteMetadata(edits, gen.OptString{}, b64, env)
	})
}
