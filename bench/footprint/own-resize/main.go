package main

import (
	"github.com/ZhijieGears/image/bench/adapt/own"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("缩放", own.PrepareResize, own.Resize) }
