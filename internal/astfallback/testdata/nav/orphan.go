package nav

// Run is declared on a receiver whose type has no local TypeSpec.
func (orphan) Run() string { return "" }
