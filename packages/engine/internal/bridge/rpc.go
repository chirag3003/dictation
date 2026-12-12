// Package bridge serves the Hub API as JSON-RPC 2.0 over stdio (ADR 0008):
// one JSON-RPC message per line on stdin/stdout, logs on stderr. Rust
// spawns it as the Hub's sidecar and forwards its calls and events, so the
// tested logic in internal/hub drives the Tauri Hub unchanged.
package bridge

import "encoding/json"

// Error is a JSON-RPC 2.0 error object.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// The JSON-RPC 2.0 error codes this package returns.
const (
	CodeParse    = -32700 // the line was not JSON
	CodeRequest  = -32600 // the line was JSON, but not a request
	CodeMethod   = -32601 // no such method
	CodeParams   = -32602 // the params don't fit the method
	CodeInternal = -32603 // the method itself failed
)

// request is one line read from the Hub. A request without an id is a
// notification: it is carried out but gets no response.
type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// response is one line written back to the Hub: its result or its error,
// under the request's id.
type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// notification is a server-to-client message with no id: the sidecar
// pushing an event (see Server.Emit).
type notification struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// EventMethod is the notification method sidecar events travel under; its
// params are one event of the Hub contract (`HubEvent` in contract.ts).
const EventMethod = "event"
