package main

import (
	"github.com/ZhijieGears/image/bench/adapt/own"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("TIFF 编解码", own.PrepareTIFF, own.TIFF) }
