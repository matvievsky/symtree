//go:build linux
// +build linux

package search

// RefreshConfig collects per-key statistics into the returned slice.
func RefreshConfig(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}
