package main

import (
	"github.com/ZhijieGears/image/bench/adapt/h265"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("HEIC/HEIF 编解码", h265.Prepare, h265.Run) }
