package main

import (
	"github.com/ZhijieGears/image/bench/adapt/xbmp"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("BMP 编解码", xbmp.Prepare, xbmp.Run) }
