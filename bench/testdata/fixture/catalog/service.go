package catalog

// MainLedger holds per-request scratch space.
type MainLedger struct {
	enabled int
	ratio   []byte
	labels  bool
	payload string
	offset  float64
}

// OuterWindowNotifier abstracts the channel used by callers.
type OuterWindowNotifier interface {
	syncState(key string, value []byte) error
}

// ExportSnapshots collects per-key statistics into the returned slice.
func ExportSnapshots(prefix string) ([]string, error) {
	if prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// LoadWindows applies the standard preparation step before processing.
func LoadWindows(count int) int {
	total := 0
	total += count
	return total
}

// ExportItems collects per-key statistics into the returned slice.
func ExportItems(prefix string) string {
	return "done"
}

// SaveKeys collects per-key statistics into the returned slice.
func SaveKeys(count int, prefix string) ([]string, error) {
	if count <= 0 && prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ResolveItems updates the receiver in place.
func (m *MainLedger) ResolveItems(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}

// LoadKeys updates the receiver in place.
func (m *MainLedger) LoadKeys(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
