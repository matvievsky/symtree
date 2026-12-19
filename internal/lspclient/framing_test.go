package lspclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestEncoderWritesFramedMessage(t *testing.T) {
	var buf bytes.Buffer
	m := &message{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "ping"}
	if err := newEncoder(&buf).Write(m); err != nil {
		t.Fatalf("Write: %v", err)
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	want := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	if buf.String() != want {
		t.Fatalf("frame = %q, want %q", buf.String(), want)
	}
}

// TestEncoderCountsBytesNotRunes pins the spec requirement that the
// Content-Length header carries the BYTE length of the JSON body, which
// differs from the rune count as soon as non-ASCII text is involved.
func TestEncoderCountsBytesNotRunes(t *testing.T) {
	var buf bytes.Buffer
	m := &message{JSONRPC: "2.0", Method: "тест/метод", Params: json.RawMessage(`{"s":"привет"}`)}
	if err := newEncoder(&buf).Write(m); err != nil {
		t.Fatalf("Write: %v", err)
	}
	frame := buf.String()
	idx := strings.Index(frame, "\r\n\r\n")
	if idx < 0 {
		t.Fatalf("no header separator in %q", frame)
	}
	header, body := frame[:idx], frame[idx+4:]
	var claimed int
	if _, err := fmt.Sscanf(header, "Content-Length: %d", &claimed); err != nil {
		t.Fatalf("header %q: %v", header, err)
	}
	if claimed != len(body) {
		t.Fatalf("Content-Length %d != body byte length %d", claimed, len(body))
	}
	if len(body) <= len([]rune(body)) {
		t.Fatalf("test body is not exercising non-ASCII: %q", body)
	}
}

func TestDecoderReadsFrame(t *testing.T) {
	body := `{"jsonrpc":"2.0","id":7,"result":{"ok":true}}`
	input := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	var m message
	if err := newDecoder(strings.NewReader(input)).Read(&m); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !m.isResponse() || idKey(m.ID) != "n:7" {
		t.Fatalf("got %+v", m)
	}
}

func TestDecoderIgnoresOtherHeaders(t *testing.T) {
	body := `{"jsonrpc":"2.0","method":"x"}`
	input := "Content-Type: application/vscode-jsonrpc; charset=utf-8\r\n" +
		fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	var m message
	if err := newDecoder(strings.NewReader(input)).Read(&m); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if m.Method != "x" {
		t.Fatalf("got %+v", m)
	}
}

// oneByteReader hands out a single byte per Read, splitting every header
// line and body read as aggressively as possible.
type oneByteReader struct {
	s string
	i int
}

func (r *oneByteReader) Read(p []byte) (int, error) {
	if r.i >= len(r.s) {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	p[0] = r.s[r.i]
	r.i++
	return 1, nil
}

func TestDecoderSplitAcrossReads(t *testing.T) {
	body := `{"jsonrpc":"2.0","id":1,"result":"привет"}`
	input := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	var m message
	if err := newDecoder(&oneByteReader{s: input}).Read(&m); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(m.Result) != `"привет"` {
		t.Fatalf("result = %s", m.Result)
	}
}

func TestDecoderBrokenHeaders(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string // substring of the expected error
	}{
		{"missing header", "\r\n{}", "without a Content-Length"},
		{"malformed line", "GARBAGE\r\n\r\n{}", "malformed header line"},
		{"non-numeric length", "Content-Length: abc\r\n\r\n{}", "invalid Content-Length"},
		{"negative length", "Content-Length: -1\r\n\r\n{}", "negative Content-Length"},
		{"oversized length", fmt.Sprintf("Content-Length: %d\r\n\r\n", maxMessageSize+1), "exceeds"},
		{"truncated body", "Content-Length: 100\r\n\r\nshort", "read message body"},
		{"invalid json body", "Content-Length: 3\r\n\r\n[[[", "decode message"},
		{"eof mid-header", "Content-Length: 5", "EOF"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var m message
			err := newDecoder(strings.NewReader(tc.input)).Read(&m)
			if err == nil {
				t.Fatalf("Read succeeded, want error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}
