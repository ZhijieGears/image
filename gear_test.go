package image

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"
	"github.com/ZhijieGears/image/imagecheck"
	"go.yaml.in/yaml/v4"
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

type batchField struct {
	field string
	item  func(c map[string]any) any
}

var batch = map[string]batchField{
	"convert":       {"images", value},
	"transform":     {"images", value},
	"compress":      {"images", value},
	"stitch":        {"groups", func(c map[string]any) any { return map[string]any{"images": c["value"]} }},
	"readMetadata":  {"images", value},
	"writeMetadata": {"images", value},
	"stripMetadata": {"images", value},
	"convertColor":  {"images", value},
	"watermark":     {"images", value},
}

func value(c map[string]any) any { return c["value"] }

func post(t *testing.T, url string, body any) (int, string, []byte) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), out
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
	code, _, body := post(t, s.URL+"/nope", map[string]any{})
	if code != http.StatusNotFound || !strings.Contains(string(body), gearkit.CodeNotFound) {
		t.Errorf("unknown path: %d %s", code, body)
	}
}

func TestCasesOverHTTP(t *testing.T) {
	paths := paths(t)
	files, _ := filepath.Glob(filepath.Join("tests", "cases", "*.json"))
	if len(files) != len(paths) {
		t.Fatalf("%d case files for %d operations", len(files), len(paths))
	}
	if len(files) == 0 {
		return
	}
	dir := dataDir(t)
	for mode, c := range gearkit.LoadModes() {
		t.Run(mode, func(t *testing.T) { casesOverHTTP(t, serverWith(t, dir, c), paths, files) })
	}
}

func casesOverHTTP(t *testing.T, s *httptest.Server, paths map[string]string, files []string) {
	for _, path := range files {
		raw, _ := os.ReadFile(path)
		var f struct {
			Operation string           `json:"operation"`
			Cases     []map[string]any `json:"cases"`
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatal(err)
		}
		in, ok := batch[f.Operation]
		if !ok {
			t.Fatalf("%s: no batch field for %s", path, f.Operation)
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
		limit := maxItems(t, paths[f.Operation], in.field)
		for _, key := range order {
			for cases := range slices.Chunk(batches[key], limit) {
				postBatch(t, s, paths, f.Operation, key, in, cases)
			}
		}
	}
}

func postBatch(t *testing.T, s *httptest.Server, paths map[string]string, op, key string, in batchField, cases []map[string]any) {
	t.Helper()
	req := map[string]any{}
	if p, ok := cases[0]["params"].(map[string]any); ok {
		maps.Copy(req, p)
	}
	items := []any{}
	for _, c := range cases {
		items = append(items, in.item(c))
	}
	req[in.field] = items
	code, _, body := post(t, s.URL+paths[op], req)
	if code != http.StatusOK {
		t.Fatalf("%s: status %d %s", op, code, body)
	}
	var got struct{ Results []map[string]any }
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Results) != len(cases) {
		t.Fatalf("%s %s: %d results for %d cases", op, key, len(got.Results), len(cases))
	}
	for i, c := range cases {
		for _, msg := range compareResult(t, s, paths, got.Results[i], c) {
			t.Errorf("%s %v %v: %s", op, c["note"], c["params"], msg)
		}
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

func compareResult(t *testing.T, s *httptest.Server, paths map[string]string, got, c map[string]any) []string {
	want := maps.Clone(c)
	for _, k := range []string{"value", "note", "params"} {
		delete(want, k)
	}
	got = maps.Clone(got)
	var msgs []string
	input, _ := c["value"].(string)
	if w, ok := want["image"].(map[string]any); ok {
		msgs = append(msgs, imagecheck.Image(got["image"], w, input)...)
		if m, ok := want["metadata"].(map[string]any); ok {
			msgs = append(msgs, compareMetadata(t, s, paths, got["image"], m)...)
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
		v, _ := got["quality"].(float64)
		if v < num(q["min"]) || v > num(q["max"]) {
			msgs = append(msgs, fmt.Sprintf("quality %v outside %v", got["quality"], q))
		}
		delete(want, "quality")
		delete(got, "quality")
	}
	if !reflect.DeepEqual(got, want) {
		msgs = append(msgs, fmt.Sprintf("\n got  %v\n want %v", got, want))
	}
	return msgs
}

func compareMetadata(t *testing.T, s *httptest.Server, paths map[string]string, img any, want map[string]any) []string {
	m, ok := img.(map[string]any)
	if !ok {
		return []string{"no image to read the metadata of"}
	}
	code, _, body := post(t, s.URL+paths["readMetadata"], map[string]any{"images": []any{m["data"]}})
	var res struct{ Results []map[string]any }
	if code != http.StatusOK || json.Unmarshal(body, &res) != nil || len(res.Results) != 1 {
		return []string{fmt.Sprintf("readMetadata: %d %s", code, body)}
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
			if !reflect.DeepEqual(g, w) {
				msgs = append(msgs, fmt.Sprintf("metadata %s:\n got  %v\n want %v", k, g, w))
			}
		}
	}
	return msgs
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
		code, ct, body := post(t, server().URL+c.path, c.body)
		var p map[string]any
		_ = json.Unmarshal(body, &p)
		if code != http.StatusBadRequest || ct != "application/problem+json" || p["code"] != gearkit.CodeInvalidRequest || p["retryable"] != false {
			t.Errorf("%s: %d %s %s", c.name, code, ct, body)
		}
	}
}

func TestConfiguredLimits(t *testing.T) {
	c, err := gearkit.ParseConfig([]byte(`{"limits":{"file_bytes":100,"pixels":10}}`))
	if err != nil {
		t.Fatal(err)
	}
	s := serverWith(t, dataDir(t), c)
	code, _, body := post(t, s.URL+"/metadata/read", map[string]any{"images": []any{png1, "iVBORw0KGgoAAAANSUhEUgAAAAQAAAAECAAAAACMmsGiAAAAEElEQVR4nGNsYGBgYGJAIQAJ5ACIUhZOXwAAAABJRU5ErkJggg=="}})
	if code != http.StatusOK || !strings.Contains(string(body), `"problems":[]`) || !strings.Contains(string(body), `"problems":["pixels"]`) {
		t.Errorf("1×1 within the limits and 4×4 over 10 pixels: %d %s", code, body)
	}
	big := make([]byte, 120)
	copy(big, "\x89PNG\r\n\x1a\n")
	code, _, body = post(t, s.URL+"/metadata/read", map[string]any{"images": []any{base64.StdEncoding.EncodeToString(big)}})
	if code != http.StatusOK || !strings.Contains(string(body), `"problems":["bytes"]`) {
		t.Errorf("120 bytes over 100: %d %s", code, body)
	}
	if _, err := gearkit.ParseConfig([]byte(`{"limits":{"pixels":0}}`)); err == nil {
		if _, _, err := New(dataDir(t), gearkit.Config{Raw: []byte(`{"limits":{"pixels":0}}`)}); err == nil {
			t.Error("a zero limit is accepted")
		}
	}
}

func TestColorWithoutLcms2(t *testing.T) {
	s := serverWith(t, t.TempDir(), gearkit.Config{})
	code, _, body := post(t, s.URL+"/color/convert", map[string]any{"images": []any{png1}, "to": "gray"})
	if code != http.StatusServiceUnavailable || !strings.Contains(string(body), gearkit.CodeDataMissing) {
		t.Errorf("without lcms2.wasm: %d %s", code, body)
	}
	code, _, _ = post(t, s.URL+"/transform", map[string]any{"images": []any{png1}})
	if code != http.StatusOK {
		t.Errorf("transform without lcms2.wasm: %d", code)
	}
}

func TestSVGWithoutResvg(t *testing.T) {
	s := serverWith(t, t.TempDir(), gearkit.Config{})
	svg := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="4" height="4"/>`))
	code, _, body := post(t, s.URL+"/convert", map[string]any{"images": []any{svg}, "output": map[string]any{"format": "png"}})
	if code != http.StatusOK || !strings.Contains(string(body), `"problems":["unsupported"]`) {
		t.Errorf("svg without resvg.wasm: %d %s", code, body)
	}
}

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}
