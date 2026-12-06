package main

import (
	"github.com/ZhijieGears/image/bench/adapt/resvg"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("SVG 栅格化", resvg.Prepare, resvg.Run) }
