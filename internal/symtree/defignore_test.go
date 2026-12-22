package symtree

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// TestDefsIgnoreFallback covers the -def ignore fallback: a name that only
// exists in files cut by ignore rules is rescued from a no-ignore re-scan
// and marked DefSpec.Ignored, while scans with no rules in effect behave
// exactly as before (counters stay zero, the re-scan never runs).
func TestDefsIgnoreFallback(t *testing.T) {
	keepSrc := "package keep\n\nfunc Kept() {}\n"
	genSrc := "package gen\n\nfunc Generated() {}\n"
	brokenSrc := "package bad\n\nfunc Broken( {"

	cases := []struct {
		name  string
		files map[string]string
		opts  Options
		names []string
		want  func(t *testing.T, res *DefResult)
	}{
		{
			name:  "symbol only in ignored file is rescued",
			files: map[string]string{"keep/keep.go": keepSrc, "gen/gen.go": genSrc},
			opts:  Options{IgnorePatterns: []string{"gen/"}},
			names: []string{"Generated"},
			want: func(t *testing.T, res *DefResult) {
				if len(res.Found) != 1 || res.Found[0].Name != "Generated" {
					t.Fatalf("found = %+v, want one Generated", res.Found)
				}
				d := res.Found[0]
				if !d.Ignored {
					t.Errorf("spec = %+v, want Ignored=true", d)
				}
				if d.File != "gen/gen.go" || d.StartLine != 3 || d.EndLine != 3 {
					t.Errorf("spec = %+v, want gen/gen.go:3-3", d)
				}
				if len(res.Missing) != 0 {
					t.Errorf("missing = %v, want none", res.Missing)
				}
			},
		},
		{
			// No ignore rules in effect: nothing is cut, so the ignore
			// counters stay zero and the fallback re-scan never runs.
			// A name that matches nothing stays Missing, with no error.
			name:  "missing symbol without ignore options",
			files: map[string]string{"keep/keep.go": keepSrc, "gen/gen.go": genSrc},
			opts:  Options{},
			names: []string{"Ghost"},
			want: func(t *testing.T, res *DefResult) {
				if len(res.Found) != 0 {
					t.Errorf("found = %+v, want none", res.Found)
				}
				if len(res.Missing) != 1 || res.Missing[0] != "Ghost" {
					t.Errorf("missing = %v, want [Ghost]", res.Missing)
				}
			},
		},
		{
			name:  "symbol in non-ignored file found in primary pass",
			files: map[string]string{"keep/keep.go": keepSrc, "gen/gen.go": genSrc},
			opts:  Options{IgnorePatterns: []string{"gen/"}},
			names: []string{"Kept"},
			want: func(t *testing.T, res *DefResult) {
				if len(res.Found) != 1 || res.Found[0].Name != "Kept" {
					t.Fatalf("found = %+v, want one Kept", res.Found)
				}
				d := res.Found[0]
				if d.Ignored {
					t.Errorf("spec = %+v, want Ignored=false", d)
				}
				if d.File != "keep/keep.go" {
					t.Errorf("spec file = %q, want keep/keep.go", d.File)
				}
			},
		},
		{
			// Ignore rules are in effect (the re-scan runs) but the name
			// exists nowhere: it stays Missing and the call never errors.
			name:  "symbol existing nowhere with fallback enabled",
			files: map[string]string{"keep/keep.go": keepSrc, "gen/gen.go": genSrc},
			opts:  Options{IgnorePatterns: []string{"gen/"}},
			names: []string{"Ghost"},
			want: func(t *testing.T, res *DefResult) {
				if len(res.Found) != 0 {
					t.Errorf("found = %+v, want none", res.Found)
				}
				if len(res.Missing) != 1 || res.Missing[0] != "Ghost" {
					t.Errorf("missing = %v, want [Ghost]", res.Missing)
				}
			},
		},
		{
			name:  "mixed request keeps request order",
			files: map[string]string{"keep/keep.go": keepSrc, "gen/gen.go": genSrc},
			opts:  Options{IgnorePatterns: []string{"gen/"}},
			names: []string{"Kept", "Ghost", "Generated"},
			want: func(t *testing.T, res *DefResult) {
				if len(res.Found) != 2 {
					t.Fatalf("found = %+v, want Kept then Generated", res.Found)
				}
				if res.Found[0].Name != "Kept" || res.Found[0].Ignored {
					t.Errorf("found[0] = %+v, want Kept with Ignored=false", res.Found[0])
				}
				if res.Found[1].Name != "Generated" || !res.Found[1].Ignored {
					t.Errorf("found[1] = %+v, want Generated with Ignored=true", res.Found[1])
				}
				if len(res.Missing) != 1 || res.Missing[0] != "Ghost" {
					t.Errorf("missing = %v, want [Ghost]", res.Missing)
				}
			},
		},
		{
			name:  "markdown marks rescued declarations",
			files: map[string]string{"keep/keep.go": keepSrc, "gen/gen.go": genSrc},
			opts:  Options{IgnorePatterns: []string{"gen/"}},
			names: []string{"Generated", "Kept"},
			want: func(t *testing.T, res *DefResult) {
				var md bytes.Buffer
				res.Markdown(&md)
				out := md.String()
				// The rescued header ends with " [ignored]"; the normal
				// header keeps the pre-change format byte-for-byte.
				want := "## gen.Generated — gen/gen.go:3-3 [ignored]\n\n" +
					"```go\nfunc Generated() {}\n```\n\n" +
					"## keep.Kept — keep/keep.go:3-3\n\n" +
					"```go\nfunc Kept() {}\n```\n\n"
				if out != want {
					t.Errorf("markdown =\n%q\nwant\n%q", out, want)
				}
				if strings.Contains(out, "## keep.Kept — keep/keep.go:3-3 [") {
					t.Errorf("normal header carries a marker:\n%s", out)
				}
			},
		},
		{
			name:  "json carries ignored only when true",
			files: map[string]string{"keep/keep.go": keepSrc, "gen/gen.go": genSrc},
			opts:  Options{IgnorePatterns: []string{"gen/"}},
			names: []string{"Generated", "Kept"},
			want: func(t *testing.T, res *DefResult) {
				var js bytes.Buffer
				if err := res.JSON(&js); err != nil {
					t.Fatal(err)
				}
				var got []map[string]any
				if err := json.Unmarshal(js.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if len(got) != 2 {
					t.Fatalf("json objects = %d, want 2", len(got))
				}
				if got[0]["name"] != "Generated" {
					t.Fatalf("first object = %v, want Generated", got[0])
				}
				if v, ok := got[0]["ignored"]; !ok || v != true {
					t.Errorf("rescued object ignored = %v (present=%t), want true", v, ok)
				}
				if _, ok := got[1]["ignored"]; ok {
					t.Errorf("non-rescued object carries ignored: %v", got[1])
				}
			},
		},
		{
			// broken.go fails to parse in both the primary and the
			// no-ignore re-scan; the merge must report it exactly once.
			name: "parse warning deduplicated across passes",
			files: map[string]string{
				"keep/keep.go":  keepSrc,
				"gen/gen.go":    genSrc,
				"bad/broken.go": brokenSrc,
			},
			opts:  Options{IgnorePatterns: []string{"gen/"}},
			names: []string{"Generated"},
			want: func(t *testing.T, res *DefResult) {
				if len(res.Found) != 1 || !res.Found[0].Ignored {
					t.Fatalf("found = %+v, want one rescued Generated", res.Found)
				}
				var n int
				for _, w := range res.Warnings {
					if strings.HasSuffix(w.File, "bad/broken.go") {
						n++
					}
				}
				if n != 1 {
					t.Errorf("broken.go warnings = %d, want 1; all = %+v", n, res.Warnings)
				}
			},
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			keys := make([]string, 0, len(c.files))
			for k := range c.files {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				writeFile(t, dir, k, c.files[k])
			}
			res, err := Defs(dir, c.opts, c.names)
			if err != nil {
				t.Fatal(err)
			}
			c.want(t, res)
		})
	}
}
