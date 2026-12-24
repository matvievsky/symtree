package symtree

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"sort"
	"strings"
)

// DefResult is the outcome of a -def extraction. Found keeps declarations in
// request order; one requested name may contribute several matches (a short
// name colliding across packages), and each match group is sorted by package
// path, file, and start line for deterministic output. Missing lists the
// requested names that matched nothing. Warnings collects per-file read and
// parse failures encountered while scanning.
type DefResult struct {
	Found    []DefSpec
	Missing  []string
	Warnings []Warning
}

// defQuery is one parsed -def entry: an optional package-path filter, an
// optional normalized receiver base type, and the bare symbol name.
type defQuery struct {
	pkg  string
	recv string
	name string
}

// parsedFile is one scanned source together with its parsed AST.
type parsedFile struct {
	src  Source
	fset *token.FileSet
	f    *ast.File
}

// parseSources parses every scanned source, returning the files that parsed
// and a Warning for each file that failed. It is shared by Defs and Resolve
// so both see identical parse-and-select behavior.
func parseSources(sources []Source) ([]parsedFile, []Warning) {
	var files []parsedFile
	var warnings []Warning
	for _, src := range sources {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, src.Path, src.Code, parser.ParseComments)
		if err != nil {
			warnings = append(warnings, Warning{File: src.Path, Err: err})
			continue
		}
		files = append(files, parsedFile{src: src, fset: fset, f: f})
	}
	return files, warnings
}

// Defs extracts the source of the named declarations under dir. Every entry
// of names is resolved independently (see parseDefName for the accepted
// forms) and results keep the request order. Files are selected exactly as
// Extract would select them, so Options.PkgFilter and Options.IncludeTests
// apply to -def as well. A name that matches nothing is reported in
// DefResult.Missing rather than as an error; malformed entries are rejected
// with an error.
//
// When a name is missing from the ignore-filtered scan and that scan cut
// files or directories with ignore rules (Options.NoIgnore, .symtreeignore,
// or Options.IgnorePatterns), Defs re-scans with the rules disabled and
// resolves the missing names against the wider source set. Declarations
// found only in ignored files are returned with DefSpec.Ignored set, so
// Markdown marks them with a trailing " [ignored]" and JSON carries
// "ignored": true. The fallback never fails the call: if the re-scan errors,
// the primary result stands. With no ignore rules in effect the counters
// stay zero, the re-scan never runs, and behavior is byte-identical to a
// scan without the fallback.
func Defs(dir string, opts Options, names []string) (*DefResult, error) {
	scanRes, err := scan(dir, opts)
	if err != nil {
		return nil, err
	}
	groups, missing, warnings, err := defsFromSources(scanRes.sources, scanRes.warnings, names)
	if err != nil {
		return nil, err
	}
	// Ignore fallback: a missing name may live in a file the ignore rules
	// cut. Re-scan with rules disabled and resolve only the missing names;
	// the counters gate the re-scan, so a plain typo with no rules in
	// effect never pays for a second parse.
	if len(missing) > 0 && (scanRes.ignoredFiles > 0 || scanRes.ignoredDirs > 0) {
		fullOpts := opts
		fullOpts.NoIgnore = true
		if fullScan, ferr := scan(dir, fullOpts); ferr == nil {
			groups, warnings = rescueIgnoredDefs(names, groups, missing, warnings, fullScan)
		}
	}
	res := &DefResult{Warnings: warnings}
	for i, raw := range names {
		if groups[i] == nil {
			if strings.TrimSpace(raw) != "" {
				res.Missing = append(res.Missing, raw)
			}
			continue
		}
		res.Found = append(res.Found, groups[i]...)
	}
	return res, nil
}

// defsFromSources is the resolution core of Defs: it resolves every entry of
// names against already-scanned sources, keeping the request order, and
// returns one match group per request entry — groups[i] holds the sorted
// matches for names[i], nil when the name matched nothing or was blank —
// plus the request indices of the names that matched nothing, in request
// order. Grouping per name lets the ignore fallback in Defs interleave
// rescued declarations at their request position instead of appending them.
// GoExtractor.ExtractDef mirrors this matching for single queries.
func defsFromSources(sources []Source, scanWarnings []Warning, names []string) ([][]DefSpec, []int, []Warning, error) {
	files, parseWarnings := parseSources(sources)
	warnings := append(scanWarnings, parseWarnings...)
	groups := make([][]DefSpec, len(names))
	var missing []int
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
	for i, raw := range names {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		q, perr := parseDefName(raw)
		if perr != nil {
			return nil, nil, nil, fmt.Errorf("symbol %q: %w", raw, perr)
		}
		matches := find(q)
		if len(matches) == 0 && q.pkg == "" && q.recv != "" {
			// "X.Y" without a package path is ambiguous: X may be a
			// receiver type or a top-level package directory. Retry as
			// a qualified package path before giving up.
			matches = find(defQuery{pkg: q.recv, name: q.name})
		}
		if len(matches) == 0 {
			missing = append(missing, i)
			continue
		}
		sortDefs(matches)
		groups[i] = matches
	}
	return groups, missing, warnings, nil
}

// sortDefs orders declaration matches deterministically by package path,
// file, and start line.
func sortDefs(matches []DefSpec) {
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Pkg != matches[j].Pkg {
			return matches[i].Pkg < matches[j].Pkg
		}
		if matches[i].File != matches[j].File {
			return matches[i].File < matches[j].File
		}
		return matches[i].StartLine < matches[j].StartLine
	})
}

// rescueIgnoredDefs re-resolves the missing names against the full
// (no-ignore) scan and merges the outcome into groups: names found only in
// files the primary scan cut get their matches marked Ignored and placed at
// their request position; names the full scan also misses keep a nil group
// and stay in Missing. The full scan's warnings are merged in, deduplicated
// by file and error: the re-scan re-warns on the same broken files the
// primary scan already reported.
func rescueIgnoredDefs(names []string, groups [][]DefSpec, missing []int, warnings []Warning, full *scanResult) ([][]DefSpec, []Warning) {
	missingNames := make([]string, len(missing))
	for j, i := range missing {
		missingNames[j] = names[i]
	}
	fullGroups, _, fullWarnings, err := defsFromSources(full.sources, full.warnings, missingNames)
	if err != nil {
		// Unreachable: every name parsed cleanly in the primary pass.
		return groups, warnings
	}
	warnings = mergeWarnings(warnings, fullWarnings)
	for j, i := range missing {
		matches := fullGroups[j]
		if len(matches) == 0 {
			continue
		}
		for k := range matches {
			matches[k].Ignored = true
		}
		groups[i] = matches
	}
	return groups, warnings
}

// mergeWarnings appends the extra warnings to base, dropping any (File, Err)
// pair already present: the no-ignore re-scan re-warns on the same broken
// files, and a warning must never be reported twice.
func mergeWarnings(base, extra []Warning) []Warning {
	seen := make(map[string]bool, len(base))
	for _, w := range base {
		seen[warningKey(w)] = true
	}
	for _, w := range extra {
		key := warningKey(w)
		if seen[key] {
			continue
		}
		seen[key] = true
		base = append(base, w)
	}
	return base
}

// warningKey is the deduplication key of a warning: its file path and the
// text of its error.
func warningKey(w Warning) string {
	if w.Err == nil {
		return w.File
	}
	return w.File + "\x00" + w.Err.Error()
}

// parseDefName parses one -def entry into a package filter, a normalized
// receiver base type, and a bare symbol name. Accepted forms:
//
//	Extract                            short name
//	callRecorder.edge                  method with receiver
//	(*callRecorder).edge               method with pointer receiver
//	internal/symtree.Extract           qualified by package path
//	internal/symtree.callRecorder.edge qualified method
func parseDefName(s string) (defQuery, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return defQuery{}, fmt.Errorf("empty symbol name")
	}
	q := defQuery{}
	rest := s
	if slash := strings.LastIndexByte(s, '/'); slash >= 0 {
		// Qualified form: the package path is everything up to the first
		// '.' after the last '/', so dots inside the path (import-style
		// paths) do not break the split.
		dot := strings.IndexByte(s[slash:], '.')
		if dot < 0 {
			return defQuery{}, fmt.Errorf("qualified names need a '.' after the package path")
		}
		q.pkg = s[:slash+dot]
		rest = s[slash+dot+1:]
	}
	switch parts := strings.Split(rest, "."); len(parts) {
	case 1:
		q.name = parts[0]
	case 2:
		q.recv = normalizeRecvType(parts[0])
		q.name = parts[1]
	default:
		return defQuery{}, fmt.Errorf("too many '.' separators")
	}
	if strings.TrimSpace(q.name) == "" {
		return defQuery{}, fmt.Errorf("missing symbol name")
	}
	return q, nil
}

// normalizeRecvType strips the pointer star and parentheses from a receiver
// type as written: "(*Store)" and "*Store" both normalize to "Store".
func normalizeRecvType(r string) string {
	r = strings.TrimSpace(r)
	r = strings.TrimPrefix(r, "(")
	r = strings.TrimSuffix(r, ")")
	r = strings.TrimPrefix(strings.TrimSpace(r), "*")
	return strings.TrimSpace(r)
}

// matchDefs returns every declaration of file matching q.
func matchDefs(fset *token.FileSet, src Source, f *ast.File, q defQuery) []DefSpec {
	var out []DefSpec
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.Name != q.name || !recvMatches(d.Recv, q.recv) {
				continue
			}
			kind, name := funcDeclIdent(d)
			if spec, ok := defFromNode(fset, src, d.Doc, d, kind, name); ok {
				out = append(out, spec)
			}
		case *ast.GenDecl:
			if d.Tok != token.TYPE || q.recv != "" {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name.Name != q.name {
					continue
				}
				var node ast.Node = ts
				doc := ts.Doc
				if doc == nil && len(d.Specs) == 1 {
					// Single-spec declaration: a leading doc hangs off
					// the GenDecl, and slicing the whole GenDecl keeps a
					// grouped "type ( ... )" block balanced.
					doc = d.Doc
					node = d
				}
				if def, ok := defFromNode(fset, src, doc, node, typeKind(ts), ts.Name.Name); ok {
					out = append(out, def)
				}
			}
		}
	}
	return out
}

// recvMatches reports whether a receiver list satisfies the normalized
// receiver type of the query (an empty query receiver matches any decl).
func recvMatches(recv *ast.FieldList, want string) bool {
	if want == "" {
		return true
	}
	if recv == nil {
		return false
	}
	return recvBase(recv) == want
}

// recvBase returns the base type name of a method receiver with any pointer
// star stripped: "(s *Store)" and "(*Store)" both yield "Store". Unnamed or
// non-ident receivers (e.g. generic) yield "".
func recvBase(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 {
		return ""
	}
	t := recv.List[0].Type
	if se, ok := t.(*ast.StarExpr); ok {
		t = se.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// funcDeclIdent classifies a function declaration the way both -def and
// Resolve report it: "func" or "method", plus the receiver-qualified name
// ("Store.Get" for a method on Store). An unnamed or generic receiver yields
// the bare function name.
func funcDeclIdent(d *ast.FuncDecl) (kind, qualified string) {
	kind, qualified = "func", d.Name.Name
	if d.Recv != nil {
		kind = "method"
		if base := recvBase(d.Recv); base != "" {
			qualified = base + "." + d.Name.Name
		}
	}
	return kind, qualified
}

// typeKind classifies a type spec the same way Symbol.Kind does.
func typeKind(ts *ast.TypeSpec) string {
	switch ts.Type.(type) {
	case *ast.InterfaceType:
		return "interface"
	case *ast.StructType:
		return "struct"
	default:
		return "type"
	}
}

// defFromNode slices the declaration source (doc comment included) out of
// the file's raw bytes, preserving original formatting. The second return
// value is false when the node's positions fall outside the loaded source
// (defensive; cannot happen for files parsed from that same slice).
func defFromNode(fset *token.FileSet, src Source, doc *ast.CommentGroup, node ast.Node, kind, name string) (DefSpec, bool) {
	start := node.Pos()
	if doc != nil && doc.Pos() < start {
		start = doc.Pos()
	}
	sp := fset.Position(start)
	ep := fset.Position(node.End())
	if sp.Offset < 0 || ep.Offset > len(src.Code) || sp.Offset > ep.Offset {
		return DefSpec{}, false
	}
	return DefSpec{
		Pkg:       src.Pkg,
		Kind:      kind,
		Name:      name,
		File:      src.Rel,
		StartLine: sp.Line,
		EndLine:   ep.Line,
		Source:    string(src.Code[sp.Offset:ep.Offset]),
		Language:  "go",
	}, true
}

// Markdown writes the -def result: one section per matched declaration with
// the qualified name, its file:line range, and the verbatim source in a
// code block tagged with the declaration's language.
func (r *DefResult) Markdown(w io.Writer) {
	for _, d := range r.Found {
		if d.Ignored {
			fmt.Fprintf(w, "## %s.%s — %s:%d-%d [ignored]\n\n", d.Pkg, d.Name, d.File, d.StartLine, d.EndLine)
		} else {
			fmt.Fprintf(w, "## %s.%s — %s:%d-%d\n\n", d.Pkg, d.Name, d.File, d.StartLine, d.EndLine)
		}
		fmt.Fprintf(w, "```%s\n%s\n```\n\n", defFence(d.Language), strings.TrimRight(d.Source, "\n"))
	}
}

// defFence maps a declaration language to its Markdown code-fence tag.
// Unknown or empty languages render a plain fence.
func defFence(language string) string {
	switch language {
	case "go", "proto":
		return language
	default:
		return ""
	}
}

// JSON writes the -def result as a JSON array of declaration objects (an
// empty array when nothing matched).
func (r *DefResult) JSON(w io.Writer) error {
	out := r.Found
	if out == nil {
		out = []DefSpec{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
