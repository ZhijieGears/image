package ops

import (
	"bytes"

	"github.com/go-text/typesetting/font"
	"golang.org/x/image/font/gofont/goregular"
)

// LoadFont parses the default watermark font, Go Regular (golang.org/x/image v0.48.0, BSD-3-Clause): the load unit
// font.
func LoadFont() (*font.Font, error) {
	f, err := font.ParseTTF(bytes.NewReader(goregular.TTF))
	if err != nil {
		return nil, err
	}
	return f.Font, nil
}
