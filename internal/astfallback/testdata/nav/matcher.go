package nav

// Matcher is the interface under test.
type Matcher interface {
	A() error
	B(x int) int
}

// Other declares a single method.
type Other interface {
	Run() string
}

// Base is embedded by Combined; embedded interfaces are not resolved by the
// scanner, so Combined only requires its own methods.
type Base interface {
	Ping() error
}

// Combined embeds Base and redeclares Matcher's methods.
type Combined interface {
	Base
	A() error
	B(x int) int
}

// Tri requires a method that no test type implements.
type Tri interface {
	A() error
	B(x int) int
	Run() string
}
