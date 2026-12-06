package main

import (
	"github.com/ZhijieGears/image/bench/adapt/bild"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("缩放", bild.Prepare, bild.Run) }
