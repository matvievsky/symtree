package extractor

import (
	"bytes"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

var testGenerated = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// mkTree builds a Tree with a fixed root and generated timestamp so rendered
// output is deterministic across runs.
func mkTree(packages ...Package) *Tree {
	return &Tree{Root: "/repo", Generated: testGenerated, Packages: packages}
}

func TestTreeTotal(t *testing.T) {
	tests := []struct {
		name string
		tree *Tree
		want int
	}{
		{"zero value tree", &Tree{}, 0},
		{"package without symbols", mkTree(Package{Path: "a"}), 0},
		{
			name: "single package",
			tree: mkTree(Package{Path: "a", Symbols: []Symbol{{Name: "A"}, {Name: "B"}}}),
			want: 2,
		},
		{
			name: "multiple packages sum",
			tree: mkTree(
				Package{Path: "a", Symbols: []Symbol{{Name: "A"}}},
				Package{Path: "b", Symbols: []Symbol{{Name: "B"}, {Name: "C"}}},
			),
			want: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tree.Total(); got != tt.want {
				t.Errorf("Total() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTreeLookup(t *testing.T) {
	syms := []Symbol{{Name: "A"}, {Name: "B"}}
	tree := mkTree(
		Package{Path: "a", Symbols: syms},
		Package{Path: "b"},
	)
	tests := []struct {
		name    string
		tree    *Tree
		pkgPath string
		want    []Symbol
	}{
		{"empty tree misses", &Tree{}, "a", nil},
		{"hit returns symbols", tree, "a", syms},
		{"hit on symbol-less package", tree, "b", nil},
		{"miss on unknown path", tree, "c", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tree.Lookup(tt.pkgPath); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Lookup(%q) = %+v, want %+v", tt.pkgPath, got, tt.want)
			}
		})
	}
}

func TestTreePackagePaths(t *testing.T) {
	tests := []struct {
		name string
		tree *Tree
		want []string
	}{
		{"empty tree", &Tree{}, []string{}},
		{"single package", mkTree(Package{Path: "a"}), []string{"a"}},
		{
			name: "render order preserved",
			tree: mkTree(
				Package{Path: "b"},
				Package{Path: "a"},
			),
			want: []string{"b", "a"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tree.PackagePaths(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("PackagePaths() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMermaid(t *testing.T) {
	tests := []struct {
		name string
		tree *Tree
		want string
	}{
		{
			name: "empty tree",
			tree: &Tree{},
			want: "flowchart TD\n",
		},
		{
			name: "symbols without calls",
			tree: mkTree(Package{Path: "a", Symbols: []Symbol{
				{Pkg: "a", Kind: "func", Name: "A"},
				{Pkg: "a", Kind: "struct", Name: "S"},
			}}),
			want: "flowchart TD\n",
		},
		{
			name: "non-call kinds are skipped",
			tree: mkTree(Package{Path: "a", Symbols: []Symbol{
				{Pkg: "a", Kind: "struct", Name: "S", Calls: []string{"b.B"}},
			}}),
			want: "flowchart TD\n",
		},
		{
			name: "single edge",
			tree: mkTree(Package{Path: "a", Symbols: []Symbol{
				{Pkg: "a", Kind: "func", Name: "A", Calls: []string{"b.B"}},
			}}),
			want: "flowchart TD\n  n0[\"a.A\"] --> n1[\"b.B\"]\n",
		},
		{
			name: "dedup and sorted labels",
			tree: mkTree(
				Package{Path: "a", Symbols: []Symbol{
					{Pkg: "a", Kind: "func", Name: "A", Calls: []string{"b.B", "b.B", "c.C"}},
					{Pkg: "a", Kind: "method", Name: "M", Calls: []string{"a.A"}},
				}},
				Package{Path: "b", Symbols: []Symbol{
					{Pkg: "b", Kind: "func", Name: "B", Calls: []string{"a.A"}},
				}},
			),
			want: "flowchart TD\n" +
				"  n0[\"a.A\"] --> n2[\"b.B\"]\n" +
				"  n0[\"a.A\"] --> n3[\"c.C\"]\n" +
				"  n1[\"a.M\"] --> n0[\"a.A\"]\n" +
				"  n2[\"b.B\"] --> n0[\"a.A\"]\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			tt.tree.Mermaid(&buf)
			if got := buf.String(); got != tt.want {
				t.Errorf("Mermaid mismatch\n--- got ---\n%s\n--- want ---\n%s", got, tt.want)
			}
		})
	}
}

func TestMermaidDeterministic(t *testing.T) {
	tree := mkTree(
		Package{Path: "z", Symbols: []Symbol{
			{Pkg: "z", Kind: "func", Name: "Z", Calls: []string{"a.A", "m.M"}},
		}},
		Package{Path: "a", Symbols: []Symbol{
			{Pkg: "a", Kind: "func", Name: "A", Calls: []string{"z.Z"}},
		}},
		Package{Path: "m", Symbols: []Symbol{
			{Pkg: "m", Kind: "method", Name: "M"},
		}},
	)
	var first, second bytes.Buffer
	tree.Mermaid(&first)
	tree.Mermaid(&second)
	if first.String() != second.String() {
		t.Errorf("mermaid output not deterministic\n--- first ---\n%s\n--- second ---\n%s",
			first.String(), second.String())
	}
}

func TestCallers(t *testing.T) {
	header := "# symtree callers — /repo\n\n_generated 2026-01-02T03:04:05Z · reverse call index (callee → callers)_\n\n"
	tests := []struct {
		name string
		tree *Tree
		want string
	}{
		{
			name: "empty tree",
			tree: mkTree(),
			want: header + "_no resolved call edges_\n",
		},
		{
			name: "symbols without calls",
			tree: mkTree(Package{Path: "a", Symbols: []Symbol{
				{Pkg: "a", Kind: "func", Name: "A"},
			}}),
			want: header + "_no resolved call edges_\n",
		},
		{
			name: "sorted callees and deduped callers",
			tree: mkTree(
				Package{Path: "a", Symbols: []Symbol{
					{Pkg: "a", Kind: "func", Name: "A", Calls: []string{"c.C", "b.B", "b.B"}},
				}},
				Package{Path: "b", Symbols: []Symbol{
					{Pkg: "b", Kind: "method", Name: "B", Calls: []string{"c.C"}},
				}},
			),
			want: header +
				"## b.B\n- a.A\n\n" +
				"## c.C\n- a.A\n- b.B\n\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			tt.tree.Callers(&buf)
			if got := buf.String(); got != tt.want {
				t.Errorf("Callers mismatch\n--- got ---\n%s\n--- want ---\n%s", got, tt.want)
			}
		})
	}
}

func TestPkgs(t *testing.T) {
	header := "# symtree — /repo\n\n_generated 2026-01-02T03:04:05Z · package summary · use -deps to drill into a package_\n\n"
	tests := []struct {
		name string
		tree *Tree
		want string
	}{
		{
			name: "empty tree",
			tree: mkTree(),
			want: header + "---\n_total: 0 symbols, 0 stubs, 0 deps across 0 packages_\n",
		},
		{
			name: "counts types and stubs",
			tree: mkTree(
				Package{Path: "a", Deps: 2, Symbols: []Symbol{
					{Pkg: "a", Kind: "struct", Name: "S"},
					{Pkg: "a", Kind: "func", Name: "F", Stub: "TODO"},
					{Pkg: "a", Kind: "func", Name: "G"},
				}},
				Package{Path: "b", Deps: 1, Symbols: []Symbol{
					{Pkg: "b", Kind: "interface", Name: "I"},
				}},
			),
			want: header +
				"## a  (3 symbols · 1 types · 1 stubs · 2 deps)\n\n" +
				"## b  (1 symbols · 1 types · 0 stubs · 1 deps)\n\n" +
				"---\n_total: 4 symbols, 1 stubs, 3 deps across 2 packages_\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			tt.tree.Pkgs(&buf)
			if got := buf.String(); got != tt.want {
				t.Errorf("Pkgs mismatch\n--- got ---\n%s\n--- want ---\n%s", got, tt.want)
			}
		})
	}
}

func TestIgnoredHint(t *testing.T) {
	tests := []struct {
		name        string
		files, dirs int
		want        string
	}{
		{"no counters", 0, 0, ""},
		{"files only", 3, 0, "_skipped 3 files via .symtreeignore (pass -ignore none to inspect)_"},
		{"dirs only", 0, 2, "_skipped 2 dirs via .symtreeignore (pass -ignore none to inspect)_"},
		{"both counters", 3, 2, "_skipped 3 files and 2 dirs via .symtreeignore (pass -ignore none to inspect)_"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree := mkTree()
			tree.IgnoredFiles = tt.files
			tree.IgnoredDirs = tt.dirs
			if got := tree.ignoredHint(); got != tt.want {
				t.Errorf("ignoredHint() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIgnoredHintInRenderedOutput(t *testing.T) {
	const hint = "_skipped 3 files and 2 dirs via .symtreeignore (pass -ignore none to inspect)_"
	pkg := Package{Path: "a", Symbols: []Symbol{{Pkg: "a", Kind: "func", Name: "F", Signature: "func F()", File: "a/a.go", Line: 3}}}
	tests := []struct {
		name     string
		render   func(*Tree, io.Writer)
		files    int
		dirs     int
		wantHint bool
	}{
		{"markdown shows the hint", (*Tree).Markdown, 3, 2, true},
		{"pkgs shows the hint", (*Tree).Pkgs, 3, 2, true},
		{"markdown omits it when both counters are zero", (*Tree).Markdown, 0, 0, false},
		{"pkgs omits it when both counters are zero", (*Tree).Pkgs, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree := mkTree(pkg)
			tree.IgnoredFiles = tt.files
			tree.IgnoredDirs = tt.dirs
			var buf bytes.Buffer
			tt.render(tree, &buf)
			out := buf.String()
			if !tt.wantHint {
				if strings.Contains(out, "skipped") {
					t.Errorf("no hint expected when both counters are zero:\n%s", out)
				}
				return
			}
			if !strings.Contains(out, hint+"\n\n") {
				t.Errorf("hint line missing from output:\n%s", out)
			}
			// The hint sits after the metadata line and before the package body.
			meta, h, body := strings.Index(out, "_generated"), strings.Index(out, hint), strings.Index(out, "## a")
			if meta < 0 || h < 0 || body < 0 || !(meta < h && h < body) {
				t.Errorf("hint must follow the metadata line and precede the package body:\n%s", out)
			}
		})
	}
}
