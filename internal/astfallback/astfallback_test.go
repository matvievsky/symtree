package astfallback

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/matvievsky/symtree/internal/extractor"
)

// inlineSource builds a Source from in-memory code for hermetic tests.
func inlineSource(rel, code string) extractor.Source {
	return extractor.Source{
		Path: filepath.Join("/virtual", rel),
		Rel:  rel,
		Pkg:  "p",
		Code: []byte(code),
	}
}

// loadTestdata reads every .go file under testdata/nav as a Source, in
// deterministic (sorted) order. broken.go is included on purpose: the
// scanner must skip it silently.
func loadTestdata(t *testing.T) []extractor.Source {
	t.Helper()
	dir := filepath.Join("testdata", "nav")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var sources []extractor.Source
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		code, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		sources = append(sources, extractor.Source{
			Path: path,
			Rel:  "testdata/nav/" + e.Name(),
			Pkg:  "nav",
			Code: code,
		})
	}
	if len(sources) == 0 {
		t.Fatalf("no testdata sources found in %s", dir)
	}
	return sources
}

func TestImplementations(t *testing.T) {
	sources := loadTestdata(t)
	const implsRel = "testdata/nav/impls.go"
	const orphanRel = "testdata/nav/orphan.go"

	matcherHits := []Hit{
		{File: implsRel, Line: 3, Note: "covers Matcher: A() error, B(int) int"},
		{File: implsRel, Line: 8, Note: "covers Matcher: A() error, B(int) int"},
	}

	tests := []struct {
		name  string
		iface string
		want  []Hit
	}{
		{
			name:  "full coverage, value and pointer receivers",
			iface: "Matcher",
			want:  matcherHits,
		},
		{
			name:  "qualified query matches bare name",
			iface: "nav.Matcher",
			want:  matcherHits,
		},
		{
			name:  "partial coverage yields no hit",
			iface: "Tri",
			want:  nil,
		},
		{
			name:  "embedded interface in target is not resolved",
			iface: "Combined",
			want: []Hit{
				{File: implsRel, Line: 3, Note: "covers Combined: A() error, B(int) int"},
				{File: implsRel, Line: 8, Note: "covers Combined: A() error, B(int) int"},
			},
		},
		{
			name:  "receiver without local TypeSpec still hits",
			iface: "Other",
			want: []Hit{
				{File: orphanRel, Line: 4, Note: "covers Other: Run() string (no local declaration found)"},
			},
		},
		{
			name:  "unknown interface yields no hits",
			iface: "NoSuchIface",
			want:  nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Implementations(sources, tt.iface)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Implementations(%q) = %+v, want %+v", tt.iface, got, tt.want)
			}
		})
	}
}

func TestImplementationsSignatureMismatch(t *testing.T) {
	sources := []extractor.Source{
		inlineSource("m.go", `package p

type Iface interface {
	M(x int) int
}

type T struct{}

func (T) M(x string) int { return 0 }
`),
	}
	if got := Implementations(sources, "Iface"); len(got) != 0 {
		t.Errorf("Implementations with mismatched signature = %+v, want no hits", got)
	}
}

func TestUnparseableSkipped(t *testing.T) {
	bad := []extractor.Source{
		inlineSource("broken.go", "package p\n\ntype Broken struct {\n\tthis is not valid go (((\n}\n"),
	}
	if got := Implementations(bad, "Iface"); len(got) != 0 {
		t.Errorf("Implementations on unparseable source = %+v, want none", got)
	}
	if got := References(bad, "Broken"); len(got) != 0 {
		t.Errorf("References on unparseable source = %+v, want none", got)
	}
}

// refSources returns two synthetic sources exercising declarations, usage,
// selectors, string literals and comments.
func refSources() []extractor.Source {
	return []extractor.Source{
		inlineSource("a.go", `package refs

func Sym() {}

type Iface interface {
	Sym() int
}

func use() {
	Sym()
	_ = pkg.Sym
	_ = "Sym" // Sym stays in a comment
}
`),
		inlineSource("b.go", `package refs

func other() {
	_ = Sym
}
`),
	}
}

func TestReferences(t *testing.T) {
	tests := []struct {
		name string
		sym  string
		want []Hit
	}{
		{
			name: "declaration, usage, selector; literals and comments excluded",
			sym:  "Sym",
			want: []Hit{
				{File: "a.go", Line: 3, Note: "declaration"},
				{File: "a.go", Line: 6, Note: "declaration"},
				{File: "a.go", Line: 10, Note: "usage"},
				{File: "a.go", Line: 11, Note: "selector"},
				{File: "b.go", Line: 4, Note: "usage"},
			},
		},
		{
			name: "TypeSpec name is a declaration",
			sym:  "Iface",
			want: []Hit{
				{File: "a.go", Line: 5, Note: "declaration"},
			},
		},
		{
			name: "unknown symbol yields no hits",
			sym:  "Nope",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := References(refSources(), tt.sym)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("References(%q) = %+v, want %+v", tt.sym, got, tt.want)
			}
		})
	}
}

func TestReferencesDedup(t *testing.T) {
	src := []extractor.Source{
		inlineSource("dup.go", `package refs

func dup() {
	Sym(); Sym()
}
`),
	}
	want := []Hit{{File: "dup.go", Line: 4, Note: "usage"}}
	got := References(src, "Sym")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("References dedup = %+v, want %+v", got, want)
	}
}

func TestDeterminism(t *testing.T) {
	sources := loadTestdata(t)
	impl1 := Implementations(sources, "Matcher")
	impl2 := Implementations(sources, "Matcher")
	if !reflect.DeepEqual(impl1, impl2) {
		t.Errorf("Implementations not deterministic:\n%+v\n%+v", impl1, impl2)
	}

	refs := refSources()
	ref1 := References(refs, "Sym")
	ref2 := References(refs, "Sym")
	if !reflect.DeepEqual(ref1, ref2) {
		t.Errorf("References not deterministic:\n%+v\n%+v", ref1, ref2)
	}
}
