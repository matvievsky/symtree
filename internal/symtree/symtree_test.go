package symtree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile writes a file under dir, creating parent directories.
func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// findSym returns the named symbol in pkg, or fails the test.
func findSym(t *testing.T, tree *Tree, pkg, name string) Symbol {
	t.Helper()
	for _, p := range tree.Packages {
		if p.Path != pkg {
			continue
		}
		for _, s := range p.Symbols {
			if s.Name == name {
				return s
			}
		}
	}
	t.Fatalf("symbol %s.%s not found (packages: %v)", pkg, name, tree.PackagePaths())
	return Symbol{}
}

func TestExtractBasicSignatures(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "demo/demo.go", `package demo

import "io"

// Reader reads things.
type Reader interface {
	Read(p []byte) (int, error)
	io.Closer
}

// Point is a 2D point.
type Point struct {
	X int
	Y int
}

type aliased = Point

func Add(a, b Point) Point {
	return Point{X: a.X + b.X, Y: a.Y + b.Y}
}

func (p Point) Norm() float64 {
	return 0
}

func helper() {}
`)
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if tree.Root != dir {
		t.Errorf("Root = %q, want %q", tree.Root, dir)
	}
	if got := tree.Total(); got != 6 {
		t.Errorf("Total() = %d, want 6", got)
	}

	reader := findSym(t, tree, "demo", "Reader")
	if reader.Kind != "interface" || !reader.Exported {
		t.Errorf("Reader: kind=%q exported=%v", reader.Kind, reader.Exported)
	}
	if len(reader.Members) != 2 || reader.Members[0] != "Read(p []byte) (int, error)" || reader.Members[1] != "io.Closer" {
		t.Errorf("Reader members = %v", reader.Members)
	}

	point := findSym(t, tree, "demo", "Point")
	if point.Kind != "struct" || point.Signature != "struct Point" {
		t.Errorf("Point: kind=%q sig=%q", point.Kind, point.Signature)
	}
	if len(point.Members) != 2 || point.Members[0] != "X int" || point.Members[1] != "Y int" {
		t.Errorf("Point members = %v", point.Members)
	}

	alias := findSym(t, tree, "demo", "aliased")
	if alias.Kind != "type" || alias.Exported {
		t.Errorf("aliased: kind=%q exported=%v", alias.Kind, alias.Exported)
	}
	if len(alias.Members) != 1 || alias.Members[0] != "= Point" {
		t.Errorf("aliased members = %v", alias.Members)
	}

	add := findSym(t, tree, "demo", "Add")
	if add.Kind != "func" || add.Signature != "func Add(a, b Point) Point" {
		t.Errorf("Add: kind=%q sig=%q", add.Kind, add.Signature)
	}

	norm := findSym(t, tree, "demo", "Norm")
	// Receiver-inclusive signatures are the owner-approved contract (18.12).
	if norm.Kind != "method" || norm.Signature != "func (p Point) Norm() float64" {
		t.Errorf("Norm: kind=%q sig=%q", norm.Kind, norm.Signature)
	}

	h := findSym(t, tree, "demo", "helper")
	if h.Exported {
		t.Error("helper should not be exported")
	}
}

func TestFileLineNumbers(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "x/x.go", `package x

// A is first.
type A struct{}

// B is second.
type B struct{}
`)
	tree, err := Extract(filepath.Join(dir, "x"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	a := findSym(t, tree, "x", "A")
	b := findSym(t, tree, "x", "B")
	if a.File != "x.go" || b.File != "x.go" {
		t.Errorf("files: A=%q B=%q", a.File, b.File)
	}
	if a.Line != 4 || b.Line != 7 {
		t.Errorf("lines: A=%d B=%d, want 4 and 7", a.Line, b.Line)
	}
}

func TestStubMarkers(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "stubs/stubs.go", `package stubs

import (
	"errors"
	"fmt"
)

func panics() {
	panic("boom")
}

func noBody()

func notImpl() error {
	return errors.New("not implemented")
}

func todo() error {
	return errors.New("todo: later")
}

func todoUpper() error {
	return errors.New("TODO: later")
}

func notImplFmt() error {
	return fmt.Errorf("not implemented yet for %s", "x")
}

func processingTodoItem() error {
	return fmt.Errorf("processing todo item %d", 1)
}

// TODO: finish this.
func todoComment() {
	x := 1
	_ = x
}

func real(x int) int {
	return x * 2
}
`)
	writeFile(t, dir, "stubs/legacy_unsupported.go", `package stubs

func unsupported() {
	// fine, but the file name marks it
}
`)
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"panics":             "panic",
		"noBody":             "nobod",
		"notImpl":            "not-implemented",
		"todo":               "todo",
		"todoUpper":          "todo",
		"notImplFmt":         "not-implemented",
		"processingTodoItem": "", // marker mid-string: not a stub
		"todoComment":        "todo-comment",
		"unsupported":        "unsupported-file",
		"real":               "",
	}
	for name, want := range cases {
		got := findSym(t, tree, "stubs", name).Stub
		if got != want {
			t.Errorf("%s: stub = %q, want %q", name, got, want)
		}
	}
	stubs := 0
	for _, s := range tree.Lookup("stubs") {
		if s.Stub != "" {
			stubs++
		}
	}
	if stubs != 8 {
		t.Errorf("stub count = %d, want 8", stubs)
	}
}

func TestBuildTags(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "tagged.go", `//go:build linux && amd64
// +build linux
// +build amd64

package tagged

func Tagged() {}
`)
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := findSym(t, tree, filepath.Base(dir), "Tagged")
	want := []string{"linux && amd64", "linux", "amd64"}
	if strings.Join(s.Tags, "|") != strings.Join(want, "|") {
		t.Errorf("tags = %v, want %v", s.Tags, want)
	}
}

func TestPkgFilter(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "alpha/a.go", "package alpha\n\nfunc A() {}\n")
	writeFile(t, dir, "beta/b.go", "package beta\n\nfunc B() {}\n")
	writeFile(t, dir, "gamma/inner/c.go", "package inner\n\nfunc C() {}\n")

	tree, err := Extract(dir, Options{PkgFilter: "alp,gam"})
	if err != nil {
		t.Fatal(err)
	}
	pkgs := tree.PackagePaths()
	if len(pkgs) != 2 || pkgs[0] != "alpha" || pkgs[1] != "gamma/inner" {
		t.Errorf("PackagePaths = %v, want [alpha gamma/inner]", pkgs)
	}
}

func TestSkippedDirs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "ok.go", "package ok\n\nfunc OK() {}\n")
	for _, d := range []string{".git", "vendor", "testdata", "node_modules", ".hidden", "_scratch"} {
		writeFile(t, dir, d+"/skip.go", "package skipped\n\nfunc Skipped() {}\n")
	}
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range tree.Packages {
		if p.Path == "skipped" {
			t.Fatalf("symbol from skipped dir leaked: %+v", p)
		}
	}
	if tree.Total() != 1 {
		t.Errorf("Total = %d, want 1", tree.Total())
	}
}

func TestTestFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", "package m\n\nfunc M() {}\n")
	writeFile(t, dir, "m/m_test.go", "package m\n\nfunc TestM() {}\n")

	without, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if without.Total() != 1 {
		t.Errorf("without -with-tests: Total = %d, want 1", without.Total())
	}
	with, err := Extract(dir, Options{IncludeTests: true})
	if err != nil {
		t.Fatal(err)
	}
	if with.Total() != 2 {
		t.Errorf("with -with-tests: Total = %d, want 2", with.Total())
	}
}

func TestParseErrorWarnsAndContinues(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "bad.go", "package bad\nfunc ( {\n")
	writeFile(t, dir, "good.go", "package good\n\nfunc Fine() {}\n")
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if tree.Total() != 1 {
		t.Errorf("Total = %d, want 1 (bad file skipped)", tree.Total())
	}
	if len(tree.Warnings) != 1 {
		t.Fatalf("Warnings = %+v, want 1", tree.Warnings)
	}
	if !strings.HasSuffix(tree.Warnings[0].File, "bad.go") {
		t.Errorf("warning file = %q", tree.Warnings[0].File)
	}
}

func TestPackagePathDerivation(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "pkg.go", "package root\n\nfunc Root() {}\n")
	writeFile(t, dir, "sub/s.go", "package sub\n\nfunc Sub() {}\n")
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Base(dir)
	pkgs := tree.PackagePaths()
	want := []string{base, "sub"}
	if strings.Join(pkgs, ",") != strings.Join(want, ",") {
		t.Errorf("packages = %v, want %v", pkgs, want)
	}
}

func TestScanSelectsSameFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "keep.go", "package k\n\nfunc K() {}\n")
	writeFile(t, dir, "skip_test.go", "package k\n\nfunc TestK() {}\n")
	writeFile(t, dir, "notes.txt", "ignore me\n")
	sources, _, err := Scan(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || sources[0].Rel != "keep.go" {
		t.Errorf("sources = %+v", sources)
	}
	if string(sources[0].Code) != "package k\n\nfunc K() {}\n" {
		t.Errorf("code = %q", sources[0].Code)
	}
}
