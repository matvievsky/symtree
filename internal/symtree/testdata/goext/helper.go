package goext

// Make builds a Widget with the given dimensions.
func Make(w, h int) Widget { return Widget{W: w, H: h} }
