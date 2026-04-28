package code_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/code"
)

func requireRipgrep(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("ripgrep not installed; skipping")
	}
}

func TestGrepTool(t *testing.T) {
	requireRipgrep(t)
	root := t.TempDir()
	ws, _ := code.NewWorkspace(root)
	tool := code.NewGrepTool(ws)

	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package x\nfunc Foo() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.txt"), []byte("foo bar\nbaz Foo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("happy path", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{"pattern": "Foo"})
		if res.Error != nil {
			t.Fatal(res.Error)
		}
		var hits []map[string]any
		if err := json.Unmarshal([]byte(res.Content), &hits); err != nil {
			t.Fatalf("non-JSON output: %v\n%s", err, res.Content)
		}
		if len(hits) < 2 {
			t.Fatalf("expected ≥2 hits, got %d", len(hits))
		}
	})

	t.Run("glob filter", func(t *testing.T) {
		res := tool.Execute(context.Background(), service.Arguments{"pattern": "Foo", "glob": "*.go"})
		if res.Error != nil {
			t.Fatal(res.Error)
		}
		if strings.Contains(res.Content, "b.txt") {
			t.Fatalf("glob did not filter: %s", res.Content)
		}
	})
}

func TestGrepTool_NoRipgrep(t *testing.T) {
	if _, err := exec.LookPath("rg"); err == nil {
		t.Skip("ripgrep is installed; cannot test missing-rg path")
	}
	ws, _ := code.NewWorkspace(t.TempDir())
	tool := code.NewGrepTool(ws)
	res := tool.Execute(context.Background(), service.Arguments{"pattern": "x"})
	if res.Error == nil {
		t.Fatal("expected error when rg missing")
	}
}
