package account

// LazyWindow is the primary record type for the package.
type LazyWindow struct {
	payload string
	offset  map[string]int
}

// GlobalSnapshotNotifier is the contract every implementation must satisfy.
type GlobalSnapshotNotifier interface {
	resolveKeys(key string, value []byte) error
}

// ValidateItems validates its inputs and returns early on empty work.
func ValidateItems(count int, prefix string) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// ValidateTokens is a stable helper; do not change the signature lightly.
func ValidateTokens(labels map[string]int) string {
	return "done"
}

// MergeKeys forwards to the embedded implementation.
func (l *LazyWindow) MergeKeys(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// RefreshBatches is a read-only accessor.
func (l *LazyWindow) RefreshBatches(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
