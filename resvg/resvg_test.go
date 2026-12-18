package resvg_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/ZhijieGears/image"
	"github.com/ZhijieGears/image/resvg"
)

func renderer(t *testing.T) *resvg.Renderer {
	t.Helper()
	dir := t.TempDir()
	if err := datapack.Install(dir, image.Manifest); err != nil {
		t.Fatal(err)
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "resvg.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := resvg.New(wasm, goregular.TTF, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	return r
}

// blurred is a document whose rendering at 1000 by 1000 pixels takes about 0.94 s (measured on the development machine,
// resvg 0.50.0 in wazero v1.12.0).
const blurred = `<svg xmlns="http://www.w3.org/2000/svg" width="1000" height="1000">` +
	`<filter id="b"><feGaussianBlur stdDeviation="30"/></filter>` +
	`<g filter="url(#b)"><rect width="500" height="500" fill="red"/><circle cx="700" cy="700" r="250" fill="blue"/></g></svg>`

func TestRenderReturnsAtItsDeadline(t *testing.T) {
	r := renderer(t)
	small := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="2" height="2"><rect width="2" height="2" fill="red"/></svg>`)
	render := func(ctx context.Context, doc []byte, side int) ([]byte, error) { return r.Render(ctx, doc, side, side) }
	want, err := render(context.Background(), small, 2)
	if err != nil {
		t.Fatal(err)
	}
	expired, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	if _, err := render(expired, small, 2); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("render past the deadline: %v, want context.DeadlineExceeded", err)
	}
	if _, _, err := r.Size(expired, small); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("size past the deadline: %v, want context.DeadlineExceeded", err)
	}
	if got, err := render(context.Background(), small, 2); err != nil || string(got) != string(want) {
		t.Fatalf("render after an expired deadline: %v %v, want %v", got, err, want)
	}
	long := []byte(blurred)
	start := time.Now()
	if _, err := render(context.Background(), long, 1000); err != nil {
		t.Fatal(err)
	}
	whole := time.Since(start)
	t.Logf("a whole render of the blurred document took %v", whole)
	ctx, cancel := context.WithTimeout(context.Background(), whole/20)
	defer cancel()
	start = time.Now()
	if _, err := render(ctx, long, 1000); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("render of %v under a deadline of %v: %v, want context.DeadlineExceeded", whole, whole/20, err)
	}
	if took := time.Since(start); took > whole/2 {
		t.Errorf("the render returned after %v under a deadline of %v; a whole render takes %v", took, whole/20, whole)
	}
	if got, err := render(context.Background(), small, 2); err != nil || string(got) != string(want) {
		t.Errorf("render after one past its deadline: %v %v, want %v", got, err, want)
	}
}
