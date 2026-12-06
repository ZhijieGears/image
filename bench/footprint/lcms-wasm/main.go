package main

import (
	"github.com/ZhijieGears/image/bench/adapt/lcms"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("ICC 转换", lcms.Prepare, lcms.Run) }
