package image

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	stdimage "image"
	"image/png"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"
	"go.yaml.in/yaml/v4"

	"github.com/ZhijieGears/image/imagecheck"
	"github.com/ZhijieGears/image/internal/casejson"
)

func dataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := datapack.Install(dir, Manifest); err != nil {
		t.Fatal(err)
	}
	return dir
}

func serverWith(t *testing.T, dir string, c gearkit.Config) *httptest.Server {
	t.Helper()
	h, err := Open(dir, c)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(gearkit.Mux(gearkit.Gear{Name: "image", Version: "test", Manifest: Manifest, Handler: h},
		false, slog.New(slog.NewJSONHandler(io.Discard, nil))))
	t.Cleanup(s.Close)
	return s
}

func paths(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("contract", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	path := ""
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "  /") && strings.HasSuffix(line, ":") {
			path = strings.TrimSuffix(strings.TrimSpace(line), ":")
		} else if id, ok := strings.CutPrefix(strings.TrimSpace(line), "operationId: "); ok {
			out[id] = path
		}
	}
	return out
}

var value = []string{"value"}

var batch = map[string]struct {
	field string
	item  []string
}{
	"convert":       {"images", value},
	"transform":     {"images", value},
	"compress":      {"images", value},
	"stitch":        {"groups", []string{"value:images"}},
	"readMetadata":  {"images", value},
	"writeMetadata": {"images", value},
	"stripMetadata": {"images", value},
	"convertColor":  {"images", value},
	"watermark":     {"images", value},
}

func item(c map[string]any, keys []string) any {
	if len(keys) == 1 && !strings.Contains(keys[0], ":") {
		return c[keys[0]]
	}
	m := map[string]any{}
	for _, k := range keys {
		from, to, ok := strings.Cut(k, ":")
		if !ok {
			to = from
		}
		m[to] = c[from]
	}
	return m
}

func TestItemTakesTheBatchFields(t *testing.T) {
	c := map[string]any{"a": 1.0, "a_text": "x", "b": true, "params": map[string]any{}}
	for _, k := range []struct {
		keys []string
		want any
	}{
		{[]string{"a"}, 1.0},
		{[]string{"a_text:a"}, map[string]any{"a": "x"}},
		{[]string{"a_text:a", "b"}, map[string]any{"a": "x", "b": true}},
	} {
		if got := item(c, k.keys); !reflect.DeepEqual(got, k.want) {
			t.Errorf("item(%v) = %v, want %v", k.keys, got, k.want)
		}
	}
}

func TestCaseFilesKeepNumberText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "op.json")
	if err := os.WriteFile(path, []byte(`{"operation": "op", "cases": [{"a": 1.10, "b": "1.10"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := readCases(t, path)
	if want := []map[string]any{{"a": json.Number("1.10"), "b": "1.10"}}; f.Operation != "op" || !reflect.DeepEqual(f.Cases, want) {
		t.Errorf("got %#v", f)
	}
}

type caseFile struct {
	Operation string           `json:"operation"`
	Echo      []string         `json:"echo"`
	Cases     []map[string]any `json:"cases"`
}

func readCases(t *testing.T, path string) caseFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f caseFile
	if err := casejson.Decode(raw, &f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	for i, c := range f.Cases {
		f.Cases[i] = casejson.ForBuild(c)
	}
	return f
}

func post(url string, body any) (int, string, []byte, error) {
	b, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		return 0, "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), out, err
}

func TestManifestListsEveryOperation(t *testing.T) {
	if !strings.Contains(string(Manifest), "name: image\n") {
		t.Fatalf("manifest: %s", Manifest)
	}
	for op := range paths(t) {
		if !strings.Contains(string(Manifest), "  "+op+":") {
			t.Errorf("gear.yaml does not list %s", op)
		}
	}
}

func TestServes(t *testing.T) {
	dir := dataDir(t)
	if len(paths(t)) == 0 {
		if _, err := Open(dir, gearkit.Config{}); err == nil {
			t.Fatal("the Gear starts without any operation in its contract")
		}
		return
	}
	s := serverWith(t, dir, gearkit.Config{})
	resp, err := http.Get(s.URL + "/manifest")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if b, _ := io.ReadAll(resp.Body); !bytes.Equal(b, Manifest) {
		t.Errorf("manifest: %s", b)
	}
	code, _, body, err := post(s.URL+"/nope", map[string]any{})
	if err != nil || code != http.StatusNotFound || !strings.Contains(string(body), gearkit.CodeNotFound) {
		t.Errorf("unknown path: %d %s %v", code, body, err)
	}
}

func caseFiles(t *testing.T) (map[string]string, []string) {
	t.Helper()
	paths := paths(t)
	files, _ := filepath.Glob(filepath.Join("tests", "cases", "*.json"))
	if len(files) != len(paths) {
		t.Fatalf("%d case files for %d operations", len(files), len(paths))
	}
	return paths, files
}

// Every case runs with every unit loaded at start-up, the default (launchpad docs/platform/performance.md section 2).
func TestCasesOverHTTP(t *testing.T) {
	paths, files := caseFiles(t)
	if len(files) == 0 {
		return
	}
	s := serverWith(t, dataDir(t), gearkit.Config{})
	for _, path := range files {
		for _, p := range caseProblems(s, paths, readCases(t, path), limits(t, paths)) {
			t.Error(p)
		}
	}
}

// unitCase names, for every load unit New registers, one case that uses it: the file in tests/cases and the case's
// note (launchpad docs/platform/performance.md section 2: one case per unit).
var unitCase = map[string]struct{ file, note string }{
	"font":  {"watermark.json", "text at the centre: only the box of the text may change"},
	"lcms2": {"convertColor.json", "sRGB to Adobe RGB (1998)"},
	"resvg": {"convert.json", "svg: pixel-aligned rectangles, exact"},
}

// In the lazy mode each unit loads on its first use, and several requests using it first at once are safe
// (launchpad docs/platform/performance.md section 2); gearcheck -race runs this under the race detector in CI.
func TestLazyUnitsLoadOnFirstUse(t *testing.T) {
	paths, _ := caseFiles(t)
	dir := dataDir(t)
	lazy := gearkit.LoadModes()["lazy"]
	_, units, err := New(dir, lazy)
	if len(paths) == 0 {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range units.Names() {
		if _, ok := unitCase[u]; !ok {
			t.Errorf("load unit %s has no case in unitCase", u)
		}
	}
	for u, c := range unitCase {
		if !slices.Contains(units.Names(), u) {
			t.Errorf("unitCase names %s, which is not a load unit", u)
			continue
		}
		f := readCases(t, filepath.Join("tests", "cases", c.file))
		f.Cases = slices.DeleteFunc(f.Cases, func(k map[string]any) bool { return k["note"] != c.note })
		if len(f.Cases) == 0 {
			t.Errorf("unit %s: no case noted %q in %s", u, c.note, c.file)
			continue
		}
		lim := limits(t, paths)
		t.Run(u, func(t *testing.T) {
			for _, p := range caseProblems(serverWith(t, dir, lazy), paths, f, lim) {
				t.Error(p)
			}
			s := serverWith(t, dir, lazy)
			var wg sync.WaitGroup
			problems := make([][]string, 8)
			for i := range problems {
				wg.Go(func() { problems[i] = caseProblems(s, paths, f, lim) })
			}
			wg.Wait()
			for _, p := range slices.Concat(problems...) {
				t.Error("concurrent first use: " + p)
			}
		})
	}
}

func limits(t *testing.T, paths map[string]string) map[string]int {
	t.Helper()
	out := map[string]int{}
	for op, path := range paths {
		if in := batch[op]; in.field != "" {
			out[op] = maxItems(t, path, in.field)
		}
	}
	return out
}

func caseProblems(s *httptest.Server, paths map[string]string, f caseFile, limits map[string]int) []string {
	in, ok := batch[f.Operation]
	if !ok {
		return []string{fmt.Sprintf("no batch field for %s", f.Operation)}
	}
	if in.field == "" {
		var out []string
		for _, c := range f.Cases {
			code, _, body, err := post(s.URL+paths[f.Operation], c["request"])
			var got map[string]any
			if err != nil || code != http.StatusOK || casejson.Decode(body, &got) != nil {
				out = append(out, fmt.Sprintf("%s: status %d %s %v", f.Operation, code, body, err))
				continue
			}
			if !casejson.Matches(got, c, nil, f.Echo) {
				out = append(out, fmt.Sprintf("%s %v:\n got  %v\n want %v", f.Operation, c["note"], got, casejson.Expected(c, nil, f.Echo)))
			}
		}
		return out
	}
	batches := map[string][]map[string]any{}
	var order []string
	for _, c := range f.Cases {
		key, _ := json.Marshal(c["params"])
		if _, ok := batches[string(key)]; !ok {
			order = append(order, string(key))
		}
		batches[string(key)] = append(batches[string(key)], c)
	}
	var out []string
	for _, key := range order {
		for cases := range slices.Chunk(batches[key], limits[f.Operation]) {
			out = append(out, batchProblems(s, paths[f.Operation], f, key, in.field, in.item, cases)...)
		}
	}
	return out
}

func batchProblems(s *httptest.Server, path string, f caseFile, key, field string, keys []string, cases []map[string]any) []string {
	req := map[string]any{}
	if p, ok := cases[0]["params"].(map[string]any); ok {
		maps.Copy(req, p)
	}
	items := []any{}
	for _, c := range cases {
		items = append(items, item(c, keys))
	}
	req[field] = items
	code, _, body, err := post(s.URL+path, req)
	if err != nil || code != http.StatusOK {
		return []string{fmt.Sprintf("%s: status %d %s %v", f.Operation, code, body, err)}
	}
	var got struct{ Results []map[string]any }
	if err := casejson.Decode(body, &got); err != nil {
		return []string{fmt.Sprintf("%s: %v", f.Operation, err)}
	}
	if len(got.Results) != len(cases) {
		return []string{fmt.Sprintf("%s %s: %d results for %d cases", f.Operation, key, len(got.Results), len(cases))}
	}
	var out []string
	for i, c := range cases {
		for _, msg := range compareResult(s, got.Results[i], c, keys, f.Echo) {
			out = append(out, fmt.Sprintf("%s %v %v: %s", f.Operation, c["note"], c["params"], msg))
		}
	}
	return out
}

// Each case says where its expected values come from (launchpad docs/platform/gears.md section 2.4): source is an
// https URL of the outside source, or reference when the reference implementation in tests/make or the vectors
// in tests/sources gave them. Fields the implementation echoes are listed in the file's echo and not compared.
func TestCaseSources(t *testing.T) {
	_, files := caseFiles(t)
	_, errMake := os.Stat(filepath.Join("tests", "make"))
	_, errSources := os.Stat(filepath.Join("tests", "sources"))
	for _, path := range files {
		f := readCases(t, path)
		for i, c := range f.Cases {
			switch src, _ := c["source"].(string); {
			case strings.HasPrefix(src, "https://"):
			case src == "reference" && (errMake == nil || errSources == nil):
			case src == "reference":
				t.Errorf("%s case %d (%v): source reference, but there is no tests/make or tests/sources", path, i, c["note"])
			default:
				t.Errorf("%s case %d (%v): source %q is neither an https URL nor reference", path, i, c["note"], c["source"])
			}
		}
	}
}

// A generator in tests/make writes the case files it makes into the directory it is given, under the names they
// have in tests/; they must equal the committed ones. It never calls the implementation under test (launchpad
// docs/platform/gears.md section 2.4), which would write the implementation's output back as expected values.
func TestGeneratedCasesAreCurrent(t *testing.T) {
	if _, err := os.Stat(filepath.Join("tests", "make")); os.IsNotExist(err) {
		return
	}
	deps, err := exec.Command("go", "list", "-deps", "-test=false", "./tests/make").Output()
	if err != nil {
		t.Fatalf("go list ./tests/make: %v", err)
	}
	const module = "github.com/ZhijieGears/image"
	for _, d := range strings.Fields(string(deps)) {
		if d == module || (strings.HasPrefix(d, module+"/") && !strings.HasPrefix(d, module+"/tests/make") && d != module+"/internal/casejson") {
			t.Errorf("tests/make imports %s: generators do not call the implementation under test", d)
		}
	}
	out := t.TempDir()
	if b, err := exec.Command("go", "run", "./tests/make", out).CombinedOutput(); err != nil {
		t.Fatalf("go run ./tests/make: %v\n%s", err, b)
	}
	made := 0
	err = filepath.WalkDir(out, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(out, path)
		made++
		want, err := os.ReadFile(filepath.Join("tests", rel))
		got, _ := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("tests/%s differs from what tests/make writes (%v): run go run ./tests/make tests and commit", rel, err)
		}
		return nil
	})
	if err != nil || made == 0 {
		t.Errorf("tests/make wrote no files: %v", err)
	}
}

func maxItems(t *testing.T, path, field string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("contract", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	at := func(v any, keys ...string) any {
		for _, k := range keys {
			m, _ := v.(map[string]any)
			v = m[k]
			if r, _ := v.(map[string]any); r != nil {
				if ref, ok := r["$ref"].(string); ok {
					v = doc
					for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
						m, _ := v.(map[string]any)
						v = m[part]
					}
				}
			}
		}
		return v
	}
	n, ok := at(doc, "paths", path, "post", "requestBody", "content", "application/json", "schema", "properties", field, "maxItems").(int)
	if !ok {
		return math.MaxInt
	}
	return n
}

// png1 is a 1×1 PNG, enough for requests rejected before any image is read.
const png1 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"

var rejected = []struct {
	name, path string
	body       any
}{
	{"no images", "/convert", map[string]any{"images": []any{}, "output": map[string]any{"format": "png"}}},
	{"unknown output format", "/convert", map[string]any{"images": []any{png1}, "output": map[string]any{"format": "gif"}}},
	{"quality 0", "/transform", map[string]any{"images": []any{png1}, "output": map[string]any{"quality": 0}}},
	{"bad colour", "/transform", map[string]any{"images": []any{png1}, "background": "red"}},
	{"min above max quality", "/compress", map[string]any{"images": []any{png1}, "max_bytes": 1000, "min_quality": 80, "max_quality": 40}},
	{"no max_bytes", "/compress", map[string]any{"images": []any{png1}}},
	{"empty group", "/stitch", map[string]any{"groups": []any{map[string]any{"images": []any{}}}}},
	{"unknown exif tag", "/metadata/write", map[string]any{"images": []any{png1}, "exif": []any{map[string]any{"tag": "NoSuchTag", "value": "x"}}}},
	{"exif tag without a type", "/metadata/write", map[string]any{"images": []any{png1}, "exif": []any{map[string]any{"tag": "0x9999", "value": "x"}}}},
	{"exif layout tag", "/metadata/write", map[string]any{"images": []any{png1}, "exif": []any{map[string]any{"tag": "StripOffsets", "value": "8"}}}},
	{"exif value of the wrong type", "/metadata/write", map[string]any{"images": []any{png1}, "exif": []any{map[string]any{"tag": "Orientation", "value": "six"}}}},
	{"profile missing", "/color/convert", map[string]any{"images": []any{png1}, "to": "profile"}},
	{"profile not ICC", "/color/convert", map[string]any{"images": []any{png1}, "to": "profile", "profile": "aGVsbG8="}},
	{"text and mark", "/watermark", map[string]any{"images": []any{png1}, "text": map[string]any{"content": "a"}, "mark": png1}},
	{"neither text nor mark", "/watermark", map[string]any{"images": []any{png1}}},
	{"font not a font", "/watermark", map[string]any{"images": []any{png1}, "text": map[string]any{"content": "a", "font": "aGVsbG8="}}},
	{"glyph missing from the default font", "/watermark", map[string]any{"images": []any{png1}, "text": map[string]any{"content": "水印"}}},
	{"mark not an image", "/watermark", map[string]any{"images": []any{png1}, "mark": "aGVsbG8="}},
}

func TestRejectedRequests(t *testing.T) {
	server := sync.OnceValue(func() *httptest.Server { return serverWith(t, dataDir(t), gearkit.Config{}) })
	for _, c := range rejected {
		code, ct, body, err := post(server().URL+c.path, c.body)
		var p map[string]any
		_ = json.Unmarshal(body, &p)
		if err != nil || code != http.StatusBadRequest || ct != "application/problem+json" || p["code"] != gearkit.CodeInvalidRequest || p["retryable"] != false {
			t.Errorf("%s: %d %s %s", c.name, code, ct, body)
		}
	}
}

func compareResult(s *httptest.Server, got, c map[string]any, keys, echo []string) []string {
	want := casejson.Expected(c, keys, echo)
	got = maps.Clone(got)
	for _, k := range echo {
		delete(got, k)
	}
	var msgs []string
	input, _ := c["value"].(string)
	if w, ok := want["image"].(map[string]any); ok {
		msgs = append(msgs, imagecheck.Image(got["image"], w, input)...)
		if m, ok := want["metadata"].(map[string]any); ok {
			msgs = append(msgs, compareMetadata(s, got["image"], m)...)
		}
		delete(want, "image")
		delete(got, "image")
		delete(want, "metadata")
	}
	if w, ok := want["images"].([]any); ok {
		g, _ := got["images"].([]any)
		if len(g) != len(w) {
			msgs = append(msgs, fmt.Sprintf("%d images, want %d", len(g), len(w)))
		} else {
			for i := range w {
				wi, _ := w[i].(map[string]any)
				msgs = append(msgs, imagecheck.Image(g[i], wi, input)...)
			}
		}
		delete(want, "images")
		delete(got, "images")
	}
	if q, ok := want["quality"].(map[string]any); ok {
		v := imagecheck.Num(got["quality"])
		if v < imagecheck.Num(q["min"]) || v > imagecheck.Num(q["max"]) {
			msgs = append(msgs, fmt.Sprintf("quality %v outside %v", got["quality"], q))
		}
		delete(want, "quality")
		delete(got, "quality")
	}
	if !casejson.Same(got, want) {
		msgs = append(msgs, fmt.Sprintf("\n got  %v\n want %v", got, want))
	}
	return msgs
}

func compareMetadata(s *httptest.Server, img any, want map[string]any) []string {
	m, ok := img.(map[string]any)
	if !ok {
		return []string{"no image to read the metadata of"}
	}
	code, _, body, err := post(s.URL+"/metadata/read", map[string]any{"images": []any{m["data"]}})
	var res struct{ Results []map[string]any }
	if err != nil || code != http.StatusOK || casejson.Decode(body, &res) != nil || len(res.Results) != 1 {
		return []string{fmt.Sprintf("readMetadata: %d %s %v", code, body, err)}
	}
	got := res.Results[0]
	var msgs []string
	for k, w := range want {
		g, has := got[k]
		switch k {
		case "icc":
			switch wv := w.(type) {
			case bool:
				if has != wv {
					msgs = append(msgs, fmt.Sprintf("icc present %v, want %v", has, wv))
				}
			case string:
				d, _ := g.(map[string]any)
				if d == nil || d["description"] != wv {
					msgs = append(msgs, fmt.Sprintf("icc %v, want %q", g, wv))
				}
			case nil:
				if has {
					msgs = append(msgs, fmt.Sprintf("icc %v, want none", g))
				}
			}
		default:
			if w == nil && !has {
				continue
			}
			if wl, ok := w.([]any); ok && len(wl) == 0 && !has {
				continue
			}
			if !casejson.Same(g, w) {
				msgs = append(msgs, fmt.Sprintf("metadata %s:\n got  %v\n want %v", k, g, w))
			}
		}
	}
	return msgs
}

func TestConfiguredLimits(t *testing.T) {
	c, err := gearkit.ParseConfig([]byte(`{"limits":{"file_bytes":100,"pixels":10}}`))
	if err != nil {
		t.Fatal(err)
	}
	s := serverWith(t, dataDir(t), c)
	code, _, body := postOK(t, s.URL+"/metadata/read", map[string]any{"images": []any{png1, "iVBORw0KGgoAAAANSUhEUgAAAAQAAAAECAAAAACMmsGiAAAAEElEQVR4nGNsYGBgYGJAIQAJ5ACIUhZOXwAAAABJRU5ErkJggg=="}})
	if code != http.StatusOK || !strings.Contains(string(body), `"problems":[]`) || !strings.Contains(string(body), `"problems":["pixels"]`) {
		t.Errorf("1×1 within the limits and 4×4 over 10 pixels: %d %s", code, body)
	}
	big := make([]byte, 120)
	copy(big, "\x89PNG\r\n\x1a\n")
	code, _, body = postOK(t, s.URL+"/metadata/read", map[string]any{"images": []any{base64.StdEncoding.EncodeToString(big)}})
	if code != http.StatusOK || !strings.Contains(string(body), `"problems":["bytes"]`) {
		t.Errorf("120 bytes over 100: %d %s", code, body)
	}
	code, _, body = postOK(t, s.URL+"/metadata/read", map[string]any{"images": []any{base64.StdEncoding.EncodeToString(big[:100])}})
	if code != http.StatusOK || !strings.Contains(string(body), `"problems":["corrupt"]`) {
		t.Errorf("100 bytes at the limit of 100 are read (and found corrupt): %d %s", code, body)
	}
	if _, err := gearkit.ParseConfig([]byte(`{"limits":{"pixels":0}}`)); err == nil {
		if _, _, err := New(dataDir(t), gearkit.Config{Raw: []byte(`{"limits":{"pixels":0}}`)}); err == nil {
			t.Error("a zero limit is accepted")
		}
	}
}

func TestColorWithoutLcms2(t *testing.T) {
	s := serverWith(t, t.TempDir(), gearkit.Config{})
	code, _, body := postOK(t, s.URL+"/color/convert", map[string]any{"images": []any{png1}, "to": "gray"})
	if code != http.StatusServiceUnavailable || !strings.Contains(string(body), gearkit.CodeDataMissing) {
		t.Errorf("without lcms2.wasm: %d %s", code, body)
	}
	code, _, _ = postOK(t, s.URL+"/transform", map[string]any{"images": []any{png1}})
	if code != http.StatusOK {
		t.Errorf("transform without lcms2.wasm: %d", code)
	}
}

func TestSVGWithoutResvg(t *testing.T) {
	s := serverWith(t, t.TempDir(), gearkit.Config{})
	svg := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="4" height="4"/>`))
	code, _, body := postOK(t, s.URL+"/convert", map[string]any{"images": []any{svg}, "output": map[string]any{"format": "png"}})
	if code != http.StatusOK || !strings.Contains(string(body), `"problems":["unsupported"]`) {
		t.Errorf("svg without resvg.wasm: %d %s", code, body)
	}
}

func postOK(t *testing.T, url string, body any) (int, string, []byte) {
	t.Helper()
	code, ct, b, err := post(url, body)
	if err != nil {
		t.Fatal(err)
	}
	return code, ct, b
}

// blurredSVG renders at 1000 by 1000 pixels in about a second, far past a Gear-Timeout of 1 ms.
const blurredSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="1000" height="1000">` +
	`<filter id="b"><feGaussianBlur stdDeviation="30"/></filter>` +
	`<g filter="url(#b)"><rect width="500" height="500" fill="red"/><circle cx="700" cy="700" r="250" fill="blue"/></g></svg>`

func TestGearTimeoutAnswersBeforeWebAssemblyEnds(t *testing.T) {
	s := serverWith(t, dataDir(t), gearkit.Config{})
	send := func(path string, body any, timeout string) (int, []byte) {
		t.Helper()
		b, _ := json.Marshal(body)
		req, err := http.NewRequest(http.MethodPost, s.URL+path, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if timeout != "" {
			req.Header.Set(gearkit.TimeoutHeader, timeout)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		out, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, out
	}
	svg := map[string]any{
		"images": []any{base64.StdEncoding.EncodeToString([]byte(blurredSVG))},
		"output": map[string]any{"format": "png"},
	}
	if code, body := send("/convert", svg, "1"); code != http.StatusGatewayTimeout || !strings.Contains(string(body), gearkit.CodeTimeout) {
		t.Errorf("svg under a Gear-Timeout of 1 ms: %d %.200s", code, body)
	}
	if code, body := send("/convert", svg, ""); code != http.StatusOK || !strings.Contains(string(body), `"valid":true`) {
		t.Errorf("svg after one past its deadline: %d %.200s", code, body)
	}
	big := stdimage.NewRGBA(stdimage.Rect(0, 0, 3000, 3000))
	for i := range big.Pix {
		big.Pix[i] = byte(i * 7919 >> 3)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, big); err != nil {
		t.Fatal(err)
	}
	color := map[string]any{"images": []any{base64.StdEncoding.EncodeToString(b.Bytes())}, "to": "adobe-rgb"}
	if code, body := send("/color/convert", color, "1"); code != http.StatusGatewayTimeout || !strings.Contains(string(body), gearkit.CodeTimeout) {
		t.Errorf("color conversion under a Gear-Timeout of 1 ms: %d %.200s", code, body)
	}
	if code, body := send("/color/convert", map[string]any{"images": []any{png1}, "to": "gray"}, ""); code != http.StatusOK || !strings.Contains(string(body), `"valid":true`) {
		t.Errorf("color conversion after one past its deadline: %d %.200s", code, body)
	}
}

// TestRuntimeComesFromGearkit keeps the Gear's WebAssembly on gearkit's pool, which holds the process's compilation
// cache and stops calls at their deadline (README of gearkit/go v0.8.0, section WebAssembly).
func TestRuntimeComesFromGearkit(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != "." {
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			}
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == "github.com/tetratelabs/wazero" || strings.HasPrefix(p, "github.com/tetratelabs/wazero/imports") {
				t.Errorf("%s imports %s: run WebAssembly through github.com/ZhijieGears/gearkit/go/wasmpool", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
