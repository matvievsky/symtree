// Package symtree builds a read-only symbol/interface tree of a Go codebase
// using go/ast inspection. It answers "what entities, interfaces, and
// functions exist, where, and which are stubs" without reading whole files —
// for delegation briefs, duplication audits, and post-compaction recovery.
//
// The package never writes to disk; it is a pure reader. Output rendering
// (markdown and JSON) lives in render.go and is byte-compatible with the
// original single-file symtree tool.
package symtree

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// scanResult carries the outputs of one directory walk: the selected
// sources, the warnings collected along the way, and the counts of files
// and directories cut by ignore rules.
type scanResult struct {
	sources      []Source
	warnings     []Warning
	ignoredFiles int
	ignoredDirs  int
}

// Scan walks dir and returns every Go source file Extract would parse, in
// walk order, with file contents loaded. It applies the same rules as the
// original tool:
//
//   - directories named .git, vendor, testdata, or node_modules are skipped,
//     as are any directories prefixed with "." or "_" (including the root
//     itself, matching the original walk callback);
//   - only *.go files are considered;
//   - _test.go files are skipped unless Options.IncludeTests is set;
//   - files whose package path does not match Options.PkgFilter are skipped.
//
// On top of those rules, the .symtreeignore file at the scan root and
// Options.IgnorePatterns cut matching files and directories (disabled by
// Options.NoIgnore); builtin directory skips are never counted as ignored.
//
// Files that cannot be read produce a Warning and are skipped. Scan is
// exported so benchmarks and the evaluation tool can reuse the exact
// file-selection semantics (e.g. to measure raw source size) without
// duplicating the walk logic.
func Scan(dir string, opts Options) ([]Source, []Warning, error) {
	res, err := scan(dir, opts)
	if err != nil {
		return nil, nil, err
	}
	return res.sources, res.warnings, nil
}

// scan is the walk core behind Scan: it selects the Go sources as above and
// additionally applies the ignore rules, counting the files and directories
// they cut. The ignore matcher is built once per scan: the .symtreeignore
// file at the scan root (a missing file contributes nothing) plus
// opts.IgnorePatterns, unless opts.NoIgnore disables rules entirely.
//
// Counting semantics: builtin directory skips (.git, vendor, ...) are
// skipped without incrementing any counter; an ignored directory is pruned
// with filepath.SkipDir and counted once in ignoredDirs, regardless of its
// contents (files inside the pruned subtree are never tested). ignoredFiles
// counts only target-language files: the .go extension gate runs before the
// ignore check, so a non-Go file matching a rule is excluded by the language
// filter and not counted — the "ignored files" figure must not suggest code
// files are hidden when only docs or logs were filtered. An empty matcher
// ignores nothing and leaves both counters at zero, keeping output identical
// to a scan without ignore rules.
func scan(dir string, opts Options) (*scanResult, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	matcher := newIgnoreMatcher(nil)
	if !opts.NoIgnore {
		patterns, ferr := loadIgnoreFile(abs)
		if ferr != nil {
			return nil, ferr
		}
		patterns = append(patterns, opts.IgnorePatterns...)
		matcher = newIgnoreMatcher(patterns)
	}
	res := &scanResult{}
	werr := filepath.Walk(abs, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped, matching the original
		}
		rel, rerr := filepath.Rel(abs, path)
		if rerr != nil {
			rel = path
		}
		relSlash := filepath.ToSlash(rel)
		if info.IsDir() {
			if isSkippedDir(info.Name()) {
				return filepath.SkipDir
			}
			// The scan root itself is never tested against the rules.
			if rel != "." && matcher.ignored(relSlash, true) {
				res.ignoredDirs++
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil // language gate first: non-Go files are never counted
		}
		if matcher.ignored(relSlash, false) {
			res.ignoredFiles++
			return nil
		}
		if strings.HasSuffix(path, "_test.go") && !opts.IncludeTests {
			return nil
		}
		pkg := filepath.Dir(rel)
		if pkg == "." {
			pkg = filepath.Base(abs)
		}
		if !pkgMatches(opts.PkgFilter, pkg) {
			return nil
		}
		code, rerr := os.ReadFile(path)
		if rerr != nil {
			res.warnings = append(res.warnings, Warning{File: path, Err: rerr})
			return nil
		}
		res.sources = append(res.sources, Source{Path: path, Rel: rel, Pkg: pkg, Code: code})
		return nil
	})
	if werr != nil {
		return nil, werr
	}
	sort.Slice(res.sources, func(i, j int) bool { return res.sources[i].Path < res.sources[j].Path })
	return res, nil
}

// Extract scans dir and builds the symbol tree. Per-file read and parse
// failures are recorded in Tree.Warnings and do not abort the scan. An error
// is returned only if the directory path cannot be made absolute. The
// ignored-file and ignored-dir counts collected by the scan are reported on
// the tree.
func Extract(dir string, opts Options) (*Tree, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	scanOpts := opts
	var rec *callRecorder
	if opts.WithCalls {
		// Call resolution uses every package of the module; the package
		// filter only narrows the rendered output.
		scanOpts.PkgFilter = ""
		rec = newCallRecorder(readModulePath(abs))
	}
	res, err := scan(abs, scanOpts)
	if err != nil {
		return nil, err
	}
	tree := buildTree(abs, res.sources, res.warnings, opts, rec)
	tree.IgnoredFiles = res.ignoredFiles
	tree.IgnoredDirs = res.ignoredDirs
	return tree, nil
}

// buildTree is the shared core of Extract and GoExtractor.Extract: it turns
// already-scanned sources into the symbol tree. root is the absolute
// directory the sources came from, scanWarnings are the warnings the scan
// collected, opts.PkgFilter narrows the rendered packages, and rec (nil
// unless Options.WithCalls) resolves call edges across the module.
func buildTree(root string, sources []Source, scanWarnings []Warning, opts Options, rec *callRecorder) *Tree {
	tree := &Tree{
		Root:      root,
		Generated: time.Now().UTC(),
		Warnings:  scanWarnings,
		Language:  "go",
	}
	byPkg := map[string][]Symbol{}
	depsByPkg := map[string]map[string]bool{}
	for _, src := range sources {
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, src.Path, src.Code, parser.ParseComments)
		if perr != nil {
			tree.Warnings = append(tree.Warnings, Warning{File: src.Path, Err: perr})
			continue
		}
		if rec != nil {
			rec.recordFile(f, src.Pkg)
		}
		for _, imp := range f.Imports {
			path, uerr := strconv.Unquote(imp.Path.Value)
			if uerr != nil {
				continue
			}
			if depsByPkg[src.Pkg] == nil {
				depsByPkg[src.Pkg] = map[string]bool{}
			}
			depsByPkg[src.Pkg][path] = true
		}
		tags := buildTags(f)
		unsupported := strings.HasSuffix(src.Path, "_unsupported.go") || strings.HasSuffix(src.Path, "_stub.go")
		syms := collect(fset, f, src.Pkg, src.Rel, tags, unsupported)
		if len(syms) > 0 {
			byPkg[src.Pkg] = append(byPkg[src.Pkg], syms...)
		}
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
		tree.Packages = append(tree.Packages, Package{Path: p, Symbols: byPkg[p], Deps: len(depsByPkg[p])})
	}
	if rec != nil {
		rec.resolve(tree)
	}
	return tree
}

func isSkippedDir(name string) bool {
	switch name {
	case ".git", "vendor", "testdata", "node_modules":
		return true
	}
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// pkgMatches reports whether pkg passes the package filter: a comma-separated
// list of substrings matched against the package's relative dir path. An
// empty filter matches everything.
func pkgMatches(filter, pkg string) bool {
	if strings.TrimSpace(filter) == "" {
		return true
	}
	for _, f := range strings.Split(filter, ",") {
		if f = strings.TrimSpace(f); f != "" && strings.Contains(pkg, f) {
			return true
		}
	}
	return false
}

func buildTags(f *ast.File) []string {
	var tags []string
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			t := c.Text
			switch {
			case strings.HasPrefix(t, "//go:build "):
				tags = append(tags, strings.TrimSpace(strings.TrimPrefix(t, "//go:build ")))
			case strings.HasPrefix(t, "// +build "):
				tags = append(tags, strings.TrimSpace(strings.TrimPrefix(t, "// +build ")))
			}
		}
	}
	return tags
}

func collect(fset *token.FileSet, f *ast.File, pkg, relpath string, tags []string, unsupported bool) []Symbol {
	var out []Symbol
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok == token.TYPE {
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					out = append(out, typeSymbol(fset, pkg, relpath, ts, tags, unsupported))
				}
			}
		case *ast.FuncDecl:
			kind := "func"
			if d.Recv != nil {
				kind = "method"
			}
			out = append(out, Symbol{
				Pkg:       pkg,
				Kind:      kind,
				Name:      d.Name.Name,
				Exported:  d.Name.IsExported(),
				Signature: funcSig(fset, d),
				File:      relpath,
				Line:      fset.Position(d.Pos()).Line,
				Tags:      tags,
				Stub:      stubReason(d, unsupported),
			})
		}
	}
	return out
}

func typeSymbol(fset *token.FileSet, pkg, relpath string, ts *ast.TypeSpec, tags []string, unsupported bool) Symbol {
	kind := "type"
	var members []string
	switch t := ts.Type.(type) {
	case *ast.InterfaceType:
		kind = "interface"
		if t.Methods != nil {
			for _, m := range t.Methods.List {
				if len(m.Names) == 0 {
					members = append(members, nodeString(fset, m.Type)) // embedded
					continue
				}
				if ft, ok := m.Type.(*ast.FuncType); ok {
					msig := strings.TrimSpace(strings.TrimPrefix(nodeString(fset, ft), "func"))
					members = append(members, m.Names[0].Name+msig)
				} else {
					members = append(members, m.Names[0].Name+" "+nodeString(fset, m.Type))
				}
			}
		}
	case *ast.StructType:
		kind = "struct"
		if t.Fields != nil {
			for _, fld := range t.Fields.List {
				ftyp := nodeString(fset, fld.Type)
				if len(fld.Names) == 0 {
					members = append(members, ftyp) // embedded
					continue
				}
				for _, n := range fld.Names {
					members = append(members, n.Name+" "+ftyp)
				}
			}
		}
	default:
		members = append(members, "= "+nodeString(fset, ts.Type))
	}
	return Symbol{
		Pkg:       pkg,
		Kind:      kind,
		Name:      ts.Name.Name,
		Exported:  ts.Name.IsExported(),
		Signature: kind + " " + ts.Name.Name,
		File:      relpath,
		Line:      fset.Position(ts.Pos()).Line,
		Tags:      tags,
		Members:   members,
	}
}

func funcSig(fset *token.FileSet, d *ast.FuncDecl) string {
	full := nodeString(fset, d.Type) // "func(params) (results)"
	rest := strings.TrimSpace(strings.TrimPrefix(full, "func"))
	if d.Recv != nil {
		return collapse("func " + recvString(fset, d.Recv) + " " + d.Name.Name + rest)
	}
	return collapse("func " + d.Name.Name + rest)
}

// recvString renders a method receiver exactly as written in source:
// "(p Point)", "(s *Store)", or "(*Store)" for an unnamed receiver.
// go/printer renders a bare *ast.FieldList as empty, so the receiver is
// assembled field by field.
func recvString(fset *token.FileSet, recv *ast.FieldList) string {
	var parts []string
	for _, f := range recv.List {
		typ := nodeString(fset, f.Type)
		if len(f.Names) == 0 {
			parts = append(parts, typ)
			continue
		}
		names := make([]string, len(f.Names))
		for i, n := range f.Names {
			names[i] = n.Name
		}
		parts = append(parts, strings.Join(names, ", ")+" "+typ)
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

func nodeString(fset *token.FileSet, n ast.Node) string {
	var buf strings.Builder
	_ = printer.Fprint(&buf, fset, n)
	return collapse(buf.String())
}

func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// stubReason classifies why a function declaration is a stub. The markers
// are part of the tool's output contract and must not be renamed:
//
//	unsupported-file  declared in a *_unsupported.go or *_stub.go file
//	nobod            declared without a body (assembly or cgo backing)
//	panic             body calls panic
//	not-implemented   body passes a string starting with "not implemented"/"unimplemented"
//	todo              body passes a string starting with "todo" (case-insensitive)
//	todo-comment      short body plus a TODO in the doc comment
func stubReason(d *ast.FuncDecl, unsupported bool) string {
	if unsupported {
		return "unsupported-file"
	}
	if d.Body == nil {
		return "nobod"
	}
	stub := ""
	ast.Inspect(d.Body, func(n ast.Node) bool {
		if stub != "" {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "panic" {
			stub = "panic"
			return false
		}
		if len(call.Args) == 0 {
			return true
		}
		bl, ok := call.Args[0].(*ast.BasicLit)
		if !ok || bl.Kind != token.STRING {
			return true
		}
		// Error-literal markers match by prefix (trimmed, case-insensitive),
		// so a marker appearing mid-string is not a stub.
		s := strings.ToLower(strings.TrimSpace(strings.Trim(bl.Value, "\"`")))
		switch {
		case strings.HasPrefix(s, "not implemented"), strings.HasPrefix(s, "unimplemented"):
			stub = "not-implemented"
		case strings.HasPrefix(s, "todo"):
			stub = "todo"
		}
		return stub == ""
	})
	if stub == "" && len(d.Body.List) <= 2 && d.Doc != nil && strings.Contains(d.Doc.Text(), "TODO") {
		stub = "todo-comment"
	}
	return stub
}
