package searxng

import (
	"context"
	"fmt"
	"strings"

	"github.com/zarldev/zarl/service"
)

const (
	defaultNumResults = 5
	maxNumResults     = 10
)

// SearchTool implements service.Tool for web search via SearXNG.
type SearchTool struct {
	client *Client
}

// NewSearchTool creates a SearchTool backed by the given client.
func NewSearchTool(client *Client) *SearchTool {
	return &SearchTool{client: client}
}

func (t *SearchTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "web_search",
		Description: "Search the live web (via SearXNG) for current, time-sensitive, or local information: news, prices, sports scores, weather, recent releases, company facts, anything that changes. Also the right call when the user asks \"look up…\", \"search for…\", \"what's the latest on…\", or names a site/product you don't know. Prefer wiki_search for stable encyclopaedic facts; prefer search_youtube when the user wants videos. Returns title + URL + snippet for each hit — cite URLs in your reply when relevant.",
		Parameters: service.Parameters{
			{Name: "query", Type: service.ParamString, Description: "Search terms. Short, keyword-style queries beat full sentences.", Required: true},
			{Name: "num_results", Type: service.ParamInteger, Description: "How many results to return (default 5, capped at 10).", Required: false},
		},
	}
}

func (t *SearchTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	query := service.Get[string](args, "query")
	if query == "" {
		return service.ToolResult{Error: fmt.Errorf("query is required")}
	}

	limit := defaultNumResults
	if n := int(service.Get[float64](args, "num_results")); n > 0 {
		limit = n
	}
	if limit > maxNumResults {
		limit = maxNumResults
	}

	results, err := t.client.Search(ctx, query, limit)
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("web search: %w", err)}
	}

	if len(results) == 0 {
		return service.ToolResult{Content: "No results found."}
	}

	var sb strings.Builder
	for i, r := range results {
		fmt.Fprintf(&sb, "%d. %s\n   %s\n   %s\n\n", i+1, r.Title, r.URL, r.Content)
	}
	return service.ToolResult{Content: strings.TrimRight(sb.String(), "\n")}
}
