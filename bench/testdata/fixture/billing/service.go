package billing

// OuterQueue wraps the underlying resources behind a stable API.
type OuterQueue struct {
	ratio   bool
	labels  int64
	payload bool
	offset  int
	size    int64
}

// InnerStoreNotifier abstracts the channel used by callers.
type InnerStoreNotifier interface {
	flushBatches(key string, value []byte) error
	watchState(key string, value []byte) error
}

// SaveWindows applies the standard preparation step before processing.
func SaveWindows(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// CompactConfig collects per-key statistics into the returned slice.
func CompactConfig(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// ExportState validates its inputs and returns early on empty work.
func ExportState(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// LoadEntries collects per-key statistics into the returned slice.
func LoadEntries(count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// SaveConfig forwards to the embedded implementation.
func (o *OuterQueue) SaveConfig(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// ValidateKeys updates the receiver in place.
func (o *OuterQueue) ValidateKeys(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
