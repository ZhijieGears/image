package main

import (
	"github.com/ZhijieGears/image/bench/adapt/moxcms"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("ICC 转换", moxcms.Prepare, moxcms.Run) }
