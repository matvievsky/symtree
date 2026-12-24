package protoextractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/matvievsky/symtree/internal/extractor"
)

func fixtureRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestProtoExtractorIdentity(t *testing.T) {
	var ex extractor.Extractor = ProtoExtractor{}
	if ex.Name() != "proto" {
		t.Fatalf("Name = %q", ex.Name())
	}
	if got := ex.Extensions(); len(got) != 1 || got[0] != ".proto" {
		t.Fatalf("Extensions = %v", got)
	}
}

func TestExtractFixtureTree(t *testing.T) {
	root := fixtureRoot(t)
	tree, err := ExtractDir(root, extractor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if tree.Root != root {
		t.Fatalf("Root = %q want %q", tree.Root, root)
	}
	if len(tree.Warnings) != 1 || !strings.HasSuffix(tree.Warnings[0].File, "broken.proto") {
		t.Fatalf("Warnings = %v", tree.Warnings)
	}
	if len(tree.Packages) != 2 {
		t.Fatalf("Packages = %+v", tree.Packages)
	}
	if tree.Packages[0].Path != "api/v1" || tree.Packages[1].Path != filepath.Base(root) {
		t.Fatalf("package paths = %q, %q", tree.Packages[0].Path, tree.Packages[1].Path)
	}
	if tree.Packages[0].Deps != 3 {
		t.Fatalf("api/v1 Deps = %d want 3", tree.Packages[0].Deps)
	}
	byName := map[string]extractor.Symbol{}
	for _, p := range tree.Packages {
		for _, s := range p.Symbols {
			byName[s.Pkg+"/"+s.Name] = s
		}
	}
	user := byName["api/v1/User"]
	if user.Kind != "struct" || user.Signature != "message User" || !user.Exported {
		t.Fatalf("User = %+v", user)
	}
	wantMembers := []string{"id: string", "email: string", "home: address.Address", "repeated tags: string", "scores: map<string, int64>", "profile: Profile", "contact.phone: string", "contact.fax: string", "legacy_score: int32"}
	if !reflect.DeepEqual(user.Members, wantMembers) {
		t.Fatalf("User members = %v want %v", user.Members, wantMembers)
	}
	profile := byName["api/v1/Profile"]
	if profile.Signature != "message User.Profile" {
		t.Fatalf("Profile signature = %q", profile.Signature)
	}
	if st := byName["api/v1/Status"]; st.Kind != "type" || !reflect.DeepEqual(st.Members, []string{"STATUS_UNSPECIFIED", "STATUS_ACTIVE", "STATUS_BANNED"}) {
		t.Fatalf("Status = %+v", st)
	}
	if svc := byName["api/v1/UserService"]; svc.Kind != "interface" || !reflect.DeepEqual(svc.Members, []string{"GetUser", "StreamUsers", "WatchUser"}) {
		t.Fatalf("UserService = %+v", svc)
	}
	if rpc := byName["api/v1/WatchUser"]; rpc.Kind != "method" || rpc.Signature != "rpc WatchUser(stream GetUserRequest) returns (stream User)" {
		t.Fatalf("WatchUser = %+v", rpc)
	}
	legacy := byName[filepath.Base(root)+"/LegacyRecord"]
	if legacy.Members[0] != "id: string" || legacy.Members[1] != "count: int32" || legacy.Members[2] != "repeated other: legacy.Other" {
		t.Fatalf("LegacyRecord members = %v", legacy.Members)
	}
	if byName[filepath.Base(root)+"/LegacyRecord"].Exported == false {
		t.Fatal("LegacyRecord should be exported")
	}
	// Determinism: two ExtractDir calls give DeepEqual packages.
	tree2, err := ExtractDir(root, extractor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tree.Packages, tree2.Packages) {
		t.Fatal("ExtractDir not deterministic")
	}
	_ = json.Marshal
}

func TestExtractBrokenOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.proto"), []byte("message M {\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree, err := ExtractDir(dir, extractor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Packages) != 0 || len(tree.Warnings) != 1 {
		t.Fatalf("tree = %+v", tree)
	}
}

func TestExtractDef(t *testing.T) {
	sources, _, _, _, err := Scan(fixtureRoot(t), extractor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ex := ProtoExtractor{}
	tests := []struct {
		query string
		want  int
	}{
		{"User", 1},
		{"api/v1.User", 1},
		{"Profile", 1},
		{"WatchUser", 1},
		{"Status", 1},
		{"Nope", 0},
	}
	for _, tc := range tests {
		defs, err := ex.ExtractDef(sources, tc.query, extractor.Options{})
		if err != nil {
			t.Fatalf("%s: %v", tc.query, err)
		}
		if len(defs) != tc.want {
			t.Fatalf("%s: got %d defs", tc.query, len(defs))
		}
	}
	// Verbatim source with leading comment.
	defs, err := ex.ExtractDef(sources, "User", extractor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(defs[0].Source, "// User is an account.") {
		t.Fatalf("source prefix = %q", defs[0].Source)
	}
	if !strings.HasSuffix(strings.TrimRight(defs[0].Source, "\n"), "}") {
		t.Fatalf("source suffix = %q", defs[0].Source)
	}
	if defs[0].Kind != "struct" || defs[0].StartLine != 21 {
		t.Fatalf("User def = %+v", defs[0])
	}
	if rpc, err := ex.ExtractDef(sources, "WatchUser", extractor.Options{}); err != nil || len(rpc) != 1 || rpc[0].Kind != "method" {
		t.Fatalf("WatchUser def = %+v %v", rpc, err)
	}
	for _, bad := range []string{"", "  ", ".User", "api/v1."} {
		if _, err := ex.ExtractDef(sources, bad, extractor.Options{}); err == nil {
			t.Fatalf("query %q should error", bad)
		}
	}
}

func TestDefsOrderAndMissing(t *testing.T) {
	found, missing, warnings, err := Defs(fixtureRoot(t), extractor.Options{}, []string{"Status", "Nope", "api/v1.User"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[0].Name != "Status" || found[1].Name != "User" {
		t.Fatalf("found = %+v", found)
	}
	if !reflect.DeepEqual(missing, []string{"Nope"}) {
		t.Fatalf("missing = %v", missing)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestScanRules(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.proto", "message A {}\n")
	write("sub/b.proto", "message B {}\n")
	write("sub/skip.txt", "message X {}\n")
	write(".hidden/c.proto", "message C {}\n")
	write("vendor/d.proto", "message D {}\n")
	write("_priv/e.proto", "message E {}\n")
	write("testdata/f.proto", "message F {}\n")
	sources, _, _, _, err := Scan(dir, extractor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 2 {
		t.Fatalf("sources = %+v", sources)
	}
	// PkgFilter
	sources, _, _, _, err = Scan(dir, extractor.Options{PkgFilter: "sub"})
	if err != nil || len(sources) != 1 || sources[0].Pkg != "sub" {
		t.Fatalf("filter: %+v %v", sources, err)
	}
	// Ignore via .symtreeignore
	write(".symtreeignore", "sub/\n")
	_, _, ignoredFiles, ignoredDirs, err := Scan(dir, extractor.Options{})
	if err != nil || ignoredDirs != 1 || ignoredFiles != 0 {
		t.Fatalf("ignore file: files=%d dirs=%d err=%v", ignoredFiles, ignoredDirs, err)
	}
	// CLI patterns + NoIgnore (remove the .symtreeignore first so the
	// two rules do not stack).
	if err := os.Remove(filepath.Join(dir, ".symtreeignore")); err != nil {
		t.Fatal(err)
	}
	sources, _, ignoredFiles, _, err = Scan(dir, extractor.Options{IgnorePatterns: []string{"a.proto"}})
	if err != nil || len(sources) != 1 || ignoredFiles != 1 {
		t.Fatalf("cli ignore: %+v files=%d err=%v", sources, ignoredFiles, err)
	}
	sources, _, _, _, err = Scan(dir, extractor.Options{IgnorePatterns: []string{"a.proto"}, NoIgnore: true})
	if err != nil || len(sources) != 2 {
		t.Fatalf("NoIgnore: %+v %v", sources, err)
	}
}
