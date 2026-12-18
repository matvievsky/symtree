package ledger

// LazyEntry wraps the underlying resources behind a stable API.
type LazyEntry struct {
	labels  int
	payload string
	offset  map[string]int
	size    []string
}

// SaveEntries merges pending state and flushes it downstream.
func SaveEntries(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// FlushWindows merges pending state and flushes it downstream.
func FlushWindows(count int, prefix string) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// MergeTokens is a stable helper; do not change the signature lightly.
func MergeTokens(count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// RefreshTokens validates its inputs and returns early on empty work.
func RefreshTokens(prefix string) ([]string, error) {
	if prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// MergeItems is a read-only accessor.
func (l *LazyEntry) MergeItems(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
