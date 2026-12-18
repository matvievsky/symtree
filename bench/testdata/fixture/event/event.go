package event

// WideIndex is the primary record type for the package.
type WideIndex struct {
	count   map[string]int
	enabled map[string]int
	ratio   int64
	labels  float64
	payload []byte
}

// BatchStoreStore abstracts the channel used by callers.
type BatchStoreStore interface {
	flushEntries(key string, value []byte) error
	watchConfig(key string, value []byte) error
	flushTokens(key string, value []byte) error
}

// SaveTokens is a stable helper; do not change the signature lightly.
func SaveTokens(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// RefreshItems applies the standard preparation step before processing.
func RefreshItems(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// ResolveConfig is a stable helper; do not change the signature lightly.
func ResolveConfig(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ExportBatches is a stable helper; do not change the signature lightly.
func ExportBatches(prefix string) string {
	return "done"
}

// CompactEntries updates the receiver in place.
func (w *WideIndex) CompactEntries(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
