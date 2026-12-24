package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// detectLang reports the language of the project rooted at root:
// "go" when a go.mod exists at the root (or .go sources are found),
// "proto" when .proto sources are found before any .go fallback.
// The error carries no command prefix — callers add their own.
func detectLang(root string) (string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("root path is not a directory: %s", root)
	}

	// A go.mod file directly under root marks a Go module.
	if fi, err := os.Stat(filepath.Join(root, "go.mod")); err == nil && fi.Mode().IsRegular() {
		return "go", nil
	}

	// Scan for sources. Hidden directories (including .git),
	// underscore-prefixed directories, and vendor are skipped;
	// lexical walk order keeps the result deterministic. Protobuf
	// takes precedence over the .go fallback when both are present
	// without a go.mod.
	foundProto, foundGo := false, false
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "vendor" {
				return fs.SkipDir
			}
			return nil
		}
		switch {
		case strings.HasSuffix(d.Name(), ".proto"):
			foundProto = true
		case strings.HasSuffix(d.Name(), ".go"):
			foundGo = true
		}
		if foundProto && foundGo {
			return fs.SkipAll
		}
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, fs.SkipAll) {
		return "", walkErr
	}
	if foundProto {
		return "proto", nil
	}
	if foundGo {
		return "go", nil
	}
	return "", fmt.Errorf("no Go or protobuf sources found under %s", root)
}
