package searxng_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/searxng"
)

func fakeServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		results := map[string]any{
			"results": []map[string]any{
				{"title": "Golang and Qdrant", "url": "https://example.com/golang-qdrant", "content": "How to use Qdrant with Go."},
				{"title": "Qdrant Go Client", "url": "https://example.com/qdrant-go", "content": "Official Qdrant Go client docs."},
				{"title": "Vector search in Go", "url": "https://example.com/vector-search", "content": "Building vector search with Go."},
			},
		}
		json.NewEncoder(w).Encode(results)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSearchTool(t *testing.T) {
	srv := fakeServer(t)
	tool := searxng.NewSearchTool(searxng.NewClient(srv.URL))

	result := tool.Execute(t.Context(), service.Arguments{"query": "golang qdrant"})
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if !strings.Contains(result.Content, "https://example.com/golang-qdrant") {
		t.Errorf("content missing first result URL: %q", result.Content)
	}
	if !strings.Contains(result.Content, "Golang and Qdrant") {
		t.Errorf("content missing first result title: %q", result.Content)
	}
}

func TestSearchToolLimit(t *testing.T) {
	srv := fakeServer(t)
	tool := searxng.NewSearchTool(searxng.NewClient(srv.URL))

	result := tool.Execute(t.Context(), service.Arguments{
		"query":       "golang qdrant",
		"num_results": float64(1),
	})
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if strings.Contains(result.Content, "https://example.com/qdrant-go") {
		t.Errorf("content should only have 1 result, got second URL: %q", result.Content)
	}
	if !strings.Contains(result.Content, "https://example.com/golang-qdrant") {
		t.Errorf("content missing the one expected result: %q", result.Content)
	}
}

func TestSearchToolEmptyQuery(t *testing.T) {
	srv := fakeServer(t)
	tool := searxng.NewSearchTool(searxng.NewClient(srv.URL))

	result := tool.Execute(t.Context(), service.Arguments{})
	if result.Error == nil {
		t.Fatal("expected error for empty query, got nil")
	}
}
