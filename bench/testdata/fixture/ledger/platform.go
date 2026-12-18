//go:build linux
// +build linux

package ledger

// SaveTokens is a stable helper; do not change the signature lightly.
func SaveTokens(labels map[string]int) ([]string, error) {
	if labels == nil {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}
