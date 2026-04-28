package mcp_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/mcp"
)

// buildFakeStdioServer compiles the tiny test server under ./testdata/stdiosrv
// and returns the resulting binary path. The binary speaks enough of the MCP
// protocol (initialize, tools/list, tools/call) to round-trip through the
// real stdioTransport.
func buildFakeStdioServer(t *testing.T) string {
	t.Helper()
	src := filepath.Join("testdata", "stdiosrv", "main.go")
	if _, err := os.Stat(src); err != nil {
		t.Skipf("test fixture missing: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "stdiosrv")
	out, err := exec.Command("go", "build", "-o", bin, "./testdata/stdiosrv").CombinedOutput()
	if err != nil {
		t.Fatalf("build fake server: %v\n%s", err, out)
	}
	return bin
}

func TestStdioTransportDiscoverAndCall(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("no go toolchain available: %v", err)
	}
	bin := buildFakeStdioServer(t)

	c, err := mcp.NewStdioClient(bin, nil, nil)
	if err != nil {
		t.Fatalf("NewStdioClient: %v", err)
	}
	defer c.Close()

	defs, err := c.Discover(t.Context())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(defs) != 1 || defs[0].Name != "echo" {
		t.Fatalf("discovered = %+v, want single echo tool", defs)
	}

	tool := mcp.NewRemoteTool(c, defs[0])
	result := tool.Execute(t.Context(), service.Arguments{"message": "hello stdio"})
	if result.Error != nil {
		t.Fatalf("Execute: %v", result.Error)
	}
	if !strings.Contains(result.Content, "hello stdio") {
		t.Errorf("content = %q, want it to contain %q", result.Content, "hello stdio")
	}
}
