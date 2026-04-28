package code_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/code"
)

func TestBashTool(t *testing.T) {
	root := t.TempDir()
	ws, _ := code.NewWorkspace(root)
	tool := code.NewBashTool(ws)

	t.Run("short command", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{
			"command": "echo hello",
		})
		if res.Error != nil {
			t.Fatalf("unexpected: %v", res.Error)
		}
		if !strings.Contains(res.Content, "hello") {
			t.Fatalf("missing output: %q", res.Content)
		}
		if !strings.Contains(res.Content, "exit") {
			t.Fatalf("missing exit info: %q", res.Content)
		}
	})

	t.Run("ANSI strip", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{
			"command": "printf '\\033[31mred\\033[0m\\n'",
		})
		if res.Error != nil {
			t.Fatal(res.Error)
		}
		if strings.Contains(res.Content, "\x1b[") {
			t.Fatalf("ANSI not stripped: %q", res.Content)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{
			"command":         "sleep 5",
			"timeout_seconds": float64(1),
		})
		if !strings.Contains(res.Content, "timed_out") && res.Error == nil {
			t.Fatalf("expected timeout marker, got %q", res.Content)
		}
	})

	t.Run("cwd is workspace", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{"command": "pwd"})
		if res.Error != nil {
			t.Fatal(res.Error)
		}
		if !strings.Contains(res.Content, ws.Root()) {
			t.Fatalf("pwd %q does not match root %q", res.Content, ws.Root())
		}
	})

	t.Run("context cancel", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		start := time.Now()
		_ = tool.Execute(ctx, service.Arguments{"command": "sleep 5"})
		if time.Since(start) > 2*time.Second {
			t.Fatal("context cancel did not abort command")
		}
	})

	t.Run("output truncation", func(t *testing.T) {
		// Generate >1MB of output.
		res := tool.Execute(context.Background(), service.Arguments{
			"command": "yes x | head -c 2000000",
		})
		if res.Error != nil {
			t.Fatal(res.Error)
		}
		if !strings.Contains(res.Content, "output_truncated") {
			t.Fatalf("expected truncation marker in %d bytes", len(res.Content))
		}
	})
}
