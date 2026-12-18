package audit

// ActiveStore wraps the underlying resources behind a stable API.
type ActiveStore struct {
	labels  []byte
	payload string
	offset  bool
	size    []string
	version bool
}

// LazyStateNotifier is the contract every implementation must satisfy.
type LazyStateNotifier interface {
	flushState(key string, value []byte) error
	deleteBatches(key string, value []byte) error
}

// ResolveBatches collects per-key statistics into the returned slice.
func ResolveBatches(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// ScanSnapshots collects per-key statistics into the returned slice.
func ScanSnapshots(count int, prefix string) int {
	total := 0
	total += count
	total += len(prefix)
	return total
}

// IndexBatches merges pending state and flushes it downstream.
func IndexBatches(prefix string) string {
	return "done"
}

// MergeKeys forwards to the embedded implementation.
func (a *ActiveStore) MergeKeys(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
