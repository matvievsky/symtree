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

// pkgSource builds a Source with an explicit package name, for tests that
// need sources from more than one package. The code must declare the same
// package clause as pkg.
func pkgSource(rel, pkg, code string) extractor.Source {
	return extractor.Source{
		Path: filepath.Join("/virtual", rel),
		Rel:  rel,
		Pkg:  pkg,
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

// TestImplementationsCrossPackage pins the normalization of signature type
// expressions: type aliases are resolved and bare named types are qualified
// with their package name, so the same type written in different packages
// compares equal.
func TestImplementationsCrossPackage(t *testing.T) {
	ifaceSrc := pkgSource("iface/iface.go", "iface", `package iface

type T struct{}

type Iface interface {
	M(x *T) error
}
`)

	tests := []struct {
		name    string
		sources []extractor.Source
		iface   string
		want    []Hit
	}{
		{
			name: "qualified reference from another package matches bare declaration",
			sources: []extractor.Source{
				ifaceSrc,
				pkgSource("impl/impl.go", "impl", `package impl

import "example.com/iface"

type Impl struct{}

func (Impl) M(x *iface.T) error { return nil }
`),
			},
			iface: "Iface",
			want: []Hit{
				{File: "impl/impl.go", Line: 5, Note: "covers Iface: M(*iface.T) error"},
			},
		},
		{
			name: "local alias of a foreign type matches the qualified form",
			sources: []extractor.Source{
				ifaceSrc,
				pkgSource("impl/impl.go", "impl", `package impl

import "example.com/iface"

type T = iface.T

type Impl struct{}

func (Impl) M(x *T) error { return nil }
`),
			},
			iface: "Iface",
			want: []Hit{
				{File: "impl/impl.go", Line: 7, Note: "covers Iface: M(*iface.T) error"},
			},
		},
		{
			name: "universe types are never qualified",
			sources: []extractor.Source{
				pkgSource("iface/iface.go", "iface", `package iface

type Iface interface {
	N(x error, s string, i int) (int, error)
}
`),
				pkgSource("impl/impl.go", "impl", `package impl

type Impl struct{}

func (Impl) N(x error, s string, i int) (int, error) { return 0, nil }
`),
			},
			iface: "Iface",
			want: []Hit{
				{File: "impl/impl.go", Line: 3, Note: "covers Iface: N(error, string, int) int, error"},
			},
		},
		{
			name: "distinct same-named types in different packages do not match",
			sources: []extractor.Source{
				pkgSource("a/a.go", "a", `package a

type T struct{}

type Iface interface {
	M(x *T) error
}
`),
				pkgSource("b/b.go", "b", `package b

type T struct{}

type Impl struct{}

func (Impl) M(x *T) error { return nil }
`),
			},
			iface: "Iface",
			want:  nil,
		},
		{
			// Interface methods cannot declare type parameters (go/parser
			// rejects them), so the generic form is a generic interface
			// matched by a generic receiver implementation. T stays bare on
			// both sides: it is the interface's / receiver's type parameter.
			name: "type parameters stay bare on both sides",
			sources: []extractor.Source{
				pkgSource("iface/iface.go", "iface", `package iface

type Iface[T any] interface {
	F(x T) T
}
`),
				pkgSource("impl/impl.go", "impl", `package impl

type Impl[T any] struct{}

func (Impl[T]) F(x T) T { return x }
`),
			},
			iface: "Iface",
			want: []Hit{
				{File: "impl/impl.go", Line: 3, Note: "covers Iface: F(T) T"},
			},
		},
		{
			name: "alias cycle terminates and still matches",
			sources: []extractor.Source{
				pkgSource("p/p.go", "p", `package p

type A = B
type B = A

type Iface interface {
	M(x *A) error
}

type Impl struct{}

func (Impl) M(x *A) error { return nil }
`),
			},
			iface: "Iface",
			want: []Hit{
				{File: "p/p.go", Line: 10, Note: "covers Iface: M(*p.A) error"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Implementations(tt.sources, tt.iface)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Implementations(%q) = %+v, want %+v", tt.iface, got, tt.want)
			}
		})
	}
}

// TestImplementationsCompositeSignatures drives normalizeFields through
// composite parameter types: the field types inside a func type or an
// anonymous struct must be normalized (bare names qualified with their
// package) exactly like top-level parameter types, so the same signature
// written in two packages compares equal.
func TestImplementationsCompositeSignatures(t *testing.T) {
	sources := []extractor.Source{
		pkgSource("iface/iface.go", "iface", `package iface

type T struct{ A int }

type Iface interface {
	M(f func(x T) T, s struct{ V T }) error
}
`),
		pkgSource("impl/impl.go", "impl", `package impl

import "example.com/iface"

type Impl struct{}

func (Impl) M(f func(x iface.T) iface.T, s struct{ V iface.T }) error { return nil }
`),
	}
	want := []Hit{
		{File: "impl/impl.go", Line: 5, Note: "covers Iface: M(func(x iface.T) iface.T, struct{V iface.T}) error"},
	}
	if got := Implementations(sources, "Iface"); !reflect.DeepEqual(got, want) {
		t.Errorf("Implementations = %+v, want %+v", got, want)
	}
}

// TestImplementationsCompositeNormalize drives the remaining normalize
// branches (map, chan, slice, ellipsis, paren, index) through composite
// parameter types, confirming they normalize identically across packages.
func TestImplementationsCompositeNormalize(t *testing.T) {
	sources := []extractor.Source{
		pkgSource("iface/iface.go", "iface", `package iface

type T struct{ A int }

type Pair[K, V any] struct{}

type Iface interface {
	M(x map[string]T, c chan T, s []T, p (T), g Pair[int, string], v ...T) error
}
`),
		pkgSource("impl/impl.go", "impl", `package impl

import "example.com/iface"

type Impl struct{}

func (Impl) M(x map[string]iface.T, c chan iface.T, s []iface.T, p (iface.T), g iface.Pair[int, string], v ...iface.T) error {
	return nil
}
`),
	}
	got := Implementations(sources, "Iface")
	if len(got) != 1 {
		t.Fatalf("Implementations = %+v, want exactly one hit", got)
	}
	if got[0].File != "impl/impl.go" {
		t.Errorf("File = %q, want impl/impl.go", got[0].File)
	}
	// The normalized signature must qualify every bare T with iface and
	// keep universe types (int, string) bare.
	if !strings.Contains(got[0].Note, "map[string]iface.T") ||
		!strings.Contains(got[0].Note, "chan iface.T") ||
		!strings.Contains(got[0].Note, "[]iface.T") ||
		!strings.Contains(got[0].Note, "...iface.T") ||
		!strings.Contains(got[0].Note, "(iface.T)") ||
		!strings.Contains(got[0].Note, "iface.Pair[int, string]") {
		t.Errorf("Note = %q, missing expected normalized composite types", got[0].Note)
	}
	if strings.Contains(got[0].Note, " T)") || strings.Contains(got[0].Note, " T,") {
		t.Errorf("Note = %q, contains an unqualified bare T", got[0].Note)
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
