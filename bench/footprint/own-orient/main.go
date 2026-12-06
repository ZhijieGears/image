package main

import (
	"github.com/ZhijieGears/image/bench/adapt/own"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("裁剪与方向", own.PrepareOrient, own.Orient) }
