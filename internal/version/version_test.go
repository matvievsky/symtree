package version

import (
	"runtime/debug"
	"testing"
)

// TestVersionDefault pins the unstamped default: without -ldflags the
// binary must report "dev", never an empty string.
func TestVersionDefault(t *testing.T) {
	if Version != "dev" {
		t.Fatalf("Version = %q, want %q (unstamped default)", Version, "dev")
	}
}

// TestResolve pins the fallback order: build stamp first, then the go
// toolchain's module version (go install), then "dev".
func TestResolve(t *testing.T) {
	stamped := func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: "v9.9.9"}}, true
	}
	devel := func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true
	}
	none := func() (*debug.BuildInfo, bool) { return nil, false }

	tests := []struct {
		name    string
		version string
		readBI  func() (*debug.BuildInfo, bool)
		want    string
	}{
		{"stamp wins over build info", "v0.1.0", devel, "v0.1.0"},
		{"install version used when unstamped", "dev", stamped, "v9.9.9"},
		{"devel falls back to dev", "dev", devel, "dev"},
		{"missing build info falls back to dev", "dev", none, "dev"},
	}
	for _, tt := range tests {
		if got := resolve(tt.version, tt.readBI); got != tt.want {
			t.Errorf("%s: resolve(%q) = %q, want %q", tt.name, tt.version, got, tt.want)
		}
	}
}
