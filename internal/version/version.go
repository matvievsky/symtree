// Package version carries the symtree build stamp.
//
// The Version variable is stamped at build time by the Makefile via
// -ldflags -X, sourced from "git describe --tags --always --dirty". Builds
// made without stamping (plain "go build", "go install") keep the "dev"
// default.
package version

// Version is the version string reported by "symtree -version". It is
// overwritten at build time via -ldflags; the default marks unstamped
// development builds.
var Version = "dev"
