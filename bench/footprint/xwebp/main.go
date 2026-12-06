package main

import (
	"github.com/ZhijieGears/image/bench/adapt/xwebp"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("WebP 解码", xwebp.PrepareDecode, xwebp.Decode) }
