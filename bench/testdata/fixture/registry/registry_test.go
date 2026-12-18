package registry

import "testing"

func TestNewRegistryValidatesWorkers(t *testing.T) {
	if _, err := NewRegistry(Options{Workers: 0}, 0); err == nil {
		t.Fatal("expected error for non-positive workers")
	}
}
