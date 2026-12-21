package extractor

import (
	"fmt"
	"sort"
	"strings"
)

// The process-wide language registry. Lookup functions (Languages, For,
// Selected) read it; Register mutates it and is documented as init-time only.
var (
	// byName maps a language name to its extractor.
	byName = map[string]Extractor{}
	// byExt maps a normalized extension (lowercase, leading dot) to the name
	// of the extractor that owns it.
	byExt = map[string]string{}
)

// normalizeExt lowercases ext and ensures a leading dot, so "GO", ".go" and
// "go" all denote the same extension. An empty extension stays empty.
func normalizeExt(ext string) string {
	ext = strings.ToLower(ext)
	if ext == "" {
		return ""
	}
	if !strings.HasPrefix(ext, ".") {
		return "." + ext
	}
	return ext
}

// Register adds e to the language registry. Register is intended for init-time
// use only: concurrent Register calls are not supported, so language packages
// must register from their init functions before any lookup.
//
// Register panics if a language with the same Name is already registered, or
// if any of e's extensions is already owned by a different extractor.
// Extensions are normalized (lowercased, leading dot ensured) before
// comparison.
func Register(e Extractor) {
	name := e.Name()
	if _, dup := byName[name]; dup {
		panic(fmt.Sprintf("extractor: language %q is already registered", name))
	}
	exts := e.Extensions()
	norms := make([]string, 0, len(exts))
	for _, ext := range exts {
		norm := normalizeExt(ext)
		if norm == "" {
			continue
		}
		if owner, ok := byExt[norm]; ok && owner != name {
			panic(fmt.Sprintf("extractor: extension %q is already owned by language %q", norm, owner))
		}
		norms = append(norms, norm)
	}
	for _, norm := range norms {
		byExt[norm] = name
	}
	byName[name] = e
}

// Languages returns the names of all registered languages, sorted.
func Languages() []string {
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// For returns the extractor that owns ext. The lookup is case-insensitive and
// the leading dot is optional. For("") and For(".") report false.
func For(ext string) (Extractor, bool) {
	norm := normalizeExt(ext)
	if norm == "" || norm == "." {
		return nil, false
	}
	name, ok := byExt[norm]
	if !ok {
		return nil, false
	}
	e, ok := byName[name]
	return e, ok
}

// Selected returns the extractors for langs. An empty or nil langs selects
// every registered extractor. Named extractors are deduplicated and the result
// is sorted by name, so the output is deterministic. An unknown name yields
// an error listing the available languages (sorted).
func Selected(langs []string) ([]Extractor, error) {
	if len(langs) == 0 {
		names := Languages()
		out := make([]Extractor, 0, len(names))
		for _, name := range names {
			out = append(out, byName[name])
		}
		return out, nil
	}
	seen := make(map[string]bool, len(langs))
	out := make([]Extractor, 0, len(langs))
	for _, lang := range langs {
		if seen[lang] {
			continue
		}
		e, ok := byName[lang]
		if !ok {
			return nil, fmt.Errorf("unknown language %q; available: %s", lang, strings.Join(Languages(), ", "))
		}
		seen[lang] = true
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out, nil
}
