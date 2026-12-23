// Command symtree prints a read-only symbol/interface tree of a codebase.
//
// Go is the supported language: AST extraction and symbol resolution run over
// Go sources, and the LSP navigation modes use gopls.
//
// Usage:
//
//	symtree [flags] <dir>
//
// Flags:
//
//	-json         emit machine-readable JSON instead of markdown
//	-lang         language of the analyzed code (default "go")
//	-with-tests   include _test.go files (excluded by default)
//	-pkg          comma-separated package-path substrings to include
//	            (e.g. -pkg internal/client,internal/apply)
//	-ignore       comma-separated ignore patterns, merged with any
//	            .symtreeignore file rules
//	-no-ignore    disable .symtreeignore and -ignore for a full scan
//	-calls        include resolved outgoing call edges per function
//	-mermaid      emit the resolved call graph as a mermaid flowchart (implies -calls)
//	-callers      emit a reverse call index, callee -> callers (implies -calls)
//	-pkgs         emit a package summary (symbol/type/stub counts), no signatures
//	-def          extract the source of named declarations (comma-separated;
//	            e.g. -def Extract,callRecorder.edge,internal/symtree.Extract)
//	-impl         list implementations of a named symbol via gopls LSP
//	-refs         list references to a named symbol via gopls LSP
//	-warmup       warm up the gopls workspace index and exit
//	-lsp-direct   run "gopls serve" directly instead of via the shared daemon
//	-version      print the version and exit
//
// Output modes are exclusive; when more than one is set -def wins, otherwise
// the first of -mermaid, -callers, -pkgs, -json wins, otherwise markdown is
// emitted. -version prints "symtree <version>" and exits without running any
// other mode.
//
// The LSP modes (-impl, -refs, -warmup) are mutually exclusive with each
// other and with every AST mode above; -json is an output modifier for them
// and -pkg/-with-tests are resolution filters they share with the AST modes.
// They need a language server on PATH. When the Go server (gopls) is
// missing, -impl/-refs/-warmup fall back to a best-effort go/ast scan and
// print a "⚠ fallback" note on stderr; every other language reports an
// install hint and exits 1. Every other mode is pure go/ast and never
// spawns a process.
//
// Output is organized by package: types (struct/interface with members) and
// funcs/methods (full signatures), each with file:line, exported flag, build
// tags, and a stub marker (panic / nobod / unsupported-file /
// not-implemented / todo / todo-comment).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/matvievsky/symtree/internal/astfallback"
	"github.com/matvievsky/symtree/internal/extractor"
	"github.com/matvievsky/symtree/internal/lspclient"
	"github.com/matvievsky/symtree/internal/symtree"
	"github.com/matvievsky/symtree/internal/version"
)

func main() {
	// Register the Go extractor before any language validation so the
	// registry knows about it. A duplicate-registration error is
	// impossible in this single-process CLI, but handle it as fatal
	// rather than panicking.
	if err := extractor.Register(symtree.GoExtractor{}); err != nil {
		fmt.Fprintf(os.Stderr, "symtree: %v\n", err)
		os.Exit(1)
	}

	// CLI help states the supported language up front: the tool is
	// language-agnostic by design, Go is the only implemented language.
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintf(out, "symtree prints a read-only symbol/interface tree of a codebase.\n")
		fmt.Fprintf(out, "Go is the supported language.\n\n")
		fmt.Fprintf(out, "Usage:\n\n  symtree [flags] <dir>\n\nFlags:\n\n")
		flag.CommandLine.PrintDefaults()
	}

	asJSON := flag.Bool("json", false, "emit JSON")
	lang := flag.String("lang", "go", "language of the analyzed code")
	withTests := flag.Bool("with-tests", false, "include _test.go")
	pkgFilter := flag.String("pkg", "", "comma-separated package-path substrings to include")
	ignoreFlag := flag.String("ignore", "", "comma-separated ignore patterns, merged with .symtreeignore rules")
	noIgnore := flag.Bool("no-ignore", false, "disable .symtreeignore and -ignore (full scan)")
	withCalls := flag.Bool("calls", false, "include resolved outgoing call edges per function")
	asMermaid := flag.Bool("mermaid", false, "emit the call graph as a mermaid flowchart (implies -calls)")
	asCallers := flag.Bool("callers", false, "emit a reverse call index, callee -> callers (implies -calls)")
	pkgSummary := flag.Bool("pkgs", false, "emit a package summary (symbol/type/stub counts), no signatures")
	defNames := flag.String("def", "", "extract the source of named declarations (comma-separated list)")
	implSymbol := flag.String("impl", "", "list implementations of a named symbol (gopls LSP)")
	refsSymbol := flag.String("refs", "", "list references to a named symbol (gopls LSP)")
	warmupFlag := flag.Bool("warmup", false, "warm up the gopls workspace index and exit")
	lspDirect := flag.Bool("lsp-direct", false, "run gopls serve directly instead of via the shared daemon")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	// LSP navigation modes are exclusive of each other and of the AST
	// modes; detect them first because -lang validation depends on the
	// category: server-backed modes check the language server registry,
	// extraction modes keep the extractor registry validation.
	lspModes := []string{}
	if strings.TrimSpace(*implSymbol) != "" {
		lspModes = append(lspModes, "-impl")
	}
	if strings.TrimSpace(*refsSymbol) != "" {
		lspModes = append(lspModes, "-refs")
	}
	if *warmupFlag {
		lspModes = append(lspModes, "-warmup")
	}

	// Validate -lang before any work. The default extraction path
	// (symtree.Extract/symtree.Defs) is unchanged, so output stays
	// byte-identical for the default language; the registry only gates
	// which languages are accepted.
	if len(lspModes) > 0 || *lspDirect {
		if _, ok := lspclient.Spec(*lang); !ok {
			fmt.Fprintf(os.Stderr, "symtree: unknown language %q; available: %s\n", *lang, strings.Join(lspclient.SpecNames(), ", "))
			os.Exit(1)
		}
	} else if _, err := extractor.Selected([]string{*lang}); err != nil {
		fmt.Fprintf(os.Stderr, "symtree: %v\n", err)
		os.Exit(1)
	}

	if *showVersion {
		fmt.Printf("symtree %s\n", version.Resolve())
		return
	}

	root := flag.Arg(0)
	if root == "" {
		root = "."
	}

	// LSP navigation modes are exclusive of each other and of the AST
	// modes; a conflict is an error, never a silent priority rule.
	if len(lspModes) > 0 || *lspDirect {
		if len(lspModes) > 1 {
			fmt.Fprintf(os.Stderr, "symtree: %s are mutually exclusive\n", strings.Join(lspModes, ", "))
			os.Exit(1)
		}
		var astModes []string
		if strings.TrimSpace(*defNames) != "" {
			astModes = append(astModes, "-def")
		}
		if *withCalls {
			astModes = append(astModes, "-calls")
		}
		if *asMermaid {
			astModes = append(astModes, "-mermaid")
		}
		if *asCallers {
			astModes = append(astModes, "-callers")
		}
		if *pkgSummary {
			astModes = append(astModes, "-pkgs")
		}
		if len(astModes) > 0 {
			fmt.Fprintf(os.Stderr, "symtree: LSP mode %s cannot be combined with AST mode(s) %s\n", lspModes[0], strings.Join(astModes, ", "))
			os.Exit(1)
		}
		if len(lspModes) == 0 {
			fmt.Fprintln(os.Stderr, "symtree: -lsp-direct requires -impl, -refs, or -warmup")
			os.Exit(1)
		}
		symbol := *implSymbol
		if symbol == "" {
			symbol = *refsSymbol
		}
		runLSPMode(root, lspModes[0], strings.TrimSpace(symbol), *lang, *lspDirect, *asJSON, symtree.Options{
			IncludeTests: *withTests,
			PkgFilter:    *pkgFilter,
		})
		return
	}

	if strings.TrimSpace(*defNames) != "" {
		var names []string
		for _, n := range strings.Split(*defNames, ",") {
			if n = strings.TrimSpace(n); n != "" {
				names = append(names, n)
			}
		}
		defs, derr := symtree.Defs(root, symtree.Options{
			IncludeTests:   *withTests,
			PkgFilter:      *pkgFilter,
			IgnorePatterns: symtree.SplitIgnoreList(*ignoreFlag),
			NoIgnore:       *noIgnore,
		}, names)
		if derr != nil {
			fmt.Fprintf(os.Stderr, "symtree: def: %v\n", derr)
			os.Exit(1)
		}
		for _, w := range defs.Warnings {
			fmt.Fprintf(os.Stderr, "symtree: parse %s: %v\n", w.File, w.Err)
		}
		if *asJSON {
			if err := defs.JSON(os.Stdout); err != nil {
				fmt.Fprintf(os.Stderr, "symtree: json: %v\n", err)
				os.Exit(1)
			}
		} else {
			defs.Markdown(os.Stdout)
		}
		for _, m := range defs.Missing {
			fmt.Fprintf(os.Stderr, "symtree: def: symbol %q not found\n", m)
		}
		if len(defs.Missing) > 0 {
			os.Exit(1)
		}
		return
	}

	tree, err := symtree.Extract(root, symtree.Options{
		IncludeTests:   *withTests,
		PkgFilter:      *pkgFilter,
		WithCalls:      *withCalls || *asMermaid || *asCallers,
		IgnorePatterns: symtree.SplitIgnoreList(*ignoreFlag),
		NoIgnore:       *noIgnore,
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

// runLSPMode executes one language-server-backed navigation mode. -impl and
// -refs resolve the target symbol once with the -def matcher before
// spawning a server, so name errors surface without starting a process and
// the AST fallback can reuse the same anchor. When the server binary is
// missing (ErrServerNotFound), Go falls back to the best-effort go/ast
// scanner with a "⚠ fallback" note on stderr and exit 0; every other
// language reports an install hint and exits 1.
func runLSPMode(root, mode, symbol, lang string, direct, asJSON bool, resolve symtree.Options) {
	client := lspclient.Options{
		RootDir:  root,
		Direct:   direct,
		Language: lang,
		// gopls's stderr stays discarded: it logs session teardown noise
		// ("remote disconnected", log messages) that would pollute CLI
		// output. Real failures surface as client errors.
	}
	ctx := context.Background()
	switch mode {
	case "-warmup":
		d, err := lspclient.Warmup(ctx, client)
		if err != nil {
			if errors.Is(err, lspclient.ErrServerNotFound) {
				if !isGoLang(lang) {
					missingServerHint(err)
				}
				fmt.Fprintf(os.Stderr, "symtree: ⚠ fallback: %v; skipping workspace warmup\n", err)
				return
			}
			fmt.Fprintf(os.Stderr, "symtree: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("gopls warmed up for %s in %s\n", root, d.Round(100*time.Millisecond))
	case "-impl", "-refs":
		kind := lspclient.NavImplementations
		if mode == "-refs" {
			kind = lspclient.NavReferences
		}
		sym, rerr := symtree.Resolve(root, resolve, symbol)
		if rerr != nil {
			fmt.Fprintf(os.Stderr, "symtree: %v\n", rerr)
			os.Exit(1)
		}
		res, err := lspclient.Navigate(ctx, client, sym, kind)
		if err != nil {
			if errors.Is(err, lspclient.ErrServerNotFound) {
				if !isGoLang(lang) {
					missingServerHint(err)
				}
				astFallback(root, resolve, sym, kind, asJSON, err)
				return
			}
			writeNav(nil, asJSON, err)
		}
		writeNav(res, asJSON, nil)
	}
}

// isGoLang reports whether lang selects the Go language server. Empty
// means "go" (the default), matching lspclient.Start.
func isGoLang(lang string) bool { return lang == "" || lang == "go" }

// missingServerHint reports a missing non-Go language server with an
// install hint and exits 1.
func missingServerHint(err error) {
	fmt.Fprintf(os.Stderr, "symtree: %v; install it or use the symtree Docker image\n", err)
	os.Exit(1)
}

// astFallback answers -impl/-refs with the best-effort go/ast scanner when
// the language server is missing: it prints a "⚠ fallback" note on stderr,
// maps the scanner hits onto navigation locations, and renders them through
// the normal output path with exit 0.
func astFallback(root string, resolve symtree.Options, sym *symtree.ResolvedSymbol, kind lspclient.NavKind, asJSON bool, err error) {
	fmt.Fprintf(os.Stderr, "symtree: ⚠ fallback: %v; using best-effort go/ast scan\n", err)
	sources, _, serr := symtree.Scan(root, resolve)
	if serr != nil {
		fmt.Fprintf(os.Stderr, "symtree: %v\n", serr)
		os.Exit(1)
	}
	var hits []astfallback.Hit
	if kind == lspclient.NavReferences {
		hits = astfallback.References(sources, sym.Name)
	} else {
		hits = astfallback.Implementations(sources, sym.Name)
	}
	res := &lspclient.NavResult{
		Kind:     kind,
		Target:   sym.Name,
		DeclFile: sym.File,
		DeclLine: sym.Line,
	}
	for _, h := range hits {
		res.Locations = append(res.Locations, lspclient.NavLocation{
			File:    h.File,
			Line:    h.Line,
			Col:     1,
			Snippet: h.Note,
		})
	}
	writeNav(res, asJSON, nil)
}

// writeNav renders a navigation result, or reports the error and exits 1.
func writeNav(res *lspclient.NavResult, asJSON bool, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "symtree: %v\n", err)
		os.Exit(1)
	}
	if asJSON {
		if err := res.JSON(os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "symtree: json: %v\n", err)
			os.Exit(1)
		}
		return
	}
	res.Markdown(os.Stdout)
}
