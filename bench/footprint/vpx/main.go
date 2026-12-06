package main

import (
	"github.com/ZhijieGears/image/bench/adapt/vpx"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("WebP 解码", vpx.PrepareDecode, vpx.Decode) }
