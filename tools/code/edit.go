package code

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/zarldev/zarl/service"
)

// EditTool performs a string replacement in a workspace file. Without
// replace_all, old_string must appear exactly once — otherwise the edit is
// rejected to prevent accidental whole-file rewrites.
type EditTool struct{ ws Workspace }

func NewEditTool(ws Workspace) *EditTool { return &EditTool{ws: ws} }

func (t *EditTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "edit",
		Description: "Replace exact text in a workspace file. By default old_string must occur exactly once. Set replace_all to substitute every occurrence.",
		Parameters: service.Parameters{
			{Name: "path", Type: service.ParamString, Description: "Path inside the workspace.", Required: true},
			{Name: "old_string", Type: service.ParamString, Description: "Exact text to replace.", Required: true},
			{Name: "new_string", Type: service.ParamString, Description: "Replacement text.", Required: true},
			{Name: "replace_all", Type: service.ParamBool, Description: "Replace every occurrence (default false).", Required: false},
		},
	}
}

func (t *EditTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	path := service.Get[string](args, "path")
	old := service.Get[string](args, "old_string")
	new_ := service.Get[string](args, "new_string")
	replaceAll := service.Get[bool](args, "replace_all")

	abs, err := t.ws.Resolve(path)
	if err != nil {
		return service.ToolResult{Error: err}
	}
	if old == "" {
		return service.ToolResult{Error: fmt.Errorf("edit %q: old_string must not be empty", path)}
	}

	data, err := os.ReadFile(abs)
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("edit read %q: %w", path, err)}
	}
	body := string(data)

	count := strings.Count(body, old)
	if count == 0 {
		return service.ToolResult{Error: fmt.Errorf("edit %q: old_string not found", path)}
	}
	if count > 1 && !replaceAll {
		return service.ToolResult{Error: fmt.Errorf("edit %q: old_string matches %d times — provide more context or set replace_all", path, count)}
	}

	updated := strings.Replace(body, old, new_, 1)
	if replaceAll {
		updated = strings.ReplaceAll(body, old, new_)
	}

	if err := os.WriteFile(abs, []byte(updated), 0o644); err != nil {
		return service.ToolResult{Error: fmt.Errorf("edit write %q: %w", path, err)}
	}
	return service.ToolResult{Content: fmt.Sprintf("edited %s (%d replacement(s))", path, count)}
}
