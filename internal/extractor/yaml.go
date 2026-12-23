package extractor

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// YAML renders the tree as hand-rolled YAML mirroring the JSON envelope:
// path and symbols per package, scalar lines quoted, two-space indent.
// Writes are unchecked, mirroring the render conventions in render.go.
func (t *Tree) YAML(w io.Writer) error {
	fmt.Fprintf(w, "root: %s\n", quoteYAML(t.Root))
	fmt.Fprintf(w, "generated: %s\n", quoteYAML(t.Generated.Format(time.RFC3339)))
	if len(t.Packages) == 0 {
		fmt.Fprint(w, "packages: []\n")
	} else {
		fmt.Fprint(w, "packages:\n")
		for _, p := range t.Packages {
			fmt.Fprintf(w, "  - path: %s\n", quoteYAML(p.Path))
			if len(p.Symbols) == 0 {
				fmt.Fprint(w, "    symbols: []\n")
				continue
			}
			fmt.Fprint(w, "    symbols:\n")
			for _, s := range p.Symbols {
				fmt.Fprintf(w, "      - pkg: %s\n", quoteYAML(s.Pkg))
				fmt.Fprintf(w, "        kind: %s\n", quoteYAML(s.Kind))
				fmt.Fprintf(w, "        name: %s\n", quoteYAML(s.Name))
				fmt.Fprintf(w, "        exported: %t\n", s.Exported)
				fmt.Fprintf(w, "        signature: %s\n", quoteYAML(s.Signature))
				if len(s.Calls) > 0 {
					fmt.Fprint(w, "        calls:\n")
					for _, c := range s.Calls {
						fmt.Fprintf(w, "          - %s\n", quoteYAML(c))
					}
				}
				fmt.Fprintf(w, "        file: %s\n", quoteYAML(s.File))
				fmt.Fprintf(w, "        line: %d\n", s.Line)
				if len(s.Tags) > 0 {
					fmt.Fprint(w, "        tags:\n")
					for _, tag := range s.Tags {
						fmt.Fprintf(w, "          - %s\n", quoteYAML(tag))
					}
				}
				if s.Stub != "" {
					fmt.Fprintf(w, "        stub: %s\n", quoteYAML(s.Stub))
				}
				if len(s.Members) > 0 {
					fmt.Fprint(w, "        members:\n")
					for _, m := range s.Members {
						fmt.Fprintf(w, "          - %s\n", quoteYAML(m))
					}
				}
			}
		}
	}
	if t.IgnoredFiles > 0 {
		fmt.Fprintf(w, "ignored_files: %d\n", t.IgnoredFiles)
	}
	return nil
}

// quoteYAML wraps s in double quotes with backslash escapes for
// backslash, quote, newline, tab, carriage return, and other control
// characters below 0x20 as \xhh (lowercase hex). All other characters,
// including non-ASCII UTF-8, are emitted literally.
func quoteYAML(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\x%02x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
