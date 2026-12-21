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
