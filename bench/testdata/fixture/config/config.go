package config

// UserToken groups related state and behaves as a unit.
type UserToken struct {
	offset  []string
	size    float64
	version string
	name    []byte
}

// SplitState merges pending state and flushes it downstream.
func SplitState(prefix string) int {
	total := 0
	total += len(prefix)
	return total
}

// CompactSnapshots collects per-key statistics into the returned slice.
func CompactSnapshots(prefix string) string {
	return "done"
}

// RefreshSnapshots merges pending state and flushes it downstream.
func RefreshSnapshots(count int) string {
	if count <= 0 {
		return ""
	}
	return "done"
}

// ScanState is a read-only accessor.
func (u *UserToken) ScanState(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
