package lspclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestParseLocationsLocationAndLink(t *testing.T) {
	dir := t.TempDir()
	code := "package p\n\ntype MemStore struct {\n\tdata map[string]string\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "mem.go"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	uri, err := fileURI(filepath.Join(dir, "mem.go"))
	if err != nil {
		t.Fatal(err)
	}
	result := json.RawMessage(fmt.Sprintf(`[`+
		// Plain Location.
		`{"uri":%q,"range":{"start":{"line":2,"character":5},"end":{"line":2,"character":14}}},`+
		// LocationLink with a selection range (and a decoy targetRange).
		`{"targetUri":%q,"targetSelectionRange":{"start":{"line":0,"character":0},"end":{"line":0,"character":7}},"targetRange":{"start":{"line":0,"character":0},"end":{"line":4,"character":1}}},`+
		// Duplicate of the first: must collapse.
		`{"uri":%q,"range":{"start":{"line":2,"character":5},"end":{"line":2,"character":14}}}`+
		`]`, uri, uri, uri))
	locs, err := parseLocations(result, dir)
	if err != nil {
		t.Fatalf("parseLocations: %v", err)
	}
	want := []NavLocation{
		{File: "mem.go", Line: 1, Col: 1, Snippet: "package p"},
		{File: "mem.go", Line: 3, Col: 6, Snippet: "type MemStore struct {"},
	}
	if len(locs) != len(want) {
		t.Fatalf("locations = %v, want %v", locs, want)
	}
	for i := range want {
		if locs[i] != want[i] {
			t.Fatalf("location %d = %+v, want %+v", i, locs[i], want[i])
		}
	}
}

func TestParseLocationsTargetRangeFallback(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte("package p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uri, err := fileURI(filepath.Join(dir, "x.go"))
	if err != nil {
		t.Fatal(err)
	}
	result := json.RawMessage(fmt.Sprintf(
		`[{"targetUri":%q,"targetRange":{"start":{"line":0,"character":3},"end":{"line":0,"character":4}}}]`, uri))
	locs, err := parseLocations(result, dir)
	if err != nil {
		t.Fatalf("parseLocations: %v", err)
	}
	want := NavLocation{File: "x.go", Line: 1, Col: 4, Snippet: "package p"}
	if len(locs) != 1 || locs[0] != want {
		t.Fatalf("locations = %v, want [%+v]", locs, want)
	}
}

func TestParseLocationsEmptyAndJunk(t *testing.T) {
	for _, in := range []string{"", "null"} {
		locs, err := parseLocations(json.RawMessage(in), "/tmp")
		if err != nil || locs != nil {
			t.Fatalf("parseLocations(%q) = %v, %v", in, locs, err)
		}
	}
	dir := t.TempDir()
	// Elements without a usable position, and a foreign scheme with one.
	result := json.RawMessage(`[{}, {"uri": "http://x/y"}, {"uri": "not a uri"}]`)
	locs, err := parseLocations(result, dir)
	if err != nil {
		t.Fatalf("parseLocations: %v", err)
	}
	if len(locs) != 0 {
		t.Fatalf("junk produced locations: %v", locs)
	}
}

func TestParseLocationsOutsideRootStaysAbsolute(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	path := filepath.Join(other, "y.go")
	if err := os.WriteFile(path, []byte("package q\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uri, err := fileURI(path)
	if err != nil {
		t.Fatal(err)
	}
	result := json.RawMessage(fmt.Sprintf(
		`[{"uri":%q,"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}}}]`, uri))
	locs, err := parseLocations(result, dir)
	if err != nil {
		t.Fatalf("parseLocations: %v", err)
	}
	if len(locs) != 1 || locs[0].File != path {
		t.Fatalf("locations = %v, want an absolute path outside the root", locs)
	}
}

func TestNavResultMarkdown(t *testing.T) {
	impl := &NavResult{
		Kind:      NavImplementations,
		Target:    "Store",
		DeclFile:  "store/store.go",
		DeclLine:  11,
		Locations: []NavLocation{{File: "store/mem.go", Line: 14, Snippet: "type MemStore struct"}},
	}
	var buf bytes.Buffer
	impl.Markdown(&buf)
	want := "## implementations of Store (store/store.go:11)\n\n- `type MemStore struct` — store/mem.go:14\n"
	if buf.String() != want {
		t.Fatalf("markdown = %q, want %q", buf.String(), want)
	}

	refs := &NavResult{
		Kind:      NavReferences,
		Target:    "Store.Get",
		DeclFile:  "store/store.go",
		DeclLine:  12,
		Locations: []NavLocation{{File: "handler/user.go", Line: 45, Snippet: "data, err := h.store.Get(ctx, id)"}},
	}
	buf.Reset()
	refs.Markdown(&buf)
	want = "## references to Store.Get (store/store.go:12)\n\n- `handler/user.go:45` — `data, err := h.store.Get(ctx, id)`\n"
	if buf.String() != want {
		t.Fatalf("markdown = %q, want %q", buf.String(), want)
	}
}

func TestNavResultJSON(t *testing.T) {
	r := &NavResult{Kind: NavReferences, Target: "Store.Get"}
	var buf bytes.Buffer
	if err := r.JSON(&buf); err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"target\": \"Store.Get\",\n  \"locations\": []\n}\n"
	if buf.String() != want {
		t.Fatalf("json = %q, want %q", buf.String(), want)
	}

	r.Locations = []NavLocation{{File: "a.go", Line: 2, Col: 5, Snippet: "x := 1"}}
	buf.Reset()
	if err := r.JSON(&buf); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Target    string        `json:"target"`
		Locations []NavLocation `json:"locations"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Target != "Store.Get" || len(out.Locations) != 1 ||
		out.Locations[0].File != "a.go" || out.Locations[0].Line != 2 ||
		out.Locations[0].Col != 5 || out.Locations[0].Snippet != "x := 1" {
		t.Fatalf("json round trip: %s", buf.String())
	}
}

func TestSourceLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.go")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := sourceLine(path, 2)
	if err != nil || string(got) != "two" {
		t.Fatalf("sourceLine = %q, %v", got, err)
	}
	if _, err := sourceLine(path, 0); err == nil {
		t.Fatal("line 0 should fail")
	}
	if _, err := sourceLine(path, 99); err == nil {
		t.Fatal("line 99 should fail")
	}
}
