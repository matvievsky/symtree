// Command symtree prints a read-only symbol/interface tree of a Go codebase.
//
// Usage:
//
//	symtree [flags] <dir>
//
// Flags:
//
//	-json         emit machine-readable JSON instead of markdown
//	-with-tests   include _test.go files (excluded by default)
//	-pkg          comma-separated package-path substrings to include
//	            (e.g. -pkg internal/client,internal/apply)
//	-calls        include resolved outgoing call edges per function
//	-mermaid      emit the resolved call graph as a mermaid flowchart (implies -calls)
//	-callers      emit a reverse call index, callee -> callers (implies -calls)
//	-pkgs         emit a package summary (symbol/type/stub counts), no signatures
//
// Output modes are exclusive; when more than one is set the first of
// -mermaid, -callers, -pkgs, -json wins, otherwise markdown is emitted.
//
// Output is organized by package: types (struct/interface with members) and
// funcs/methods (full signatures), each with file:line, exported flag, build
// tags, and a stub marker (panic / nobod / unsupported-file /
// not-implemented / todo / todo-comment).
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/matvievsky/symtree/internal/symtree"
)

func main() {
	asJSON := flag.Bool("json", false, "emit JSON")
	withTests := flag.Bool("with-tests", false, "include _test.go")
	pkgFilter := flag.String("pkg", "", "comma-separated package-path substrings to include")
	withCalls := flag.Bool("calls", false, "include resolved outgoing call edges per function")
	asMermaid := flag.Bool("mermaid", false, "emit the call graph as a mermaid flowchart (implies -calls)")
	asCallers := flag.Bool("callers", false, "emit a reverse call index, callee -> callers (implies -calls)")
	pkgSummary := flag.Bool("pkgs", false, "emit a package summary (symbol/type/stub counts), no signatures")
	flag.Parse()

	root := flag.Arg(0)
	if root == "" {
		root = "."
	}
	tree, err := symtree.Extract(root, symtree.Options{
		IncludeTests: *withTests,
		PkgFilter:    *pkgFilter,
		WithCalls:    *withCalls || *asMermaid || *asCallers,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "symtree: abs: %v\n", err)
		os.Exit(1)
	}
	for _, w := range tree.Warnings {
		fmt.Fprintf(os.Stderr, "symtree: parse %s: %v\n", w.File, w.Err)
	}

	switch {
	case *asMermaid:
		tree.Mermaid(os.Stdout)
	case *asCallers:
		tree.Callers(os.Stdout)
	case *pkgSummary:
		tree.Pkgs(os.Stdout)
	case *asJSON:
		if err := tree.JSON(os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "symtree: json: %v\n", err)
			os.Exit(1)
		}
	default:
		tree.Markdown(os.Stdout)
	}
}
