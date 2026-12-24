package protoextractor

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/matvievsky/symtree/internal/extractor"
)

// Compile-time proof that ProtoExtractor satisfies the contract.
var _ extractor.Extractor = (*ProtoExtractor)(nil)

// ProtoExtractor adapts the protobuf parser to the language-neutral
// Extractor contract. WithCalls and Options.IncludeTests are no-ops:
// protobuf has no call resolution and no test-file concept.
type ProtoExtractor struct{}

// Name returns the registry name of the protobuf backend.
func (ProtoExtractor) Name() string { return "proto" }

// Extensions returns the file extensions the protobuf backend consumes.
func (ProtoExtractor) Extensions() []string { return []string{".proto"} }

// Extract builds the symbol tree from pre-scanned sources. Per-file
// parse failures become Tree.Warnings and never abort extraction.
// Symbols are grouped by package (sorted by path) and sorted within a
// package by (File, Line). Packages with no symbols are omitted, so
// Deps counts distinct imports across the package's symbol-bearing
// files.
func (ProtoExtractor) Extract(sources []extractor.Source, opts extractor.Options) (*extractor.Tree, error) {
	root := ""
	if len(sources) > 0 {
		root = filepath.Dir(sources[0].Path)
	}
	tree := &extractor.Tree{Root: root, Generated: time.Now().UTC(), Language: "proto"}
	byPkg := map[string][]extractor.Symbol{}
	depsByPkg := map[string]map[string]bool{}
	for _, src := range sources {
		model, err := parseFile(src.Code)
		if err != nil {
			tree.Warnings = append(tree.Warnings, extractor.Warning{File: src.Path, Err: err})
			continue
		}
		hasSyms := len(model.Decls) > 0
		if hasSyms {
			if depsByPkg[src.Pkg] == nil {
				depsByPkg[src.Pkg] = map[string]bool{}
			}
			for _, imp := range model.Imports {
				depsByPkg[src.Pkg][imp] = true
			}
		}
		for _, d := range model.Decls {
			byPkg[src.Pkg] = append(byPkg[src.Pkg], extractor.Symbol{
				Pkg:       src.Pkg,
				Kind:      symbolKind(d.Kind),
				Name:      d.Name,
				Exported:  isExported(d.Name),
				Signature: d.Signature,
				File:      src.Rel,
				Line:      d.Line,
				Members:   d.Members,
			})
		}
	}
	// Sort each package's symbols by (File, Line) for determinism.
	for pkg := range byPkg {
		syms := byPkg[pkg]
		sort.SliceStable(syms, func(i, j int) bool {
			if syms[i].File != syms[j].File {
				return syms[i].File < syms[j].File
			}
			return syms[i].Line < syms[j].Line
		})
	}
	pkgs := make([]string, 0, len(byPkg))
	for p := range byPkg {
		pkgs = append(pkgs, p)
	}
	sort.Strings(pkgs)
	for _, p := range pkgs {
		if !pkgMatches(opts.PkgFilter, p) {
			continue
		}
		tree.Packages = append(tree.Packages, extractor.Package{
			Path:    p,
			Symbols: byPkg[p],
			Deps:    len(depsByPkg[p]),
		})
	}
	return tree, nil
}

func symbolKind(kind string) string {
	switch kind {
	case declMessage:
		return "struct"
	case declEnum:
		return "type"
	case declService:
		return "interface"
	case declRPC:
		return "method"
	}
	return kind
}

func isExported(name string) bool {
	if name == "" {
		return false
	}
	c := name[0]
	return c >= 'A' && c <= 'Z'
}

// ExtractDef resolves one definition query against pre-scanned sources.
// Query forms: "Name" matches any declaration with that simple name
// (top-level or nested); "pkgpath.Name" matches only declarations whose
// Pkg equals pkgpath (everything before the last dot). Empty or
// name-less queries are errors; no match yields an empty result, no
// error. Results are sorted by (Pkg, File, StartLine).
func (ProtoExtractor) ExtractDef(sources []extractor.Source, query string, opts extractor.Options) ([]extractor.Definition, error) {
	pkg, name, err := parseDefQuery(query)
	if err != nil {
		return nil, fmt.Errorf("symbol %q: %w", query, err)
	}
	var out []extractor.Definition
	for _, src := range sources {
		model, perr := parseFile(src.Code)
		if perr != nil {
			continue
		}
		if pkg != "" && src.Pkg != pkg {
			continue
		}
		for _, d := range model.Decls {
			if d.Name != name {
				continue
			}
			out = append(out, definitionFrom(src, d))
		}
	}
	sortDefinitions(out)
	return out, nil
}

func parseDefQuery(query string) (pkg, name string, err error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return "", "", fmt.Errorf("empty symbol name")
	}
	if slash := strings.LastIndexByte(q, '/'); slash >= 0 {
		// Slash form (internal/symtree.Extract style): package path is
		// everything up to the first dot after the last slash.
		rest := q[slash+1:]
		dot := strings.IndexByte(rest, '.')
		if dot >= 0 {
			pkg, name = q[:slash+1+dot], rest[dot+1:]
			if pkg == "" || name == "" {
				return "", "", fmt.Errorf("malformed symbol %q", query)
			}
			return pkg, name, nil
		}
		// No dot after the last slash: fall through to the last-dot
		// form (the whole string is then treated as a bare name).
	}
	if idx := strings.LastIndex(q, "."); idx >= 0 {
		pkg, name = q[:idx], q[idx+1:]
		if pkg == "" || name == "" {
			return "", "", fmt.Errorf("malformed symbol %q", query)
		}
		return pkg, name, nil
	}
	return "", q, nil
}

func definitionFrom(src extractor.Source, d *decl) extractor.Definition {
	startLine := lineAt(src.Code, d.Start)
	endLine := lineAt(src.Code, max(d.End-1, d.Start))
	return extractor.Definition{
		Pkg:       src.Pkg,
		Kind:      symbolKind(d.Kind),
		Name:      d.Name,
		File:      src.Rel,
		StartLine: startLine,
		EndLine:   endLine,
		Source:    string(src.Code[d.Start:d.End]),
		Language:  "proto",
	}
}

func lineAt(src []byte, off int) int {
	line := 1
	for _, b := range src[:min(off, len(src))] {
		if b == '\n' {
			line++
		}
	}
	return line
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func sortDefinitions(defs []extractor.Definition) {
	sort.Slice(defs, func(i, j int) bool {
		if defs[i].Pkg != defs[j].Pkg {
			return defs[i].Pkg < defs[j].Pkg
		}
		if defs[i].File != defs[j].File {
			return defs[i].File < defs[j].File
		}
		return defs[i].StartLine < defs[j].StartLine
	})
}

// Defs extracts definitions for names under root, scanning once and
// resolving each name independently in request order. It returns found
// definitions grouped per name in request order, the names with no
// match, and scan+parse warnings. A malformed query is an error.
func Defs(root string, opts extractor.Options, names []string) ([]extractor.Definition, []string, []extractor.Warning, error) {
	sources, scanWarnings, _, _, err := Scan(root, opts)
	if err != nil {
		return nil, nil, nil, err
	}
	var found []extractor.Definition
	var missing []string
	var warnings = scanWarnings
	ex := ProtoExtractor{}
	for _, raw := range names {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		defs, derr := ex.ExtractDef(sources, raw, opts)
		if derr != nil {
			return nil, nil, nil, derr
		}
		if len(defs) == 0 {
			missing = append(missing, raw)
			continue
		}
		found = append(found, defs...)
	}
	// Collect parse warnings from sources that failed to parse, once.
	for _, src := range sources {
		if _, perr := parseFile(src.Code); perr != nil {
			warnings = append(warnings, extractor.Warning{File: src.Path, Err: perr})
		}
	}
	return found, missing, warnings, nil
}
