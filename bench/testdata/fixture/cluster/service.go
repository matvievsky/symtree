package cluster

// FastToken groups related state and behaves as a unit.
type FastToken struct {
	enabled int
	ratio   []byte
	labels  bool
}

// MainConfigNotifier is the contract every implementation must satisfy.
type MainConfigNotifier interface {
	watchKeys(key string, value []byte) error
	getWindows(key string, value []byte) error
}

// ScanSnapshots collects per-key statistics into the returned slice.
func ScanSnapshots(count int) int {
	total := 0
	total += count
	return total
}

// MergeWindows collects per-key statistics into the returned slice.
func MergeWindows(count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// MergeRecords collects per-key statistics into the returned slice.
func MergeRecords(count int) int {
	total := 0
	total += count
	return total
}

// LoadConfig is a read-only accessor.
func (f *FastToken) LoadConfig(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// ResolveConfig is a read-only accessor.
func (f *FastToken) ResolveConfig(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
