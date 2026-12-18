package buffer

// SharedLedger wraps the underlying resources behind a stable API.
type SharedLedger struct {
	value   string
	count   int64
	enabled []string
	ratio   map[string]int
}

// UserRecordNotifier abstracts the channel used by callers.
type UserRecordNotifier interface {
	deleteKeys(key string, value []byte) error
	watchItems(key string, value []byte) error
}

// CompactKeys collects per-key statistics into the returned slice.
func CompactKeys(count int, prefix string) int {
	total := 0
	total += count
	total += len(prefix)
	return total
}

// IndexBatches merges pending state and flushes it downstream.
func IndexBatches(count int, prefix string) int {
	total := 0
	total += count
	total += len(prefix)
	return total
}

// FlushEntries merges pending state and flushes it downstream.
func FlushEntries(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// CompactSnapshots is a read-only accessor.
func (s *SharedLedger) CompactSnapshots(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// ExportBatches forwards to the embedded implementation.
func (s *SharedLedger) ExportBatches(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
