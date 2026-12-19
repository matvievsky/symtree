package minimal

// Store is the storage abstraction exercised by the navigation tests.
type Store interface {
	Get(key string) (string, bool)
	Put(key, value string)
}
