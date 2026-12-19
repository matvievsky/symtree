package version

import "testing"

// TestVersionDefault pins the unstamped default: without -ldflags the
// binary must report "dev", never an empty string.
func TestVersionDefault(t *testing.T) {
	if Version != "dev" {
		t.Fatalf("Version = %q, want %q (unstamped default)", Version, "dev")
	}
}
