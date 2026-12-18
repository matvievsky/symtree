package symtree

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Markdown writes the tree in the tool's markdown format. The format is part
// of the tool's output contract (shared with the original single-file tool):
// an H1 header with the absolute root path, a generated timestamp line, one
// section per package split into "types" and "funcs/methods", and a total
// footer.
func (t *Tree) Markdown(w io.Writer) {
	fmt.Fprintf(w, "# symtree — %s\n\n", t.Root)
	fmt.Fprintf(w, "_generated %s · read-only go/ast inspection · _test.go excluded unless -with-tests_\n\n",
		t.Generated.Format(time.RFC3339))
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
		fmt.Fprintf(w, "## %s  (%d symbols)\n\n", p.Path, len(syms))
		if len(types) > 0 {
			fmt.Fprintf(w, "### types (%d)\n\n", len(types))
			for _, s := range types {
				printSym(w, s)
			}
			fmt.Fprintln(w)
		}
		if len(funcs) > 0 {
			fmt.Fprintf(w, "### funcs/methods (%d)\n\n", len(funcs))
			for _, s := range funcs {
				printSym(w, s)
			}
			fmt.Fprintln(w)
		}
	}
	fmt.Fprintf(w, "---\n_total: %d symbols across %d packages_\n", total, len(t.Packages))
}

func printSym(w io.Writer, s Symbol) {
	exp := "unexported"
	if s.Exported {
		exp = "exported"
	}
	line := fmt.Sprintf("- `%s` — %s:%d · %s", s.Signature, s.File, s.Line, exp)
	if len(s.Tags) > 0 {
		line += " · tags:" + strings.Join(s.Tags, ",")
	}
	if s.Stub != "" {
		line += " · **STUB:" + s.Stub + "**"
	}
	fmt.Fprintln(w, line)
	if len(s.Calls) > 0 {
		fmt.Fprintln(w, "    - calls: "+strings.Join(s.Calls, ", "))
	}
	for _, m := range s.Members {
		fmt.Fprintln(w, "    - "+m)
	}
}

// JSON writes the machine-readable envelope used by the -json flag:
// {"root", "generated", "packages":[{"path","symbols"}]}. The encoding uses
// the same map-based structure as the original tool so output stays
// byte-compatible (keys sorted alphabetically by encoding/json).
func (t *Tree) JSON(w io.Writer) error {
	pkgs := make([]map[string]any, 0, len(t.Packages))
	for _, p := range t.Packages {
		pkgs = append(pkgs, map[string]any{"path": p.Path, "symbols": p.Symbols})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"root":      t.Root,
		"generated": t.Generated.Format(time.RFC3339),
		"packages":  pkgs,
	})
}
