package symtree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goExtSources loads the testdata/goext fixture tree as Sources, in
// deterministic (sorted) order, the same shape Scan would produce.
func goExtSources(t *testing.T) []Source {
	t.Helper()
	dir := filepath.Join("testdata", "goext")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var sources []Source
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		code, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		sources = append(sources, Source{
			Path: path,
			Rel:  "testdata/goext/" + e.Name(),
			Pkg:  "goext",
			Code: code,
		})
	}
	if len(sources) == 0 {
		t.Fatalf("no fixture sources found in %s", dir)
	}
	return sources
}

func TestGoExtractorNameExtensions(t *testing.T) {
	ex := GoExtractor{}
	if got := ex.Name(); got != "go" {
		t.Errorf("Name() = %q, want %q", got, "go")
	}
	if got := ex.Extensions(); len(got) != 1 || got[0] != ".go" {
		t.Errorf("Extensions() = %v, want [.go]", got)
	}
}

func TestGoExtractorExtract(t *testing.T) {
	sources := goExtSources(t)
	ex := GoExtractor{}

	tree, err := ex.Extract(sources, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if tree == nil {
		t.Fatal("Extract returned nil tree")
	}
	wantRoot := filepath.Dir(sources[0].Path)
	if tree.Root != wantRoot {
		t.Errorf("Root = %q, want %q", tree.Root, wantRoot)
	}
	if len(tree.Packages) != 1 || tree.Packages[0].Path != "goext" {
		t.Fatalf("Packages = %+v, want exactly one package %q", tree.Packages, "goext")
	}
	if got := tree.Total(); got != 3 {
		t.Errorf("Total() = %d, want 3 (Widget, Area, Make)", got)
	}
	widget := findSym(t, tree, "goext", "Widget")
	if widget.Kind != "struct" {
		t.Errorf("Widget kind = %q, want struct", widget.Kind)
	}
	area := findSym(t, tree, "goext", "Area")
	if area.Kind != "method" {
		t.Errorf("Area kind = %q, want method", area.Kind)
	}
	make := findSym(t, tree, "goext", "Make")
	if make.Kind != "func" {
		t.Errorf("Make kind = %q, want func", make.Kind)
	}

	// WithCalls exercises the call-recorder branch; the fixture has no
	// go.mod at its root, so the module path resolves to "" and the
	// recorder simply finds no cross-package edges.
	treeCalls, err := ex.Extract(sources, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	if treeCalls == nil || len(treeCalls.Packages) != 1 {
		t.Fatalf("Extract(WithCalls) = %+v, want one package", treeCalls)
	}

	// Empty sources: no root, no packages, still no error.
	empty, err := ex.Extract(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if empty == nil || empty.Root != "" || len(empty.Packages) != 0 {
		t.Errorf("Extract(nil) = %+v, want empty tree with empty Root", empty)
	}
}

func TestGoExtractorExtractDef(t *testing.T) {
	sources := goExtSources(t)
	ex := GoExtractor{}

	tests := []struct {
		name  string
		query string
		want  int    // expected number of matches
		kind  string // expected Kind of the first match ("" to skip)
	}{
		{"short type name", "Widget", 1, "struct"},
		{"method with receiver", "Widget.Area", 1, "method"},
		{"plain function", "Make", 1, "func"},
		{"ambiguous X.Y retries as package path", "goext.Widget", 1, "struct"},
		{"unknown symbol matches nothing", "NoSuchSymbol", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defs, err := ex.ExtractDef(sources, tt.query, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if len(defs) != tt.want {
				t.Fatalf("ExtractDef(%q) = %+v, want %d matches", tt.query, defs, tt.want)
			}
			if tt.want == 0 {
				return
			}
			d := defs[0]
			if d.Pkg != "goext" {
				t.Errorf("Pkg = %q, want goext", d.Pkg)
			}
			if d.Kind != tt.kind {
				t.Errorf("Kind = %q, want %q", d.Kind, tt.kind)
			}
			if !strings.HasPrefix(d.File, "testdata/goext/") {
				t.Errorf("File = %q, want under testdata/goext/", d.File)
			}
			if d.StartLine <= 0 || d.EndLine < d.StartLine {
				t.Errorf("line range = %d..%d, want valid", d.StartLine, d.EndLine)
			}
			if strings.TrimSpace(d.Source) == "" {
				t.Errorf("Source is empty for %q", tt.query)
			}
		})
	}

	// Invalid queries surface the parse error.
	for _, q := range []string{"", "a.b.c"} {
		if _, err := ex.ExtractDef(sources, q, Options{}); err == nil {
			t.Errorf("ExtractDef(%q) = nil error, want parse error", q)
		}
	}
}
