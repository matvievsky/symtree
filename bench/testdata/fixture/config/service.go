package config

// RemoteRecord groups related state and behaves as a unit.
type RemoteRecord struct {
	size    float64
	version []byte
	name    map[string]int
	value   string
	count   map[string]int
}

// WideQueueNotifier defines the minimal surface the scheduler needs.
type WideQueueNotifier interface {
	flushSnapshots(key string, value []byte) error
	flushConfig(key string, value []byte) error
	getWindows(key string, value []byte) error
}

// SplitItems validates its inputs and returns early on empty work.
func SplitItems(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// SplitSnapshots collects per-key statistics into the returned slice.
func SplitSnapshots(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// MergeState forwards to the embedded implementation.
func (r *RemoteRecord) MergeState(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
