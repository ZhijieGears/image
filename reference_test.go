package image

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/ZhijieGears/image/imagecheck"
	"github.com/ZhijieGears/image/internal/casejson"
)

// referenceFile holds a reference library's output on the cases of one case file (launchpad docs/platform/gears.md
// section 2.4, differential checks kept as tests). Only its outputs are stored: it runs under Pillow in CPython.
// select limits the cases to those whose input is select.input or whose output format is select.output; with no
// select every case of the file has an entry. Each entry names its case by note and holds the images the reference
// gave (PNG) or the error it raised; skip is a case the reference cannot run, differs one where its output is known
// to differ; both say why. The Pillow vectors in tests/sources/pillow are not here: tests/make writes every one of
// them into tests/cases as a case.
type referenceFile struct {
	Reference struct {
		Name     string `json:"name"`
		Version  string `json:"version"`
		Runtime  string `json:"runtime"`
		Settings string `json:"settings"`
	} `json:"reference"`
	Cases  string `json:"cases"`
	Select *struct {
		Input  string `json:"input"`
		Output string `json:"output"`
	} `json:"select"`
	Entries []referenceEntry `json:"entries"`
}

type referenceEntry struct {
	Note    string   `json:"note"`
	Images  []string `json:"images"`
	Error   string   `json:"error"`
	Differs string   `json:"differs"`
	Skip    string   `json:"skip"`
}

func (f referenceFile) selects(c map[string]any) bool {
	if f.Select == nil {
		return true
	}
	p, _ := c["params"].(map[string]any)
	o, _ := p["output"].(map[string]any)
	return (f.Select.Input != "" && c["input"] == f.Select.Input) || (f.Select.Output != "" && o["format"] == f.Select.Output)
}

// referenceAgrees says whether the reference's output meets the case: an error where the case is invalid, or images
// that pass the case's own pixel comparison (imagecheck.Pixels: max_diff, min_psnr) where it is valid. The cases are
// read as written, with the HEIC codec: the reference has it whatever this build has.
func referenceAgrees(e referenceEntry, c map[string]any) (bool, error) {
	if e.Error != "" || c["valid"] != true {
		return e.Error != "" && c["valid"] == false, nil
	}
	want, _ := c["images"].([]any)
	if img, ok := c["image"]; ok {
		want = []any{img}
	}
	if len(e.Images) != len(want) {
		return false, nil
	}
	for i, s := range e.Images {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return false, err
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return false, fmt.Errorf("image %d: %w", i, err)
		}
		w, _ := want[i].(map[string]any)
		if len(imagecheck.Pixels(img, w)) > 0 {
			return false, nil
		}
	}
	return true, nil
}

func readReference(t *testing.T, path string) referenceFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f referenceFile
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	r := f.Reference
	if r.Name == "" || r.Version == "" || r.Runtime == "" || r.Settings == "" || f.Cases == "" {
		t.Fatalf("%s: the reference's name, version, runtime, settings and case file must be given", path)
	}
	return f
}

func TestReferenceOutputs(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("tests", "sources", "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no reference outputs in tests/sources: %v", err)
	}
	for _, path := range paths {
		f := readReference(t, path)
		raw, err := os.ReadFile(filepath.Join("tests", "cases", f.Cases))
		if err != nil {
			t.Fatal(err)
		}
		var cf caseFile
		if err := casejson.Decode(raw, &cf); err != nil {
			t.Fatalf("%s: %v", f.Cases, err)
		}
		byNote := map[string]map[string]any{}
		for _, c := range cf.Cases {
			if f.selects(c) {
				note, _ := c["note"].(string)
				byNote[note] = c
			}
		}
		seen := map[string]bool{}
		for _, e := range f.Entries {
			c, ok := byNote[e.Note]
			switch {
			case seen[e.Note]:
				t.Errorf("%s: %q is listed twice", path, e.Note)
				continue
			case !ok:
				t.Errorf("%s: %q is no selected case of %s", path, e.Note, f.Cases)
				continue
			}
			seen[e.Note] = true
			hasOutput := e.Images != nil || e.Error != ""
			if e.Skip != "" {
				if hasOutput || e.Differs != "" {
					t.Errorf("%s: %q is skipped, so it holds no output and no difference", path, e.Note)
				}
				continue
			}
			if !hasOutput {
				t.Errorf("%s: %q has no output and no reason to skip it", path, e.Note)
				continue
			}
			same, err := referenceAgrees(e, c)
			switch {
			case err != nil:
				t.Errorf("%s: %q: %v", path, e.Note, err)
			case same && e.Differs != "":
				t.Errorf("%s: %q is marked differs (%s) but agrees: drop the mark", path, e.Note, e.Differs)
			case !same && e.Differs == "":
				t.Errorf("%s: %q: %s %s disagrees with the case (error %q)", path, e.Note, f.Reference.Name, f.Reference.Version, e.Error)
			}
		}
		for note := range byNote {
			if !seen[note] {
				t.Errorf("%s: case %q has no entry", path, note)
			}
		}
	}
}
