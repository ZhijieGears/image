package main

import (
	"github.com/ZhijieGears/image/bench/adapt/jpegn"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("JPEG 解码", jpegn.PrepareDecode, jpegn.Decode) }
