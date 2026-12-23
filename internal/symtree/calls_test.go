package symtree

import (
	"bytes"
	"strings"
	"testing"
)

func TestCallsSamePackageFunc(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", `package m

func Helper() {}

func User() {
	Helper()
}
`)
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	sym := findSym(t, tree, "m", "User")
	if len(sym.Calls) != 1 || sym.Calls[0] != "m.Helper" {
		t.Errorf("User.Calls = %v, want [m.Helper]", sym.Calls)
	}
}

func TestCallsCrossPackage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/demo\n\ngo 1.27\n")
	writeFile(t, dir, "alpha/a.go", "package alpha\n\nfunc Exported() {}\n")
	writeFile(t, dir, "beta/b.go", `package beta

import "example.com/demo/alpha"

func Use() {
	alpha.Exported()
}
`)
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	sym := findSym(t, tree, "beta", "Use")
	if len(sym.Calls) != 1 || sym.Calls[0] != "alpha.Exported" {
		t.Errorf("Use.Calls = %v, want [alpha.Exported]", sym.Calls)
	}
}

func TestCallsMethodInference(t *testing.T) {
	const base = `package m

type T struct{}

func (t T) M() {}
`
	tests := []struct {
		name   string
		body   string
		caller string
	}{
		{"var declaration", "func Use() {\n\tvar x T\n\tx.M()\n}\n", "Use"},
		{"own receiver", "func (t T) Run() {\n\tt.M()\n}\n", "Run"},
		{"parameter", "func Use(t T) {\n\tt.M()\n}\n", "Use"},
		{"composite literal", "func Use() {\n\tx := T{}\n\tx.M()\n}\n", "Use"},
		{"addr composite literal", "func Use() {\n\tx := &T{}\n\tx.M()\n}\n", "Use"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "m/m.go", base+"\n"+tt.body)
			tree, err := Extract(dir, Options{WithCalls: true})
			if err != nil {
				t.Fatal(err)
			}
			sym := findSym(t, tree, "m", tt.caller)
			// Method callees are receiver-qualified with the package,
			// matching the -def convention pkg.Type.Method.
			if len(sym.Calls) != 1 || sym.Calls[0] != "m.T.M" {
				t.Errorf("%s.Calls = %v, want [m.T.M]", tt.caller, sym.Calls)
			}
		})
	}
}

// TestCallsSameNameMethodsNoCrossing verifies that two methods sharing a name
// on different receiver types get separate edge buckets: each resolves only to
// its own helper. Under the old base-name keying (pkg#Name) both methods shared
// one bucket, so each picked up both helpers and this test fails against that
// behaviour (every Run would carry two calls instead of one).
func TestCallsSameNameMethodsNoCrossing(t *testing.T) {
	const src = `package m

type Alpha struct{}
type Beta struct{}

func helperA() {}
func helperB() {}

func (a *Alpha) Run() { helperA() }
func (b *Beta) Run() { helperB() }
`
	tests := []struct {
		recv   string // receiver type named in the method signature
		callee string // the only callee this method may have
	}{
		{"Alpha", "m.helperA"},
		{"Beta", "m.helperB"},
	}
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", src)
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	var runs []Symbol
	for _, p := range tree.Packages {
		if p.Path != "m" {
			continue
		}
		for _, s := range p.Symbols {
			if s.Kind == "method" && s.Name == "Run" {
				runs = append(runs, s)
			}
		}
	}
	if len(runs) != len(tests) {
		t.Fatalf("got %d methods named Run, want %d", len(runs), len(tests))
	}
	for _, tt := range tests {
		var found bool
		for _, s := range runs {
			if !strings.Contains(s.Signature, tt.recv) {
				continue
			}
			found = true
			if len(s.Calls) != 1 || s.Calls[0] != tt.callee {
				t.Errorf("%s.Run.Calls = %v, want [%s]", tt.recv, s.Calls, tt.callee)
			}
		}
		if !found {
			t.Errorf("method Run on receiver %s not found", tt.recv)
		}
	}
}

func TestCallsSkipsUnresolvable(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"builtin len", "package m\n\nfunc Use(xs []int) int {\n\treturn len(xs)\n}\n"},
		{"external package", "package m\n\nimport \"strings\"\n\nfunc Use() string {\n\treturn strings.ToUpper(\"x\")\n}\n"},
		{"unknown receiver", "package m\n\nfunc Use(s string) {\n\ts.Foo()\n}\n"},
		{"chained selector", "package m\n\nfunc Use(s string) {\n\t_ = s.Foo().Bar()\n}\n"},
		{"ambiguous method name", `package m

type A struct{}
type B struct{}

func (a A) Do() {}
func (b B) Do() {}

func Use(a A) {
	a.Do()
}
`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "m/m.go", tt.src)
			tree, err := Extract(dir, Options{WithCalls: true})
			if err != nil {
				t.Fatal(err)
			}
			sym := findSym(t, tree, "m", "Use")
			if len(sym.Calls) != 0 {
				t.Errorf("Use.Calls = %v, want none", sym.Calls)
			}
		})
	}
}

func TestCallsDedupAndSort(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", `package m

func Zeta() {}
func Alpha() {}

func User() {
	Alpha()
	Zeta()
	Alpha()
}
`)
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	sym := findSym(t, tree, "m", "User")
	want := []string{"m.Alpha", "m.Zeta"}
	if len(sym.Calls) != len(want) {
		t.Fatalf("User.Calls = %v, want %v", sym.Calls, want)
	}
	for i := range want {
		if sym.Calls[i] != want[i] {
			t.Fatalf("User.Calls = %v, want %v", sym.Calls, want)
		}
	}
}

func TestCallsFunctionLiteralAttribution(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", `package m

func Helper() {}

func User() {
	f := func() {
		Helper()
	}
	f()
}
`)
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	sym := findSym(t, tree, "m", "User")
	if len(sym.Calls) != 1 || sym.Calls[0] != "m.Helper" {
		t.Errorf("User.Calls = %v, want [m.Helper]", sym.Calls)
	}
}

func TestCallsOffByDefault(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", `package m

func Helper() {}

func User() {
	Helper()
}
`)
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range tree.Packages {
		for _, s := range p.Symbols {
			if len(s.Calls) != 0 {
				t.Errorf("symbol %s.%s has Calls %v with flag off", p.Path, s.Name, s.Calls)
			}
		}
	}
}

func TestJSONCallsKey(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", `package m

func Helper() {}

func User() {
	Helper()
}
`)
	withCalls, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := withCalls.JSON(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"calls"`) {
		t.Errorf("JSON with calls should contain the \"calls\" key:\n%s", buf.String())
	}
	without, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := without.JSON(&buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `"calls"`) {
		t.Errorf("JSON without calls should omit the \"calls\" key:\n%s", buf.String())
	}
}

func TestMarkdownCallsLine(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", `package m

func Helper() {}

func User() {
	Helper()
}
`)
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	tree.Markdown(&buf)
	if !strings.Contains(buf.String(), "  - calls: Helper\n") {
		t.Errorf("markdown missing the calls line:\n%s", buf.String())
	}
}

// graphFixture writes a two-package module where beta.Use calls
// alpha.Exported, giving exactly one resolvable cross-package call edge.
func graphFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/demo\n\ngo 1.27\n")
	writeFile(t, dir, "alpha/a.go", "package alpha\n\ntype T struct{}\n\nfunc Exported() {}\n")
	writeFile(t, dir, "beta/b.go", `package beta

import "example.com/demo/alpha"

func Use() {
	alpha.Exported()
}
`)
	return dir
}

func TestMermaidGraph(t *testing.T) {
	dir := graphFixture(t)
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	tree.Mermaid(&buf)
	// Labels sort to alpha.Exported=n0, beta.Use=n1; the single edge is
	// beta.Use --> alpha.Exported.
	want := "flowchart TD\n" +
		"  n1[\"beta.Use\"] --> n0[\"alpha.Exported\"]\n"
	if buf.String() != want {
		t.Errorf("Mermaid output:\ngot:\n%s\nwant:\n%s", buf.String(), want)
	}
}

func TestMermaidDeterministic(t *testing.T) {
	dir := graphFixture(t)
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	var a, b bytes.Buffer
	tree.Mermaid(&a)
	tree.Mermaid(&b)
	if a.String() != b.String() {
		t.Errorf("Mermaid not deterministic:\n%s\nvs\n%s", a.String(), b.String())
	}
}

func TestMermaidEmpty(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", "package m\n\nfunc Helper() {}\n")
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	tree.Mermaid(&buf)
	if buf.String() != "flowchart TD\n" {
		t.Errorf("Mermaid with no edges = %q, want %q", buf.String(), "flowchart TD\n")
	}
}

func TestCallersReverseIndex(t *testing.T) {
	dir := graphFixture(t)
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	tree.Callers(&buf)
	if !strings.Contains(buf.String(), "## alpha.Exported\n- beta.Use\n") {
		t.Errorf("Callers missing the reverse edge:\n%s", buf.String())
	}
}

func TestCallersEmpty(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", "package m\n\nfunc Helper() {}\n")
	tree, err := Extract(dir, Options{WithCalls: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	tree.Callers(&buf)
	if !strings.Contains(buf.String(), "_no resolved call edges_") {
		t.Errorf("Callers with no edges should report empty:\n%s", buf.String())
	}
}

func TestPkgsSummary(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "alpha/a.go", `package alpha

type T struct{}

func Exported() {}

func Todo() { panic("todo") }
`)
	writeFile(t, dir, "beta/b.go", "package beta\n\nfunc Use() {}\n")
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	tree.Pkgs(&buf)
	out := buf.String()
	for _, want := range []string{
		"## alpha  (3 symbols · 1 types · 1 stubs · 0 deps)",
		"## beta  (1 symbols · 0 types · 0 stubs · 0 deps)",
		"_total: 4 symbols, 1 stubs, 0 deps across 2 packages_",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Pkgs missing %q:\n%s", want, out)
		}
	}
}
