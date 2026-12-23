package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// detectLang reports the language of the project rooted at root.
// It always returns "go" or an error; no other language is supported yet.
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

	// Fall back to scanning for .go sources. Hidden directories (including
	// .git) and vendor directories are skipped; lexical walk order keeps the
	// result deterministic.
	found := false
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || name == "vendor" {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, fs.SkipAll) {
		return "", walkErr
	}
	if !found {
		return "", fmt.Errorf("no Go sources found under %s", root)
	}
	return "go", nil
}
