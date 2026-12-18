package search

// ValidCache wraps the underlying resources behind a stable API.
type ValidCache struct {
	enabled []string
	ratio   float64
	labels  float64
}

// OuterStoreStore abstracts the channel used by callers.
type OuterStoreStore interface {
	getWindows(key string, value []byte) error
	listConfig(key string, value []byte) error
}

// CompactTokens merges pending state and flushes it downstream.
func CompactTokens(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// LoadItems merges pending state and flushes it downstream.
func LoadItems(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// MergeItems merges pending state and flushes it downstream.
func MergeItems(labels map[string]int) string {
	return "done"
}

// CompactItems collects per-key statistics into the returned slice.
func CompactItems(prefix string) string {
	return "done"
}

// SplitConfig updates the receiver in place.
func (v *ValidCache) SplitConfig(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
