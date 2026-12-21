// Package astfallback provides a best-effort, pure go/ast scanner that finds
// interface implementations and symbol references without a language server.
// It powers the fallback navigation path used when gopls is unavailable.
//
// Everything here is syntactic: no type checking, no generics resolution, no
// build information. Unparseable files are skipped silently and unknown
// symbols produce empty results.
package astfallback

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"github.com/matvievsky/symtree/internal/extractor"
)

// Hit is one best-effort navigation hit.
type Hit struct {
	File string // repo-relative path (Source.Rel)
	Line int    // 1-based
	Note string // short human context, e.g. "covers Matcher: A() error, B(int) int" or "usage"
}

// parsedSource is a successfully parsed file together with its repo-relative
// path.
type parsedSource struct {
	rel  string
	file *ast.File
}

// methodDecl is one method declared with a receiver.
type methodDecl struct {
	file string
	line int
	name string
	sig  string
}

// specDecl locates a type's TypeSpec declaration.
type specDecl struct {
	file string
	line int
}

// parseSources parses every source with parser.SkipObjectResolution,
// skipping files that fail to parse.
func parseSources(sources []extractor.Source, fset *token.FileSet) []parsedSource {
	out := make([]parsedSource, 0, len(sources))
	for _, src := range sources {
		f, err := parser.ParseFile(fset, src.Path, src.Code, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		out = append(out, parsedSource{rel: src.Rel, file: f})
	}
	return out
}

// Implementations returns the types whose declared methods cover every
// method of the named interface.
//
// Best-effort by design: the query matches on the bare interface name (a
// qualified "pkg.Iface" matches the last element), method names must match,
// and signatures are compared as normalized type strings rendered with
// types.ExprString (parameter and result names are dropped). There is no
// type checking and no generics resolution, and embedded interfaces in the
// target are not resolved. Unparseable files are skipped. There is one hit
// per covering type, at the type's TypeSpec when one is in the sources and
// otherwise at its first method; hits are sorted by (File, Line).
func Implementations(sources []extractor.Source, iface string) []Hit {
	name := bareName(iface)
	if name == "" {
		return nil
	}
	fset := token.NewFileSet()
	parsed := parseSources(sources, fset)

	ifaceMethods := collectInterfaceMethods(parsed, name)
	if len(ifaceMethods) == 0 {
		return nil
	}
	methodsByType, typeSpecs := collectTypeDecls(parsed, fset)

	var hits []Hit
	for _, typeName := range sortedKeys(methodsByType) {
		methods := methodsByType[typeName]
		entries, ok := coverEntries(methods, ifaceMethods)
		if !ok {
			continue
		}
		note := "covers " + name + ": " + strings.Join(entries, ", ")
		if spec, ok := typeSpecs[typeName]; ok {
			hits = append(hits, Hit{File: spec.file, Line: spec.line, Note: note})
			continue
		}
		// The receiver type has no TypeSpec in the sources: methods may
		// reference locally unnamed types, so still emit a hit, but be
		// honest that no local declaration was found.
		hits = append(hits, Hit{
			File: methods[0].file,
			Line: methods[0].line,
			Note: note + " (no local declaration found)",
		})
	}
	sortHits(hits)
	return hits
}

// References returns every occurrence of sym: bare identifiers and selector
// members (ast.SelectorExpr.Sel). Only the structured AST is inspected, so
// string literals and comments never match. Declaration sites (FuncDecl
// names, TypeSpec names and interface method names) are included with a
// "declaration" note; unlike gopls, which excludes them, the fallback is
// honest about being approximate. Hits are deduplicated by (File, Line,
// Note) and sorted by (File, Line). Unparseable files are skipped.
func References(sources []extractor.Source, sym string) []Hit {
	if sym == "" {
		return nil
	}
	fset := token.NewFileSet()
	seen := map[Hit]bool{}
	var hits []Hit
	add := func(file string, line int, note string) {
		h := Hit{File: file, Line: line, Note: note}
		if seen[h] {
			return
		}
		seen[h] = true
		hits = append(hits, h)
	}
	for _, src := range sources {
		file, err := parser.ParseFile(fset, src.Path, src.Code, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		declared := map[ast.Node]bool{}
		selectorParts := map[*ast.Ident]bool{}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Name != nil {
					declared[n.Name] = true
				}
			case *ast.TypeSpec:
				if n.Name != nil {
					declared[n.Name] = true
				}
				if it, ok := n.Type.(*ast.InterfaceType); ok && it.Methods != nil {
					for _, field := range it.Methods.List {
						for _, name := range field.Names {
							declared[name] = true
						}
					}
				}
			case *ast.SelectorExpr:
				if n.Sel != nil && n.Sel.Name == sym {
					add(src.Rel, fset.Position(n.Sel.Pos()).Line, "selector")
					selectorParts[n.Sel] = true
				}
			case *ast.Ident:
				if selectorParts[n] {
					return false
				}
				if n.Name != sym {
					return true
				}
				note := "usage"
				if declared[n] {
					note = "declaration"
				}
				add(src.Rel, fset.Position(n.Pos()).Line, note)
			}
			return true
		})
	}
	sortHits(hits)
	return hits
}

// collectInterfaceMethods gathers the declared methods of every interface
// TypeSpec whose bare name matches name. Embedded interface fields are
// skipped (best-effort: they are not resolved). The result maps method name
// to the set of acceptable signature strings.
func collectInterfaceMethods(parsed []parsedSource, name string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, p := range parsed {
		ast.Inspect(p.file, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok || ts.Name == nil || ts.Name.Name != name {
				return true
			}
			it, ok := ts.Type.(*ast.InterfaceType)
			if !ok || it.Methods == nil {
				return true
			}
			for _, field := range it.Methods.List {
				if len(field.Names) == 0 {
					continue // embedded interface: not resolved
				}
				ft, ok := field.Type.(*ast.FuncType)
				if !ok {
					continue
				}
				methodName := field.Names[0].Name
				if out[methodName] == nil {
					out[methodName] = map[string]bool{}
				}
				out[methodName][signature(ft)] = true
			}
			return true
		})
	}
	return out
}

// collectTypeDecls groups receiver method declarations by receiver base type
// name and locates every type's TypeSpec (first declaration wins).
func collectTypeDecls(parsed []parsedSource, fset *token.FileSet) (map[string][]methodDecl, map[string]specDecl) {
	byType := map[string][]methodDecl{}
	specs := map[string]specDecl{}
	for _, p := range parsed {
		for _, decl := range p.file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil || len(d.Recv.List) == 0 || d.Name == nil {
					continue
				}
				recv := receiverBaseName(d.Recv.List[0])
				if recv == "" {
					continue
				}
				byType[recv] = append(byType[recv], methodDecl{
					file: p.rel,
					line: fset.Position(d.Pos()).Line,
					name: d.Name.Name,
					sig:  signature(d.Type),
				})
			case *ast.GenDecl:
				if d.Tok != token.TYPE {
					continue
				}
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok || ts.Name == nil {
						continue
					}
					if _, dup := specs[ts.Name.Name]; !dup {
						specs[ts.Name.Name] = specDecl{file: p.rel, line: fset.Position(ts.Pos()).Line}
					}
				}
			}
		}
	}
	return byType, specs
}

// coverEntries reports whether methods covers every interface method. On
// success it returns one "Name(sig)" entry per interface method, in
// interface-method-name order.
func coverEntries(methods []methodDecl, iface map[string]map[string]bool) ([]string, bool) {
	entries := make([]string, 0, len(iface))
	for _, name := range sortedKeys(iface) {
		allowed := iface[name]
		found := ""
		matched := false
		for _, m := range methods {
			if m.name == name && allowed[m.sig] {
				found = m.sig
				matched = true
				break
			}
		}
		if !matched {
			return nil, false
		}
		entries = append(entries, name+found)
	}
	return entries, true
}

// receiverBaseName strips pointers and generics indices from a receiver
// field and returns the base type name ("" if it is not a simple name).
func receiverBaseName(field *ast.Field) string {
	t := field.Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		default:
			if id, ok := t.(*ast.Ident); ok {
				return id.Name
			}
			return ""
		}
	}
}

// signature renders a func type as a normalized one-line string: "(params)"
// followed by a space and the results when present. Parameter and result
// names are dropped; only type strings (via types.ExprString) are compared,
// whitespace-trimmed.
func signature(ft *ast.FuncType) string {
	if ft == nil {
		return ""
	}
	return "(" + fieldTypes(ft.Params) + ")" + resultsSuffix(ft.Results)
}

func resultsSuffix(results *ast.FieldList) string {
	if results == nil || len(results.List) == 0 {
		return ""
	}
	return " " + fieldTypes(results)
}

func fieldTypes(fl *ast.FieldList) string {
	if fl == nil {
		return ""
	}
	parts := make([]string, 0, len(fl.List))
	for _, field := range fl.List {
		if field.Type == nil {
			continue
		}
		parts = append(parts, strings.TrimSpace(types.ExprString(field.Type)))
	}
	return strings.Join(parts, ", ")
}

// bareName returns the last element of a possibly qualified name.
func bareName(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimSpace(name)
}

// sortedKeys returns the map's keys in sorted order for deterministic output.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// sortHits orders hits by (File, Line), with Note as a deterministic
// tie-breaker.
func sortHits(hits []Hit) {
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].File != hits[j].File {
			return hits[i].File < hits[j].File
		}
		if hits[i].Line != hits[j].Line {
			return hits[i].Line < hits[j].Line
		}
		return hits[i].Note < hits[j].Note
	})
}
