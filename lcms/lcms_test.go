package lcms_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/image"
	"github.com/ZhijieGears/image/lcms"
)

func engine(t *testing.T) *lcms.Engine {
	t.Helper()
	dir := t.TempDir()
	if err := datapack.Install(dir, image.Manifest); err != nil {
		t.Fatal(err)
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "lcms2.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	e, err := lcms.New(wasm, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close(context.Background()) })
	return e
}

func TestTransformReturnsAtItsDeadline(t *testing.T) {
	e := engine(t)
	srgb, err := e.Builtin(context.Background(), lcms.SRGB)
	if err != nil {
		t.Fatal(err)
	}
	adobe, err := e.Builtin(context.Background(), lcms.AdobeRGB)
	if err != nil {
		t.Fatal(err)
	}
	transform := func(ctx context.Context, pix []byte) ([]byte, error) {
		return e.Transform(ctx, srgb, adobe, lcms.RGBA, lcms.RGBA, pix, len(pix)/4, 0, 0)
	}
	small := []byte{200, 100, 50, 255}
	want, err := transform(context.Background(), small)
	if err != nil {
		t.Fatal(err)
	}
	expired, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	if _, err := transform(expired, small); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("transform past the deadline: %v, want context.DeadlineExceeded", err)
	}
	if got, err := transform(context.Background(), small); err != nil || string(got) != string(want) {
		t.Fatalf("transform after an expired deadline: %v %v, want %v", got, err, want)
	}
	// Random pixels miss the one-pixel cache of Little CMS 2.20 (src/cmsxform.c, CachedXFORM), so every pixel goes
	// through the whole pipeline; 4,000,000 of them take about 0.6 s (measured on the development machine, wazero v1.12.0).
	rng := rand.New(rand.NewPCG(1, 2))
	long := make([]byte, 4*4_000_000)
	for i := range long {
		long[i] = byte(rng.Uint32())
	}
	start := time.Now()
	if _, err := transform(context.Background(), long); err != nil {
		t.Fatal(err)
	}
	whole := time.Since(start)
	t.Logf("a whole transform of the noise took %v", whole)
	ctx, cancel := context.WithTimeout(context.Background(), whole/20)
	defer cancel()
	start = time.Now()
	if _, err := transform(ctx, long); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("transform of %v under a deadline of %v: %v, want context.DeadlineExceeded", whole, whole/20, err)
	}
	if took := time.Since(start); took > whole/2 {
		t.Errorf("the transform returned after %v under a deadline of %v; a whole transform takes %v", took, whole/20, whole)
	}
	if got, err := transform(context.Background(), small); err != nil || string(got) != string(want) {
		t.Errorf("transform after one past its deadline: %v %v, want %v", got, err, want)
	}
}
