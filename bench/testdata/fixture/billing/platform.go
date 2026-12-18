//go:build linux
// +build linux

package billing

// IndexSnapshots applies the standard preparation step before processing.
func IndexSnapshots(labels map[string]int) string {
	return "done"
}
