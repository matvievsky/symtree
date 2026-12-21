package symtree

// Call-graph resolution lives here. When Options.WithCalls is set, Extract
// records every statically visible call site during the per-file walk and,
// once all packages of the module have been collected, resolves each site to
// at most one edge. Identities are receiver-qualified: functions are
// "pkgPath.Name" and methods are "pkgPath.Type.Name", on both the caller and
// the callee side, so same-named methods on different types keep separate
// edge buckets. Edges are deduplicated, sorted lexicographically per caller,
// and stored in Symbol.Calls.

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// callSite is one call occurrence inside a function body. Calls made by
// nested function literals are attributed to the enclosing FuncDecl.
type callSite struct {
	pkg      string            // package path of the caller
	caller   string            // receiver-qualified caller key: pkg + "#" + Name for functions, pkg + "#" + Type + "." + Name for methods
	bare     string            // bare identifier call target ("" for selector calls)
	recv     string            // receiver identifier of a selector call ("" when the receiver is not a plain identifier)
	sel      string            // selected name of a selector call
	recvType string            // type inferred for recv ("" when inference fails)
	imports  map[string]string // file import map: local name -> import path
}

// pkgDeclIndex holds the per-package declaration facts the edge rules need.
type pkgDeclIndex struct {
	funcs   map[string]bool            // package-level function names
	types   map[string]bool            // declared type names
	ifaces  map[string]bool            // subset of types that are interfaces
	methods map[string]map[string]bool // method name -> receiver type names
}

// callRecorder accumulates call sites and declaration indexes while files are
// walked, then resolves them after the full symbol index exists.
type callRecorder struct {
	modulePath string
	sites      []callSite
	indexes    map[string]*pkgDeclIndex
}

func newCallRecorder(modulePath string) *callRecorder {
	return &callRecorder{modulePath: modulePath, indexes: map[string]*pkgDeclIndex{}}
}

// readModulePath returns the module path declared by the go.mod at root, or
// the empty string when there is no usable module line.
func readModulePath(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			return fields[1]
		}
	}
	return ""
}

// recordFile indexes the declarations of one file and records its call sites.
// It runs during the per-file walk, before resolution.
func (r *callRecorder) recordFile(f *ast.File, pkg string) {
	idx := r.index(pkg)
	imports := importNames(f)
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			r.indexFunc(idx, d)
			r.recordFunc(pkg, d, imports)
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				idx.types[ts.Name.Name] = true
				if _, isIface := ts.Type.(*ast.InterfaceType); isIface {
					idx.ifaces[ts.Name.Name] = true
				}
			}
		}
	}
}

func (r *callRecorder) index(pkg string) *pkgDeclIndex {
	idx := r.indexes[pkg]
	if idx == nil {
		idx = &pkgDeclIndex{
			funcs:   map[string]bool{},
			types:   map[string]bool{},
			ifaces:  map[string]bool{},
			methods: map[string]map[string]bool{},
		}
		r.indexes[pkg] = idx
	}
	return idx
}

func (r *callRecorder) indexFunc(idx *pkgDeclIndex, d *ast.FuncDecl) {
	if d.Recv == nil {
		idx.funcs[d.Name.Name] = true
		return
	}
	if t, ok := receiverType(d.Recv); ok {
		if idx.methods[d.Name.Name] == nil {
			idx.methods[d.Name.Name] = map[string]bool{}
		}
		idx.methods[d.Name.Name][t] = true
	}
}

// recordFunc records the call sites of one FuncDecl. Function literal bodies
// are part of the FuncDecl body, so their calls are attributed to the
// enclosing declaration.
func (r *callRecorder) recordFunc(pkg string, d *ast.FuncDecl, imports map[string]string) {
	if d.Body == nil {
		return
	}
	caller := pkg + "#" + d.Name.Name
	localTypes := map[string]string{}
	if t, ok := receiverType(d.Recv); ok {
		// Methods get a receiver-qualified caller key so that
		// same-named methods on different types do not share a bucket.
		caller = pkg + "#" + t + "." + d.Name.Name
		for _, n := range d.Recv.List[0].Names {
			localTypes[n.Name] = t
		}
	}
	if d.Type != nil && d.Type.Params != nil {
		for _, p := range d.Type.Params.List {
			t, ok := simpleTypeName(p.Type)
			if !ok {
				continue
			}
			for _, n := range p.Names {
				localTypes[n.Name] = t
			}
		}
	}
	ast.Inspect(d.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.DeclStmt:
			gd, ok := n.Decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				return true
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || vs.Type == nil {
					continue
				}
				if t, ok := simpleTypeName(vs.Type); ok {
					for _, name := range vs.Names {
						localTypes[name.Name] = t
					}
				}
			}
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE || len(n.Lhs) != 1 || len(n.Rhs) != 1 {
				return true
			}
			id, ok := n.Lhs[0].(*ast.Ident)
			if !ok {
				return true
			}
			if t, ok := compositeType(n.Rhs[0]); ok {
				localTypes[id.Name] = t
			}
		case *ast.CallExpr:
			site := callSite{pkg: pkg, caller: caller, imports: imports}
			switch fun := n.Fun.(type) {
			case *ast.Ident:
				site.bare = fun.Name
			case *ast.SelectorExpr:
				site.sel = fun.Sel.Name
				if id, ok := fun.X.(*ast.Ident); ok {
					site.recv = id.Name
					site.recvType = localTypes[id.Name]
				}
				// Receivers that are not plain identifiers (field
				// selectors, chained calls) resolve to no edge.
			default:
				return true
			}
			r.sites = append(r.sites, site)
		}
		return true
	})
}

// resolve turns the recorded call sites into Symbol.Calls. It runs once,
// after every package of the module has been collected.
func (r *callRecorder) resolve(tree *Tree) {
	edges := map[string]map[string]bool{}
	for _, s := range r.sites {
		edge, ok := r.edge(s)
		if !ok {
			continue
		}
		if edges[s.caller] == nil {
			edges[s.caller] = map[string]bool{}
		}
		edges[s.caller][edge] = true
	}
	for i := range tree.Packages {
		p := &tree.Packages[i]
		for j := range p.Symbols {
			sym := &p.Symbols[j]
			if sym.Kind != "func" && sym.Kind != "method" {
				continue
			}
			// Methods are keyed by receiver type, recovered from the
			// signature, to match the receiver-qualified caller key
			// recorded at walk time.
			key := p.Path + "#" + sym.Name
			if sym.Kind == "method" {
				if recv, ok := methodReceiverFromSignature(sym.Signature); ok {
					key = p.Path + "#" + recv + "." + sym.Name
				}
			}
			set := edges[key]
			if len(set) == 0 {
				continue
			}
			sorted := make([]string, 0, len(set))
			for e := range set {
				sorted = append(sorted, e)
			}
			sort.Strings(sorted)
			sym.Calls = sorted
		}
	}
}

// edge applies the call-edge rules to one call site and reports whether an
// edge was resolved.
func (r *callRecorder) edge(s callSite) (string, bool) {
	idx := r.indexes[s.pkg]
	if idx == nil {
		return "", false
	}
	if s.bare != "" {
		// Bare identifier call to a package-level function of the
		// caller's own package.
		if idx.funcs[s.bare] {
			return s.pkg + "." + s.bare, true
		}
		return "", false
	}
	if s.recv == "" {
		// Field selectors, chained selectors, and other non-identifier
		// receivers produce no edge.
		return "", false
	}
	// Selector call whose receiver is an import mapping into the tree.
	if imp, ok := s.imports[s.recv]; ok {
		if rel := r.mapImport(imp); rel != "" {
			return rel + "." + s.sel, true
		}
	}
	// Selector call whose receiver is a local variable, parameter, or the
	// method's own receiver typed with a same-package type.
	t := s.recvType
	if t == "" || !idx.types[t] || idx.ifaces[t] {
		return "", false
	}
	if len(idx.methods[s.sel]) >= 2 {
		// The method name maps to two or more receiver types in the
		// package: ambiguous, so no edge.
		return "", false
	}
	return s.pkg + "." + t + "." + s.sel, true
}

// mapImport maps an import path to a tree package path: the remainder of the
// module path when the import lives inside the module, otherwise the longest
// suffix match against the known package paths. An import that maps to
// nothing is external and reports the empty string.
func (r *callRecorder) mapImport(imp string) string {
	if r.modulePath != "" && strings.HasPrefix(imp, r.modulePath+"/") {
		return strings.TrimPrefix(imp, r.modulePath+"/")
	}
	best := ""
	for p := range r.indexes {
		if imp == p || strings.HasSuffix(imp, "/"+p) {
			if len(p) > len(best) {
				best = p
			}
		}
	}
	return best
}

// importNames maps each import of the file to its local name: the explicit
// alias when present, otherwise the last segment of the import path.
func importNames(f *ast.File) map[string]string {
	if len(f.Imports) == 0 {
		return nil
	}
	m := make(map[string]string, len(f.Imports))
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := path
		if i := strings.LastIndex(path, "/"); i >= 0 {
			name = path[i+1:]
		}
		if imp.Name != nil {
			name = imp.Name.Name
		}
		m[name] = path
	}
	return m
}

// receiverType returns the type name of a method receiver, with at most one
// leading star stripped.
func receiverType(recv *ast.FieldList) (string, bool) {
	if recv == nil || len(recv.List) == 0 {
		return "", false
	}
	return simpleTypeName(recv.List[0].Type)
}

// methodReceiverFromSignature extracts the receiver type name from a method
// signature of the form "func (t Type) Name(...)", "func (*Type) Name(...)",
// or "func (Type) Name(...)". It reports false for free-function signatures
// and for receivers that are not a single identifier (generics, qualified
// names, ...), so callers can fall back to the bare-name key.
func methodReceiverFromSignature(sig string) (string, bool) {
	rest, ok := strings.CutPrefix(sig, "func ")
	if !ok {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	if !strings.HasPrefix(rest, "(") {
		return "", false
	}
	end := strings.Index(rest, ")")
	if end < 0 {
		return "", false
	}
	fields := strings.Fields(rest[1:end])
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}
	ty := strings.TrimPrefix(fields[len(fields)-1], "*")
	if !isSimpleIdent(ty) {
		return "", false
	}
	return ty, true
}

// isSimpleIdent reports whether s is a single Go identifier: it starts with a
// letter or underscore and continues with letters, digits, or underscores.
func isSimpleIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case i == 0:
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
		default:
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				return false
			}
		}
	}
	return true
}

// simpleTypeName returns the identifier of a type expression with at most one
// leading star stripped. Anything else (qualified names, generics, slices,
// maps, ...) is not a simple type and reports false.
func simpleTypeName(e ast.Expr) (string, bool) {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name, true
	}
	return "", false
}

// compositeType returns the type name of an expression of the form T{...} or
// &T{...}.
func compositeType(e ast.Expr) (string, bool) {
	if un, ok := e.(*ast.UnaryExpr); ok && un.Op == token.AND {
		e = un.X
	}
	if cl, ok := e.(*ast.CompositeLit); ok {
		return simpleTypeName(cl.Type)
	}
	return "", false
}
