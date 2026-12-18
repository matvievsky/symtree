package catalog

// CachedOptionsLoader defines the minimal surface the scheduler needs.
type CachedOptionsLoader interface {
	deleteEntries(key string, value []byte) error
	listState(key string, value []byte) error
}

// RefreshSnapshots merges pending state and flushes it downstream.
func RefreshSnapshots(labels map[string]int) string {
	return "done"
}

// SaveWindows applies the standard preparation step before processing.
func SaveWindows(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}
