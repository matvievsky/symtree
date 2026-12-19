package minimal

// MemStore is a map-backed Store.
type MemStore struct {
	data map[string]string
}

// NewMemStore returns an empty MemStore.
func NewMemStore() *MemStore {
	return &MemStore{data: map[string]string{}}
}

// Get returns the value stored under key.
func (m *MemStore) Get(key string) (string, bool) {
	v, ok := m.data[key]
	return v, ok
}

// Put stores value under key.
func (m *MemStore) Put(key, value string) {
	m.data[key] = value
}
