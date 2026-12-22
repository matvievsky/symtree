package symtree

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// ignoreWalkFixture writes the standard tree used by the scan ignore tests:
//
//	a.go, b.pb.go, keep.pb.go, notes.md, app.log at the root;
//	gen/x.go and gen/sub/y.go in a nested package;
//	vendor/v.go and .git/g.go in builtin-skipped directories.
func ignoreWalkFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "a.go", "package root\n\nfunc A() {}\n")
	writeFile(t, dir, "b.pb.go", "package root\n\nfunc B() {}\n")
	writeFile(t, dir, "keep.pb.go", "package root\n\nfunc Keep() {}\n")
	writeFile(t, dir, "notes.md", "# notes\n")
	writeFile(t, dir, "app.log", "log line\n")
	writeFile(t, dir, "gen/x.go", "package gen\n\nfunc X() {}\n")
	writeFile(t, dir, "gen/sub/y.go", "package sub\n\nfunc Y() {}\n")
	writeFile(t, dir, "vendor/v.go", "package vendor\n\nfunc V() {}\n")
	writeFile(t, dir, ".git/g.go", "package git\n\nfunc G() {}\n")
	return dir
}

// allGoSources is the sorted Rel list every Go file in the fixture yields
// when no ignore rules cut anything (vendor/ and .git/ stay builtin-skipped).
var allGoSources = []string{"a.go", "b.pb.go", "gen/sub/y.go", "gen/x.go", "keep.pb.go"}

func TestScanIgnoreWalk(t *testing.T) {
	cases := []struct {
		name         string
		ignoreFile   string // .symtreeignore content; empty means no file
		opts         Options
		wantSources  []string
		wantIgnFiles int
		wantIgnDirs  int
	}{
		{
			name:         "file rules select files and dirs",
			ignoreFile:   "*.pb.go\n!keep.pb.go\ngen/\n",
			wantSources:  []string{"a.go", "keep.pb.go"},
			wantIgnFiles: 1, // b.pb.go; keep.pb.go re-included by the negation
			wantIgnDirs:  1, // gen pruned once; vendor/.git are builtin skips
		},
		{
			name:        "no rules is backward compatible",
			wantSources: allGoSources,
		},
		{
			name:         "IgnorePatterns option applies without a file",
			opts:         Options{IgnorePatterns: []string{"*.pb.go", "!keep.pb.go", "gen/"}},
			wantSources:  []string{"a.go", "keep.pb.go"},
			wantIgnFiles: 1,
			wantIgnDirs:  1,
		},
		{
			name:        "NoIgnore disables the file",
			ignoreFile:  "*.pb.go\ngen/\n",
			opts:        Options{NoIgnore: true},
			wantSources: allGoSources,
		},
		{
			name:        "builtin skips are never counted",
			ignoreFile:  "vendor/\n.git/\n",
			wantSources: allGoSources,
		},
		{
			name:         "ignored dir prunes its subtree",
			ignoreFile:   "gen/\n",
			wantSources:  []string{"a.go", "b.pb.go", "keep.pb.go"},
			wantIgnFiles: 0, // gen/x.go and gen/sub/y.go are never visited
			wantIgnDirs:  1, // gen counted once; its subtree adds nothing
		},
		{
			name:         "negation re-includes",
			ignoreFile:   "*.pb.go\n!keep.pb.go\n",
			wantSources:  []string{"a.go", "gen/sub/y.go", "gen/x.go", "keep.pb.go"},
			wantIgnFiles: 1,
		},
		{
			name:         "go file matching a rule is counted",
			ignoreFile:   "b.pb.go\n",
			wantSources:  []string{"a.go", "gen/sub/y.go", "gen/x.go", "keep.pb.go"},
			wantIgnFiles: 1,
		},
		{
			name:         "non-go file matching a rule is not counted",
			ignoreFile:   "*.md\n*.log\n",
			wantSources:  allGoSources,
			wantIgnFiles: 0, // notes.md and app.log fall to the language gate first
		},
		{
			name:        "comment-only file is an empty matcher",
			ignoreFile:  "# nothing here\n\n   \n",
			wantSources: allGoSources,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := ignoreWalkFixture(t)
			if tc.ignoreFile != "" {
				writeFile(t, dir, ignoreFileName, tc.ignoreFile)
			}
			res, err := scan(dir, tc.opts)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			var got []string
			for _, s := range res.sources {
				got = append(got, s.Rel)
			}
			if !reflect.DeepEqual(got, tc.wantSources) {
				t.Errorf("sources = %v, want %v", got, tc.wantSources)
			}
			if res.ignoredFiles != tc.wantIgnFiles {
				t.Errorf("ignoredFiles = %d, want %d", res.ignoredFiles, tc.wantIgnFiles)
			}
			if res.ignoredDirs != tc.wantIgnDirs {
				t.Errorf("ignoredDirs = %d, want %d", res.ignoredDirs, tc.wantIgnDirs)
			}
			if len(res.warnings) != 0 {
				t.Errorf("warnings = %v, want none", res.warnings)
			}
		})
	}
}

func TestScanWrapperMatchesScanCore(t *testing.T) {
	dir := ignoreWalkFixture(t)
	writeFile(t, dir, ignoreFileName, "*.pb.go\n!keep.pb.go\ngen/\n")
	sources, warnings, err := Scan(dir, Options{})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	res, err := scan(dir, Options{})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if !reflect.DeepEqual(sources, res.sources) {
		t.Errorf("Scan sources differ from scan sources:\n%v\n%v", sources, res.sources)
	}
	if !reflect.DeepEqual(warnings, res.warnings) {
		t.Errorf("Scan warnings = %v, scan warnings = %v", warnings, res.warnings)
	}
}

func TestExtractSetsIgnoredCounters(t *testing.T) {
	dir := ignoreWalkFixture(t)
	writeFile(t, dir, ignoreFileName, "*.pb.go\n!keep.pb.go\ngen/\n")
	tree, err := Extract(dir, Options{})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if tree.IgnoredFiles != 1 {
		t.Errorf("IgnoredFiles = %d, want 1", tree.IgnoredFiles)
	}
	if tree.IgnoredDirs != 1 {
		t.Errorf("IgnoredDirs = %d, want 1", tree.IgnoredDirs)
	}
}

func TestGoExtractorCountersStayZero(t *testing.T) {
	dir := ignoreWalkFixture(t)
	writeFile(t, dir, ignoreFileName, "*.pb.go\ngen/\n")
	sources, _, err := Scan(dir, Options{})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	// GoExtractor receives pre-scanned sources; the walk counters cannot
	// apply there and must stay zero by design.
	tree, err := (GoExtractor{}).Extract(sources, Options{})
	if err != nil {
		t.Fatalf("GoExtractor.Extract: %v", err)
	}
	if tree.IgnoredFiles != 0 || tree.IgnoredDirs != 0 {
		t.Errorf("counters = (%d, %d), want (0, 0)", tree.IgnoredFiles, tree.IgnoredDirs)
	}
}

func TestScanIgnoreFileReadError(t *testing.T) {
	dir := t.TempDir()
	// A directory where the file should be: ReadFile fails with
	// something other than fs.ErrNotExist, and scan must report it.
	if err := os.Mkdir(filepath.Join(dir, ignoreFileName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := scan(dir, Options{}); err == nil {
		t.Error("expected an error when .symtreeignore is unreadable")
	}
}
