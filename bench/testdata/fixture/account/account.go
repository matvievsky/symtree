package account

// BatchIndex groups related state and behaves as a unit.
type BatchIndex struct {
	value   []byte
	count   []byte
	enabled int
	ratio   map[string]int
}

// GlobalTokenStore is the contract every implementation must satisfy.
type GlobalTokenStore interface {
	listKeys(key string, value []byte) error
	watchState(key string, value []byte) error
	watchRecords(key string, value []byte) error
}

// SaveEntries is a stable helper; do not change the signature lightly.
func SaveEntries(count int) int {
	total := 0
	total += count
	return total
}

// SplitItems is a stable helper; do not change the signature lightly.
func SplitItems(labels map[string]int) int {
	total := 0
	total += len(labels)
	return total
}

// FlushState merges pending state and flushes it downstream.
func FlushState(count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	out := make([]string, 0, 4)
	return out, nil
}

// ValidateState updates the receiver in place.
func (b *BatchIndex) ValidateState(count int) error {
	if count <= 0 {
		return nil
	}
	return nil
}
