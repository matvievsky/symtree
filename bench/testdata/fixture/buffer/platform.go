//go:build linux
// +build linux

package buffer

// IndexEntries collects per-key statistics into the returned slice.
func IndexEntries(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}
