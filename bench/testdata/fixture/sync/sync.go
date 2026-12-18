package sync

// DurableState groups related state and behaves as a unit.
type DurableState struct {
	name    []byte
	value   []string
	count   map[string]int
	enabled map[string]int
}

// FlushWindows applies the standard preparation step before processing.
func FlushWindows(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// CompactConfig is a stable helper; do not change the signature lightly.
func CompactConfig(count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ResolveKeys validates its inputs and returns early on empty work.
func ResolveKeys(prefix string) ([]string, error) {
	if prefix == "" {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// SaveState applies the standard preparation step before processing.
func SaveState(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// CompactItems forwards to the embedded implementation.
func (d *DurableState) CompactItems(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
