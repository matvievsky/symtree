// Package extractor defines the language-agnostic extraction contract used by
// symtree: the shared result types, the Extractor interface every language
// backend implements, and the process-wide language registry.
package extractor

import "time"

// Extractor maps one language's sources into the shared contract types.
// Implementations must be deterministic: identical sources and options must
// always produce identical results.
type Extractor interface {
	Name() string
	Extensions() []string
	Extract(sources []Source, opts Options) (*Tree, error)
	ExtractDef(sources []Source, query string, opts Options) ([]Definition, error)
}

// Source is one scanned source file, selected exactly as Extract would select it.
type Source struct {
	Path string // absolute path
	Rel  string // repo-relative path
	Pkg  string // package path key (repo-relative dir; root files use the root's base name)
	Code []byte
}

// Options controls which files are scanned.
type Options struct {
	// IncludeTests keeps _test.go files (excluded by default).
	IncludeTests bool
	// PkgFilter is a comma-separated list of substrings matched against the
	// package's repo-relative directory path. An empty filter matches everything.
	PkgFilter string
	// WithCalls resolves statically derivable outgoing call edges for
	// func/method symbols. Off by default.
	WithCalls bool
	// IgnorePatterns holds the ignore patterns from the -ignore CLI flag
	// (comma-split), merged with the .symtreeignore file at scan time.
	// Empty means no CLI patterns.
	IgnorePatterns []string
	// NoIgnore disables all ignore rules (the .symtreeignore file and the
	// -ignore patterns). Off by default.
	NoIgnore bool
}

// Tree is the extraction result for one codebase.
type Tree struct {
	// Root is the absolute path of the scanned directory.
	Root string
	// Generated is the scan timestamp (UTC).
	Generated time.Time
	// Packages lists packages with at least one symbol, sorted by path.
	Packages []Package
	// Warnings collects per-file read and parse failures.
	Warnings []Warning
	// IgnoredFiles is the number of files skipped by ignore rules during
	// the scan.
	IgnoredFiles int
	// IgnoredDirs is the number of directories skipped by ignore rules
	// during the scan.
	IgnoredDirs int
	// Language is the extractor language ("go", "proto", ...). json:"-"
	// keeps the Tree JSON contract unchanged.
	Language string `json:"-"`
}

// Package is one scanned package directory.
type Package struct {
	Path    string // repo-relative directory path
	Symbols []Symbol
	// Deps is the number of distinct import package paths across the
	// package's included files.
	Deps int
}

// Symbol is one declared entity.
type Symbol struct {
	Pkg       string   `json:"pkg"`
	Kind      string   `json:"kind"` // type | interface | struct | func | method
	Name      string   `json:"name"`
	Exported  bool     `json:"exported"`
	Signature string   `json:"signature"`
	Calls     []string `json:"calls,omitempty"`
	File      string   `json:"file"`
	Line      int      `json:"line"`
	Tags      []string `json:"tags,omitempty"`
	Stub      string   `json:"stub,omitempty"`
	Members   []string `json:"members,omitempty"`
}

// Warning is a non-fatal per-file problem (e.g. a parse error). Extraction
// continues past warnings.
type Warning struct {
	File string // absolute path of the file
	Err  error
}

// Definition is one extracted declaration: its package, kind, name, location,
// and the verbatim source slice (doc comment included) copied byte-for-byte
// from the file so original formatting and inner comments are preserved.
type Definition struct {
	Pkg       string `json:"pkg"`
	Kind      string `json:"kind"` // func | method | struct | interface | type
	Name      string `json:"name"`
	File      string `json:"file"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Source    string `json:"source"`
	// Ignored marks a declaration rescued by the -def ignore fallback: it
	// was found only in a file the primary scan cut with ignore rules.
	// omitempty keeps JSON output byte-identical when false.
	Ignored bool `json:"ignored,omitempty"`
	// Language is the extractor language ("go", "proto", ...). json:"-"
	// keeps the Definition JSON contract unchanged.
	Language string `json:"-"`
}
