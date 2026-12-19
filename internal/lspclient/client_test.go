package lspclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// mockServer is an in-process LSP server for transport tests: it reads
// framed messages from the client and answers according to the test script.
type mockServer struct {
	dec  *decoder
	send func(*message)
	done chan struct{}
}

// newMockConn builds a conn wired over two io.Pipes to a server goroutine
// driven by fn. fn consumes client messages from srv.dec and answers with
// srv.send; it must return when srv.dec.Read starts failing.
func newMockConn(t *testing.T, to time.Duration, fn func(srv *mockServer)) *conn {
	t.Helper()
	c2sR, c2sW := io.Pipe() // client -> server
	s2cR, s2cW := io.Pipe() // server -> client
	srv := &mockServer{
		dec:  newDecoder(c2sR),
		done: make(chan struct{}),
	}
	srv.send = func(msg *message) {
		// A failed write means the client hung up: stop answering.
		_ = newEncoder(s2cW).Write(msg)
	}
	c := newConn(s2cR, c2sW, to, nil)
	go func() {
		defer close(srv.done)
		fn(srv)
	}()
	t.Cleanup(func() {
		_ = c2sW.Close()
		_ = s2cR.Close()
		<-srv.done
	})
	return c
}

func TestConnRequestResponse(t *testing.T) {
	c := newMockConn(t, 5*time.Second, func(srv *mockServer) {
		for {
			var req message
			if err := srv.dec.Read(&req); err != nil {
				return
			}
			if req.Method != "test/echo" {
				continue
			}
			srv.send(&message{JSONRPC: "2.0", ID: req.ID, Result: req.Params})
		}
	})
	res, err := c.request(context.Background(), "test/echo", map[string]any{"n": 41})
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	var got struct {
		N int `json:"n"`
	}
	if err := json.Unmarshal(res, &got); err != nil || got.N != 41 {
		t.Fatalf("echo mismatch: %s (%v)", res, err)
	}
}

func TestIDKeyNumbersAndStrings(t *testing.T) {
	if idKey(json.RawMessage(`7`)) != "n:7" {
		t.Fatal("numeric id canonicalization")
	}
	if idKey(json.RawMessage(`"7"`)) != "s:7" {
		t.Fatal("string id canonicalization")
	}
	if idKey(json.RawMessage(`7`)) == idKey(json.RawMessage(`"7"`)) {
		t.Fatal("numeric and string ids must not collide")
	}
}

// TestConnConcurrentRequestsDispatchByID fires overlapping requests and has
// the server answer them out of order: each caller must still receive its
// own response, proving dispatch is by id and not by arrival.
func TestConnConcurrentRequestsDispatchByID(t *testing.T) {
	c := newMockConn(t, 10*time.Second, func(srv *mockServer) {
		var reqs []*message
		for len(reqs) < 5 {
			var req message
			if err := srv.dec.Read(&req); err != nil {
				return
			}
			reqs = append(reqs, &req)
		}
		for i := len(reqs) - 1; i >= 0; i-- {
			srv.send(&message{JSONRPC: "2.0", ID: reqs[i].ID, Result: reqs[i].Params})
		}
	})
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res, err := c.request(context.Background(), "test/echo", map[string]any{"n": i})
			if err != nil {
				errs <- err
				return
			}
			var got struct {
				N int `json:"n"`
			}
			if err := json.Unmarshal(res, &got); err != nil || got.N != i {
				errs <- fmt.Errorf("echo mismatch: got %s, want n=%d", res, i)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

// TestConnDrainsNotificationsWithoutDeadlock pushes a storm of server-
// originated traffic (log messages, progress, telemetry, unknown methods,
// a server-to-client request) ahead of the response to a client request:
// nothing may block, and a $/progress begin/end pair must close progressEnd.
func TestConnDrainsNotificationsWithoutDeadlock(t *testing.T) {
	c := newMockConn(t, 5*time.Second, func(srv *mockServer) {
		srv.send(&message{JSONRPC: "2.0", Method: "window/logMessage", Params: json.RawMessage(`{"type":3,"message":"hi"}`)})
		srv.send(&message{JSONRPC: "2.0", Method: "$/progress", Params: json.RawMessage(`{"token":"idx","value":{"kind":"begin"}}`)})
		srv.send(&message{JSONRPC: "2.0", Method: "$/progress", Params: json.RawMessage(`{"token":"idx","value":{"kind":"end"}}`)})
		srv.send(&message{JSONRPC: "2.0", Method: "telemetry/event", Params: json.RawMessage(`{"x":1}`)})
		srv.send(&message{JSONRPC: "2.0", Method: "unknown/method", Params: json.RawMessage(`{}`)})
		srv.send(&message{JSONRPC: "2.0", ID: json.RawMessage(`"srv-1"`), Method: "window/workDoneProgress/create", Params: json.RawMessage(`{}`)})
		for {
			var req message
			if err := srv.dec.Read(&req); err != nil {
				return
			}
			srv.send(&message{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"pong"`)})
		}
	})
	res, err := c.request(context.Background(), "test/ping", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if string(res) != `"pong"` {
		t.Fatalf("result = %s", res)
	}
	select {
	case <-c.progressEnd:
	default:
		t.Fatal("$/progress begin/end did not close progressEnd")
	}
}

func TestHandleProgress(t *testing.T) {
	c := &conn{
		pending:     map[string]chan *message{},
		closed:      make(chan struct{}),
		progressEnd: make(chan struct{}),
		active:      map[string]bool{},
		to:          time.Second,
	}
	begin := func(tok string) {
		c.handleProgress(json.RawMessage(`{"token":"` + tok + `","value":{"kind":"begin"}}`))
	}
	end := func(tok string) {
		c.handleProgress(json.RawMessage(`{"token":"` + tok + `","value":{"kind":"end"}}`))
	}
	begin("a")
	begin("b")
	end("a")
	select {
	case <-c.progressEnd:
		t.Fatal("progressEnd closed while a task was still active")
	default:
	}
	end("b")
	select {
	case <-c.progressEnd:
	default:
		t.Fatal("progressEnd not closed after the last task ended")
	}
	// Malformed, empty, and non-begin/end kinds are ignored without panic.
	c.handleProgress(nil)
	c.handleProgress(json.RawMessage(`{`))
	c.handleProgress(json.RawMessage(`{"token":"c","value":{"kind":"report"}}`))
}

func TestHandshakeProgressThenProbe(t *testing.T) {
	var initParams map[string]any
	c := newMockConn(t, 5*time.Second, func(srv *mockServer) {
		for {
			var msg message
			if err := srv.dec.Read(&msg); err != nil {
				return
			}
			switch msg.Method {
			case "initialize":
				_ = json.Unmarshal(msg.Params, &initParams)
				srv.send(&message{JSONRPC: "2.0", ID: msg.ID, Result: json.RawMessage(`{"capabilities":{}}`)})
			case "initialized":
				srv.send(&message{JSONRPC: "2.0", Method: "$/progress", Params: json.RawMessage(`{"token":"idx","value":{"kind":"begin"}}`)})
				srv.send(&message{JSONRPC: "2.0", Method: "$/progress", Params: json.RawMessage(`{"token":"idx","value":{"kind":"end"}}`)})
			case "workspace/symbol":
				srv.send(&message{JSONRPC: "2.0", ID: msg.ID, Result: json.RawMessage(`[]`)})
			}
		}
	})
	if err := c.handshake(context.Background(), "file:///workspace"); err != nil {
		t.Fatalf("handshake: %v", err)
	}
	if got, _ := initParams["rootUri"].(string); got != "file:///workspace" {
		t.Fatalf("rootUri = %v", initParams["rootUri"])
	}
	caps, _ := initParams["capabilities"].(map[string]any)
	window, _ := caps["window"].(map[string]any)
	if wdp, _ := window["workDoneProgress"].(bool); !wdp {
		t.Fatalf("window.workDoneProgress not advertised: %v", caps)
	}
}

// TestHandshakeProbeErrorResponseStillReady: an LSP error to the warmup
// probe still proves the server answers requests, so readiness succeeds.
func TestHandshakeProbeErrorResponseStillReady(t *testing.T) {
	c := newMockConn(t, 5*time.Second, func(srv *mockServer) {
		for {
			var msg message
			if err := srv.dec.Read(&msg); err != nil {
				return
			}
			switch msg.Method {
			case "initialize":
				srv.send(&message{JSONRPC: "2.0", ID: msg.ID, Result: json.RawMessage(`{}`)})
			case "workspace/symbol":
				srv.send(&message{JSONRPC: "2.0", ID: msg.ID, Error: &rpcError{Code: -32600, Message: "empty query"}})
			}
		}
	})
	if err := c.handshake(context.Background(), "file:///w"); err != nil {
		t.Fatalf("handshake: %v", err)
	}
}

func TestHandshakeInitializeError(t *testing.T) {
	c := newMockConn(t, 5*time.Second, func(srv *mockServer) {
		for {
			var msg message
			if err := srv.dec.Read(&msg); err != nil {
				return
			}
			if msg.Method == "initialize" {
				srv.send(&message{JSONRPC: "2.0", ID: msg.ID, Error: &rpcError{Code: -32600, Message: "no"}})
			}
		}
	})
	err := c.handshake(context.Background(), "file:///w")
	if err == nil || !strings.Contains(err.Error(), "initialize") {
		t.Fatalf("handshake error = %v", err)
	}
}

func TestHandshakeServerDies(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	c := newConn(s2cR, c2sW, 2*time.Second, nil)
	go func() {
		// Read the initialize request, then hang up without answering.
		var m message
		_ = newDecoder(c2sR).Read(&m)
		_ = s2cW.Close()
	}()
	t.Cleanup(func() {
		_ = c2sW.Close()
		_ = s2cR.Close()
	})
	if err := c.handshake(context.Background(), "file:///w"); err == nil {
		t.Fatal("handshake succeeded against a dead server")
	}
}

func TestConnRequestTimeout(t *testing.T) {
	c := newMockConn(t, 50*time.Millisecond, func(srv *mockServer) {
		for {
			var msg message
			if err := srv.dec.Read(&msg); err != nil {
				return
			}
			// Never answer: the client must time out.
		}
	})
	_, err := c.request(context.Background(), "test/slow", nil)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("error = %v", err)
	}
}

func TestClientCloseSendsShutdownAndExit(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	exitSeen := make(chan struct{}, 1)
	go func() {
		dec := newDecoder(c2sR)
		for {
			var msg message
			if err := dec.Read(&msg); err != nil {
				return
			}
			switch msg.Method {
			case "shutdown":
				_ = newEncoder(s2cW).Write(&message{JSONRPC: "2.0", ID: msg.ID, Result: json.RawMessage(`null`)})
			case "exit":
				select {
				case exitSeen <- struct{}{}:
				default:
				}
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = c2sW.Close()
		_ = s2cR.Close()
	})
	client := &Client{conn: newConn(s2cR, c2sW, 5*time.Second, nil)}
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Close must be idempotent.
	if err := client.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	select {
	case <-exitSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("exit notification never arrived")
	}
}

func TestStartWithoutGopls(t *testing.T) {
	t.Setenv("PATH", "")
	_, err := Start(context.Background(), Options{RootDir: "."})
	if !errors.Is(err, ErrGoplsNotFound) {
		t.Fatalf("error = %v, want ErrGoplsNotFound", err)
	}
	// The message is part of the CLI contract and must stay stable.
	if want := "gopls not found in PATH; required for -impl, -refs, and -warmup"; err.Error() != want {
		t.Fatalf("error text = %q, want %q", err.Error(), want)
	}
}

func TestModuleRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ModuleRoot(child)
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}
	want, _ := filepath.Abs(root)
	if got != want {
		t.Fatalf("ModuleRoot(%s) = %s, want %s", child, got, want)
	}

	bare := t.TempDir()
	if _, err := ModuleRoot(bare); err == nil || !strings.Contains(err.Error(), "no go.mod") {
		t.Fatalf("error = %v, want a no-go.mod error", err)
	}
}
