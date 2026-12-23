package symtree

import "testing"

// TestBuildTreeDeps verifies that buildTree collects distinct import paths
// per package and reports the count as Package.Deps.
func TestBuildTreeDeps(t *testing.T) {
	sources := []Source{
		{
			Path: "/repo/alpha/a1.go",
			Rel:  "alpha/a1.go",
			Pkg:  "alpha",
			Code: []byte("package alpha\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc A1() {\n\tfmt.Println(os.Args)\n}\n"),
		},
		{
			Path: "/repo/alpha/a2.go",
			Rel:  "alpha/a2.go",
			Pkg:  "alpha",
			Code: []byte("package alpha\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\nfunc A2() {\n\tfmt.Println(strings.ToUpper(\"x\"))\n}\n"),
		},
		{
			Path: "/repo/beta/b1.go",
			Rel:  "beta/b1.go",
			Pkg:  "beta",
			Code: []byte("package beta\n\nimport (\n\t\"os\"\n)\n\nfunc B1() {\n\t_ = os.Args\n}\n"),
		},
	}

	tree := buildTree("/repo", sources, nil, Options{}, nil)

	if len(tree.Packages) != 2 {
		t.Fatalf("expected 2 packages, got %d", len(tree.Packages))
	}
	if tree.Packages[0].Path != "alpha" || tree.Packages[1].Path != "beta" {
		t.Fatalf("expected packages sorted alpha, beta; got %q, %q",
			tree.Packages[0].Path, tree.Packages[1].Path)
	}
	if got := tree.Packages[0].Deps; got != 3 {
		t.Errorf("alpha Deps = %d, want 3 (distinct fmt, os, strings)", got)
	}
	if got := tree.Packages[1].Deps; got != 1 {
		t.Errorf("beta Deps = %d, want 1 (os)", got)
	}
}
