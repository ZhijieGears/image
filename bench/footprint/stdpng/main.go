package main

import (
	"github.com/ZhijieGears/image/bench/adapt/stdpng"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("PNG 编解码", stdpng.Prepare, stdpng.Run) }
