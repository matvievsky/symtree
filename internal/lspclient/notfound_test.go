package lspclient

import (
	"errors"
	"testing"
)

// TestNotFoundUnwrap pins the sentinel chain: every notFoundError wraps
// ErrServerNotFound so errors.Is detects a missing server for any language,
// while the rendered text stays the stable CLI contract.
func TestNotFoundUnwrap(t *testing.T) {
	if !errors.Is(ErrGoplsNotFound, ErrServerNotFound) {
		t.Error("errors.Is(ErrGoplsNotFound, ErrServerNotFound) = false, want true")
	}

	wantText := "gopls not found in PATH; required for -impl, -refs, and -warmup"
	if got := ErrGoplsNotFound.Error(); got != wantText {
		t.Errorf("ErrGoplsNotFound.Error() = %q, want %q", got, wantText)
	}

	e := &notFoundError{msg: "x"}
	if got := e.Error(); got != "x" {
		t.Errorf("Error() = %q, want %q", got, "x")
	}
	if got := e.Unwrap(); got != ErrServerNotFound {
		t.Errorf("Unwrap() = %v, want ErrServerNotFound", got)
	}
	if !errors.Is(e, ErrServerNotFound) {
		t.Error("errors.Is(&notFoundError{\"x\"}, ErrServerNotFound) = false, want true")
	}
}
