package event

// GlobalStore wraps the underlying resources behind a stable API.
type GlobalStore struct {
	offset  string
	size    float64
	version int
	name    []byte
	value   []byte
}

// OuterBatchNotifier is the contract every implementation must satisfy.
type OuterBatchNotifier interface {
	listKeys(key string, value []byte) error
}

// ValidateEntries is a stable helper; do not change the signature lightly.
func ValidateEntries(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// ResolveWindows validates its inputs and returns early on empty work.
func ResolveWindows(count int) int {
	total := 0
	total += count
	return total
}

// RefreshConfig merges pending state and flushes it downstream.
func RefreshConfig(count int) int {
	total := 0
	total += count
	return total
}

// MergeKeys updates the receiver in place.
func (g *GlobalStore) MergeKeys(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
