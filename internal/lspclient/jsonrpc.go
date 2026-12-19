package lspclient

import (
	"encoding/json"
	"fmt"
)

// message is one JSON-RPC 2.0 frame as used by LSP. The id stays raw: the
// spec allows numbers and strings, and a response must echo the request id
// unchanged, so ids are compared in their canonical textual form.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcError is a JSON-RPC error object.
type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Error implements the error interface.
func (e *rpcError) Error() string {
	return fmt.Sprintf("jsonrpc error %d: %s", e.Code, e.Message)
}

// isResponse reports whether m is a response to a request: it carries an id
// and no method.
func (m *message) isResponse() bool {
	return len(m.ID) > 0 && m.Method == ""
}

// isRequest reports whether m is a request (from the server to the client):
// it carries an id and a method.
func (m *message) isRequest() bool {
	return len(m.ID) > 0 && m.Method != ""
}

// idKey canonicalizes a raw JSON-RPC id for pending-request lookup. Numbers
// and strings are both valid ids; the canonical form keeps them distinct.
func idKey(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return "s:" + s
	}
	return "n:" + string(raw)
}

// marshalParams encodes request/notification params, returning nil for nil.
func marshalParams(params any) (json.RawMessage, error) {
	if params == nil {
		return nil, nil
	}
	return json.Marshal(params)
}
