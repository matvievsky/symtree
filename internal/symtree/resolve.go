package symtree

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strings"
)

// ResolvedSymbol is the declaration location of one symbol resolved by
// name, using the same name formats -def accepts (Store, Store.Get,
// internal/store.Store). Line and Col are 1-based; Col is the byte column
// of the declaration's identifier, which is the position LSP clients send
// as the symbol's location.
type ResolvedSymbol struct {
	Name      string // the query as given
	Pkg       string // package path key (repo-relative dir)
	Kind      string // func | method | struct | interface | type
	Qualified string // receiver-qualified name, e.g. "Store.Get"
	File      string // repo-relative path
	Path      string // absolute path
	Line      int    // 1-based line of the identifier
	Col       int    // 1-based byte column of the identifier
}

// Resolve locates the declaration named by name under dir, using the same
// name formats and file selection as Defs (-def). Exactly one declaration
// must match: zero matches are an error, and several matches (a short name
// colliding across the module) are an error listing the candidates and
// suggesting -pkg or a pkg.Symbol qualified name.
func Resolve(dir string, opts Options, name string) (*ResolvedSymbol, error) {
	q, err := parseDefName(name)
	if err != nil {
		return nil, fmt.Errorf("symbol %q: %w", name, err)
	}
	sources, _, err := Scan(dir, opts)
	if err != nil {
		return nil, err
	}
	var matches []ResolvedSymbol
	collect := func(q defQuery) {
		for _, src := range sources {
			if q.pkg != "" && src.Pkg != q.pkg {
				continue
			}
			fset := token.NewFileSet()
			f, perr := parser.ParseFile(fset, src.Path, src.Code, parser.ParseComments)
			if perr != nil {
				continue // parse failures are not resolution failures here
			}
			matches = append(matches, matchResolve(fset, src, f, q)...)
		}
	}
	collect(q)
	if len(matches) == 0 && q.pkg == "" && q.recv != "" {
		// Same ambiguity retry Defs performs: "X.Y" without a package
		// path may be a package-path-qualified name, not recv.name.
		collect(defQuery{pkg: q.recv, name: q.name})
	}
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("symbol %q not found", name)
	case 1:
		r := matches[0]
		r.Name = name
		return &r, nil
	default:
		sort.Slice(matches, func(i, j int) bool {
			if matches[i].Pkg != matches[j].Pkg {
				return matches[i].Pkg < matches[j].Pkg
			}
			if matches[i].File != matches[j].File {
				return matches[i].File < matches[j].File
			}
			return matches[i].Line < matches[j].Line
		})
		var b strings.Builder
		fmt.Fprintf(&b, "symbol %q is ambiguous: %d declarations match", name, len(matches))
		for _, m := range matches {
			fmt.Fprintf(&b, "\n  %s:%d: %s", m.File, m.Line, m.Qualified)
		}
		fmt.Fprintf(&b, "\nclarify with -pkg <substring> or a qualified name like pkgpath.Symbol")
		return nil, fmt.Errorf("%s", b.String())
	}
}

// matchResolve returns every declaration of file matching q, with the
// position of the declaration's identifier. The matching rules are the
// same as matchDefs (-def): top-level type specs by name, func/method
// decls by name and normalized receiver. On top of that, "Recv.Name"
// resolves to a method name declared inside an interface body named
// Recv, which is where LSP navigation needs interface methods to point.
func matchResolve(fset *token.FileSet, src Source, f *ast.File, q defQuery) []ResolvedSymbol {
	var out []ResolvedSymbol
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.Name != q.name || !recvMatches(d.Recv, q.recv) {
				continue
			}
			kind := "func"
			qualified := d.Name.Name
			if d.Recv != nil {
				kind = "method"
				if base := recvBase(d.Recv); base != "" {
					qualified = base + "." + d.Name.Name
				}
			}
			out = append(out, resolvedIdent(fset, src, d.Name, kind, qualified))
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if q.recv == "" && ts.Name.Name == q.name {
					out = append(out, resolvedIdent(fset, src, ts.Name, typeKind(ts), ts.Name.Name))
					continue
				}
				// "Recv.Name" with Recv naming an interface: the
				// method may be declared in the interface body.
				if q.recv != "" && ts.Name.Name == q.recv {
					it, ok := ts.Type.(*ast.InterfaceType)
					if !ok || it.Methods == nil {
						continue
					}
					for _, m := range it.Methods.List {
						if len(m.Names) == 0 {
							continue
						}
						for _, id := range m.Names {
							if id.Name == q.name {
								out = append(out, resolvedIdent(fset, src, id, "method", q.recv+"."+q.name))
							}
						}
					}
				}
			}
		}
	}
	return out
}

// resolvedIdent builds a ResolvedSymbol anchored at the identifier's own
// position (not the declaration's start), which is what LSP positions
// must point at.
func resolvedIdent(fset *token.FileSet, src Source, id *ast.Ident, kind, qualified string) ResolvedSymbol {
	sp := fset.Position(id.Pos())
	return ResolvedSymbol{
		Pkg:       src.Pkg,
		Kind:      kind,
		Qualified: qualified,
		File:      src.Rel,
		Path:      src.Path,
		Line:      sp.Line,
		Col:       sp.Column,
	}
}
