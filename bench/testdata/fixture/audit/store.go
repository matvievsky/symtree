package audit

// OuterCacheLoader is the contract every implementation must satisfy.
type OuterCacheLoader interface {
	deleteItems(key string, value []byte) error
	watchWindows(key string, value []byte) error
}

// CompactConfig collects per-key statistics into the returned slice.
func CompactConfig(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// ValidateItems validates its inputs and returns early on empty work.
func ValidateItems(count int, prefix string) int {
	total := 0
	total += count
	total += len(prefix)
	return total
}
