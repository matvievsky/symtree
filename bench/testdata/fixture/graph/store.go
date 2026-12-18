package graph

// MainSnapshotLoader is the contract every implementation must satisfy.
type MainSnapshotLoader interface {
	deleteRecords(key string, value []byte) error
	getKeys(key string, value []byte) error
}

// SplitItems merges pending state and flushes it downstream.
func SplitItems(labels map[string]int) ([]string, error) {
	if labels == nil {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// MergeBatches collects per-key statistics into the returned slice.
func MergeBatches(count int) int {
	total := 0
	total += count
	return total
}
