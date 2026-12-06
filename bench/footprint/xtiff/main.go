package main

import (
	"github.com/ZhijieGears/image/bench/adapt/xtiff"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("TIFF 编解码", xtiff.Prepare, xtiff.Run) }
