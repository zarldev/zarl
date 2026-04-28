package code_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/code"
)

func TestReadTool(t *testing.T) {
	root := t.TempDir()
	ws, err := code.NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	tool := code.NewReadTool(ws)

	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "binary.bin"), []byte{0x00, 0x01, 0x02}, 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("happy path", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{"path": "hello.txt"})
		if res.Error != nil {
			t.Fatalf("unexpected error: %v", res.Error)
		}
		if !strings.Contains(res.Content, "1\tone") {
			t.Fatalf("expected line-numbered output, got %q", res.Content)
		}
	})

	t.Run("offset and limit", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{
			"path":   "hello.txt",
			"offset": float64(1),
			"limit":  float64(1),
		})
		if res.Error != nil {
			t.Fatalf("unexpected error: %v", res.Error)
		}
		if !strings.Contains(res.Content, "two") || strings.Contains(res.Content, "one") {
			t.Fatalf("expected just 'two', got %q", res.Content)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{"path": "nope.txt"})
		if res.Error == nil {
			t.Fatal("expected error for missing file")
		}
	})

	t.Run("binary refusal", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{"path": "binary.bin"})
		if res.Error == nil {
			t.Fatal("expected error for binary file")
		}
	})

	t.Run("escape refusal", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{"path": "../escape"})
		if res.Error == nil {
			t.Fatal("expected error for path escape")
		}
	})
}
