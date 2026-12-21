package lspclient

import (
	"sort"
	"strings"
)

// ServerSpec describes how to launch one language server.
type ServerSpec struct {
	Name        string   // language key: "go", "kotlin", "java", "ts", "js", "python"
	Binaries    []string // PATH candidates, first found wins
	ServeArgs   []string // base args after the daemon args
	DaemonArgs  []string // prepended when Options.Direct is false
	Extensions  []string // file extensions handled, lowercase with dot
	RootMarkers []string // workspace-root markers, checked while walking up
}

// specs is the registry of known language servers, kept sorted by Name.
var specs = []ServerSpec{
	{
		Name:        "go",
		Binaries:    []string{"gopls"},
		ServeArgs:   []string{"serve"},
		DaemonArgs:  []string{"-remote=auto"},
		Extensions:  []string{".go"},
		RootMarkers: []string{"go.mod"},
	},
	{
		Name:        "java",
		Binaries:    []string{"jdtls"},
		Extensions:  []string{".java"},
		RootMarkers: []string{"pom.xml", "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"},
	},
	{
		Name:        "js",
		Binaries:    []string{"typescript-language-server"},
		ServeArgs:   []string{"--stdio"},
		Extensions:  []string{".js", ".jsx", ".mjs", ".cjs"},
		RootMarkers: []string{"package.json", "tsconfig.json"},
	},
	{
		Name:        "kotlin",
		Binaries:    []string{"kotlin-ls"},
		Extensions:  []string{".kt", ".kts"},
		RootMarkers: []string{"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts", "pom.xml"},
	},
	{
		Name:        "python",
		Binaries:    []string{"pyright-langserver"},
		ServeArgs:   []string{"--stdio"},
		Extensions:  []string{".py", ".pyi"},
		RootMarkers: []string{"pyproject.toml", "setup.py", "requirements.txt"},
	},
	{
		Name:        "ts",
		Binaries:    []string{"typescript-language-server"},
		ServeArgs:   []string{"--stdio"},
		Extensions:  []string{".ts", ".tsx"},
		RootMarkers: []string{"package.json", "tsconfig.json"},
	},
}

// Spec returns the server spec for an exact language name.
func Spec(lang string) (ServerSpec, bool) {
	for _, s := range specs {
		if s.Name == lang {
			return s, true
		}
	}
	return ServerSpec{}, false
}

// SpecForExt returns the first (sorted) spec whose Extensions contain ext.
// ext is normalized to lowercase.
func SpecForExt(ext string) (ServerSpec, bool) {
	ext = strings.ToLower(ext)
	for _, s := range specs {
		for _, e := range s.Extensions {
			if e == ext {
				return s, true
			}
		}
	}
	return ServerSpec{}, false
}

// SpecNames returns the sorted names of all known language servers.
func SpecNames() []string {
	names := make([]string, 0, len(specs))
	for _, s := range specs {
		names = append(names, s.Name)
	}
	sort.Strings(names)
	return names
}
