package main

import (
	"fmt"
	"os"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/image"
	"github.com/ZhijieGears/image/bench/datadir"
)

func main() {
	dir, err := datadir.Install()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bench.Load(func(lazy bool) (bench.Units, error) {
		c := gearkit.LoadModes()["eager"]
		if lazy {
			c = gearkit.LoadModes()["lazy"]
		}
		_, units, err := image.New(dir, c)
		return units, err
	})
}
