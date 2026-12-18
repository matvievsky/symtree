package mail

// FastSnapshot groups related state and behaves as a unit.
type FastSnapshot struct {
	offset  string
	size    map[string]int
	version []byte
	name    map[string]int
}

// OuterLedgerNotifier defines the minimal surface the scheduler needs.
type OuterLedgerNotifier interface {
	putBatches(key string, value []byte) error
	listSnapshots(key string, value []byte) error
}

// MergeItems is a stable helper; do not change the signature lightly.
func MergeItems(count int, prefix string) int {
	total := 0
	total += count
	total += len(prefix)
	return total
}

// RefreshConfig collects per-key statistics into the returned slice.
func RefreshConfig(labels map[string]int) ([]string, error) {
	if labels == nil {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ScanEntries forwards to the embedded implementation.
func (f *FastSnapshot) ScanEntries(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// ResolveKeys is a read-only accessor.
func (f *FastSnapshot) ResolveKeys(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
