package extractor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Markdown writes the tree in the tool's markdown format. The format is part
// of the tool's output contract (shared with the original single-file tool):
// an H1 header with the absolute root path, a generated timestamp line that
// also carries a rough token-budget estimate, one compact section per package
// (type symbols first, funcs/methods after one blank line), and a total
// footer.
//
// The body is rendered into a buffer first so the header can report an
// approximate token count (body bytes / 4); the estimate covers the tree
// body, which is what gets fed to an LLM, and is stable for a given tree.
func (t *Tree) Markdown(w io.Writer) {
	var body bytes.Buffer
	total := 0
	for _, p := range t.Packages {
		syms := p.Symbols
		total += len(syms)
		var types, funcs []Symbol
		for _, s := range syms {
			if s.Kind == "struct" || s.Kind == "interface" || s.Kind == "type" {
				types = append(types, s)
			} else {
				funcs = append(funcs, s)
			}
		}
		fmt.Fprintf(&body, "## %s (%d)\n", p.Path, len(syms))
		if len(types) > 0 {
			for _, s := range types {
				printSym(&body, s, p.Path)
			}
			if len(funcs) > 0 {
				fmt.Fprintln(&body)
			}
		}
		if len(funcs) > 0 {
			for _, s := range funcs {
				printSym(&body, s, p.Path)
			}
		}
		fmt.Fprintln(&body)
	}
	fmt.Fprintf(&body, "---\n_total: %d symbols across %d packages_\n", total, len(t.Packages))
	fmt.Fprintf(w, "# symtree — %s\n\n", t.Root)
	fmt.Fprintf(w, "_generated %s · ~%s tokens · read-only go/ast inspection · _test.go excluded unless -tests_\n\n",
		t.Generated.Format(time.RFC3339), formatTokens(body.Len()/4))
	if hint := t.ignoredHint(); hint != "" {
		fmt.Fprintf(w, "%s\n\n", hint)
	}
	fmt.Fprint(w, body.String())
}

// ignoredHint returns the skip note rendered after the metadata line when
// the scan cut files or directories via ignore rules: only the non-zero
// counters are shown, joined with "and". The zero value is "" so trees
// without ignore activity render exactly as before. The phrase names
// .symtreeignore regardless of whether the rules came from the file or the
// -ignore flag.
func (t *Tree) ignoredHint() string {
	if t.IgnoredFiles == 0 && t.IgnoredDirs == 0 {
		return ""
	}
	var parts []string
	if t.IgnoredFiles > 0 {
		parts = append(parts, fmt.Sprintf("%d files", t.IgnoredFiles))
	}
	if t.IgnoredDirs > 0 {
		parts = append(parts, fmt.Sprintf("%d dirs", t.IgnoredDirs))
	}
	return fmt.Sprintf("_skipped %s via .symtreeignore (pass -ignore none to inspect)_", strings.Join(parts, " and "))
}

// formatTokens renders a rough token estimate: a "k" suffix at and above 1000
// ("4.2k"), otherwise the plain integer. The input is already body bytes / 4.
func formatTokens(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return strconv.Itoa(n)
}

// printSym renders one symbol as "- signature @ file:line" with the file
// path shortened to the package directory, the "· exported" marker for
// public API, then 2-space indented call edges and type members. pkgPath is
// the package being rendered: file paths and same-package call edges
// ("PKGPATH.Name") are shortened against it; cross-package edges keep
// their full path.
func printSym(w io.Writer, s Symbol, pkgPath string) {
	file := s.File
	if prefix := pkgPath + "/"; strings.HasPrefix(file, prefix) {
		file = file[len(prefix):]
	}
	line := fmt.Sprintf("- %s @ %s:%d", s.Signature, file, s.Line)
	if s.Exported {
		line += " · exported"
	}
	if len(s.Tags) > 0 {
		line += " · tags:" + strings.Join(s.Tags, ",")
	}
	if s.Stub != "" {
		line += " · **STUB:" + s.Stub + "**"
	}
	fmt.Fprintln(w, line)
	if len(s.Calls) > 0 {
		edgePrefix := pkgPath + "."
		calls := make([]string, 0, len(s.Calls))
		for _, c := range s.Calls {
			calls = append(calls, strings.TrimPrefix(c, edgePrefix))
		}
		fmt.Fprintln(w, "  - calls: "+strings.Join(calls, ", "))
	}
	for _, m := range s.Members {
		fmt.Fprintln(w, "  - "+m)
	}
}

// Mermaid writes the resolved call graph as a mermaid flowchart (the -out mermaid
// format): one node per caller and callee, one directed edge per resolved call.
// Caller nodes are labeled pkg.Name — the same pkg#Name identity the resolver
// keys callers by — and callee nodes carry the Symbol.Calls edge target
// (pkgpath.Func or Type.Method). Node ids are assigned in sorted-label order
// and edges are deduplicated and sorted, so two runs over the same tree are
// byte-identical (no timestamp: the output is meant to be piped to a mermaid
// renderer). Call resolution must have run (Options.WithCalls); with no
// resolved edges the diagram is just the flowchart header.
func (t *Tree) Mermaid(w io.Writer) {
	type edge struct{ from, to string }
	labels := map[string]bool{}
	var edges []edge
	for _, p := range t.Packages {
		for _, s := range p.Symbols {
			if s.Kind != "func" && s.Kind != "method" || len(s.Calls) == 0 {
				continue
			}
			from := s.Pkg + "." + s.Name
			labels[from] = true
			for _, to := range s.Calls {
				labels[to] = true
				edges = append(edges, edge{from: from, to: to})
			}
		}
	}
	if len(edges) == 0 {
		fmt.Fprintln(w, "flowchart TD")
		return
	}
	sorted := make([]string, 0, len(labels))
	for l := range labels {
		sorted = append(sorted, l)
	}
	sort.Strings(sorted)
	id := make(map[string]string, len(sorted))
	for i, l := range sorted {
		id[l] = "n" + strconv.Itoa(i)
	}
	seen := map[edge]bool{}
	uniq := make([]edge, 0, len(edges))
	for _, e := range edges {
		if !seen[e] {
			seen[e] = true
			uniq = append(uniq, e)
		}
	}
	sort.Slice(uniq, func(i, j int) bool {
		if uniq[i].from != uniq[j].from {
			return uniq[i].from < uniq[j].from
		}
		return uniq[i].to < uniq[j].to
	})
	var buf strings.Builder
	buf.WriteString("flowchart TD\n")
	for _, e := range uniq {
		fmt.Fprintf(&buf, "  %s[%q] --> %s[%q]\n", id[e.from], e.from, id[e.to], e.to)
	}
	fmt.Fprint(w, buf.String())
}

// Callers writes the reverse call index (the -callers flag): every resolved
// callee with the sorted, deduplicated list of callers that reference it —
// the "what breaks if I change this signature" view. Caller labels are
// pkg.Name and callee labels are the Symbol.Calls edge targets, matching the
// forward graph. Implies Options.WithCalls; with no resolved edges the index
// is empty. Callers are grouped and sorted so the output is deterministic and
// grep-friendly (`grep -A5 '<callee>'`).
func (t *Tree) Callers(w io.Writer) {
	index := map[string]map[string]bool{}
	for _, p := range t.Packages {
		for _, s := range p.Symbols {
			if s.Kind != "func" && s.Kind != "method" || len(s.Calls) == 0 {
				continue
			}
			caller := s.Pkg + "." + s.Name
			for _, callee := range s.Calls {
				if index[callee] == nil {
					index[callee] = map[string]bool{}
				}
				index[callee][caller] = true
			}
		}
	}
	fmt.Fprintf(w, "# symtree callers — %s\n\n", t.Root)
	fmt.Fprintf(w, "_generated %s · reverse call index (callee → callers)_\n\n",
		t.Generated.Format(time.RFC3339))
	if len(index) == 0 {
		fmt.Fprintln(w, "_no resolved call edges_")
		return
	}
	callees := make([]string, 0, len(index))
	for c := range index {
		callees = append(callees, c)
	}
	sort.Strings(callees)
	for _, callee := range callees {
		fmt.Fprintf(w, "## %s\n", callee)
		callers := make([]string, 0, len(index[callee]))
		for c := range index[callee] {
			callers = append(callers, c)
		}
		sort.Strings(callers)
		for _, c := range callers {
			fmt.Fprintf(w, "- %s\n", c)
		}
		fmt.Fprintln(w)
	}
}

// Pkgs writes a package-summary view (the -deps summary): one header per
// package with its symbol, type, stub, and dependency counts — the top-level
// map to read before drilling into a package with -deps. No signatures and no
// call edges, so it stays small on large repos.
func (t *Tree) Pkgs(w io.Writer) {
	fmt.Fprintf(w, "# symtree — %s\n\n", t.Root)
	fmt.Fprintf(w, "_generated %s · package summary · use -deps to drill into a package_\n\n",
		t.Generated.Format(time.RFC3339))
	if hint := t.ignoredHint(); hint != "" {
		fmt.Fprintf(w, "%s\n\n", hint)
	}
	totalSyms, totalStubs, totalDeps := 0, 0, 0
	for _, p := range t.Packages {
		types, stubs := 0, 0
		for _, s := range p.Symbols {
			if s.Kind == "struct" || s.Kind == "interface" || s.Kind == "type" {
				types++
			}
			if s.Stub != "" {
				stubs++
			}
		}
		totalSyms += len(p.Symbols)
		totalStubs += stubs
		totalDeps += p.Deps
		fmt.Fprintf(w, "## %s  (%d symbols · %d types · %d stubs · %d deps)\n\n", p.Path, len(p.Symbols), types, stubs, p.Deps)
	}
	fmt.Fprintf(w, "---\n_total: %d symbols, %d stubs, %d deps across %d packages_\n", totalSyms, totalStubs, totalDeps, len(t.Packages))
}

// JSON writes the machine-readable envelope used by the -out json format:
// {"root", "generated", "packages":[{"path","symbols"}]}. The encoding uses
// the same map-based structure as the original tool so output stays
// byte-compatible (keys sorted alphabetically by encoding/json).
// ignored_files is emitted only when at least one file was skipped by
// ignore rules; it is omitted entirely otherwise.
func (t *Tree) JSON(w io.Writer) error {
	pkgs := make([]map[string]any, 0, len(t.Packages))
	for _, p := range t.Packages {
		pkgs = append(pkgs, map[string]any{"path": p.Path, "symbols": p.Symbols})
	}
	env := map[string]any{
		"root":      t.Root,
		"generated": t.Generated.Format(time.RFC3339),
		"packages":  pkgs,
	}
	if t.IgnoredFiles > 0 {
		env["ignored_files"] = t.IgnoredFiles
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(env)
}
