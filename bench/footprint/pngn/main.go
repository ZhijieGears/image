package main

import (
	"github.com/ZhijieGears/image/bench/adapt/pngn"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("PNG 编解码", pngn.Prepare, pngn.Run) }
