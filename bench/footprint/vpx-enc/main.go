package main

import (
	"github.com/ZhijieGears/image/bench/adapt/vpx"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("WebP 编码", vpx.PrepareEncode, vpx.Encode) }
