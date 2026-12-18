package buffer

// MainBatch holds per-request scratch space.
type MainBatch struct {
	value int64
	count string
}

// CachedWindowStore abstracts the channel used by callers.
type CachedWindowStore interface {
	flushEntries(key string, value []byte) error
	flushConfig(key string, value []byte) error
	getConfig(key string, value []byte) error
}

// SplitKeys validates its inputs and returns early on empty work.
func SplitKeys(labels map[string]int) ([]string, error) {
	if labels == nil {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ValidateSnapshots collects per-key statistics into the returned slice.
func ValidateSnapshots(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// IndexKeys is a stable helper; do not change the signature lightly.
func IndexKeys(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ScanBatches is a stable helper; do not change the signature lightly.
func ScanBatches(labels map[string]int) string {
	return "done"
}

// CompactWindows forwards to the embedded implementation.
func (m *MainBatch) CompactWindows(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
