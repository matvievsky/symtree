package lspclient

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// maxMessageSize caps one framed message body so a corrupt or hostile
// Content-Length cannot make the client allocate unbounded memory.
const maxMessageSize = 32 << 20

// encoder writes Content-Length framed JSON-RPC messages to a writer. The
// header length is the byte length of the encoded JSON body, as the LSP
// spec requires.
type encoder struct {
	w io.Writer
}

func newEncoder(w io.Writer) *encoder { return &encoder{w: w} }

// Write marshals m and writes it as one framed message. The whole frame is
// assembled before a single Write call so a header and its body can never
// interleave with another message (the client serializes writes with a
// mutex).
func (e *encoder) Write(m any) error {
	body, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("lsp: encode message: %w", err)
	}
	frame := make([]byte, 0, len(body)+64)
	frame = append(frame, fmt.Sprintf("Content-Length: %d\r\n\r\n", len(body))...)
	frame = append(frame, body...)
	_, err = e.w.Write(frame)
	return err
}

// decoder reads Content-Length framed messages. bufio.Reader keeps header
// parsing correct even when the peer splits a header line or the separator
// across reads; io.ReadFull keeps body reads correct under the same
// conditions.
type decoder struct {
	r *bufio.Reader
}

func newDecoder(r io.Reader) *decoder { return &decoder{r: bufio.NewReader(r)} }

// Read reads one framed message and unmarshals its body into m.
func (d *decoder) Read(m any) error {
	length, err := d.readLength()
	if err != nil {
		return err
	}
	if length > maxMessageSize {
		return fmt.Errorf("lsp: message of %d bytes exceeds the %d byte limit", length, maxMessageSize)
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(d.r, body); err != nil {
		return fmt.Errorf("lsp: read message body: %w", err)
	}
	if err := json.Unmarshal(body, m); err != nil {
		return fmt.Errorf("lsp: decode message: %w", err)
	}
	return nil
}

// readLength consumes header lines up to the empty separator line and
// returns the Content-Length value. A message without the header, with a
// malformed or non-numeric header line, or with a negative length is an
// error. Other headers (Content-Type and the like) are ignored.
func (d *decoder) readLength() (int, error) {
	length := -1
	for {
		line, err := d.r.ReadString('\n')
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed != "" {
			name, value, ok := strings.Cut(trimmed, ":")
			if !ok {
				return 0, fmt.Errorf("lsp: malformed header line %q", trimmed)
			}
			if strings.EqualFold(strings.TrimSpace(name), "content-length") {
				n, cerr := strconv.Atoi(strings.TrimSpace(value))
				if cerr != nil {
					return 0, fmt.Errorf("lsp: invalid Content-Length %q", value)
				}
				if n < 0 {
					return 0, fmt.Errorf("lsp: negative Content-Length %d", n)
				}
				length = n
			}
		}
		if err != nil {
			// EOF or a read error mid-header: the stream is broken.
			return 0, err
		}
		if trimmed == "" {
			break // empty line: end of headers
		}
	}
	if length < 0 {
		return 0, errors.New("lsp: message without a Content-Length header")
	}
	return length, nil
}
