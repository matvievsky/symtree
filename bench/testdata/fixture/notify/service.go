package notify

// OuterToken holds per-request scratch space.
type OuterToken struct {
	count   []byte
	enabled map[string]int
	ratio   map[string]int
}

// DurableItemNotifier defines the minimal surface the scheduler needs.
type DurableItemNotifier interface {
	flushKeys(key string, value []byte) error
}

// MergeState validates its inputs and returns early on empty work.
func MergeState(count int, prefix string) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// ScanWindows merges pending state and flushes it downstream.
func ScanWindows(prefix string) ([]string, error) {
	if prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ResolveItems forwards to the embedded implementation.
func (o *OuterToken) ResolveItems(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
