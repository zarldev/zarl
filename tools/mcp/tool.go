package mcp

import (
	"context"
	"fmt"

	"github.com/zarldev/zarl/service"
)

// RemoteTool implements service.Tool by delegating to an MCP server.
type RemoteTool struct {
	client *Client
	def    service.ToolDefinition
}

// NewRemoteTool creates a RemoteTool for the given definition.
func NewRemoteTool(client *Client, def service.ToolDefinition) *RemoteTool {
	return &RemoteTool{client: client, def: def}
}

// Definition returns the tool's definition.
func (t *RemoteTool) Definition() service.ToolDefinition {
	return t.def
}

// Execute calls the remote MCP tool with the given arguments.
func (t *RemoteTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	content, err := t.client.Call(ctx, t.def.Name, map[string]any(args))
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("execute %s: %w", t.def.Name, err)}
	}
	return service.ToolResult{Content: content}
}
