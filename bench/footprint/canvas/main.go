package main

import (
	"github.com/ZhijieGears/image/bench/adapt/canvas"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("SVG 栅格化", canvas.Prepare, canvas.Run) }
