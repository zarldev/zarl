package wiki

import (
	"context"
	"fmt"
	"strings"

	"github.com/zarldev/zarl/qdrant"
	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/memory"
)

// Collection is the Qdrant collection name for Wikipedia passages.
const Collection = "wikipedia"

// SearchTool searches a local Wikipedia knowledge base via Qdrant.
type SearchTool struct {
	qdrant   *qdrant.Client
	embedder memory.Embedder
}

// NewSearchTool creates a SearchTool.
func NewSearchTool(q *qdrant.Client, e memory.Embedder) *SearchTool {
	return &SearchTool{qdrant: q, embedder: e}
}

func (t *SearchTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "wiki_search",
		Description: "Look up encyclopaedic facts in a local Wikipedia index: history, science, geography, notable people, definitions, concepts. Prefer this over web_search for stable/reference knowledge (\"who was…\", \"what is…\", \"when did…\", \"where is…\") — it's faster, offline, and already curated. Use web_search instead for current events, news, prices, or anything time-sensitive. Phrase the query as a topic or noun-phrase (\"Battle of Clontarf\", \"photosynthesis\", \"Ada Lovelace\") rather than a full question.",
		Parameters: service.Parameters{
			{Name: "query", Type: service.ParamString, Description: "Topic or noun phrase to look up.", Required: true},
			{Name: "num_results", Type: service.ParamInteger, Description: "How many passages to return (default 5, capped at 10).", Required: false},
		},
	}
}

func (t *SearchTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	query := service.Get[string](args, "query")
	if query == "" {
		return service.ToolResult{Error: fmt.Errorf("query is required")}
	}

	limit := 5
	if n := service.Get[float64](args, "num_results"); n > 0 {
		limit = min(int(n), 10)
	}

	vec, err := t.embedder.Embed(ctx, query)
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("embed query: %w", err)}
	}

	results, err := t.qdrant.Search(ctx, qdrant.SearchRequest{
		Collection: Collection,
		Vector:     vec,
		Limit:      limit,
	})
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("search wikipedia: %w", err)}
	}

	if len(results) == 0 {
		return service.ToolResult{Content: "No Wikipedia passages found."}
	}

	var sb strings.Builder
	for i, r := range results {
		title, _ := r.Payload["title"].(string)
		section, _ := r.Payload["section"].(string)
		text, _ := r.Payload["text"].(string)
		fmt.Fprintf(&sb, "%d. [%s > %s] (score: %.2f)\n%s\n", i+1, title, section, r.Score, text)
	}

	return service.ToolResult{Content: strings.TrimRight(sb.String(), "\n")}
}
