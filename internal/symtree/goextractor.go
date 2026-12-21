package symtree

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/matvievsky/symtree/internal/extractor"
)

// Compile-time proof that GoExtractor satisfies the contract.
var _ extractor.Extractor = (*GoExtractor)(nil)

// GoExtractor adapts the Go engine to the language-neutral Extractor
// contract. The dir-based entry points (Extract, Defs) remain the CLI
// path; GoExtractor serves registry selection and programmatic callers.
type GoExtractor struct{}

// Name returns the registry name of the Go backend.
func (GoExtractor) Name() string { return "go" }

// Extensions returns the file extensions the Go backend consumes.
func (GoExtractor) Extensions() []string { return []string{".go"} }

// Extract builds the symbol tree from pre-scanned sources. Tree.Root is a
// best-effort parent directory of the first source; the dir-based Extract
// remains the authoritative CLI path, which scans the file system itself.
// Scan warnings cannot occur here (sources arrive already selected), so
// Tree.Warnings collects only parse failures. WithCalls mirrors Extract:
// call edges are resolved across every package of the module.
func (GoExtractor) Extract(sources []Source, opts Options) (*Tree, error) {
	root := ""
	if len(sources) > 0 {
		root = filepath.Dir(sources[0].Path)
	}
	var rec *callRecorder
	if opts.WithCalls {
		rec = newCallRecorder(readModulePath(root))
	}
	return buildTree(root, sources, nil, opts, rec), nil
}

// ExtractDef resolves one definition query against pre-scanned sources,
// mirroring Defs' matching, its ambiguous "X.Y" retry, and its deterministic
// ordering. The contract has no channel for Missing or Warnings: a query
// that matches nothing yields an empty result, and parse failures are
// dropped. opts is unused — file selection already happened when the
// sources were scanned.
func (GoExtractor) ExtractDef(sources []Source, query string, opts Options) ([]extractor.Definition, error) {
	files, _ := parseSources(sources)
	q, perr := parseDefName(query)
	if perr != nil {
		return nil, fmt.Errorf("symbol %q: %w", query, perr)
	}
	find := func(q defQuery) []DefSpec {
		var matches []DefSpec
		for _, pf := range files {
			if q.pkg != "" && pf.src.Pkg != q.pkg {
				continue
			}
			matches = append(matches, matchDefs(pf.fset, pf.src, pf.f, q)...)
		}
		return matches
	}
	matches := find(q)
	if len(matches) == 0 && q.pkg == "" && q.recv != "" {
		// "X.Y" without a package path is ambiguous: X may be a
		// receiver type or a top-level package directory. Retry as
		// a qualified package path before giving up.
		matches = find(defQuery{pkg: q.recv, name: q.name})
	}
	if len(matches) == 0 {
		return nil, nil
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Pkg != matches[j].Pkg {
			return matches[i].Pkg < matches[j].Pkg
		}
		if matches[i].File != matches[j].File {
			return matches[i].File < matches[j].File
		}
		return matches[i].StartLine < matches[j].StartLine
	})
	return matches, nil
}
