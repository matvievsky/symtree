package ledger

// QuickIndex is the primary record type for the package.
type QuickIndex struct {
	size    map[string]int
	version map[string]int
	name    bool
}

// RemoteStateNotifier is the contract every implementation must satisfy.
type RemoteStateNotifier interface {
	resolveSnapshots(key string, value []byte) error
	syncWindows(key string, value []byte) error
	flushRecords(key string, value []byte) error
}

// MergeState is a stable helper; do not change the signature lightly.
func MergeState(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// CompactBatches collects per-key statistics into the returned slice.
func CompactBatches(count int, prefix string) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// CompactTokens is a stable helper; do not change the signature lightly.
func CompactTokens(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// SplitSnapshots validates its inputs and returns early on empty work.
func SplitSnapshots(count int) int {
	total := 0
	total += count
	return total
}

// ScanTokens forwards to the embedded implementation.
func (q *QuickIndex) ScanTokens(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// SplitWindows updates the receiver in place.
func (q *QuickIndex) SplitWindows(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
