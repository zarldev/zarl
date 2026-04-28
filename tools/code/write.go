package code

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zarldev/zarl/service"
)

// WriteTool overwrites (or creates) a file inside the workspace.
type WriteTool struct{ ws Workspace }

func NewWriteTool(ws Workspace) *WriteTool { return &WriteTool{ws: ws} }

func (t *WriteTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "write",
		Description: "Write or overwrite a file in the workspace. Creates parent directories as needed.",
		Parameters: service.Parameters{
			{Name: "path", Type: service.ParamString, Description: "Path relative to workspace root.", Required: true},
			{Name: "content", Type: service.ParamString, Description: "Full file contents to write.", Required: true},
		},
	}
}

func (t *WriteTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	path := service.Get[string](args, "path")
	content := service.Get[string](args, "content")

	abs, err := t.ws.Resolve(path)
	if err != nil {
		return service.ToolResult{Error: err}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return service.ToolResult{Error: fmt.Errorf("write mkdir %q: %w", path, err)}
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		return service.ToolResult{Error: fmt.Errorf("write %q: %w", path, err)}
	}
	return service.ToolResult{Content: fmt.Sprintf("wrote %d bytes to %s", len(content), path)}
}
