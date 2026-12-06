package main

import (
	"github.com/ZhijieGears/image/bench/adapt/jpegn"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("JPEG 编码", jpegn.PrepareEncode, jpegn.Encode) }
