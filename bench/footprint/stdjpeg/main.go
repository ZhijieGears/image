package main

import (
	"github.com/ZhijieGears/image/bench/adapt/stdjpeg"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("JPEG 解码", stdjpeg.PrepareDecode, stdjpeg.Decode) }
