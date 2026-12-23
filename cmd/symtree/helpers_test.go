package main

import "testing"

func TestIsGoLang(t *testing.T) {
	tests := []struct {
		name string
		lang string
		want bool
	}{
		{"empty means default go", "", true},
		{"explicit go", "go", true},
		{"gopls is not go", "gopls", false},
		{"other language server", "rust-analyzer", false},
		{"mixed case does not match", "Go", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isGoLang(tt.lang); got != tt.want {
				t.Errorf("isGoLang(%q) = %v, want %v", tt.lang, got, tt.want)
			}
		})
	}
}

func TestPrescanDeps(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"bare -deps at end", []string{"-deps"}, []string{"-deps=all"}},
		{"-deps with value passes through", []string{"-deps", "internal"}, []string{"-deps", "internal"}},
		{"-deps before another flag", []string{"-deps", "-impl"}, []string{"-deps=all", "-impl"}},
		{"-deps before dot passes dot through", []string{"-deps", "."}, []string{"-deps=all", "."}},
		{"double-dash bare", []string{"--deps"}, []string{"--deps=all"}},
		{"double-dash with value passes through", []string{"--deps", "api"}, []string{"--deps", "api"}},
		{"-deps=value passes through", []string{"-deps=x,y"}, []string{"-deps=x,y"}},
		{"-deps after other flags", []string{"-callers", "-deps"}, []string{"-callers", "-deps=all"}},
		{"-deps after flag with value", []string{"-lang", "go", "-deps"}, []string{"-lang", "go", "-deps=all"}},
		{"empty args", []string{}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := prescanDeps(tt.args)
			if len(got) != len(tt.want) {
				t.Fatalf("prescanDeps(%q) = %q, want %q", tt.args, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("prescanDeps(%q) = %q, want %q", tt.args, got, tt.want)
				}
			}
		})
	}
}
