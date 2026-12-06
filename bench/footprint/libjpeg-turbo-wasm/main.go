package main

import (
	"github.com/ZhijieGears/image/bench/adapt/libjpegturbo"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("JPEG 编码", libjpegturbo.PrepareEncode, libjpegturbo.Encode) }
