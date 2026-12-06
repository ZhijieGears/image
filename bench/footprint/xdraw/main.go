package main

import (
	"github.com/ZhijieGears/image/bench/adapt/xdraw"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("缩放", xdraw.Prepare, xdraw.Run) }
