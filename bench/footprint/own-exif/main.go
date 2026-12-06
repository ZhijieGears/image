package main

import (
	"github.com/ZhijieGears/image/bench/adapt/own"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("EXIF 读写", own.PrepareExif, own.Exif) }
