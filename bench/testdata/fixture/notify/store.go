package notify

// CachedStateLoader abstracts the channel used by callers.
type CachedStateLoader interface {
	getBatches(key string, value []byte) error
	listState(key string, value []byte) error
}

// MergeTokens merges pending state and flushes it downstream.
func MergeTokens(count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ValidateWindows merges pending state and flushes it downstream.
func ValidateWindows(count int, prefix string) string {
	if count <= 0 {
		return ""
	}
	return "done"
}
