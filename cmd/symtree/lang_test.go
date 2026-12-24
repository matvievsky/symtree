package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectLang(t *testing.T) {
	mustWrite := func(t *testing.T, path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("MkdirAll(%s): %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("WriteFile(%s): %v", path, err)
		}
	}

	tests := []struct {
		name    string
		setup   func(t *testing.T, root string)
		root    string // optional override; empty means the temp dir
		want    string
		wantErr bool
	}{
		{
			name: "go.mod at root",
			setup: func(t *testing.T, root string) {
				mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n\ngo 1.27\n")
			},
			want: "go",
		},
		{
			name: "go source without go.mod",
			setup: func(t *testing.T, root string) {
				mustWrite(t, filepath.Join(root, "internal", "app", "main.go"), "package main\n")
			},
			want: "go",
		},
		{
			name: "test file counts as go source",
			setup: func(t *testing.T, root string) {
				mustWrite(t, filepath.Join(root, "widget_test.go"), "package main\n")
			},
			want: "go",
		},
		{
			name:    "empty directory",
			setup:   func(t *testing.T, root string) {},
			wantErr: true,
		},
		{
			name: "go sources only in hidden and vendor dirs",
			setup: func(t *testing.T, root string) {
				mustWrite(t, filepath.Join(root, ".hidden", "a.go"), "package hidden\n")
				mustWrite(t, filepath.Join(root, "vendor", "b.go"), "package vendor\n")
			},
			wantErr: true,
		},
		{
			name: "proto only",
			setup: func(t *testing.T, root string) {
				mustWrite(t, filepath.Join(root, "api", "user.proto"), "syntax = \"proto3\";\n")
			},
			want: "proto",
		},
		{
			name: "buf.yaml present, no go.mod, proto present",
			setup: func(t *testing.T, root string) {
				mustWrite(t, filepath.Join(root, "buf.yaml"), "version: v1\n")
				mustWrite(t, filepath.Join(root, "user.proto"), "syntax = \"proto3\";\n")
			},
			want: "proto",
		},
		{
			name: "go.mod wins over proto",
			setup: func(t *testing.T, root string) {
				mustWrite(t, filepath.Join(root, "go.mod"), "module example.com/x\n")
				mustWrite(t, filepath.Join(root, "user.proto"), "syntax = \"proto3\";\n")
			},
			want: "go",
		},
		{
			name: "proto only in hidden and vendor dirs",
			setup: func(t *testing.T, root string) {
				mustWrite(t, filepath.Join(root, ".hidden", "a.proto"), "syntax = \"proto3\";\n")
				mustWrite(t, filepath.Join(root, "vendor", "b.proto"), "syntax = \"proto3\";\n")
			},
			wantErr: true,
		},
		{
			name:    "root does not exist",
			setup:   func(t *testing.T, root string) {},
			root:    filepath.Join(os.TempDir(), "symtree-detectlang-does-not-exist"),
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.root != "" {
				root = tc.root
			}
			if tc.setup != nil {
				tc.setup(t, root)
			}
			got, err := detectLang(root)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("detectLang(%s) = %q, nil; want error", root, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("detectLang(%s): unexpected error: %v", root, err)
			}
			if got != tc.want {
				t.Fatalf("detectLang(%s) = %q; want %q", root, got, tc.want)
			}
		})
	}
}

func TestDetectLangDeterministic(t *testing.T) {
	root := t.TempDir()
	files := []string{
		"a.go",
		filepath.Join("nested", "b.go"),
		filepath.Join("nested", "deep", "c_test.go"),
		"go.mod",
	}
	for _, f := range files {
		path := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("MkdirAll(%s): %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte("package x\n"), 0o644); err != nil {
			t.Fatalf("WriteFile(%s): %v", path, err)
		}
	}

	first, firstErr := detectLang(root)
	second, secondErr := detectLang(root)

	if firstErr != nil || secondErr != nil {
		t.Fatalf("detectLang errors: first=%v second=%v", firstErr, secondErr)
	}
	if first != second {
		t.Fatalf("detectLang not deterministic: %q vs %q", first, second)
	}
	if first != "go" {
		t.Fatalf("detectLang(%s) = %q; want %q", root, first, "go")
	}
}
