package main

import (
	"github.com/ZhijieGears/image/bench/adapt/oksvg"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("SVG 栅格化", oksvg.Prepare, oksvg.Run) }
