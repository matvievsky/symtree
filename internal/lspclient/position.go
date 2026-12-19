package lspclient

import (
	"fmt"
	"net/url"
	"unicode/utf8"
)

// UTF16Column converts a 0-based byte offset within a line to the 0-based
// UTF-16 code unit column LSP positions require. ASCII and BMP runes count
// as one unit; runes outside the BMP (emoji and the like) count as two
// (surrogate pairs). Offsets outside the line clamp to its bounds.
func UTF16Column(line []byte, byteOffset int) int {
	if byteOffset <= 0 {
		return 0
	}
	if byteOffset > len(line) {
		byteOffset = len(line)
	}
	units := 0
	for i := 0; i < byteOffset; {
		r, size := utf8.DecodeRune(line[i:])
		if r == utf8.RuneError && size == 1 {
			// Invalid byte: count it as one unit and move on rather
			// than desynchronizing from the caller's offset.
			units++
			i++
			continue
		}
		if r > 0xFFFF {
			units += 2
		} else {
			units++
		}
		i += size
	}
	return units
}

// fileURI builds the file:// URI for an absolute path. url.URL.String never
// fails, so there is no error to return.
func fileURI(path string) string {
	u := &url.URL{Scheme: "file", Path: path}
	return u.String()
}

// uriPath converts a file:// URI back to an absolute filesystem path.
func uriPath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("lsp: parse uri %q: %w", uri, err)
	}
	if u.Scheme != "file" {
		return "", fmt.Errorf("lsp: unsupported uri scheme %q", u.Scheme)
	}
	// u.Path is already percent-decoded. On unix-like systems it is the
	// filesystem path as-is (no drive-letter handling needed).
	return u.Path, nil
}
