package main

import (
	"github.com/ZhijieGears/image/bench/adapt/gav1d"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("AVIF 编解码", gav1d.Prepare, gav1d.Run) }
