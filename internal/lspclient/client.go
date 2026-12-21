package lspclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultTimeout bounds every LSP request. A cold gopls daemon can spend a
// long time indexing a large workspace before it answers, so the default is
// deliberately generous.
const DefaultTimeout = 120 * time.Second

// ErrServerNotFound is the sentinel wrapped by every "language server not
// found in PATH" error, so callers can detect a missing server for any
// language with errors.Is.
var ErrServerNotFound = errors.New("language server not found in PATH")

// notFoundError carries a stable, language-specific message while wrapping
// ErrServerNotFound: errors.Is matches the sentinel and the rendered text
// stays byte-identical to the pre-sentinel CLI contract.
type notFoundError struct{ msg string }

func (e *notFoundError) Error() string { return e.msg }
func (e *notFoundError) Unwrap() error { return ErrServerNotFound }

// ErrGoplsNotFound is returned when the gopls binary is not on PATH. The
// message is part of the CLI contract and must stay stable; it wraps
// ErrServerNotFound so callers can detect any missing server uniformly.
var ErrGoplsNotFound error = &notFoundError{
	msg: "gopls not found in PATH; required for -impl, -refs, and -warmup",
}

// Options configures one client session.
type Options struct {
	// RootDir is the directory the CLI was invoked with; the module root
	// (nearest go.mod upward) becomes the LSP workspace root.
	RootDir string
	// Direct launches "gopls serve" without the shared daemon (-lsp-direct).
	Direct bool
	// Timeout bounds each request; DefaultTimeout when zero.
	Timeout time.Duration
	// Stderr, when non-nil, receives gopls's own stderr output. Nil
	// discards it so CLI output stays clean.
	Stderr io.Writer
	// Logf, when non-nil, receives human-readable progress lines.
	Logf func(format string, args ...any)
	// Language selects which language server to launch: one of the keys
	// returned by SpecNames. Empty means "go".
	Language string
}

func (o Options) timeout() time.Duration {
	if o.Timeout > 0 {
		return o.Timeout
	}
	return DefaultTimeout
}

// Client is one LSP session. The transport half (request/response
// dispatch, notification draining) lives in conn so it can be exercised
// against plain io streams without a gopls process; Client adds the
// process lifecycle (spawn, handshake, teardown) on top.
type Client struct {
	conn *conn
	cmd  *exec.Cmd // nil when built over external streams (tests)
}

// Start launches the language server for opts.Language (default "go"),
// performs the initialize handshake, waits for the workspace to be ready,
// and returns the connected client. The caller must Close it. On any error
// the process is torn down before returning.
func Start(ctx context.Context, opts Options) (*Client, error) {
	lang := opts.Language
	if lang == "" {
		lang = "go"
	}
	spec, ok := Spec(lang)
	if !ok {
		return nil, fmt.Errorf("unknown language %q (known: %s)", lang, strings.Join(SpecNames(), ", "))
	}
	bin := ""
	for _, candidate := range spec.Binaries {
		if _, err := exec.LookPath(candidate); err == nil {
			bin = candidate
			break
		}
	}
	if bin == "" {
		if lang == "go" {
			return nil, ErrGoplsNotFound
		}
		return nil, &notFoundError{
			msg: fmt.Sprintf("%s language server not found in PATH (tried: %s)", lang, strings.Join(spec.Binaries, ", ")),
		}
	}
	root, err := rootFor(opts.RootDir, spec.RootMarkers)
	if err != nil {
		return nil, err
	}
	rootURI := fileURI(root)

	args := append([]string{}, spec.ServeArgs...)
	if !opts.Direct {
		args = append(append([]string{}, spec.DaemonArgs...), spec.ServeArgs...)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = root
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("lsp: stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("lsp: stdout pipe: %w", err)
	}
	cmd.Stderr = opts.Stderr
	if opts.Stderr == nil {
		cmd.Stderr = io.Discard
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("lsp: start %s: %w", bin, err)
	}

	c := &Client{
		conn: newConn(stdout, stdin, opts.timeout(), opts.Logf),
		cmd:  cmd,
	}
	if err := c.conn.handshake(ctx, rootURI); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// moduleRoot walks up from dir looking for go.mod and returns the directory
// that holds it.
func moduleRoot(dir string) (string, error) {
	return rootFor(dir, []string{"go.mod"})
}

// rootFor walks up from dir looking for any of the given root markers and
// returns the directory that holds one. When the marker list is exactly
// ["go.mod"] and nothing is found, it returns the historical Go-module
// error; for any other marker list it falls back to the absolute starting
// directory without error, since non-Go workspaces are best-effort.
func rootFor(dir string, markers []string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		for _, marker := range markers {
			if fi, err := os.Stat(filepath.Join(abs, marker)); err == nil && !fi.IsDir() {
				return abs, nil
			}
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			if len(markers) == 1 && markers[0] == "go.mod" {
				return "", fmt.Errorf("no go.mod found at or above %s: LSP navigation needs a Go module root", abs)
			}
			return abs, nil
		}
		abs = parent
	}
}

// DidOpen opens a file as an open text document so the server analyzes its
// current content.
func (c *Client) DidOpen(ctx context.Context, path string) error {
	code, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	uri := fileURI(path)
	return c.conn.notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{
			"uri":        uri,
			"languageId": "go",
			"version":    1,
			"text":       string(code),
		},
	})
}

// Request sends a JSON-RPC request and returns the raw result payload.
func (c *Client) Request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return c.conn.request(ctx, method, params)
}

// Close shuts the session down: shutdown request, exit notification, then
// wait for the process with a grace period before killing it. It is safe to
// call more than once and on a partially failed session.
func (c *Client) Close() error {
	c.conn.closeOnce.Do(func() {
		c.conn.closeErr = c.shutdown()
	})
	return c.conn.closeErr
}

func (c *Client) shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Best effort: a server that already died must not block teardown.
	_, _ = c.conn.request(ctx, "shutdown", nil)
	_ = c.conn.notify("exit", nil)
	c.conn.closeWriter()

	if c.cmd == nil {
		return nil
	}
	done := make(chan struct{})
	go func() {
		_ = c.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		if c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
		<-done
	}
	return nil
}

// conn is the transport half of the client: one writer, one reader
// goroutine, and a pending-request table keyed by canonical id.
type conn struct {
	w    io.WriteCloser
	dec  *decoder
	logf func(format string, args ...any)
	to   time.Duration

	wmu      sync.Mutex // serializes whole-frame writes
	closedW  bool
	mu       sync.Mutex
	pending  map[string]chan *message
	nextID   atomic.Int64
	closed   chan struct{}
	closeErr error

	// progressEnd is closed once the server signals that initial indexing
	// is done (a $/progress notification with value.kind == "end").
	progressEnd chan struct{}
	// progressOnce guards closing progressEnd exactly once.
	progressOnce sync.Once
	// activeTracks the tokens of $/progress notifications seen with
	// kind "begin" but not yet "end".
	active map[string]bool

	closeOnce sync.Once
}

func newConn(r io.Reader, w io.WriteCloser, to time.Duration, logf func(format string, args ...any)) *conn {
	c := &conn{
		w:           w,
		dec:         newDecoder(r),
		logf:        logf,
		to:          to,
		pending:     map[string]chan *message{},
		closed:      make(chan struct{}),
		progressEnd: make(chan struct{}),
		active:      map[string]bool{},
	}
	go c.readLoop()
	return c
}

// readLoop is the single reader goroutine: it decodes framed messages,
// dispatches responses to their waiting callers, and drains notifications
// (window/logMessage, $/progress, telemetry, ...) without ever blocking.
// Unexpected or malformed messages are ignored rather than fatal.
func (c *conn) readLoop() {
	defer close(c.closed)
	for {
		var m message
		if err := c.dec.Read(&m); err != nil {
			// EOF or broken frame: fail every pending request.
			c.mu.Lock()
			pending := c.pending
			c.pending = map[string]chan *message{}
			c.mu.Unlock()
			for _, ch := range pending {
				select {
				case ch <- nil:
				default:
				}
			}
			return
		}
		switch {
		case m.isResponse():
			key := idKey(m.ID)
			c.mu.Lock()
			ch, ok := c.pending[key]
			delete(c.pending, key)
			c.mu.Unlock()
			if ok {
				select {
				case ch <- &m:
				default:
				}
			}
		case m.Method == "$/progress":
			c.handleProgress(m.Params)
		case m.isRequest():
			c.handleServerRequest(&m)
		default:
			// window/logMessage, telemetry/event, unknown notifications:
			// drain and move on.
		}
	}
}

// handleServerRequest answers server-to-client requests so the server never
// blocks waiting for us. gopls sends window/workDoneProgress/create right
// after initialize and waits for the reply before it starts indexing; with
// no answer, every later request stalls forever. Progress creation is
// acknowledged with an explicit null result; anything else is refused with
// MethodNotFound, a valid LSP error response that keeps the server moving.
func (c *conn) handleServerRequest(m *message) {
	resp := &message{JSONRPC: "2.0", ID: m.ID}
	switch m.Method {
	case "window/workDoneProgress/create":
		resp.Result = json.RawMessage("null")
	default:
		resp.Error = &rpcError{Code: -32601, Message: "not supported: " + m.Method}
	}
	// Write from a goroutine: over synchronous pipes a blocked reply write
	// would stall the readLoop, and the server may be blocked waiting for
	// exactly this reply — a deadlock. Replies are matched by id, so
	// reply ordering does not matter.
	go func() {
		if err := c.write(resp); err != nil && c.logf != nil {
			c.logf("lsp: reply to %s: %v", m.Method, err)
		}
	}()
}

// handleProgress watches $/progress notifications for the end of initial
// indexing. A token that begins and then ends counts as one completed
// task; progressEnd closes once at least one task has begun and none are
// left active.
func (c *conn) handleProgress(params json.RawMessage) {
	if len(params) == 0 {
		return
	}
	var p struct {
		Token string `json:"token"`
		Value struct {
			Kind string `json:"kind"`
		} `json:"value"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch p.Value.Kind {
	case "begin":
		c.active[p.Token] = true
	case "end":
		delete(c.active, p.Token)
		if len(c.active) == 0 {
			c.progressOnce.Do(func() { close(c.progressEnd) })
		}
	}
}

// write encodes and writes one message, serialized against other writers so
// a header and its body can never interleave.
func (c *conn) write(m any) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closedW {
		return errors.New("lsp: connection writer closed")
	}
	return newEncoder(c.w).Write(m)
}

// closeWriter closes the underlying writer exactly once.
func (c *conn) closeWriter() {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if !c.closedW {
		c.closedW = true
		_ = c.w.Close()
	}
}

// handshake runs initialize -> initialized and then waits for readiness:
// either the server's initial-indexing progress ends, or a warmup
// workspace/symbol probe answers, whichever comes first.
func (c *conn) handshake(ctx context.Context, rootURI string) error {
	params := map[string]any{
		"processId": os.Getpid(),
		"clientInfo": map[string]any{
			"name":    "symtree",
			"version": "0",
		},
		"rootUri": rootURI,
		"capabilities": map[string]any{
			"window": map[string]any{
				"workDoneProgress": true,
			},
		},
		"initializationOptions": map[string]any{},
	}
	if _, err := c.request(ctx, "initialize", params); err != nil {
		return fmt.Errorf("lsp: initialize: %w", err)
	}
	if err := c.notify("initialized", map[string]any{}); err != nil {
		return fmt.Errorf("lsp: initialized: %w", err)
	}

	// Readiness: the server may signal indexing completion through
	// $/progress, or it may answer a warmup probe as soon as it can serve
	// symbol requests. Whichever happens first unblocks the session.
	probe := make(chan error, 1)
	go func() {
		resp, err := c.requestMsg(ctx, "workspace/symbol", map[string]any{"query": ""})
		if err != nil {
			probe <- err
			return
		}
		// An LSP error response still proves the server is answering
		// requests; only transport-level failures block readiness.
		if resp.Error != nil && c.logf != nil {
			c.logf("lsp: warmup probe answered with error: %v", resp.Error)
		}
		probe <- nil
	}()
	select {
	case <-c.progressEnd:
		if c.logf != nil {
			c.logf("lsp: indexing progress reported end")
		}
	case err := <-probe:
		if err != nil {
			return fmt.Errorf("lsp: warmup probe: %w", err)
		}
		if c.logf != nil {
			c.logf("lsp: warmup probe answered")
		}
	case <-ctx.Done():
		return ctx.Err()
	case <-c.closed:
		return errors.New("lsp: gopls exited during handshake")
	}
	return nil
}

// requestMsg sends a JSON-RPC request and returns the server's response
// message. A non-nil error means the exchange could not complete at the
// transport level (timeout, cancellation, closed connection, write
// failure); a nil error with resp.Error set is a well-formed LSP error
// response from the server.
func (c *conn) requestMsg(ctx context.Context, method string, params any) (*message, error) {
	id := c.nextID.Add(1)
	req := &message{
		JSONRPC: "2.0",
		ID:      json.RawMessage(strconv.FormatInt(id, 10)),
		Method:  method,
	}
	if params != nil {
		p, err := marshalParams(params)
		if err != nil {
			return nil, err
		}
		req.Params = p
	}
	key := idKey(req.ID)
	ch := make(chan *message, 1)
	c.mu.Lock()
	c.pending[key] = ch
	c.mu.Unlock()

	if err := c.write(req); err != nil {
		c.mu.Lock()
		delete(c.pending, key)
		c.mu.Unlock()
		return nil, err
	}

	timer := time.NewTimer(c.to)
	defer timer.Stop()
	select {
	case resp, ok := <-ch:
		if !ok || resp == nil {
			return nil, fmt.Errorf("lsp: %s: connection closed", method)
		}
		return resp, nil
	case <-timer.C:
		c.mu.Lock()
		delete(c.pending, key)
		c.mu.Unlock()
		return nil, fmt.Errorf("lsp: %s: timed out after %s", method, c.to)
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, key)
		c.mu.Unlock()
		return nil, ctx.Err()
	case <-c.closed:
		return nil, fmt.Errorf("lsp: %s: connection closed", method)
	}
}

// request sends a JSON-RPC request and returns its raw result, turning a
// well-formed LSP error response into an error.
func (c *conn) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	resp, err := c.requestMsg(ctx, method, params)
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("lsp: %s: %w", method, resp.Error)
	}
	return resp.Result, nil
}

// notify sends a JSON-RPC notification (no response expected).
func (c *conn) notify(method string, params any) error {
	n := &message{JSONRPC: "2.0", Method: method}
	if params != nil {
		p, err := marshalParams(params)
		if err != nil {
			return err
		}
		n.Params = p
	}
	return c.write(n)
}
