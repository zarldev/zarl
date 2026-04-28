package mcp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/mcp"
)

func fakeMCPServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("authorization = %q, want Bearer test-token", r.Header.Get("Authorization"))
		}

		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}

		method, _ := req["method"].(string)
		w.Header().Set("Content-Type", "application/json")

		switch method {
		case "tools/list":
			json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"result": map[string]any{
					"tools": []map[string]any{
						{
							"name":        "echo",
							"description": "Echoes the input back",
							"inputSchema": map[string]any{
								"properties": map[string]any{
									"message": map[string]any{
										"type":        "string",
										"description": "The message to echo",
									},
								},
								"required": []string{"message"},
							},
						},
					},
				},
			})
		case "tools/call":
			params, _ := req["params"].(map[string]any)
			args, _ := params["arguments"].(map[string]any)
			msg, _ := args["message"].(string)
			json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"result": map[string]any{
					"content": []map[string]any{
						{"type": "text", "text": msg},
					},
				},
			})
		default:
			t.Errorf("unknown method: %s", method)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
}

func TestDiscover(t *testing.T) {
	srv := fakeMCPServer(t)
	defer srv.Close()

	c := mcp.NewClient(srv.URL, "test-token")
	defs, err := c.Discover(t.Context())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	if len(defs) != 1 {
		t.Fatalf("len(defs) = %d, want 1", len(defs))
	}

	def := defs[0]
	if def.Name != "echo" {
		t.Errorf("name = %q, want echo", def.Name)
	}
	if def.Description != "Echoes the input back" {
		t.Errorf("description = %q", def.Description)
	}
	if def.RawSchema == nil {
		t.Fatalf("RawSchema is nil")
	}
	props, _ := def.RawSchema["properties"].(map[string]any)
	if _, ok := props["message"]; !ok {
		t.Errorf("RawSchema.properties missing message: %v", props)
	}
	req, _ := def.RawSchema["required"].([]any)
	if len(req) != 1 || req[0] != "message" {
		t.Errorf("RawSchema.required = %v, want [message]", req)
	}
}

func TestCallAndRemoteTool(t *testing.T) {
	srv := fakeMCPServer(t)
	defer srv.Close()

	c := mcp.NewClient(srv.URL, "test-token")

	defs, err := c.Discover(t.Context())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(defs) == 0 {
		t.Fatal("no tools discovered")
	}

	tool := mcp.NewRemoteTool(c, defs[0])

	if tool.Definition().Name != "echo" {
		t.Errorf("definition name = %q, want echo", tool.Definition().Name)
	}

	result := tool.Execute(t.Context(), service.Arguments{"message": "hello"})
	if result.Error != nil {
		t.Fatalf("Execute: %v", result.Error)
	}
	if result.Content != "hello" {
		t.Errorf("content = %q, want hello", result.Content)
	}
}
