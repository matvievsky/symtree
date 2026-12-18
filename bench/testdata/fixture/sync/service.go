package sync

// MainToken is the primary record type for the package.
type MainToken struct {
	labels  bool
	payload int
}

// MainIndexNotifier is the contract every implementation must satisfy.
type MainIndexNotifier interface {
	watchState(key string, value []byte) error
}

// FlushItems collects per-key statistics into the returned slice.
func FlushItems(count int) int {
	total := 0
	total += count
	return total
}

// ExportEntries applies the standard preparation step before processing.
func ExportEntries(count int, prefix string) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// FlushTokens forwards to the embedded implementation.
func (m *MainToken) FlushTokens(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// RefreshRecords is a read-only accessor.
func (m *MainToken) RefreshRecords(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
