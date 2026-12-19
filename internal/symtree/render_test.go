package symtree

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMarkdownGolden(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m/m.go", `package m

// Reader reads.
type Reader interface {
	Read() error
}

func Go() {}
`)
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	tree.Generated = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var buf bytes.Buffer
	tree.Markdown(&buf)
	want := "# symtree — " + dir + `

_` + "generated 2026-01-02T03:04:05Z · ~51 tokens · read-only go/ast inspection · _test.go excluded unless -with-tests_" + `

## m  (2 symbols)

### types (1)

- ` + "`interface Reader`" + ` — m/m.go:4 · exported
    - Read() error

### funcs/methods (1)

- ` + "`func Go()`" + ` — m/m.go:8 · exported

---
_total: 2 symbols across 1 packages_
`
	if got := buf.String(); got != want {
		t.Errorf("markdown mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestRenderJSON(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "demo/demo.go", "package demo\n\nfunc F() {}\n")
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	tree.Generated = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var buf bytes.Buffer
	if err := tree.JSON(&buf); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Generated string `json:"generated"`
		Root      string `json:"root"`
		Packages  []struct {
			Path    string   `json:"path"`
			Symbols []Symbol `json:"symbols"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	if doc.Generated != "2026-01-02T03:04:05Z" {
		t.Errorf("generated = %q", doc.Generated)
	}
	if doc.Root != dir {
		t.Errorf("root = %q, want %q", doc.Root, dir)
	}
	if len(doc.Packages) != 1 || doc.Packages[0].Path != "demo" {
		t.Fatalf("packages = %+v", doc.Packages)
	}
	if len(doc.Packages[0].Symbols) != 1 || doc.Packages[0].Symbols[0].Name != "F" {
		t.Errorf("symbols = %+v", doc.Packages[0].Symbols)
	}
}

func TestJSONOmitsEmptyStubAndTags(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "m.go", "package m\n\nfunc F() {}\n")
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tree.JSON(&buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `"stub"`) {
		t.Error("empty stub should be omitted")
	}
	if strings.Contains(buf.String(), `"tags"`) {
		t.Error("empty tags should be omitted")
	}
}
