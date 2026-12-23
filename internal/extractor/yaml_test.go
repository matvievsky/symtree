package extractor

import (
	"bytes"
	"testing"
	"time"
)

var yamlFixedTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func TestYAMLFullSymbol(t *testing.T) {
	tree := Tree{
		Root:      "/repo",
		Generated: yamlFixedTime,
		Packages: []Package{
			{
				Path: "internal/foo",
				Symbols: []Symbol{
					{
						Pkg:       "internal/foo",
						Kind:      "func",
						Name:      "Bar",
						Exported:  true,
						Signature: "func Bar() error",
						Calls:     []string{"Bar.Baz"},
						File:      "foo.go",
						Line:      10,
						Tags:      []string{"stub"},
						Stub:      "TODO",
						Members:   []string{"Field string"},
					},
				},
			},
		},
	}
	want := `root: "/repo"
generated: "2026-01-02T03:04:05Z"
packages:
  - path: "internal/foo"
    symbols:
      - pkg: "internal/foo"
        kind: "func"
        name: "Bar"
        exported: true
        signature: "func Bar() error"
        calls:
          - "Bar.Baz"
        file: "foo.go"
        line: 10
        tags:
          - "stub"
        stub: "TODO"
        members:
          - "Field string"
`
	var buf bytes.Buffer
	if err := tree.YAML(&buf); err != nil {
		t.Fatalf("YAML returned error: %v", err)
	}
	if buf.String() != want {
		t.Errorf("YAML output mismatch:\n--- got ---\n%s\n--- want ---\n%s", buf.String(), want)
	}
}

func TestYAMLMinimalSymbol(t *testing.T) {
	tree := Tree{
		Root:      "/repo",
		Generated: yamlFixedTime,
		Packages: []Package{
			{
				Path: "a",
				Symbols: []Symbol{
					{
						Pkg:       "a",
						Kind:      "func",
						Name:      "F",
						Exported:  false,
						Signature: "func F()",
						File:      "a.go",
						Line:      1,
					},
				},
			},
		},
	}
	want := `root: "/repo"
generated: "2026-01-02T03:04:05Z"
packages:
  - path: "a"
    symbols:
      - pkg: "a"
        kind: "func"
        name: "F"
        exported: false
        signature: "func F()"
        file: "a.go"
        line: 1
`
	var buf bytes.Buffer
	if err := tree.YAML(&buf); err != nil {
		t.Fatalf("YAML returned error: %v", err)
	}
	if buf.String() != want {
		t.Errorf("YAML output mismatch:\n--- got ---\n%s\n--- want ---\n%s", buf.String(), want)
	}
}

func TestYAMLIgnoredFiles(t *testing.T) {
	base := Tree{
		Root:      "/repo",
		Generated: yamlFixedTime,
	}
	withIgnored := base
	withIgnored.IgnoredFiles = 3
	var buf bytes.Buffer
	if err := withIgnored.YAML(&buf); err != nil {
		t.Fatalf("YAML returned error: %v", err)
	}
	if got := buf.String(); got != "root: \"/repo\"\ngenerated: \"2026-01-02T03:04:05Z\"\npackages: []\nignored_files: 3\n" {
		t.Errorf("YAML output mismatch:\n--- got ---\n%s", got)
	}

	var buf2 bytes.Buffer
	if err := base.YAML(&buf2); err != nil {
		t.Fatalf("YAML returned error: %v", err)
	}
	if got := buf2.String(); got != "root: \"/repo\"\ngenerated: \"2026-01-02T03:04:05Z\"\npackages: []\n" {
		t.Errorf("YAML output mismatch:\n--- got ---\n%s", got)
	}
}

func TestYAMLEscaping(t *testing.T) {
	tree := Tree{
		Root:      "/repo",
		Generated: yamlFixedTime,
		Packages: []Package{
			{
				Path: `q"b\p`,
				Symbols: []Symbol{
					{
						Pkg:       "a",
						Kind:      "func",
						Name:      "F",
						Signature: "line1\nline2\ttabbed",
						File:      "a.go",
						Line:      1,
					},
				},
			},
		},
	}
	var buf bytes.Buffer
	if err := tree.YAML(&buf); err != nil {
		t.Fatalf("YAML returned error: %v", err)
	}
	got := buf.String()
	if !bytes.Contains([]byte(got), []byte(`  - path: "q\"b\\p"`)) {
		t.Errorf("expected escaped path line, got:\n%s", got)
	}
	if !bytes.Contains([]byte(got), []byte(`        signature: "line1\nline2\ttabbed"`)) {
		t.Errorf("expected escaped signature line, got:\n%s", got)
	}
}

func TestYAMLDeterminism(t *testing.T) {
	tree := Tree{
		Root:      "/repo",
		Generated: yamlFixedTime,
		Packages: []Package{
			{
				Path: "internal/foo",
				Symbols: []Symbol{
					{
						Pkg:       "internal/foo",
						Kind:      "func",
						Name:      "Bar",
						Exported:  true,
						Signature: "func Bar() error",
						Calls:     []string{"Bar.Baz"},
						File:      "foo.go",
						Line:      10,
						Tags:      []string{"stub"},
						Stub:      "TODO",
						Members:   []string{"Field string"},
					},
				},
			},
		},
	}
	var buf1, buf2 bytes.Buffer
	if err := tree.YAML(&buf1); err != nil {
		t.Fatalf("first YAML call returned error: %v", err)
	}
	if err := tree.YAML(&buf2); err != nil {
		t.Fatalf("second YAML call returned error: %v", err)
	}
	if buf1.String() != buf2.String() {
		t.Errorf("YAML output not deterministic:\n--- first ---\n%s\n--- second ---\n%s", buf1.String(), buf2.String())
	}
}

func TestYAMLEmptyTree(t *testing.T) {
	tree := Tree{
		Root:      "",
		Generated: yamlFixedTime,
	}
	want := "root: \"\"\ngenerated: \"2026-01-02T03:04:05Z\"\npackages: []\n"
	var buf bytes.Buffer
	if err := tree.YAML(&buf); err != nil {
		t.Fatalf("YAML returned error: %v", err)
	}
	if buf.String() != want {
		t.Errorf("YAML output mismatch:\n--- got ---\n%s\n--- want ---\n%s", buf.String(), want)
	}
}
