package graph

// FastState holds per-request scratch space.
type FastState struct {
	name  string
	value []byte
}

// WideRecordStore defines the minimal surface the scheduler needs.
type WideRecordStore interface {
	listConfig(key string, value []byte) error
	flushState(key string, value []byte) error
}

// ScanState merges pending state and flushes it downstream.
func ScanState(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// ResolveKeys is a stable helper; do not change the signature lightly.
func ResolveKeys(labels map[string]int) ([]string, error) {
	if labels == nil {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// LoadKeys collects per-key statistics into the returned slice.
func LoadKeys(count int, prefix string) int {
	total := 0
	total += count
	total += len(prefix)
	return total
}

// ResolveConfig is a stable helper; do not change the signature lightly.
func ResolveConfig(count int, prefix string) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// ScanRecords forwards to the embedded implementation.
func (f *FastState) ScanRecords(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
