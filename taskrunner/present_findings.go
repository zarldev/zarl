package taskrunner

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/zarldev/zarl/service"
)

// PresentFindingsTool lets a background task push a rich, visual summary of
// findings (ranked links, videos, articles) to the user's frontend. Parallels
// render_chart — the structured payload is rendered as a floating panel in the
// immersive UI; the tool call is the entire display mechanism.
type PresentFindingsTool struct {
	notifications *service.NotificationStore
}

func NewPresentFindingsTool(notifications *service.NotificationStore) *PresentFindingsTool {
	return &PresentFindingsTool{notifications: notifications}
}

func (t *PresentFindingsTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "present_findings",
		Description: "Display a ranked list of links, videos, or articles as a floating panel in the user's UI. Use this whenever a research task produces concrete URLs the user should see (e.g. Boiler Room sets, product pages, articles). The panel appears automatically — do NOT paste the same URLs into your text reply. Keep report_progress for prose observations; use present_findings for the actual links. Each item must have a title and url; summary is a short 1-2 sentence blurb.",
		RawSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"title": map[string]any{"type": "string", "description": "Panel heading (e.g. 'Recent Boiler Room sets')"},
				"items": map[string]any{
					"type":        "array",
					"description": "Ranked list of findings, best first",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"title":   map[string]any{"type": "string"},
							"url":     map[string]any{"type": "string"},
							"summary": map[string]any{"type": "string", "description": "1-2 sentence blurb"},
							"source":  map[string]any{"type": "string", "description": "Optional source name (youtube, soundcloud, nytimes, etc.)"},
						},
						"required": []string{"title", "url"},
					},
				},
			},
			"required": []string{"title", "items"},
		},
	}
}

type findingItem struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Summary string `json:"summary,omitempty"`
	Source  string `json:"source,omitempty"`
}

type findingsSpec struct {
	Title string        `json:"title"`
	Items []findingItem `json:"items"`
}

func (t *PresentFindingsTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	sessionID := service.SessionIDFromCtx(ctx)
	if sessionID == "" {
		return service.ToolResult{Error: fmt.Errorf("present_findings: no session in context")}
	}

	raw, err := json.Marshal(args)
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("marshal args: %w", err)}
	}
	var spec findingsSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return service.ToolResult{Error: fmt.Errorf("decode findings spec: %w", err)}
	}
	if spec.Title == "" || len(spec.Items) == 0 {
		return service.ToolResult{Error: fmt.Errorf("title and at least one item are required")}
	}
	for i, it := range spec.Items {
		if it.Title == "" || it.URL == "" {
			return service.ToolResult{Error: fmt.Errorf("item %d: title and url are required", i)}
		}
	}

	payload, err := json.Marshal(spec)
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("marshal findings spec: %w", err)}
	}

	t.notifications.Push(service.Notification{
		SessionID: sessionID,
		ToolName:  "findings",
		Content:   string(payload),
		Broadcast: true,
	})

	return service.ToolResult{
		Content: fmt.Sprintf("Presented %d findings under %q in the UI.", len(spec.Items), spec.Title),
	}
}
