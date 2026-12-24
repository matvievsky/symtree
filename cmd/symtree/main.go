// Command symtree prints a read-only symbol/interface tree of a codebase.
//
// Usage:
//
//	symtree [flags] <dir>
//
// Flags form three groups. Views & Navigation select what is emitted:
// -deps prints a package/module summary (or, with a comma-separated list,
// filters the tree to matching modules), -def extracts the verbatim source
// of named declarations, -impl and -refs navigate through the language
// server, and -callers prints a reverse call index. Modifiers & Filters
// refine the result: -calls adds outgoing call edges, -out selects the
// output format, -lang selects the language, -ignore filters paths, and
// -tests includes test files. System flags manage the language-server
// workspace (-warmup), the server launch (-lsp-direct), and the build
// identity (-version).
//
// The navigation modes (-impl, -refs, -warmup) are mutually exclusive with
// each other and with the AST views: -def, -callers, and the package
// summary cannot be combined with an LSP mode, and -lsp-direct still
// requires exactly one navigation mode. A conflict is an error, never a
// silent priority rule.
//
// The supported -out formats depend on the view: the navigation and
// definition views accept md and json; the callers view and the package
// summary accept md only; the tree view accepts md, json, yaml, and
// mermaid. An unsupported combination exits 1.
//
// Language selection is automatic by default: -lang auto detects the
// language from the target directory, and an explicit -lang value skips
// detection. Go and protobuf are supported: AST extraction and symbol
// resolution run over Go sources, and the navigation modes use gopls
// (Go only). Protobuf extraction covers messages, enums, services, and
// rpc methods, but has no navigation or call resolution. When the Go
// server (gopls) is missing, -impl/-refs/-warmup fall back to a
// best-effort go/ast scan and print a "⚠ fallback" note on stderr; every
// other language reports an install hint and exits 1. Every other mode is
// pure go/ast or hand-written parsing and never spawns a process.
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
	"github.com/matvievsky/symtree/internal/protoextractor"
	"github.com/matvievsky/symtree/internal/symtree"
	"github.com/matvievsky/symtree/internal/version"
)

// usageText is the hand-written grouped help block printed by -h and by
// flag parse errors. The stdlib PrintDefaults is deliberately not used:
// this block is the only help surface.
const usageText = `Usage of symtree [flags] <dir>:

Views & Navigation:
  -deps [list]
        without args (or "all"): emit package/module summary & dependency counts;
        with comma-separated paths (e.g. -deps internal/store,api): filter tree to matching modules
  -def string
        extract verbatim source of named declarations (comma-separated)
  -impl string
        list implementations of a symbol (LSP with AST fallback)
  -refs string
        list all references to a symbol (LSP with AST fallback)
  -callers
        emit reverse call index: callee -> callers

Modifiers & Filters:
  -calls
        include outgoing call edges per symbol
  -out string
        output format: md, json, yaml, mermaid (default "md")
  -lang string
        target language(s): auto, go, proto (default "auto")
  -ignore string
        comma-separated ignore patterns merged with .symtreeignore ("none" disables all)
  -tests
        include test files (*_test.go, etc.)

System:
  -warmup
        pre-warm the LSP workspace index for target language and exit
  -lsp-direct
        run LSP server directly without shared background daemon
  -version
        print version and exit
`

// prescanDeps rewrites bare -deps tokens into the explicit -deps=all form
// before flag.Parse. The stdlib flag package cannot express optional flag
// values: a -deps followed by nothing, by another flag, or by the root
// directory "." selects the package summary, so it is expanded here. Every
// other token passes through unchanged, including -deps=x forms.
func prescanDeps(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		tok := args[i]
		if tok != "-deps" && tok != "--deps" {
			out = append(out, tok)
			continue
		}
		if i+1 < len(args) {
			next := args[i+1]
			if !strings.HasPrefix(next, "-") && next != "." {
				out = append(out, tok, next)
				i++
				continue
			}
		}
		out = append(out, tok+"=all")
	}
	return out
}

func main() {
	// Register the Go extractor before any language validation so the
	// registry knows about it. A duplicate-registration error is
	// impossible in this single-process CLI, but handle it as fatal
	// rather than panicking.
	if err := extractor.Register(symtree.GoExtractor{}); err != nil {
		fmt.Fprintf(os.Stderr, "symtree: %v\n", err)
		os.Exit(1)
	}
	if err := extractor.Register(protoextractor.ProtoExtractor{}); err != nil {
		fmt.Fprintf(os.Stderr, "symtree: %v\n", err)
		os.Exit(1)
	}

	// The hand-written grouped help replaces the stdlib usage printer,
	// and parsing switches to ContinueOnError so parse errors stay under
	// our control: an undefined flag exits 1 here, while the
	// ExitOnError default exits 2.
	flag.CommandLine.Init(os.Args[0], flag.ContinueOnError)
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), usageText)
	}

	depsFlag := flag.String("deps", "", "package summary with \"all\", or a comma-separated module filter")
	defFlag := flag.String("def", "", "extract the source of named declarations (comma-separated list)")
	implSymbol := flag.String("impl", "", "list implementations of a named symbol (LSP with AST fallback)")
	refsSymbol := flag.String("refs", "", "list references to a named symbol (LSP with AST fallback)")
	callersFlag := flag.Bool("callers", false, "emit a reverse call index, callee -> callers")
	callsFlag := flag.Bool("calls", false, "include resolved outgoing call edges per function")
	outFlag := flag.String("out", "md", "output format: md, json, yaml, mermaid")
	lang := flag.String("lang", "auto", "target language: auto, go, proto")
	ignoreFlag := flag.String("ignore", "", "comma-separated ignore patterns, merged with .symtreeignore rules")
	testsFlag := flag.Bool("tests", false, "include test files")
	warmupFlag := flag.Bool("warmup", false, "warm up the workspace index and exit")
	lspDirect := flag.Bool("lsp-direct", false, "run the language server directly instead of via the shared daemon")
	showVersion := flag.Bool("version", false, "print the version and exit")

	// The stdlib flag package cannot express optional flag values:
	// rewrite bare -deps tokens before parsing (see prescanDeps).
	os.Args = append([]string{os.Args[0]}, prescanDeps(os.Args[1:])...)
	if err := flag.CommandLine.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		// The flag package already printed the parse error and the
		// usage block to stderr; exit 1 without repeating them.
		os.Exit(1)
	}

	// -version answers before any language work, validation, or mode
	// checks.
	if *showVersion {
		fmt.Printf("symtree %s\n", version.Resolve())
		return
	}

	root := flag.Arg(0)
	if root == "" {
		root = "."
	}

	// Language selection: -lang auto detects the language from the
	// target directory; an explicit value skips detection. A detection
	// failure is fatal before any registry validation.
	if *lang == "auto" {
		detected, derr := detectLang(root)
		if derr != nil {
			fmt.Fprintf(os.Stderr, "symtree: %v\n", derr)
			os.Exit(1)
		}
		*lang = detected
	}

	// -deps view state: only the exact value "all" selects the package
	// summary; any other value filters the tree to matching modules. A
	// missing -deps means the default tree view: no summary, no filter.
	summaryView := *depsFlag == "all"
	pkgFilter := strings.TrimSpace(*depsFlag)
	if *depsFlag == "" || summaryView {
		pkgFilter = ""
	}

	// Ignore wiring: the exact trimmed value "none" disables all ignore
	// rules; any other value merges its patterns with .symtreeignore.
	noIgnore := strings.TrimSpace(*ignoreFlag) == "none"
	var ignorePatterns []string
	if !noIgnore {
		ignorePatterns = symtree.SplitIgnoreList(*ignoreFlag)
	}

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

	// Validate the resolved language before any work. The default
	// extraction path (symtree.Extract/symtree.Defs) is unchanged, so
	// output stays byte-identical for the default language; the registry
	// only gates which languages are accepted.
	if len(lspModes) > 0 || *lspDirect {
		if _, ok := lspclient.Spec(*lang); !ok {
			fmt.Fprintf(os.Stderr, "symtree: unknown language %q; available: %s\n", *lang, strings.Join(lspclient.SpecNames(), ", "))
			os.Exit(1)
		}
	} else if _, err := extractor.Selected([]string{*lang}); err != nil {
		fmt.Fprintf(os.Stderr, "symtree: %v\n", err)
		os.Exit(1)
	}

	// LSP navigation modes are exclusive of each other and of the AST
	// modes; a conflict is an error, never a silent priority rule.
	if len(lspModes) > 0 || *lspDirect {
		if len(lspModes) > 1 {
			fmt.Fprintf(os.Stderr, "symtree: %s are mutually exclusive\n", strings.Join(lspModes, ", "))
			os.Exit(1)
		}
		var astModes []string
		if strings.TrimSpace(*defFlag) != "" {
			astModes = append(astModes, "-def")
		}
		if *callersFlag {
			astModes = append(astModes, "-callers")
		}
		if summaryView {
			astModes = append(astModes, "-deps")
		}
		if len(astModes) > 0 {
			fmt.Fprintf(os.Stderr, "symtree: LSP mode %s cannot be combined with AST mode(s) %s\n", lspModes[0], strings.Join(astModes, ", "))
			os.Exit(1)
		}
		if len(lspModes) == 0 {
			fmt.Fprintln(os.Stderr, "symtree: -lsp-direct requires -impl, -refs, or -warmup")
			os.Exit(1)
		}
	}

	// The supported -out formats depend on the selected view; the md
	// default always passes.
	viewName := "tree"
	var viewFormats []string
	switch {
	case len(lspModes) > 0 || *lspDirect:
		viewName = "navigation"
		viewFormats = []string{"md", "json"}
	case strings.TrimSpace(*defFlag) != "":
		viewName = "definition"
		viewFormats = []string{"md", "json"}
	case *callersFlag:
		viewName = "callers"
		viewFormats = []string{"md"}
	case summaryView:
		viewName = "package-summary"
		viewFormats = []string{"md"}
	default:
		viewFormats = []string{"md", "json", "yaml", "mermaid"}
	}
	outOK := false
	for _, format := range viewFormats {
		if *outFlag == format {
			outOK = true
			break
		}
	}
	if !outOK {
		fmt.Fprintf(os.Stderr, "symtree: -out %q not supported with the %s view\n", *outFlag, viewName)
		os.Exit(1)
	}

	// LSP navigation modes run through the language-server path.
	if len(lspModes) > 0 || *lspDirect {
		symbol := *implSymbol
		if symbol == "" {
			symbol = *refsSymbol
		}
		runLSPMode(root, lspModes[0], strings.TrimSpace(symbol), *lang, *lspDirect, *outFlag == "json", symtree.Options{
			IncludeTests: *testsFlag,
			PkgFilter:    pkgFilter,
		})
		return
	}

	if strings.TrimSpace(*defFlag) != "" {
		var names []string
		for _, n := range strings.Split(*defFlag, ",") {
			if n = strings.TrimSpace(n); n != "" {
				names = append(names, n)
			}
		}
		if *lang == "proto" {
			found, missing, warnings, derr := protoextractor.Defs(root, extractor.Options{
				PkgFilter:      pkgFilter,
				IgnorePatterns: ignorePatterns,
				NoIgnore:       noIgnore,
			}, names)
			if derr != nil {
				fmt.Fprintf(os.Stderr, "symtree: def: %v\n", derr)
				os.Exit(1)
			}
			for _, w := range warnings {
				fmt.Fprintf(os.Stderr, "symtree: parse %s: %v\n", w.File, w.Err)
			}
			// Reuse the Go DefResult rendering so md/json bytes stay
			// in one shape; DefSpec aliases extractor.Definition.
			defs := &symtree.DefResult{Found: found, Missing: missing, Warnings: warnings}
			if *outFlag == "json" {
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
		defs, derr := symtree.Defs(root, symtree.Options{
			IncludeTests:   *testsFlag,
			PkgFilter:      pkgFilter,
			IgnorePatterns: ignorePatterns,
			NoIgnore:       noIgnore,
		}, names)
		if derr != nil {
			fmt.Fprintf(os.Stderr, "symtree: def: %v\n", derr)
			os.Exit(1)
		}
		for _, w := range defs.Warnings {
			fmt.Fprintf(os.Stderr, "symtree: parse %s: %v\n", w.File, w.Err)
		}
		if *outFlag == "json" {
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

	var tree *extractor.Tree
	var terr error
	if *lang == "proto" {
		tree, terr = protoextractor.ExtractDir(root, extractor.Options{
			PkgFilter:      pkgFilter,
			IgnorePatterns: ignorePatterns,
			NoIgnore:       noIgnore,
		})
	} else {
		tree, terr = symtree.Extract(root, symtree.Options{
			IncludeTests:   *testsFlag,
			PkgFilter:      pkgFilter,
			WithCalls:      *callsFlag || *outFlag == "mermaid" || *callersFlag,
			IgnorePatterns: ignorePatterns,
			NoIgnore:       noIgnore,
		})
	}
	if terr != nil {
		fmt.Fprintf(os.Stderr, "symtree: abs: %v\n", terr)
		os.Exit(1)
	}
	for _, w := range tree.Warnings {
		fmt.Fprintf(os.Stderr, "symtree: parse %s: %v\n", w.File, w.Err)
	}

	// Render precedence: the callers view, then the package summary,
	// then the -out format of the tree view.
	switch {
	case *callersFlag:
		tree.Callers(os.Stdout)
	case summaryView:
		tree.Pkgs(os.Stdout)
	default:
		switch *outFlag {
		case "json":
			if err := tree.JSON(os.Stdout); err != nil {
				fmt.Fprintf(os.Stderr, "symtree: json: %v\n", err)
				os.Exit(1)
			}
		case "yaml":
			if err := tree.YAML(os.Stdout); err != nil {
				fmt.Fprintf(os.Stderr, "symtree: yaml: %v\n", err)
				os.Exit(1)
			}
		case "mermaid":
			tree.Mermaid(os.Stdout)
		default:
			tree.Markdown(os.Stdout)
		}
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
