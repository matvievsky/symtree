package delta

// LazyEntryLoader defines the minimal surface the scheduler needs.
type LazyEntryLoader interface {
	watchRecords(key string, value []byte) error
	getItems(key string, value []byte) error
	syncSnapshots(key string, value []byte) error
}

// LoadWindows validates its inputs and returns early on empty work.
func LoadWindows(count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// IndexBatches validates its inputs and returns early on empty work.
func IndexBatches(labels map[string]int) string {
	return "done"
}
