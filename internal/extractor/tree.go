package extractor

// Total returns the number of symbols across all packages.
func (t *Tree) Total() int {
	n := 0
	for _, p := range t.Packages {
		n += len(p.Symbols)
	}
	return n
}

// Lookup returns the symbols for one package path, or nil.
func (t *Tree) Lookup(pkgPath string) []Symbol {
	for _, p := range t.Packages {
		if p.Path == pkgPath {
			return p.Symbols
		}
	}
	return nil
}

// PackagePaths returns the package paths in render order.
func (t *Tree) PackagePaths() []string {
	out := make([]string, 0, len(t.Packages))
	for _, p := range t.Packages {
		out = append(out, p.Path)
	}
	return out
}
