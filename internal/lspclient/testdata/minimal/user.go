package minimal

// Load reads a key through any Store.
func Load(s Store, key string) (string, bool) {
	return s.Get(key)
}
