package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ZhijieGears/image/bench/inputs"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: geninputs DIR")
		os.Exit(2)
	}
	png := func(s string) []byte {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			panic(err)
		}
		return b
	}
	rects, rectsRef := inputs.Rects(1200, 800, 2000)
	files := map[string][]byte{
		"rects.svg":  rects,
		"rects.png":  png(rectsRef),
		"source.png": png(inputs.PNG(inputs.Source())),
		"photo.jpg":  inputs.JPEG(),
		"photo.webp": inputs.WebP(),
		"photo.avif": inputs.AVIF(),
		"photo.heic": inputs.HEIC(),
		"big.png":    png(inputs.PNG(inputs.Photo(2400, 1600))),
		"small.png":  png(inputs.PNG(inputs.Photo(600, 400))),
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(os.Args[1], name), b, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
