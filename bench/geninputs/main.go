package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"

	"github.com/ZhijieGears/image/bench/compare"
	"github.com/ZhijieGears/image/bench/datadir"
	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/lcms"
	"github.com/ZhijieGears/image/ops"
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
	src := inputs.Source()
	oriented, _ := ops.Crop(inputs.Rotated(src), image.Rect(100, 50, 1100, 850))
	files["oriented.png"] = png(inputs.PNG(oriented))
	files["source.tiff"] = inputs.TIFF(src)
	files["source.bmp"] = inputs.BMP(src)
	files["photo-exif.jpg"] = inputs.ExifJPEG()
	tags, err := json.Marshal(map[string][]inputs.ExifTag{"read": inputs.ExifTags, "written": inputs.ExifWritten()})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	files["exif.json"] = tags
	var marks []map[string]any
	for _, c := range compare.WatermarkCases() {
		delete(c, "rgba")
		marks = append(marks, c)
	}
	if files["watermark.json"], err = json.Marshal(marks); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, to := range []string{"display-p3", "adobe-rgb", "gray"} {
		files[to+".png"] = png(inputs.ColorRef(src, to))
	}
	if err := profiles(files); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(os.Args[1], name), b, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func profiles(files map[string][]byte) error {
	dir, err := datadir.Install()
	if err != nil {
		return err
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "lcms2.wasm"))
	if err != nil {
		return err
	}
	c, err := ops.NewColor(wasm, 1)
	if err != nil {
		return err
	}
	for name, k := range map[string]int{"srgb": lcms.SRGB, "display-p3": lcms.DisplayP3, "adobe-rgb": lcms.AdobeRGB, "gray": lcms.Gray} {
		files[name+".icc"] = c.Builtins[k]
	}
	return nil
}
