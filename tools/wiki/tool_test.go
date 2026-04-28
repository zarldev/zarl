package wiki_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zarldev/zarl/qdrant"
	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/wiki"
)

// fakeEmbedder returns a zero 768-dim vector.
type fakeEmbedder struct{}

func (f *fakeEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	return make([]float32, 768), nil
}

// newFakeQdrantServer returns an httptest.Server that serves one Wikipedia result on search.
func newFakeQdrantServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/points/search") {
			result := map[string]any{
				"result": []map[string]any{
					{
						"id":    "1",
						"score": float32(0.92),
						"payload": map[string]any{
							"title":   "Go (programming language)",
							"section": "History",
							"text":    "Go was designed at Google in 2007.",
						},
						"vector": []float32{},
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(result)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestWikiSearchTool(t *testing.T) {
	srv := newFakeQdrantServer(t)
	q := qdrant.NewClient(srv.URL)
	e := &fakeEmbedder{}

	tool := wiki.NewSearchTool(q, e)

	result := tool.Execute(t.Context(), service.Arguments{"query": "Go programming language"})
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if !strings.Contains(result.Content, "Go (programming language)") {
		t.Errorf("content %q should contain article title", result.Content)
	}
	if !strings.Contains(result.Content, "Go was designed at Google in 2007.") {
		t.Errorf("content %q should contain article text", result.Content)
	}
}

func TestWikiSearchToolEmptyQuery(t *testing.T) {
	srv := newFakeQdrantServer(t)
	q := qdrant.NewClient(srv.URL)
	e := &fakeEmbedder{}

	tool := wiki.NewSearchTool(q, e)

	result := tool.Execute(t.Context(), service.Arguments{})
	if result.Error == nil {
		t.Fatal("expected error for empty query")
	}
}
