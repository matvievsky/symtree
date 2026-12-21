package lspclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/matvievsky/symtree/internal/symtree"
)

// NavKind distinguishes the two navigation queries.
type NavKind int

const (
	// NavImplementations is textDocument/implementation.
	NavImplementations NavKind = iota
	// NavReferences is textDocument/references with
	// context.includeDeclaration=false.
	NavReferences
)

// NavLocation is one resolved hit: a repo-relative file, a 1-based line, a
// 1-based column counted in UTF-16 code units (what LSP reports), and the
// trimmed source line for context.
type NavLocation struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Col     int    `json:"col"`
	Snippet string `json:"snippet"`
}

// NavResult is the outcome of an -impl or -refs query: the target symbol,
// its declaration anchor, and every hit, deduplicated and sorted.
type NavResult struct {
	Kind      NavKind
	Target    string // symbol name as queried
	DeclFile  string // repo-relative file of the declaration
	DeclLine  int    // 1-based line of the declaration
	Locations []NavLocation
}

// Implementations resolves symbol under client.RootDir and asks gopls for
// its implementations (textDocument/implementation at the symbol's
// declaration position). Symbol names use the same formats -def accepts;
// resolution reuses the -def matcher (symtree.Resolve).
func Implementations(ctx context.Context, client Options, resolve symtree.Options, symbol string) (*NavResult, error) {
	return navigate(ctx, client, resolve, symbol, NavImplementations)
}

// References resolves symbol under client.RootDir and asks gopls for its
// references (textDocument/references, includeDeclaration=false).
func References(ctx context.Context, client Options, resolve symtree.Options, symbol string) (*NavResult, error) {
	return navigate(ctx, client, resolve, symbol, NavReferences)
}

// Warmup starts a session for client.RootDir, waits for the workspace to be
// ready (the same handshake every query performs), and tears the session
// down again, returning how long the whole thing took. With the shared
// daemon (-remote=auto) this leaves gopls warm for later queries.
func Warmup(ctx context.Context, client Options) (time.Duration, error) {
	start := time.Now()
	c, err := Start(ctx, client)
	if err != nil {
		return 0, err
	}
	return time.Since(start), c.Close()
}

// navigate is the shared flow of -impl and -refs: resolve the symbol with
// the AST scanner, then navigate from its declaration.
func navigate(ctx context.Context, client Options, resolve symtree.Options, symbol string, kind NavKind) (*NavResult, error) {
	sym, err := symtree.Resolve(client.RootDir, resolve, symbol)
	if err != nil {
		return nil, err
	}
	return Navigate(ctx, client, sym, kind)
}

// Navigate asks the language server for the implementations or references
// of an already-resolved symbol (see symtree.Resolve): it opens the
// declaration file, requests the hits, and renders them as deduplicated,
// deterministic locations. The CLI resolves the target once up front so a
// missing server can fall back to the AST scanner on the same anchor.
func Navigate(ctx context.Context, client Options, sym *symtree.ResolvedSymbol, kind NavKind) (*NavResult, error) {
	c, err := Start(ctx, client)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	if err := c.DidOpen(ctx, sym.Path); err != nil {
		return nil, fmt.Errorf("lsp: open %s: %w", sym.File, err)
	}
	line, err := sourceLine(sym.Path, sym.Line)
	if err != nil {
		return nil, err
	}
	uri := fileURI(sym.Path)
	// LSP positions are 0-based and counted in UTF-16 code units; the
	// resolver reports a 1-based byte column.
	params := map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position": map[string]any{
			"line":      sym.Line - 1,
			"character": UTF16Column(line, sym.Col-1),
		},
	}
	method := "textDocument/implementation"
	if kind == NavReferences {
		method = "textDocument/references"
		params["context"] = map[string]any{"includeDeclaration": false}
	}
	result, err := c.Request(ctx, method, params)
	if err != nil {
		return nil, err
	}
	absDir, err := filepath.Abs(client.RootDir)
	if err != nil {
		return nil, err
	}
	locs, err := parseLocations(result, absDir)
	if err != nil {
		return nil, err
	}
	return &NavResult{
		Kind:      kind,
		Target:    sym.Name,
		DeclFile:  sym.File,
		DeclLine:  sym.Line,
		Locations: locs,
	}, nil
}

// sourceLine returns the bytes of a 1-based line number of path.
func sourceLine(path string, line int) ([]byte, error) {
	code, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("lsp: read %s: %w", path, err)
	}
	lines := strings.Split(string(code), "\n")
	if line < 1 || line > len(lines) {
		return nil, fmt.Errorf("lsp: line %d out of range in %s", line, path)
	}
	return []byte(lines[line-1]), nil
}

// parseLocations converts an LSP result payload (Location[], LocationLink[],
// or null) into deduplicated NavLocations sorted by (file, line, col), with
// repo-relative paths and trimmed source-line snippets.
func parseLocations(result json.RawMessage, absRoot string) ([]NavLocation, error) {
	if len(result) == 0 || string(result) == "null" {
		return nil, nil
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(result, &raws); err != nil {
		return nil, fmt.Errorf("lsp: parse locations: %w", err)
	}
	cache := &lineCache{}
	type seenKey struct {
		file string
		line int
		col  int
	}
	seen := map[seenKey]bool{}
	out := make([]NavLocation, 0, len(raws))
	for _, raw := range raws {
		loc, ok, err := parseOneLocation(raw, absRoot, cache)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		k := seenKey{loc.File, loc.Line, loc.Col}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, loc)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
	return out, nil
}

// parseOneLocation decodes one result element, accepting both the plain
// Location form and the LocationLink form (targetUri plus a selection
// range, falling back to targetRange). ok is false for elements that carry
// no usable position.
func parseOneLocation(raw json.RawMessage, absRoot string, cache *lineCache) (NavLocation, bool, error) {
	var el struct {
		URI                  string    `json:"uri"`
		TargetURI            string    `json:"targetUri"`
		Range                *navRange `json:"range"`
		TargetSelectionRange *navRange `json:"targetSelectionRange"`
		TargetRange          *navRange `json:"targetRange"`
	}
	if err := json.Unmarshal(raw, &el); err != nil {
		return NavLocation{}, false, fmt.Errorf("lsp: parse location: %w", err)
	}
	uri, r := el.URI, el.Range
	if uri == "" {
		uri = el.TargetURI
		r = el.TargetSelectionRange
		if r == nil {
			r = el.TargetRange
		}
	}
	if uri == "" || r == nil {
		return NavLocation{}, false, nil
	}
	path, err := uriPath(uri)
	if err != nil {
		return NavLocation{}, false, err
	}
	return NavLocation{
		File:    relTo(absRoot, path),
		Line:    r.Start.Line + 1,
		Col:     r.Start.Character + 1,
		Snippet: cache.snippet(path, r.Start.Line+1),
	}, true, nil
}

type navRange struct {
	Start navCoord `json:"start"`
	End   navCoord `json:"end"`
}

type navCoord struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// relTo makes path relative to absRoot when it lies underneath, and leaves
// it absolute otherwise (hits outside the scanned directory keep their
// context instead of rendering as ../../ chains).
func relTo(absRoot, path string) string {
	rel, err := filepath.Rel(absRoot, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return rel
}

// lineCache memoizes source lines so many hits in one file read it once.
type lineCache struct {
	files map[string][]string
}

func (c *lineCache) snippet(path string, line int) string {
	if c.files == nil {
		c.files = map[string][]string{}
	}
	lines, ok := c.files[path]
	if !ok {
		code, err := os.ReadFile(path)
		if err != nil {
			lines = nil
		} else {
			lines = strings.Split(string(code), "\n")
		}
		c.files[path] = lines
	}
	if line < 1 || line > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[line-1])
}

// Markdown writes the query result exactly as the CLI contract defines:
//
//	## implementations of Store (store/store.go:11)
//
//	- `type MemStore struct` — store/mem.go:14
//
// or, for references:
//
//	## references to Store.Get (store/store.go:12)
//
//	- `handler/user.go:45` — `data, err := h.store.Get(ctx, id)`
func (r *NavResult) Markdown(w io.Writer) {
	noun, prep := "implementations", "of"
	if r.Kind == NavReferences {
		noun, prep = "references", "to"
	}
	fmt.Fprintf(w, "## %s %s %s (%s:%d)\n\n", noun, prep, r.Target, r.DeclFile, r.DeclLine)
	for _, loc := range r.Locations {
		if r.Kind == NavReferences {
			fmt.Fprintf(w, "- `%s:%d` — `%s`\n", loc.File, loc.Line, loc.Snippet)
		} else {
			fmt.Fprintf(w, "- `%s` — %s:%d\n", loc.Snippet, loc.File, loc.Line)
		}
	}
}

// JSON writes the result as {"target": ..., "locations": [...]} with an
// empty array when nothing matched.
func (r *NavResult) JSON(w io.Writer) error {
	out := struct {
		Target    string        `json:"target"`
		Locations []NavLocation `json:"locations"`
	}{Target: r.Target, Locations: r.Locations}
	if out.Locations == nil {
		out.Locations = []NavLocation{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
