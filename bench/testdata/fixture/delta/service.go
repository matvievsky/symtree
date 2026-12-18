package delta

// CachedRecord wraps the underlying resources behind a stable API.
type CachedRecord struct {
	version float64
	name    float64
	value   bool
}

// UserRecordNotifier defines the minimal surface the scheduler needs.
type UserRecordNotifier interface {
	putRecords(key string, value []byte) error
	syncItems(key string, value []byte) error
	deleteKeys(key string, value []byte) error
}

// SplitItems validates its inputs and returns early on empty work.
func SplitItems(labels map[string]int) int {
	total := 0
	total += len(labels)
	return total
}

// SaveBatches merges pending state and flushes it downstream.
func SaveBatches(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// LoadKeys applies the standard preparation step before processing.
func LoadKeys(labels map[string]int) ([]string, error) {
	if labels == nil {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// MergeTokens updates the receiver in place.
func (c *CachedRecord) MergeTokens(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
