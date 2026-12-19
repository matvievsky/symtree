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

// DefSpec is one extracted declaration: its package, kind, name, location,
// and the verbatim source slice (doc comment included) copied byte-for-byte
// from the file so original formatting and inner comments are preserved.
type DefSpec struct {
	Pkg       string `json:"pkg"`
	Kind      string `json:"kind"` // func | method | struct | interface | type
	Name      string `json:"name"`
	File      string `json:"file"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Source    string `json:"source"`
}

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
func Defs(dir string, opts Options, names []string) (*DefResult, error) {
	sources, warnings, err := Scan(dir, opts)
	if err != nil {
		return nil, err
	}
	files, parseWarnings := parseSources(sources)
	warnings = append(warnings, parseWarnings...)
	res := &DefResult{Warnings: warnings}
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
	for _, raw := range names {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		q, perr := parseDefName(raw)
		if perr != nil {
			return nil, fmt.Errorf("symbol %q: %w", raw, perr)
		}
		matches := find(q)
		if len(matches) == 0 && q.pkg == "" && q.recv != "" {
			// "X.Y" without a package path is ambiguous: X may be a
			// receiver type or a top-level package directory. Retry as
			// a qualified package path before giving up.
			matches = find(defQuery{pkg: q.recv, name: q.name})
		}
		if len(matches) == 0 {
			res.Missing = append(res.Missing, raw)
			continue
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
		res.Found = append(res.Found, matches...)
	}
	return res, nil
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
	}, true
}

// Markdown writes the -def result: one section per matched declaration with
// the qualified name, its file:line range, and the verbatim source in a go
// code block.
func (r *DefResult) Markdown(w io.Writer) {
	for _, d := range r.Found {
		fmt.Fprintf(w, "## %s.%s — %s:%d-%d\n\n", d.Pkg, d.Name, d.File, d.StartLine, d.EndLine)
		fmt.Fprintf(w, "```go\n%s\n```\n\n", strings.TrimRight(d.Source, "\n"))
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
