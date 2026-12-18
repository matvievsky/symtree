package main

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// marshalJSON is split out so main stays focused; it indents with two spaces
// to match the fixture's other JSON artifacts.
func marshalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	return buf.Bytes(), nil
}
