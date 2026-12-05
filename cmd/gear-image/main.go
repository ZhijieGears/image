package main

import (
	"os"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/image"
)

var version = "dev"

func main() {
	os.Exit(gearkit.Main(gearkit.Gear{
		Name: "image", Version: version, Manifest: image.Manifest, Open: image.Open,
	}, os.Args[1:], os.Stdout, os.Stderr))
}
