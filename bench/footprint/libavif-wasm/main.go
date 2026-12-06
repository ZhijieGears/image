package main

import (
	"github.com/ZhijieGears/image/bench/adapt/libavif"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("AVIF 编解码", libavif.Prepare, libavif.Run) }
