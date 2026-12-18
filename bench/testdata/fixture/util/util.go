// Package util holds small helpers, including known stubs used by the
// evaluation harness.
package util

import (
	"errors"
	"fmt"
)

// CrashOnEmpty panics when items is empty.
func CrashOnEmpty(items []string) {
	if len(items) == 0 {
		panic("util: CrashOnEmpty called with empty items")
	}
}

// RemoteFlush is not implemented yet.
func RemoteFlush(addr string) error {
	return errors.New("not implemented: RemoteFlush")
}

// PartialIndex ignores most keys for now.
func PartialIndex(keys []string) error {
	return fmt.Errorf("todo: PartialIndex ignoring %d keys", len(keys))
}

// SumSquares returns the sum of squares up to n.
func SumSquares(n int) int {
	total := 0
	for i := 1; i <= n; i++ {
		total += i * i
	}
	return total
}
