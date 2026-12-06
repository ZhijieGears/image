package main

import (
	"github.com/ZhijieGears/image/bench/adapt/nativewebp"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("WebP 编码", nativewebp.PrepareEncode, nativewebp.Encode) }
