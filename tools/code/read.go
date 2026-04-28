package code

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/zarldev/zarl/service"
)

const (
	readDefaultLimit = 2000
	readMaxBytes     = 10 * 1024 * 1024 // 10 MB
	binarySniffBytes = 8 * 1024
)

// ReadTool reads a file from the workspace and returns line-numbered content.
type ReadTool struct{ ws Workspace }

func NewReadTool(ws Workspace) *ReadTool { return &ReadTool{ws: ws} }

func (t *ReadTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "read",
		Description: "Read a text file from the workspace. Returns line-numbered content. Refuses binary files and files larger than 10 MB.",
		Parameters: service.Parameters{
			{Name: "path", Type: service.ParamString, Description: "Path relative to the workspace root (or absolute, must be inside root).", Required: true},
			{Name: "offset", Type: service.ParamInteger, Description: "Zero-based line offset to start reading from.", Required: false},
			{Name: "limit", Type: service.ParamInteger, Description: "Maximum number of lines to return (default 2000).", Required: false},
		},
	}
}

func (t *ReadTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	path := service.Get[string](args, "path")
	abs, err := t.ws.Resolve(path)
	if err != nil {
		return service.ToolResult{Error: err}
	}

	info, err := os.Stat(abs)
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("read stat %q: %w", path, err)}
	}
	if info.Size() > readMaxBytes {
		return service.ToolResult{Error: fmt.Errorf("read %q: file too large (%d bytes, max %d)", path, info.Size(), readMaxBytes)}
	}

	data, err := os.ReadFile(abs)
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("read %q: %w", path, err)}
	}

	sniffEnd := min(len(data), binarySniffBytes)
	if bytes.IndexByte(data[:sniffEnd], 0) >= 0 {
		return service.ToolResult{Error: fmt.Errorf("read %q: binary file refused", path)}
	}

	offset := intArg(args, "offset", 0)
	limit := intArg(args, "limit", readDefaultLimit)
	if limit <= 0 {
		limit = readDefaultLimit
	}

	lines := strings.Split(string(data), "\n")
	if offset >= len(lines) {
		return service.ToolResult{Content: ""}
	}
	wantedEnd := offset + limit
	end := min(wantedEnd, len(lines))
	truncated := wantedEnd < len(lines)

	var b strings.Builder
	for i := offset; i < end; i++ {
		fmt.Fprintf(&b, "%d\t%s\n", i+1, lines[i])
	}
	if truncated {
		fmt.Fprintf(&b, "... (truncated at line %d of %d)\n", end, len(lines))
	}
	return service.ToolResult{Content: b.String()}
}

// intArg returns an integer argument, accepting both float64 (JSON-decoded)
// and int forms.
func intArg(a service.Arguments, key string, dflt int) int {
	if v, ok := a[key].(float64); ok {
		return int(v)
	}
	if v, ok := a[key].(int); ok {
		return v
	}
	return dflt
}
