package symtree

// Transparent ignore layer: a trimmed gitignore-syntax filter layered on top
// of the builtin directory skips (.git, vendor, ...). Patterns come from the
// per-root .symtreeignore file and the -ignore CLI flag; parseIgnoreRule
// documents the exact subset of the syntax that is supported.

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ignoreFileName is the ignore file consulted at the scan root.
const ignoreFileName = ".symtreeignore"

// ignoreRule is one compiled pattern line.
type ignoreRule struct {
	negate  bool     // "!" prefix re-includes what earlier rules ignored
	dirOnly bool     // trailing "/" restricts the rule to directories
	byPath  bool     // pattern contained "/": matched against the full path
	segs    []string // byPath: pattern split on "/"
	glob    string   // byName: basename glob
}

// ignoreMatcher is a compiled rule set. The zero value matches nothing, so a
// scan without .symtreeignore or -ignore behaves exactly as before.
type ignoreMatcher struct {
	rules []ignoreRule
}

// newIgnoreMatcher compiles raw pattern lines into a matcher. Blank lines and
// "#" comments are dropped. Lines are processed in order and the last matching
// rule wins, so a negation ("!keep.pb.go") must come after the rule it
// re-includes ("*.pb.go").
func newIgnoreMatcher(patterns []string) ignoreMatcher {
	var m ignoreMatcher
	for _, line := range patterns {
		if r, ok := parseIgnoreRule(line); ok {
			m.rules = append(m.rules, r)
		}
	}
	return m
}

// ignored reports whether rel — a clean slash-separated path relative to the
// scan root, with isDir marking directories — is cut by the rules. Callers
// walking a tree should prune a subtree once a directory is ignored, so files
// under an ignored directory are never tested here (and negations cannot
// re-include them — the same caveat gitignore has).
func (m ignoreMatcher) ignored(rel string, isDir bool) bool {
	if rel == "" || len(m.rules) == 0 {
		return false
	}
	segs := strings.Split(rel, "/")
	ignored := false
	for _, r := range m.rules {
		if r.match(segs, isDir) {
			ignored = !r.negate
		}
	}
	return ignored
}

// match tests one rule against pre-split path segments.
func (r ignoreRule) match(segs []string, isDir bool) bool {
	if !r.byPath {
		// Name rule: match the basename at any depth. A malformed glob
		// yields err != nil and never matches, keeping the scan tolerant.
		ok, err := path.Match(r.glob, segs[len(segs)-1])
		return err == nil && ok
	}
	if r.dirOnly {
		// Directory-only rule ("gen/"): the entry matches when it IS such a
		// directory (isDir required) or lives underneath one (any entry
		// type). A plain file named gen does not match gen/.
		for k := 1; k <= len(segs); k++ {
			if !matchSegs(r.segs, segs[:k]) {
				continue
			}
			if k == len(segs) {
				return isDir
			}
			return true // entry is under a matching directory
		}
		return false
	}
	return matchSegs(r.segs, segs)
}

// matchSegs matches pattern segments against path segments, backtracking
// over "**" (which spans zero or more segments). "*" and "?" match within a
// single segment; a malformed glob never matches.
func matchSegs(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			for i := 0; i <= len(segs); i++ {
				if matchSegs(pat[1:], segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], segs[0])
		if err != nil || !ok {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

// parseIgnoreRule compiles one pattern line. Blank lines and "#" comments are
// dropped; a malformed glob yields a rule that never matches rather than an
// error, keeping the scan tolerant. Supported syntax:
//
//   - patterns without "/" match a file or directory name at any depth
//     ("*.pb.go", "mocks");
//   - patterns with "/" (or a trailing "/") match the slash-separated path
//     relative to the scan root ("gen/", "internal/mocks/**");
//   - a trailing "/" restricts the rule to directories;
//   - "**" spans zero or more path segments;
//   - a "!" prefix re-includes paths matched by earlier rules;
//   - "*" and "?" match within one segment, "[a-z]" classes are supported.
func parseIgnoreRule(line string) (ignoreRule, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return ignoreRule{}, false
	}
	var r ignoreRule
	if strings.HasPrefix(line, "!") {
		r.negate = true
		line = strings.TrimSpace(line[1:])
		if line == "" {
			return ignoreRule{}, false
		}
	}
	r.byPath = strings.Contains(line, "/")
	if !r.byPath {
		r.glob = line
		return r, true
	}
	// A leading "/" only anchors to the root, which is already implied.
	line = strings.TrimPrefix(line, "/")
	r.dirOnly = strings.HasSuffix(line, "/")
	line = strings.TrimSuffix(line, "/")
	if line == "" {
		return ignoreRule{}, false // degenerate "/", "//", ...
	}
	r.segs = strings.Split(line, "/")
	return r, true
}

// loadIgnoreFile reads the .symtreeignore file at root. A missing file is not
// an error; it simply contributes no patterns. A UTF-8 BOM is tolerated so
// the first pattern still compiles.
func loadIgnoreFile(root string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, ignoreFileName))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	return strings.Split(text, "\n"), nil
}

// The ignore layer is shared across language backends: protoextractor (and
// any future language) reuses these exported entry points instead of
// duplicating the matcher. Pure additions — the unexported originals and
// their semantics stay exactly as they were.

// IgnoreMatcher is a compiled ignore-rule set. The zero value matches
// nothing, so a scan without .symtreeignore or -ignore patterns behaves as
// if no rules existed.
type IgnoreMatcher = ignoreMatcher

// NewIgnoreMatcher compiles raw pattern lines into an IgnoreMatcher. Blank
// lines and "#" comments are dropped; see parseIgnoreRule for the supported
// syntax. Lines are processed in order and the last matching rule wins.
func NewIgnoreMatcher(patterns []string) IgnoreMatcher {
	return newIgnoreMatcher(patterns)
}

// Ignored reports whether rel — a clean slash-separated path relative to
// the scan root, with isDir marking directories — is cut by the rules.
// Callers walking a tree should prune a subtree once a directory is
// ignored (see ignored).
func (m ignoreMatcher) Ignored(rel string, isDir bool) bool {
	return m.ignored(rel, isDir)
}

// LoadIgnoreFile reads the .symtreeignore file at root. A missing file is
// not an error; it simply contributes no patterns. A UTF-8 BOM is tolerated
// so the first pattern still compiles.
func LoadIgnoreFile(root string) ([]string, error) {
	return loadIgnoreFile(root)
}

// SplitIgnoreList splits a comma-separated -ignore value into trimmed,
// non-empty pattern entries.
func SplitIgnoreList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
