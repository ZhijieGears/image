package main

import (
	"github.com/ZhijieGears/image/bench/adapt/littleexif"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("EXIF 读写", littleexif.Prepare, littleexif.Run) }
