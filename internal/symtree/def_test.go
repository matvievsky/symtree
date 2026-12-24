package symtree

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestDefsFuncWithDoc(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "demo/demo.go", `package demo

// Add adds two points.
//
// It never fails.
func Add(a, b Point) Point {
	return Point{X: a.X + b.X, Y: a.Y + b.Y}
}

func hidden() {}
`)
	res, err := Defs(dir, Options{}, []string{"Add"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 || len(res.Missing) != 0 {
		t.Fatalf("found=%d missing=%v", len(res.Found), res.Missing)
	}
	d := res.Found[0]
	if d.Pkg != "demo" || d.Kind != "func" || d.Name != "Add" || d.File != "demo/demo.go" {
		t.Errorf("spec = %+v", d)
	}
	if d.StartLine != 3 || d.EndLine != 8 {
		t.Errorf("lines = %d-%d, want 3-8", d.StartLine, d.EndLine)
	}
	want := "// Add adds two points.\n//\n// It never fails.\nfunc Add(a, b Point) Point {\n\treturn Point{X: a.X + b.X, Y: a.Y + b.Y}\n}"
	if d.Source != want {
		t.Errorf("source = %q, want %q", d.Source, want)
	}
}

func TestDefsMethods(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "c/counter.go", `package c

type counter struct{ n int }

// Inc bumps the counter.
func (c *counter) Inc() { c.n++ }

// Val reads the counter.
func (c counter) Val() int { return c.n }
`)
	// Pointer-receiver form with parenthesized star.
	res, err := Defs(dir, Options{}, []string{"(*counter).Inc"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 {
		t.Fatalf("found = %d, want 1", len(res.Found))
	}
	d := res.Found[0]
	if d.Kind != "method" || d.Name != "counter.Inc" || d.StartLine != 5 || d.EndLine != 6 {
		t.Errorf("spec = %+v", d)
	}
	want := "// Inc bumps the counter.\nfunc (c *counter) Inc() { c.n++ }"
	if d.Source != want {
		t.Errorf("source = %q, want %q", d.Source, want)
	}

	// Value receiver, explicit receiver type without star or parens.
	res, err = Defs(dir, Options{}, []string{"counter.Val"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 {
		t.Fatalf("found = %d, want 1", len(res.Found))
	}
	d = res.Found[0]
	if d.Name != "counter.Val" || d.StartLine != 8 || d.EndLine != 9 {
		t.Errorf("spec = %+v", d)
	}

	// Explicit value receiver in parens normalizes the same way.
	res, err = Defs(dir, Options{}, []string{"(counter).Val"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 {
		t.Fatalf("found = %d, want 1", len(res.Found))
	}

	// Bare method name matches any receiver.
	res, err = Defs(dir, Options{}, []string{"Val"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 || res.Found[0].Name != "counter.Val" {
		t.Errorf("found = %+v", res.Found)
	}

	// Wrong receiver type: no match.
	res, err = Defs(dir, Options{}, []string{"other.Inc"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 0 || len(res.Missing) != 1 {
		t.Errorf("found=%d missing=%v", len(res.Found), res.Missing)
	}
}

func TestDefsGroupedTypes(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "g/g.go", `package g

type (
	// Reader reads bytes.
	Reader interface {
		Read(p []byte) (int, error)
	}

	// Point is a point.
	Point struct {
		X, Y int
	}
)

// Pair groups two points.
type (
	Pair struct{ A, B Point }
)
`)
	res, err := Defs(dir, Options{}, []string{"Reader", "Point", "Pair"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 3 {
		t.Fatalf("found = %d, want 3", len(res.Found))
	}
	byName := map[string]DefSpec{}
	for _, d := range res.Found {
		byName[d.Name] = d
	}
	r := byName["Reader"]
	if r.Kind != "interface" || r.StartLine != 4 || r.EndLine != 7 {
		t.Errorf("Reader = %+v", r)
	}
	if !strings.Contains(r.Source, "Reader interface {") {
		t.Errorf("Reader source = %q", r.Source)
	}
	p := byName["Point"]
	if p.Kind != "struct" || p.StartLine != 9 || p.EndLine != 12 {
		t.Errorf("Point = %+v", p)
	}
	pair := byName["Pair"]
	if pair.Kind != "struct" || pair.StartLine != 15 || pair.EndLine != 18 {
		t.Errorf("Pair = %+v", pair)
	}
	// Single-spec group: the doc lives on the GenDecl, so the slice spans
	// the whole "type ( ... )" block.
	if !strings.Contains(pair.Source, "type (") {
		t.Errorf("Pair source = %q", pair.Source)
	}
}

func TestDefsNameCollision(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a/a.go", "package a\n\nfunc Shared() {}\n")
	writeFile(t, dir, "b/b.go", "package b\n\nfunc Shared() {}\n")
	res, err := Defs(dir, Options{}, []string{"Shared"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 2 {
		t.Fatalf("found = %d, want 2", len(res.Found))
	}
	if res.Found[0].Pkg != "a" || res.Found[1].Pkg != "b" {
		t.Errorf("order = %s, %s; want a then b", res.Found[0].Pkg, res.Found[1].Pkg)
	}
	// Qualified form disambiguates.
	res, err = Defs(dir, Options{}, []string{"b.Shared"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 || res.Found[0].Pkg != "b" || res.Found[0].Name != "Shared" {
		t.Errorf("found = %+v", res.Found)
	}
}

func TestDefsMissingAndOrder(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", "package m\n\nfunc One() {}\n\nfunc Two() {}\n")
	res, err := Defs(dir, Options{}, []string{"Two", "Nope", "One"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 2 {
		t.Fatalf("found = %d, want 2", len(res.Found))
	}
	if res.Found[0].Name != "Two" || res.Found[1].Name != "One" {
		t.Errorf("order = %s, %s; want Two then One (request order)", res.Found[0].Name, res.Found[1].Name)
	}
	if len(res.Missing) != 1 || res.Missing[0] != "Nope" {
		t.Errorf("missing = %v", res.Missing)
	}
}

func TestDefsFilters(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "alpha/a.go", "package alpha\n\nfunc Target() {}\n")
	writeFile(t, dir, "beta/b.go", "package beta\n\nfunc Target() {}\n")
	writeFile(t, dir, "beta/b_test.go", "package beta\n\nfunc TestTarget() {}\n")

	res, err := Defs(dir, Options{PkgFilter: "alpha"}, []string{"Target"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 || res.Found[0].Pkg != "alpha" {
		t.Errorf("found = %+v", res.Found)
	}

	res, err = Defs(dir, Options{}, []string{"TestTarget"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 0 || len(res.Missing) != 1 {
		t.Errorf("test files excluded by default: found=%d missing=%v", len(res.Found), res.Missing)
	}

	res, err = Defs(dir, Options{IncludeTests: true}, []string{"TestTarget"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 || res.Found[0].Pkg != "beta" {
		t.Errorf("with -tests: found = %+v", res.Found)
	}
}

func TestDefsParseDefName(t *testing.T) {
	ok := []struct{ in, pkg, recv, name string }{
		{"Extract", "", "", "Extract"},
		{"callRecorder.edge", "", "callRecorder", "edge"},
		{"(*callRecorder).edge", "", "callRecorder", "edge"},
		{"(callRecorder).edge", "", "callRecorder", "edge"},
		{"*callRecorder.edge", "", "callRecorder", "edge"},
		{"internal/symtree.Extract", "internal/symtree", "", "Extract"},
		{"internal/symtree.callRecorder.edge", "internal/symtree", "callRecorder", "edge"},
	}
	for _, c := range ok {
		q, err := parseDefName(c.in)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if q.pkg != c.pkg || q.recv != c.recv || q.name != c.name {
			t.Errorf("%q → %+v, want pkg=%q recv=%q name=%q", c.in, q, c.pkg, c.recv, c.name)
		}
	}
	for _, bad := range []string{"", "   ", "internal/symtree", "a.b.c", "pkg."} {
		if _, err := parseDefName(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestDefsRender(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "r/r.go", "package r\n\n// Thing is a thing.\ntype Thing struct{}\n")
	res, err := Defs(dir, Options{}, []string{"Thing"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 {
		t.Fatalf("found = %d, want 1", len(res.Found))
	}

	var md bytes.Buffer
	res.Markdown(&md)
	out := md.String()
	if !strings.Contains(out, "## r.Thing — r/r.go:3-4\n") {
		t.Errorf("markdown header missing:\n%s", out)
	}
	if !strings.Contains(out, "```go\n// Thing is a thing.\ntype Thing struct{}\n```") {
		t.Errorf("markdown code block missing:\n%s", out)
	}

	var js bytes.Buffer
	if err := res.JSON(&js); err != nil {
		t.Fatal(err)
	}
	var got []DefSpec
	if err := json.Unmarshal(js.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("json len = %d", len(got))
	}
	d := got[0]
	if d.Pkg != "r" || d.Kind != "struct" || d.Name != "Thing" || d.File != "r/r.go" || d.StartLine != 3 || d.EndLine != 4 {
		t.Errorf("json object = %+v", d)
	}
	if d.Source != "// Thing is a thing.\ntype Thing struct{}" {
		t.Errorf("json source = %q", d.Source)
	}

	// Empty result encodes as an empty JSON array.
	var empty bytes.Buffer
	if err := (&DefResult{}).JSON(&empty); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(empty.String()) != "[]" {
		t.Errorf("empty json = %q", empty.String())
	}
}

func TestDefResultMarkdownFences(t *testing.T) {
	cases := []struct {
		language string
		want     string
	}{
		{"go", "```go\nmessage User {}\n```\n"},
		{"proto", "```proto\nmessage User {}\n```\n"},
		{"", "```\nmessage User {}\n```\n"},
		{"unknown", "```\nmessage User {}\n```\n"},
	}
	for _, tc := range cases {
		res := &DefResult{Found: []DefSpec{{
			Pkg: "p", Name: "User", File: "p/x", StartLine: 1, EndLine: 1,
			Source: "message User {}", Language: tc.language,
		}}}
		var buf bytes.Buffer
		res.Markdown(&buf)
		if !strings.Contains(buf.String(), tc.want) {
			t.Errorf("language %q: markdown = %q, want fence %q", tc.language, buf.String(), tc.want)
		}
	}
}

func TestDefsPreservesFormatting(t *testing.T) {
	content := "package f\n\n// S is spaced out.\ntype S   struct {\n\tA   int // trailing\n\n\tB string\n}\n"
	dir := t.TempDir()
	writeFile(t, dir, "f/f.go", content)
	res, err := Defs(dir, Options{}, []string{"S"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 {
		t.Fatalf("found = %d, want 1", len(res.Found))
	}
	d := res.Found[0]
	if d.StartLine != 3 || d.EndLine != 8 {
		t.Errorf("lines = %d-%d, want 3-8", d.StartLine, d.EndLine)
	}
	want := "// S is spaced out.\ntype S   struct {\n\tA   int // trailing\n\n\tB string\n}"
	if d.Source != want {
		t.Errorf("source = %q, want %q", d.Source, want)
	}
	if !strings.Contains(content, d.Source) {
		t.Error("source is not a verbatim slice of the file")
	}
}

// TestDefsParseWarning checks that a file which fails to parse is reported
// as a warning and does not hide declarations from files that do parse.
func TestDefsParseWarning(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "demo/broken.go", "package demo\n\nfunc Broken( {")
	writeFile(t, dir, "demo/good.go", "package demo\n\n// Good is fine.\nfunc Good() {}\n")
	res, err := Defs(dir, Options{}, []string{"Good"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Found) != 1 || res.Found[0].Name != "Good" {
		t.Fatalf("found = %+v", res.Found)
	}
	var warned bool
	for _, w := range res.Warnings {
		if strings.HasSuffix(w.File, "broken.go") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("no parse warning for broken.go; warnings = %+v", res.Warnings)
	}
}
