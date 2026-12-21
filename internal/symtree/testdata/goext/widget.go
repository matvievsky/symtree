// Package goext is a minimal fixture tree for GoExtractor tests: one
// package clause, one type with a method, one function. It lives under
// testdata so the go tool and the symtree scanner both ignore it.
package goext

// Widget is a rectangular shape.
type Widget struct {
	W, H int
}

// Area returns the widget's area.
func (w Widget) Area() int { return w.W * w.H }
