package service_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zarldev/zarl/service"
)

func TestOllamaChat(t *testing.T) {
	tests := []struct {
		name     string
		messages []service.Message
		response string
		want     string
	}{
		{
			name: "simple response",
			messages: []service.Message{
				{Role: "user", Content: "hello"},
			},
			response: "Hi there!",
			want:     "Hi there!",
		},
		{
			name: "multi-turn",
			messages: []service.Message{
				{Role: "user", Content: "hello"},
				{Role: "assistant", Content: "Hi!"},
				{Role: "user", Content: "how are you?"},
			},
			response: "I'm doing great!",
			want:     "I'm doing great!",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/chat" {
					t.Errorf("unexpected path: %s", r.URL.Path)
				}
				if r.Method != http.MethodPost {
					t.Errorf("unexpected method: %s", r.Method)
				}

				var body struct {
					Model    string            `json:"model"`
					Messages []service.Message `json:"messages"`
					Stream   bool              `json:"stream"`
				}
				json.NewDecoder(r.Body).Decode(&body)

				if body.Stream {
					t.Error("expected stream=false")
				}

				json.NewEncoder(w).Encode(map[string]any{
					"message": map[string]string{
						"role":    "assistant",
						"content": tt.response,
					},
				})
			}))
			defer srv.Close()

			o := service.NewOllamaClient(srv.URL, "test-model", nil)
			result, err := o.Chat(t.Context(), tt.messages, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.Content != tt.want {
				t.Errorf("got %q, want %q", result.Content, tt.want)
			}
		})
	}
}

func TestOllamaChatWithImages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string   `json:"role"`
				Content string   `json:"content"`
				Images  []string `json:"images"`
			} `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&body)

		last := body.Messages[len(body.Messages)-1]
		if len(last.Images) != 1 {
			t.Errorf("expected 1 image, got %d", len(last.Images))
		}

		json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]string{
				"role":    "assistant",
				"content": "I see a cat.",
			},
		})
	}))
	defer srv.Close()

	o := service.NewOllamaClient(srv.URL, "test-model", nil)
	msgs := []service.Message{
		{Role: "user", Content: "what do you see?", Images: []string{"base64data"}},
	}
	result, err := o.Chat(t.Context(), msgs, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "I see a cat." {
		t.Errorf("got %q, want %q", result.Content, "I see a cat.")
	}
}

func TestOllamaChat_TextResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string             `json:"model"`
			Messages []service.Message  `json:"messages"`
			Tools    []service.ToolSpec `json:"tools"`
			Stream   bool               `json:"stream"`
		}
		json.NewDecoder(r.Body).Decode(&req)

		if req.Stream {
			t.Error("expected stream=false")
		}

		resp := map[string]any{
			"message": map[string]any{
				"role":    "assistant",
				"content": "The temperature is 22 degrees.",
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := service.NewOllamaClient(srv.URL, "test-model", nil)
	result, err := client.Chat(t.Context(), []service.Message{
		{Role: "user", Content: "What's the temperature?"},
	}, nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "The temperature is 22 degrees." {
		t.Errorf("content = %q", result.Content)
	}
	if len(result.ToolCalls) != 0 {
		t.Errorf("expected no tool calls, got %d", len(result.ToolCalls))
	}
}

func TestOllamaChat_ToolCallResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"message": map[string]any{
				"role":    "assistant",
				"content": "",
				"tool_calls": []map[string]any{
					{
						"function": map[string]any{
							"name":      "get_state",
							"arguments": map[string]any{"entity_id": "sensor.temperature"},
						},
					},
				},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := service.NewOllamaClient(srv.URL, "test-model", nil)
	result, err := client.Chat(t.Context(), []service.Message{
		{Role: "user", Content: "What's the temperature?"},
	}, []service.ToolSpec{
		{Type: "function", Function: service.FunctionSpec{Name: "get_state"}},
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "" {
		t.Errorf("expected empty content, got %q", result.Content)
	}
	if len(result.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(result.ToolCalls))
	}
	if result.ToolCalls[0].Function.Name != "get_state" {
		t.Errorf("tool name = %q, want get_state", result.ToolCalls[0].Function.Name)
	}
	entityID := service.Get[string](result.ToolCalls[0].Function.Arguments, "entity_id")
	if entityID != "sensor.temperature" {
		t.Errorf("entity_id = %q, want sensor.temperature", entityID)
	}
}
