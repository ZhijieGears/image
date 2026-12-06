package main

import (
	"github.com/ZhijieGears/image/bench/adapt/own"
	"github.com/ZhijieGears/image/bench/footprint/measure"
)

func main() { measure.Run("文字与图片水印", own.PrepareWatermark, own.Watermark) }
