// Command make writes tests/cases/*.json: go run ./tests/make <dir> writes cases/<file> under dir (go run
// ./tests/make tests from the repository root to update them).
//
// The cases are the Pillow vectors in tests/sources/pillow, written with Pillow 12.1.1 and pillow-heif 1.8.1 (a
// reference in another runtime is kept as its output, launchpad docs/platform/gears.md section 2.4; the header
// reference of each file names it and is not copied into the cases), so every case is source reference. A case that needs the HEIC codec also gets
// without: {heic: ...}: the result of a build without the build tag heic, where the contract's problem unsupported
// takes the place of the image (null for a field that is then left out).
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/ZhijieGears/image/internal/casejson"
)

type m = map[string]any

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tests/make <dir>")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir string) error {
	src, err := os.OpenRoot(filepath.Join("tests", "sources", "pillow"))
	if err != nil {
		return err
	}
	files, err := fs.Glob(src.FS(), "*.json")
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no vectors in tests/sources/pillow")
	}
	root, err := os.OpenRoot(dir)
	if err == nil {
		err = root.MkdirAll("cases", 0o750)
	}
	if err != nil {
		return err
	}
	for _, path := range files {
		b, err := src.ReadFile(path)
		if err != nil {
			return err
		}
		var f m
		if err := casejson.Decode(b, &f); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		delete(f, "reference")
		op, _ := f["operation"].(string)
		cases, _ := f["cases"].([]any)
		for _, c := range cases {
			k, _ := c.(m)
			k["source"] = "reference"
			if w := withoutHEIC(op, k); w != nil {
				k["without"] = m{"heic": w}
			}
		}
		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", " ")
		if err := enc.Encode(f); err != nil {
			return err
		}
		if err := root.WriteFile(filepath.Join("cases", filepath.Base(path)), out.Bytes(), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func withoutHEIC(op string, k m) m {
	p, _ := k["params"].(m)
	o, _ := p["output"].(m)
	if k["valid"] != true || (k["input"] != "heic" && o["format"] != "heic") {
		return nil
	}
	w := m{"valid": false, "problems": []any{"unsupported"}}
	if k["input"] != "heic" {
		w["input"] = k["input"]
	}
	switch op {
	case "convert":
		w["images"] = []any{}
	case "stripMetadata":
		w["removed"] = []any{}
	}
	if !slices.Contains([]string{"convert", "readMetadata", "stripMetadata"}, op) {
		panic(fmt.Sprintf("%s: a HEIC case of an operation without its result for a build without HEIC", op))
	}
	for f := range k {
		if _, ok := w[f]; !ok && f != "value" && !slices.Contains(casejson.NotCompared, f) {
			w[f] = nil
		}
	}
	return w
}
