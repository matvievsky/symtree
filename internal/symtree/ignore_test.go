package symtree

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIgnoreMatcher(t *testing.T) {
	cases := []struct {
		name     string
		patterns []string
		path     string
		isDir    bool
		want     bool
	}{
		// Name patterns (no "/") match a file or directory name at any depth.
		{"name glob at root", []string{"*.pb.go"}, "api.pb.go", false, true},
		{"name glob at depth", []string{"*.pb.go"}, "internal/gen/api.pb.go", false, true},
		{"name glob no match", []string{"*.pb.go"}, "internal/api.go", false, false},
		{"name pattern dir at depth", []string{"mocks"}, "internal/mocks", true, true},
		{"name pattern file at depth", []string{"mocks"}, "vendor/mocks", false, true},
		{"name pattern not a prefix", []string{"mocks"}, "internal/mocksx", true, false},

		// Path patterns (with "/") are anchored at the scan root.
		{"exact path", []string{"internal/mocks/x.go"}, "internal/mocks/x.go", false, true},
		{"path anchored at root", []string{"internal/mocks/x.go"}, "other/internal/mocks/x.go", false, false},
		{"leading slash anchors to root", []string{"/gen/x.go"}, "gen/x.go", false, true},
		{"star does not cross slash", []string{"internal/*"}, "internal/a.go", false, true},
		{"star does not cross slash deep", []string{"internal/*"}, "internal/sub/a.go", false, false},

		// Trailing "/" is a directory-only rule.
		{"dirOnly matches the dir", []string{"gen/"}, "gen", true, true},
		{"dirOnly does not match a file", []string{"gen/"}, "gen", false, false},
		{"dirOnly matches everything under", []string{"gen/"}, "gen/x/y.go", false, true},
		{"dirOnly matches under dir entry", []string{"gen/"}, "gen/sub", true, true},
		{"dirOnly not a name prefix", []string{"gen/"}, "generator/x.go", false, false},
		{"dirOnly deeper than path", []string{"a/b/"}, "a", true, false},
		{"dirOnly with ** inside", []string{"a/**/b/"}, "a/x/y/b", true, true},
		{"dirOnly with ** inside under", []string{"a/**/b/"}, "a/x/y/b/c.go", false, true},
		{"dirOnly with ** inside no match", []string{"a/**/b/"}, "a/x/c", true, false},

		// "**" spans zero or more path segments.
		{"** spans zero (dir itself)", []string{"internal/mocks/**"}, "internal/mocks", true, true},
		{"** spans one", []string{"internal/mocks/**"}, "internal/mocks/x.go", false, true},
		{"** spans many", []string{"internal/mocks/**"}, "internal/mocks/a/b/c.go", false, true},
		{"** prefix any depth", []string{"**/foo.go"}, "foo.go", false, true},
		{"** prefix deep", []string{"**/foo.go"}, "a/b/foo.go", false, true},
		{"** prefix no match", []string{"**/foo.go"}, "a/bar.go", false, false},
		{"** middle zero span", []string{"a/**/b"}, "a/b", false, true},
		{"** middle deep", []string{"a/**/b"}, "a/x/y/b", false, true},
		{"** middle no match", []string{"a/**/b"}, "a/x/y/c", false, false},

		// "!" negation: last matching rule wins.
		{"negation re-includes", []string{"*.pb.go", "!keep.pb.go"}, "keep.pb.go", false, false},
		{"negation before rule does not help", []string{"!keep.pb.go", "*.pb.go"}, "keep.pb.go", false, true},
		{"negation leaves others ignored", []string{"*.pb.go", "!keep.pb.go"}, "other.pb.go", false, true},
		{"negation path rule", []string{"gen/**", "!gen/keep.go"}, "gen/keep.go", false, false},
		{"negation path rule others", []string{"gen/**", "!gen/keep.go"}, "gen/drop.go", false, true},

		// Comments and blank lines are skipped.
		{"comment line skipped", []string{"# *.pb.go"}, "api.pb.go", false, false},
		{"indented comment skipped", []string{"   # *.pb.go"}, "api.pb.go", false, false},
		{"blank lines skipped", []string{"", "   ", "*.pb.go"}, "api.pb.go", false, true},

		// Degenerate patterns compile to nothing.
		{"degenerate slash", []string{"/"}, "x.go", false, false},
		{"degenerate double slash", []string{"//"}, "x.go", false, false},
		{"lone bang", []string{"!"}, "x.go", false, false},
		{"bang with only space", []string{"! "}, "x.go", false, false},

		// Malformed globs never match but never crash or break other rules.
		{"malformed name glob", []string{"[bad"}, "x.go", false, false},
		{"malformed path glob", []string{"a/[bad/x.go"}, "a/[bad/x.go", false, false},
		{"malformed does not break others", []string{"[bad", "*.go"}, "x.go", false, true},

		// Character classes and "?" behave like path.Match within a segment.
		{"char class", []string{"file[0-9].go"}, "file7.go", false, true},
		{"char class no match", []string{"file[0-9].go"}, "filex.go", false, false},
		{"question mark", []string{"a?c.go"}, "abc.go", false, true},
		{"question mark length", []string{"a?c.go"}, "ac.go", false, false},

		// Empty rule sets are a no-op (backward compatibility).
		{"no patterns", nil, "anything/at/all.go", false, false},
		{"only comments", []string{"# c", "", "  "}, "anything.go", false, false},
		{"empty path never ignored", []string{"*"}, "", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newIgnoreMatcher(tc.patterns)
			if got := m.ignored(tc.path, tc.isDir); got != tc.want {
				t.Errorf("ignored(%q, isDir=%v) = %v, want %v (patterns %q)",
					tc.path, tc.isDir, got, tc.want, tc.patterns)
			}
		})
	}
}

func TestIgnoreMatcherZeroValue(t *testing.T) {
	var m ignoreMatcher
	if m.ignored("anything.go", false) {
		t.Error("zero-value ignoreMatcher must match nothing")
	}
	m = newIgnoreMatcher([]string{"# only comments", ""})
	if len(m.rules) != 0 {
		t.Errorf("comment-only pattern set compiled %d rules, want 0", len(m.rules))
	}
	if m.ignored("x.go", false) {
		t.Error("comment-only matcher must match nothing")
	}
}

func TestSplitIgnoreList(t *testing.T) {
	cases := []struct {
		value string
		want  []string
	}{
		{"", nil},
		{"   ", nil},
		{",, ,", nil},
		{"a", []string{"a"}},
		{"a,b", []string{"a", "b"}},
		{" a , b ,, c ", []string{"a", "b", "c"}},
		{"a,b,", []string{"a", "b"}},
		{"*.pb.go,gen/,!keep.go", []string{"*.pb.go", "gen/", "!keep.go"}},
	}
	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			got := splitIgnoreList(tc.value)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("splitIgnoreList(%q) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}

func TestLoadIgnoreFile(t *testing.T) {
	t.Run("missing file is not an error", func(t *testing.T) {
		root := t.TempDir()
		got, err := loadIgnoreFile(root)
		if err != nil {
			t.Fatalf("loadIgnoreFile on missing file: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("got %q, want no patterns", got)
		}
	})

	t.Run("BOM and comments tolerated", func(t *testing.T) {
		root := t.TempDir()
		content := "\ufeff*.pb.go\n# keep these\n!keep.pb.go\n"
		if err := os.WriteFile(filepath.Join(root, ignoreFileName), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		lines, err := loadIgnoreFile(root)
		if err != nil {
			t.Fatal(err)
		}
		m := newIgnoreMatcher(lines)
		if !m.ignored("api.pb.go", false) {
			t.Error("first pattern after BOM must still compile")
		}
		if m.ignored("keep.pb.go", false) {
			t.Error("negation after comment must re-include")
		}
	})

	t.Run("read error is reported", func(t *testing.T) {
		root := t.TempDir()
		// A directory where the file should be: ReadFile fails with
		// something other than fs.ErrNotExist.
		if err := os.Mkdir(filepath.Join(root, ignoreFileName), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := loadIgnoreFile(root); err == nil {
			t.Error("expected an error when .symtreeignore is unreadable")
		}
	})
}
