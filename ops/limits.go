package ops

import (
	"encoding/json"
	"fmt"
)

// Limits bound what one image may cost; the contract's description gives their meaning and defaults.
type Limits struct {
	FileBytes int `json:"file_bytes"`
	Pixels    int `json:"pixels"`
	Side      int `json:"side"`
	Pages     int `json:"pages"`
}

func DefaultLimits() Limits {
	return Limits{FileBytes: 52428800, Pixels: 100000000, Side: 65535, Pages: 100}
}

// ParseLimits reads the limits object of the Gear's configuration over the defaults.
func ParseLimits(raw json.RawMessage) (Limits, error) {
	l := DefaultLimits()
	if len(raw) == 0 {
		return l, nil
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return l, fmt.Errorf("config limits: %w", err)
	}
	if l.FileBytes < 1 || l.Pixels < 1 || l.Side < 1 || l.Pages < 1 {
		return l, fmt.Errorf("config limits: every limit must be at least 1: %+v", l)
	}
	return l, nil
}

// Size checks a declared picture size against the limits.
func (l Limits) Size(w, h int) *Problem {
	if w <= 0 || h <= 0 {
		return problem(ProblemCorrupt, fmt.Sprintf("declared size %dx%d", w, h))
	}
	if w > l.Side || h > l.Side || w > l.Pixels/h {
		return problem(ProblemPixels, fmt.Sprintf("%dx%d is over the limits (%d pixels, side %d)", w, h, l.Pixels, l.Side))
	}
	return nil
}

// u32 converts a length or offset within one file or request; the contract's maxLength (70000000 characters of
// base64) and limits.file_bytes keep them far under 4 GiB.
func u32(n int) uint32 { return uint32(n) } //nolint:gosec // see the comment above
