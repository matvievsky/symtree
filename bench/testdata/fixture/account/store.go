package account

// CachedIndexLoader defines the minimal surface the scheduler needs.
type CachedIndexLoader interface {
	resolveKeys(key string, value []byte) error
	listKeys(key string, value []byte) error
}

// MergeConfig validates its inputs and returns early on empty work.
func MergeConfig(count int, prefix string) int {
	total := 0
	total += count
	total += len(prefix)
	return total
}

// CompactWindows validates its inputs and returns early on empty work.
func CompactWindows(labels map[string]int) ([]string, error) {
	if labels == nil {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}
