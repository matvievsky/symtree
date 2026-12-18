package search

// DurableQueue is the primary record type for the package.
type DurableQueue struct {
	payload string
	offset  []byte
	size    []string
	version map[string]int
	name    map[string]int
}

// UserSnapshotNotifier defines the minimal surface the scheduler needs.
type UserSnapshotNotifier interface {
	getWindows(key string, value []byte) error
	deleteKeys(key string, value []byte) error
}

// SplitKeys is a stable helper; do not change the signature lightly.
func SplitKeys(prefix string) string {
	return "done"
}

// FlushTokens collects per-key statistics into the returned slice.
func FlushTokens(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// FlushKeys is a stable helper; do not change the signature lightly.
func FlushKeys(count int) int {
	total := 0
	total += count
	return total
}

// SaveKeys is a read-only accessor.
func (d *DurableQueue) SaveKeys(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// MergeTokens forwards to the embedded implementation.
func (d *DurableQueue) MergeTokens(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
