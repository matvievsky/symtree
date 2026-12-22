package extractor

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMarkdownGolden(t *testing.T) {
	dir := t.TempDir()
	tree := &Tree{
		Root:      dir,
		Generated: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Packages: []Package{{
			Path: "m",
			Symbols: []Symbol{
				{Pkg: "m", Kind: "interface", Name: "Reader", Exported: true, Signature: "interface Reader", File: "m/m.go", Line: 4, Members: []string{"Read() error"}},
				{Pkg: "m", Kind: "func", Name: "Go", Exported: true, Signature: "func Go()", File: "m/m.go", Line: 8},
			},
		}},
	}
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
	tree := &Tree{
		Root:      dir,
		Generated: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Packages: []Package{{
			Path:    "demo",
			Symbols: []Symbol{{Pkg: "demo", Kind: "func", Name: "F", Exported: true, Signature: "func F()", File: "demo/demo.go", Line: 3}},
		}},
	}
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
	tree := &Tree{
		Root: dir,
		Packages: []Package{{
			Path:    "m",
			Symbols: []Symbol{{Pkg: "m", Kind: "func", Name: "F", Exported: true, Signature: "func F()", File: "m.go", Line: 3}},
		}},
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

func TestJSONIgnoredFiles(t *testing.T) {
	dir := t.TempDir()
	newTree := func(ignoredFiles int) *Tree {
		return &Tree{
			Root: dir,
			Packages: []Package{{
				Path:    "m",
				Symbols: []Symbol{{Pkg: "m", Kind: "func", Name: "F", Exported: true, Signature: "func F()", File: "m.go", Line: 3}},
			}},
			IgnoredFiles: ignoredFiles,
		}
	}
	var buf bytes.Buffer
	if err := newTree(3).JSON(&buf); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, `"ignored_files": 3`) {
		t.Errorf("ignored_files should be emitted when > 0:\n%s", got)
	}
	buf.Reset()
	if err := newTree(0).JSON(&buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `"ignored_files"`) {
		t.Error("ignored_files should be omitted when 0")
	}
}
