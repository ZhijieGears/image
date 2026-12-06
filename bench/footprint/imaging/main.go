package main

import (
	"github.com/ZhijieGears/image/bench/adapt/imaging"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("缩放", imaging.Prepare, imaging.Run) }
