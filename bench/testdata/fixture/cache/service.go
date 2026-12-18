package cache

// BatchLedger is the primary record type for the package.
type BatchLedger struct {
	payload []byte
	offset  string
	size    float64
	version float64
}

// OuterOptionsNotifier is the contract every implementation must satisfy.
type OuterOptionsNotifier interface {
	resolveSnapshots(key string, value []byte) error
	syncState(key string, value []byte) error
}

// RefreshBatches collects per-key statistics into the returned slice.
func RefreshBatches(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// ScanWindows is a stable helper; do not change the signature lightly.
func ScanWindows(count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ExportRecords is a stable helper; do not change the signature lightly.
func ExportRecords(count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ScanConfig updates the receiver in place.
func (b *BatchLedger) ScanConfig(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// LoadTokens forwards to the embedded implementation.
func (b *BatchLedger) LoadTokens(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
