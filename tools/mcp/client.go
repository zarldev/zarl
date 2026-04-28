package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/zarldev/zarl/service"
)

// Client talks to an MCP server using JSON-RPC 2.0. The wire transport is
// pluggable — HTTP for remote servers, stdio for local subprocess servers.
type Client struct {
	transport Transport
	nextID    atomic.Int64

	subM     sync.Mutex
	subs     map[string][]subscription // method → handlers
	subWired bool                      // true once OnNotification is registered with transport
}

// subscription is a live Subscribe registration. nextSubID makes each
// handle unique so Unsubscribe can find-and-remove in O(n).
type subscription struct {
	id      int64
	handler NotificationHandler
}

var nextSubID atomic.Int64

// NotificationHandler receives the `params` payload of a JSON-RPC
// notification pushed by the server. The handler must not block — long
// work should be dispatched to a goroutine owned by the caller.
type NotificationHandler func(params json.RawMessage)

// Subscribe registers handler for server-pushed notifications with the
// given JSON-RPC method. Returns a cancel function that unregisters the
// handler. Transports that don't surface notifications (e.g. the current
// HTTP transport) silently swallow pushes — the cancel still works but
// the handler was never going to fire.
func (c *Client) Subscribe(method string, handler NotificationHandler) func() {
	c.subM.Lock()
	if c.subs == nil {
		c.subs = make(map[string][]subscription)
	}
	// First subscribe wires the transport-level dispatch hook (if the
	// transport supports it). Subsequent Subscribes reuse the same hook.
	if !c.subWired {
		if nr, ok := c.transport.(NotificationReceiver); ok {
			nr.OnNotification(c.dispatchNotification)
		}
		c.subWired = true
	}
	subID := nextSubID.Add(1)
	c.subs[method] = append(c.subs[method], subscription{id: subID, handler: handler})
	c.subM.Unlock()

	return func() {
		c.subM.Lock()
		defer c.subM.Unlock()
		list := c.subs[method]
		for i, s := range list {
			if s.id == subID {
				c.subs[method] = append(list[:i], list[i+1:]...)
				return
			}
		}
	}
}

// dispatchNotification is the transport-level hook registered on first
// Subscribe. It fans a single incoming notification out to every
// matching handler. Runs on the transport's reader goroutine, so
// handlers must not block.
func (c *Client) dispatchNotification(method string, params json.RawMessage) {
	c.subM.Lock()
	handlers := append([]subscription(nil), c.subs[method]...)
	c.subM.Unlock()
	for _, s := range handlers {
		s.handler(params)
	}
}

// NewClient creates a Client that talks to an MCP server over HTTP.
func NewClient(baseURL, authToken string) *Client {
	return NewClientWithTransport(newHTTPTransport(baseURL, authToken))
}

// NewStdioClient creates a Client that launches command+args as a subprocess
// and talks JSON-RPC 2.0 over stdin/stdout. Env is merged on top of the
// parent process environment.
func NewStdioClient(command string, args []string, env map[string]string) (*Client, error) {
	t, err := newStdioTransport(command, args, env)
	if err != nil {
		return nil, err
	}
	c := NewClientWithTransport(t)
	// Stdio servers generally require an `initialize` handshake before any
	// other calls will succeed. HTTP servers we've connected to are tolerant
	// of skipping it; we do it here to keep stdio reliable.
	if err := c.initialize(context.Background()); err != nil {
		_ = t.Close()
		return nil, fmt.Errorf("mcp initialize: %w", err)
	}
	return c, nil
}

// NewClientWithTransport wraps an arbitrary transport.
func NewClientWithTransport(t Transport) *Client {
	return &Client{transport: t}
}

// Close releases transport resources (e.g. terminates the stdio subprocess).
func (c *Client) Close() error {
	return c.transport.Close()
}

func (c *Client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := int(c.nextID.Add(1))
	resp, err := c.transport.Call(ctx, rpcRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, resp.Error
	}
	return resp.Result, nil
}

type initializeParams struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    map[string]any `json:"capabilities"`
	ClientInfo      map[string]any `json:"clientInfo"`
}

// initialize performs the MCP handshake. It is idempotent per Client so it's
// safe to call multiple times; servers may return different capabilities on
// each call, we don't inspect them.
func (c *Client) initialize(ctx context.Context) error {
	_, err := c.call(ctx, "initialize", initializeParams{
		ProtocolVersion: "2024-11-05",
		Capabilities:    map[string]any{},
		ClientInfo:      map[string]any{"name": "zarl", "version": "0.1.0"},
	})
	if err != nil {
		return err
	}
	// Per the MCP spec, the client sends `notifications/initialized` after
	// receiving the server's initialize response. Transports that don't
	// support notifications (current HTTP impl) can ignore it silently.
	if notifier, ok := c.transport.(interface {
		Notify(ctx context.Context, n rpcNotification) error
	}); ok {
		_ = notifier.Notify(ctx, rpcNotification{
			JSONRPC: "2.0",
			Method:  "notifications/initialized",
		})
	}
	return nil
}

// mcpTool is the MCP wire format for a tool definition. InputSchema is kept as
// raw JSON so features like anyOf, array items, minimum/maximum survive through
// to the LLM without a lossy round-trip.
type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// listResult is the result of a tools/list call.
type listResult struct {
	Tools []mcpTool `json:"tools"`
}

// Discover calls tools/list and returns the available tool definitions.
func (c *Client) Discover(ctx context.Context) ([]service.ToolDefinition, error) {
	raw, err := c.call(ctx, "tools/list", nil)
	if err != nil {
		return nil, fmt.Errorf("tools/list: %w", err)
	}

	var result listResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("parse tools/list result: %w", err)
	}

	defs := make([]service.ToolDefinition, 0, len(result.Tools))
	for _, t := range result.Tools {
		schema := t.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		defs = append(defs, service.ToolDefinition{
			Name:        t.Name,
			Description: t.Description,
			RawSchema:   schema,
		})
	}
	return defs, nil
}

// callParams are the params for a tools/call request.
type callParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// callResult is the result of a tools/call call.
type callResult struct {
	Content []contentItem `json:"content"`
}

// contentItem is a single item in the call result content array.
type contentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Call invokes a tool by name with the given arguments and returns the text content.
func (c *Client) Call(ctx context.Context, name string, args map[string]any) (string, error) {
	raw, err := c.call(ctx, "tools/call", callParams{Name: name, Arguments: args})
	if err != nil {
		return "", fmt.Errorf("tools/call %s: %w", name, err)
	}

	var result callResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("parse tools/call result: %w", err)
	}

	for _, item := range result.Content {
		if item.Type == "text" {
			return item.Text, nil
		}
	}
	return "", nil
}
