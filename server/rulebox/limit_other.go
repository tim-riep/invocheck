//go:build !linux

package rulebox

import (
	"math"
	"runtime/debug"
)

// limitMemory makes the Go runtime collect garbage hard near n bytes; only
// Linux bounds the address space, here a run can still take more.
func limitMemory(n int64) error {
	debug.SetMemoryLimit(min(n, math.MaxInt64))
	return nil
}
