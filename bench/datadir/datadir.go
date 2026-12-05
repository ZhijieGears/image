package datadir

import (
	"os"
	"path/filepath"

	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/image"
)

func Install() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "gears", "load", "image")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, datapack.Install(dir, image.Manifest)
}
