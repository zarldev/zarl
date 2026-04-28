package mcp

import (
	"context"
	"encoding/json"
	"fmt"
)

// Transport sends a JSON-RPC 2.0 request and receives a matching response.
// Implementations must be safe for concurrent use and correlate responses
// with their originating requests by the numeric ID embedded in rpcRequest.
type Transport interface {
	Call(ctx context.Context, req rpcRequest) (rpcResponse, error)
	Close() error
}

// NotificationReceiver is optionally implemented by transports that
// surface server-pushed JSON-RPC notifications (stdio does; HTTP
// doesn't). The registered handler is invoked for every incoming
// notification — Client multiplexes by method over a single handler.
type NotificationReceiver interface {
	OnNotification(handler func(method string, params json.RawMessage))
}

// rpcNotificationIn is an incoming JSON-RPC 2.0 notification. Params
// stays as RawMessage so handlers can decode the provider-specific
// payload without the transport interpreting it.
type rpcNotificationIn struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// rpcRequest is a JSON-RPC 2.0 request.
type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// rpcNotification is a JSON-RPC 2.0 notification (fire-and-forget, no ID).
type rpcNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// rpcResponse is a JSON-RPC 2.0 response.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcError is a JSON-RPC 2.0 error object.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string {
	return fmt.Sprintf("rpc error %d: %s", e.Code, e.Message)
}
