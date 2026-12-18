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
			if len(sym.Calls) != 1 || sym.Calls[0] != "T.M" {
				t.Errorf("%s.Calls = %v, want [T.M]", tt.caller, sym.Calls)
			}
		})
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
	if !strings.Contains(buf.String(), "    - calls: m.Helper\n") {
		t.Errorf("markdown missing the calls line:\n%s", buf.String())
	}
}
