package code_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/code"
)

func TestWriteTool(t *testing.T) {
	root := t.TempDir()
	ws, _ := code.NewWorkspace(root)
	tool := code.NewWriteTool(ws)

	t.Run("happy path", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{
			"path":    "out.txt",
			"content": "hello world\n",
		})
		if res.Error != nil {
			t.Fatalf("unexpected: %v", res.Error)
		}
		got, err := os.ReadFile(filepath.Join(root, "out.txt"))
		if err != nil || string(got) != "hello world\n" {
			t.Fatalf("file not written correctly: %q err=%v", got, err)
		}
	})

	t.Run("creates parent dirs", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{
			"path":    "deep/nested/dir/file.txt",
			"content": "x",
		})
		if res.Error != nil {
			t.Fatalf("unexpected: %v", res.Error)
		}
		if _, err := os.Stat(filepath.Join(root, "deep/nested/dir/file.txt")); err != nil {
			t.Fatalf("expected file: %v", err)
		}
	})

	t.Run("escape refusal", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{
			"path":    "../outside.txt",
			"content": "x",
		})
		if res.Error == nil {
			t.Fatal("expected escape error")
		}
	})
}
