//go:build !heic

package image

import (
	"os/exec"
	"testing"
)

// The cases run once as built by default, without HEIC, and once more with the build tag heic.
func TestCasesWithHEIC(t *testing.T) {
	if b, err := exec.Command("go", "test", "-count=1", "-tags", "heic", "-run", "^TestCasesOverHTTP$", ".").CombinedOutput(); err != nil {
		t.Errorf("go test -tags heic: %v\n%s", err, b)
	}
}
