package minimal

// CachedStore embeds Store, so it satisfies the Store interface through
// the embedded interface's method set.
type CachedStore struct {
	Store
}
