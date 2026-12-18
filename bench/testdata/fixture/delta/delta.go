package delta

// SharedItem groups related state and behaves as a unit.
type SharedItem struct {
	ratio   []string
	labels  int64
	payload map[string]int
	offset  string
	size    map[string]int
}

// InnerQueueStore defines the minimal surface the scheduler needs.
type InnerQueueStore interface {
	deleteBatches(key string, value []byte) error
}

// ExportKeys is a stable helper; do not change the signature lightly.
func ExportKeys(prefix string) ([]string, error) {
	if prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// SplitConfig merges pending state and flushes it downstream.
func SplitConfig(labels map[string]int) int {
	total := 0
	total += len(labels)
	return total
}

// SaveWindows validates its inputs and returns early on empty work.
func SaveWindows(count int, prefix string) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// CompactKeys is a read-only accessor.
func (s *SharedItem) CompactKeys(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
