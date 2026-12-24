package protoextractor

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/matvievsky/symtree/internal/extractor"
	"github.com/matvievsky/symtree/internal/symtree"
)

// Scan walks root in lexical order and returns every .proto source
// Extract would parse, mirroring symtree.Scan's rules:
//
//   - directories starting with "." or "_" and vendor, testdata, and
//     node_modules are skipped (builtin skips, never counted ignored);
//   - only *.proto files are considered; PkgFilter is a comma-separated
//     list of substrings matched against the repo-relative directory;
//   - .symtreeignore at the root plus Options.IgnorePatterns cut files
//     and directories (disabled by Options.NoIgnore), reusing the
//     exported ignore matcher from internal/symtree. Ignored
//     directories are pruned and counted once; ignored files count
//     only .proto files.
//
// Read failures produce a Warning and the file is skipped. The returned
// counts are ignoredFiles and ignoredDirs respectively.
func Scan(root string, opts extractor.Options) ([]extractor.Source, []extractor.Warning, int, int, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	matcher := symtree.NewIgnoreMatcher(nil)
	if !opts.NoIgnore {
		patterns, ferr := symtree.LoadIgnoreFile(abs)
		if ferr != nil {
			return nil, nil, 0, 0, ferr
		}
		patterns = append(patterns, opts.IgnorePatterns...)
		matcher = symtree.NewIgnoreMatcher(patterns)
	}
	var sources []extractor.Source
	var warnings []extractor.Warning
	ignoredFiles, ignoredDirs := 0, 0
	werr := filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(abs, path)
		if rerr != nil {
			rel = path
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && isSkippedDir(d.Name()) {
				return filepath.SkipDir
			}
			if rel != "." && matcher.Ignored(relSlash, true) {
				ignoredDirs++
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".proto") {
			return nil
		}
		if matcher.Ignored(relSlash, false) {
			ignoredFiles++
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
			warnings = append(warnings, extractor.Warning{File: path, Err: rerr})
			return nil
		}
		sources = append(sources, extractor.Source{Path: path, Rel: relSlash, Pkg: pkg, Code: code})
		return nil
	})
	if werr != nil {
		return nil, nil, 0, 0, werr
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Path < sources[j].Path })
	return sources, warnings, ignoredFiles, ignoredDirs, nil
}

// ExtractDir scans root and builds the symbol tree for proto sources.
// It is the dir-based entry point used by the CLI; Extract builds the
// tree from pre-scanned sources.
func ExtractDir(root string, opts extractor.Options) (*extractor.Tree, error) {
	sources, warnings, ignoredFiles, ignoredDirs, err := Scan(root, opts)
	if err != nil {
		return nil, err
	}
	tree, err := (&ProtoExtractor{}).Extract(sources, opts)
	if err != nil {
		return nil, err
	}
	tree.Root = mustAbs(root)
	tree.Warnings = append(warnings, tree.Warnings...)
	tree.IgnoredFiles = ignoredFiles
	tree.IgnoredDirs = ignoredDirs
	return tree, nil
}

func mustAbs(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	return abs
}

func isSkippedDir(name string) bool {
	switch name {
	case "vendor", "testdata", "node_modules":
		return true
	}
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

func pkgMatches(filter, pkg string) bool {
	if strings.TrimSpace(filter) == "" {
		return true
	}
	for _, part := range strings.Split(filter, ",") {
		if part = strings.TrimSpace(part); part != "" && strings.Contains(pkg, part) {
			return true
		}
	}
	return false
}
