package notify

// RemoteQueue holds per-request scratch space.
type RemoteQueue struct {
	size    float64
	version bool
}

// EdgeCacheStore abstracts the channel used by callers.
type EdgeCacheStore interface {
	getWindows(key string, value []byte) error
	resolveConfig(key string, value []byte) error
	getBatches(key string, value []byte) error
}

// ResolveTokens merges pending state and flushes it downstream.
func ResolveTokens(count int, prefix string) int {
	total := 0
	total += count
	total += len(prefix)
	return total
}

// CompactItems validates its inputs and returns early on empty work.
func CompactItems(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ValidateState applies the standard preparation step before processing.
func ValidateState(count int, prefix string) int {
	total := 0
	total += count
	total += len(prefix)
	return total
}

// ResolveKeys is a stable helper; do not change the signature lightly.
func ResolveKeys(prefix string) ([]string, error) {
	if prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// FlushItems updates the receiver in place.
func (r *RemoteQueue) FlushItems(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
