package symtree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeResolveFixture builds a two-package module for Resolve tests:
// package a has an interface Store with method Get plus a MemStore
// implementation; package b has a different Store.
func writeResolveFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test\n\ngo 1.27\n",
		"a/store.go": `package a

// Store does things.
type Store interface {
	Get(key string) (string, bool)
}

// MemStore implements Store.
type MemStore struct{}

// Get returns the value stored under key.
func (m *MemStore) Get(key string) (string, bool) {
	return "", false
}
`,
		"b/store.go": `package b

// Store is a different Store: ambiguity fuel.
type Store interface {
	Run() error
}
`,
	}
	for rel, content := range files {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestResolveUnique(t *testing.T) {
	dir := writeResolveFixture(t)
	r, err := Resolve(dir, Options{PkgFilter: "a"}, "Store")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if r.Kind != "interface" || r.Qualified != "Store" {
		t.Fatalf("got %+v", r)
	}
	if !strings.HasPrefix(r.File, "a"+string(filepath.Separator)) {
		t.Fatalf("file = %s", r.File)
	}
	// The identifier sits on the "type Store interface {" line at column 6.
	if r.Line != 4 || r.Col != 6 {
		t.Fatalf("position = %s:%d:%d", r.File, r.Line, r.Col)
	}
	if r.Path != filepath.Join(dir, "a", "store.go") {
		t.Fatalf("path = %s", r.Path)
	}
}

func TestResolveMethodName(t *testing.T) {
	dir := writeResolveFixture(t)
	// "Store.Get" points at the method declared in the interface body...
	r, err := Resolve(dir, Options{PkgFilter: "a"}, "Store.Get")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if r.Kind != "method" || r.Qualified != "Store.Get" {
		t.Fatalf("got %+v", r)
	}
	if r.Line != 5 || r.Col != 2 { // tab-indented inside the interface
		t.Fatalf("position = %s:%d:%d", r.File, r.Line, r.Col)
	}
	// ...while "MemStore.Get" points at the method implementation.
	r, err = Resolve(dir, Options{PkgFilter: "a"}, "MemStore.Get")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if r.Kind != "method" || r.Qualified != "MemStore.Get" || r.Line != 12 || r.Col != 20 {
		t.Fatalf("got %+v", r)
	}
}

func TestResolveAmbiguous(t *testing.T) {
	dir := writeResolveFixture(t)
	_, err := Resolve(dir, Options{}, "Store")
	if err == nil {
		t.Fatal("Resolve succeeded on an ambiguous name")
	}
	msg := err.Error()
	for _, want := range []string{"ambiguous", "-deps", "a/store.go", "b/store.go"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error %q missing %q", msg, want)
		}
	}
}

func TestResolveQualified(t *testing.T) {
	dir := writeResolveFixture(t)
	r, err := Resolve(dir, Options{}, "a.Store")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if r.Qualified != "Store" || r.Line != 4 {
		t.Fatalf("got %+v", r)
	}
}

func TestResolveNotFound(t *testing.T) {
	dir := writeResolveFixture(t)
	_, err := Resolve(dir, Options{}, "NoSuchSymbol")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("error = %v", err)
	}
}

// TestResolveSkipsUnparseable checks the documented behavior that a file
// failing to parse is skipped, not treated as a resolution failure: the
// symbol is still found in the file that does parse.
func TestResolveSkipsUnparseable(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.test\n\ngo 1.27\n")
	writeFile(t, dir, "a/broken.go", "package a\n\ntype Store interface { Get( ")
	writeFile(t, dir, "a/store.go", "package a\n\n// Store does things.\ntype Store interface {\n	Get(key string) (string, bool)\n}\n")
	r, err := Resolve(dir, Options{PkgFilter: "a"}, "Store")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if r.Kind != "interface" || r.Line != 4 {
		t.Fatalf("got %+v", r)
	}
}
