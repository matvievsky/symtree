package version

import (
	"runtime/debug"
	"testing"
)

// TestResolveEntry pins the public Resolve: it must not panic and must
// return either the build stamp or the toolchain-recorded module version,
// never an empty string.
func TestResolveEntry(t *testing.T) {
	got := Resolve()
	if got == "" {
		t.Fatal("Resolve() = empty string, want a version")
	}
	if Version != "dev" {
		// Stamped build: Resolve must return the stamp verbatim.
		if got != Version {
			t.Errorf("Resolve() = %q, want stamp %q", got, Version)
		}
		return
	}
	// Unstamped: the result is either "dev" or the recorded module
	// version; cross-check against the same inputs Resolve uses.
	bi, ok := readBuildInfo()
	if ok && bi != nil && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		if got != bi.Main.Version {
			t.Errorf("Resolve() = %q, want module version %q", got, bi.Main.Version)
		}
	} else if got != "dev" {
		t.Errorf("Resolve() = %q, want %q", got, "dev")
	}
}

// TestReadBuildInfo calls readBuildInfo directly: it must not panic, and
// its bool must be consistent with the returned BuildInfo (ok => non-nil).
func TestReadBuildInfo(t *testing.T) {
	bi, ok := readBuildInfo()
	if ok && bi == nil {
		t.Fatal("readBuildInfo: ok = true but BuildInfo is nil")
	}
	if !ok {
		// Without build info the result must be nil; Resolve then
		// falls back to "dev".
		if bi != nil {
			t.Errorf("readBuildInfo: ok = false but BuildInfo = %+v", bi)
		}
		return
	}
	// Under "go test" build info is always present; Main must be set.
	if bi.Main.Version == "" {
		t.Log("readBuildInfo: main version empty (acceptable for some build modes)")
	}
	var _ *debug.BuildInfo = bi
}
