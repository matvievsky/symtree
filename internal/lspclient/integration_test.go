package lspclient

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/matvievsky/symtree/internal/symtree"
)

// These tests drive a real gopls against the self-contained module in
// testdata/minimal (one interface, one direct implementation, one
// implementation via interface embedding, one call site). They skip only
// when gopls is not installed; on machines with gopls they must pass.

const minimalDir = "testdata/minimal"

func requireGopls(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skipf("gopls not found in PATH: %v", err)
	}
}

func integrationOptions() Options {
	return Options{RootDir: minimalDir, Timeout: DefaultTimeout}
}

func TestIntegrationWarmup(t *testing.T) {
	requireGopls(t)
	d, err := Warmup(context.Background(), integrationOptions())
	if err != nil {
		t.Fatalf("Warmup: %v", err)
	}
	if d <= 0 {
		t.Fatalf("Warmup returned non-positive duration %s", d)
	}
	t.Logf("gopls warmed up in %s", d)
}

func TestIntegrationImplementations(t *testing.T) {
	requireGopls(t)
	res, err := Implementations(context.Background(), integrationOptions(), symtree.Options{}, "Store")
	if err != nil {
		t.Fatalf("Implementations: %v", err)
	}
	if res.Target != "Store" || res.DeclFile != "store.go" || res.DeclLine < 1 {
		t.Fatalf("unexpected declaration anchor: %+v", res)
	}
	files := map[string]bool{}
	for _, l := range res.Locations {
		files[l.File] = true
		if l.Line < 1 || l.Col < 1 || l.Snippet == "" {
			t.Errorf("bad location %+v", l)
		}
	}
	// The direct implementation...
	if !files["mem.go"] {
		t.Errorf("missing MemStore implementation; got %v", res.Locations)
	}
	// ...and the one satisfied through interface embedding.
	if !files["cached.go"] {
		t.Errorf("missing CachedStore (embedded) implementation; got %v", res.Locations)
	}
	// Deterministic order: sorted by (file, line, col).
	for i := 1; i < len(res.Locations); i++ {
		a, b := res.Locations[i-1], res.Locations[i]
		if a.File > b.File || (a.File == b.File &&
			(a.Line > b.Line || (a.Line == b.Line && a.Col > b.Col))) {
			t.Fatalf("locations not sorted: %v", res.Locations)
		}
	}
}

func TestIntegrationReferences(t *testing.T) {
	requireGopls(t)
	res, err := References(context.Background(), integrationOptions(), symtree.Options{}, "Store.Get")
	if err != nil {
		t.Fatalf("References: %v", err)
	}
	found := false
	for _, l := range res.Locations {
		if l.File == "store.go" {
			t.Errorf("includeDeclaration=false leaked the declaration: %+v", l)
		}
		if l.File == "user.go" && l.Snippet != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing the s.Get call site in user.go; got %v", res.Locations)
	}
}

// TestIntegrationSmokeRepoRoot resolves a real symbol in the symtree
// repository itself and asks gopls for its references.
func TestIntegrationSmokeRepoRoot(t *testing.T) {
	requireGopls(t)
	const root = "../.."
	if _, err := moduleRoot(root); err != nil {
		t.Fatalf("repo root is not a module: %v", err)
	}
	res, err := References(context.Background(),
		Options{RootDir: root, Timeout: DefaultTimeout},
		symtree.Options{}, "Extract")
	if err != nil {
		t.Fatalf("References(Extract): %v", err)
	}
	found := false
	for _, l := range res.Locations {
		if l.File == filepath.Join("cmd", "symtree", "main.go") {
			found = true
		}
	}
	if !found {
		t.Fatalf("cmd/symtree/main.go should reference Extract; got %d locations", len(res.Locations))
	}
}
