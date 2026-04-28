package taskrunner

import (
	"context"
	"fmt"

	"github.com/zarldev/zarl/service"
)

// SensorProposalStore persists sensor proposals. The admin panel reads from
// the same store to surface them for human review. Each Kind has its own
// constructor because the column subsets differ: poll carries tool+args+
// interval, hass_state is entity-only, mcp_notification repurposes
// tool_name/entity_id as provider/method.
type SensorProposalStore interface {
	CreatePollProposal(ctx context.Context, toolName string, args service.Arguments, intervalSeconds int, rationale string) (id string, err error)
	CreateHassStateProposal(ctx context.Context, entityID, rationale string) (id string, err error)
	CreateMcpNotificationProposal(ctx context.Context, provider, method, rationale string) (id string, err error)
}

// ProposeSensorTool lets the agent suggest that a registered tool should be
// polled periodically, with the result broadcast as a sensor observation.
// Proposals are inert until a human approves them via the admin UI (or SQL).
type ProposeSensorTool struct {
	store    SensorProposalStore
	registry *service.Registry
}

func NewProposeSensorTool(store SensorProposalStore, registry *service.Registry) *ProposeSensorTool {
	return &ProposeSensorTool{store: store, registry: registry}
}

func (t *ProposeSensorTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "propose_sensor",
		Description: "Propose that one of your existing tools be invoked periodically so changes are surfaced to the user without them asking. Use this when the user expresses an ongoing interest (e.g. 'keep an eye on the front door', 'let me know when the battery drops', 'tell me when there's news about X'). Pick an appropriate tool, realistic arguments, and an interval proportional to how often the value can meaningfully change (seconds for door sensors, minutes for prices, hours for weather). Proposals are inert until a human approves them.",
		Parameters: service.Parameters{
			{Name: "tool_name", Type: service.ParamString, Description: "Exact name of a registered tool to invoke each tick (e.g. ha_get_state, web_search).", Required: true},
			{Name: "interval_seconds", Type: service.ParamInteger, Description: "How often to poll, in seconds. Minimum 30; prefer 300+ for external APIs to avoid rate limits.", Required: true},
			{Name: "rationale", Type: service.ParamString, Description: "Why this sensor is useful — the prompt the user gave or the pattern you inferred.", Required: true},
		},
		// ToolArgs is intentionally a free-form JSON blob; we decode it from
		// the raw arguments passed to Execute rather than via the Parameters
		// surface so nested objects survive without a schema.
		RawSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"tool_name":        map[string]any{"type": "string"},
				"tool_args":        map[string]any{"type": "object", "description": "Arguments to pass to the tool on each poll. Shape depends on the tool.", "additionalProperties": true},
				"interval_seconds": map[string]any{"type": "integer", "minimum": 30},
				"rationale":        map[string]any{"type": "string"},
			},
			"required": []string{"tool_name", "interval_seconds", "rationale"},
		},
	}
}

func (t *ProposeSensorTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	toolName := service.Get[string](args, "tool_name")
	rationale := service.Get[string](args, "rationale")

	interval := int(service.Get[float64](args, "interval_seconds"))
	if interval == 0 {
		// Some LLMs pass integers as int, not float; pick whichever lands.
		if n, ok := args["interval_seconds"].(int); ok {
			interval = n
		}
	}

	toolArgsRaw, _ := args["tool_args"].(map[string]any)
	toolArgs := service.Arguments(toolArgsRaw)

	switch {
	case toolName == "":
		return service.ToolResult{Error: fmt.Errorf("tool_name is required")}
	case interval < 30:
		return service.ToolResult{Error: fmt.Errorf("interval_seconds must be at least 30 (got %d)", interval)}
	case rationale == "":
		return service.ToolResult{Error: fmt.Errorf("rationale is required")}
	}

	if t.registry != nil {
		if _, ok := t.registry.Get(toolName); !ok {
			return service.ToolResult{Error: fmt.Errorf("tool %q is not registered — pick a tool that exists in your current tool list", toolName)}
		}
	}

	// The agent's propose_sensor tool only creates poll-kind proposals.
	// Reactive kinds (hass_state, mcp_notification) are created by the
	// sensor subsystem itself when it detects relevant event streams.
	id, err := t.store.CreatePollProposal(ctx, toolName, toolArgs, interval, rationale)
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("create sensor proposal: %w", err)}
	}
	return service.ToolResult{Content: fmt.Sprintf("Sensor proposal %s queued for human approval (tool=%q, interval=%ds).", id, toolName, interval)}
}
