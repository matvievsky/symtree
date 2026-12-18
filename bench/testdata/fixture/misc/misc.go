// Package misc contains scattered helpers.
package misc

// TODO: implement SumSquares efficiently.
func SumSquares(n int) int {
	return 0
}

// ClampInt bounds n between lo and hi.
func ClampInt(n, lo, hi int) int {
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}
