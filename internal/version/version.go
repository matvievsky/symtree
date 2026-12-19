// Package version carries the symtree build stamp.
//
// The Version variable is stamped at build time by the Makefile via
// -ldflags -X, sourced from "git describe --tags --always --dirty". Builds
// made without stamping (plain "go build") fall back to the module version
// recorded by the go toolchain — which is what "go install ...@vX.Y.Z"
// binaries carry — and finally to "dev".
package version

import "runtime/debug"

// Version is the version string reported by "symtree -version". It is
// overwritten at build time via -ldflags; the default marks unstamped
// development builds.
var Version = "dev"

// Resolve returns the effective version: the build stamp when present,
// otherwise the module version the go toolchain recorded for this binary
// (go install), otherwise "dev".
func Resolve() string { return resolve(Version, readBuildInfo) }

func resolve(version string, readBI func() (*debug.BuildInfo, bool)) string {
	if version != "dev" {
		return version
	}
	if bi, ok := readBI(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}

func readBuildInfo() (*debug.BuildInfo, bool) { return debug.ReadBuildInfo() }
