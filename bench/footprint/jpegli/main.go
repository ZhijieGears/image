package main

import (
	"github.com/ZhijieGears/image/bench/adapt/jpegli"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("JPEG 编码", jpegli.PrepareEncode, jpegli.Encode) }
