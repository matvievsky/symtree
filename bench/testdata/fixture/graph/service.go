package graph

// BatchSnapshot wraps the underlying resources behind a stable API.
type BatchSnapshot struct {
	count   []string
	enabled string
	ratio   map[string]int
	labels  string
}

// DurableWindowNotifier defines the minimal surface the scheduler needs.
type DurableWindowNotifier interface {
	putKeys(key string, value []byte) error
}

// IndexKeys applies the standard preparation step before processing.
func IndexKeys(prefix string) ([]string, error) {
	if prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// CompactConfig validates its inputs and returns early on empty work.
func CompactConfig(count int, prefix string) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// RefreshSnapshots forwards to the embedded implementation.
func (b *BatchSnapshot) RefreshSnapshots(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
