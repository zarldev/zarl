package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

var _ ChatClient = (*AnthropicClient)(nil)

// AnthropicOption configures an AnthropicClient.
type AnthropicOption func(*anthropicConfig)

type anthropicConfig struct {
	baseURL string
}

// WithAnthropicBaseURL overrides the Anthropic API base URL (used in tests).
func WithAnthropicBaseURL(url string) AnthropicOption {
	return func(c *anthropicConfig) {
		c.baseURL = url
	}
}

// AnthropicClient talks to the Anthropic Messages API.
type AnthropicClient struct {
	client *anthropic.Client
	model  string
}

// NewAnthropicClient creates an Anthropic client.
func NewAnthropicClient(apiKey, model string, opts ...AnthropicOption) *AnthropicClient {
	cfg := &anthropicConfig{}
	for _, o := range opts {
		o(cfg)
	}

	sdkOpts := []option.RequestOption{
		option.WithAPIKey(apiKey),
	}
	if cfg.baseURL != "" {
		sdkOpts = append(sdkOpts, option.WithBaseURL(cfg.baseURL))
	}

	c := anthropic.NewClient(sdkOpts...)
	return &AnthropicClient{client: &c, model: model}
}

// Chat sends messages to the Anthropic Messages API and returns the result.
func (a *AnthropicClient) Chat(ctx context.Context, messages []Message, tools []ToolSpec) (ChatResult, error) {
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(a.model),
		MaxTokens: 4096,
		Messages:  toAnthropicMessages(messages),
		Tools:     toAnthropicToolUnions(tools),
	}

	if len(messages) > 0 && messages[0].Role == "system" {
		params.System = []anthropic.TextBlockParam{
			{Text: messages[0].Content},
		}
	}

	resp, err := a.client.Messages.New(ctx, params)
	if err != nil {
		return ChatResult{}, fmt.Errorf("anthropic chat: %w", err)
	}

	// Anthropic returns content as a typed block array. Thinking lives on
	// its own `thinking` block (from extended thinking) — we read it into
	// ChatResult.Thinking and never let it concat into Content, so no
	// downstream regex is needed.
	var result ChatResult
	var thinking []string
	for i, block := range resp.Content {
		switch block.Type {
		case "text":
			result.Content += block.Text
		case "thinking":
			if t := block.AsThinking().Thinking; t != "" {
				thinking = append(thinking, t)
			}
		case "tool_use":
			tu := block.AsToolUse()
			args, err := parseAnthropicArguments(tu.Input)
			if err != nil {
				return ChatResult{}, fmt.Errorf("anthropic chat: parse tool call %d arguments: %w", i, err)
			}
			result.ToolCalls = append(result.ToolCalls, ToolCall{
				Function: FunctionCall{
					Name:      tu.Name,
					Arguments: args,
				},
			})
		}
	}
	if len(thinking) > 0 {
		result.Thinking = strings.Join(thinking, "\n\n")
	}

	if len(result.ToolCalls) == 0 && result.Content != "" {
		if parsed, remaining := ParseToolCallsFromText(result.Content); len(parsed) > 0 {
			result.ToolCalls = parsed
			result.Content = remaining
		}
	}

	return result, nil
}

func toAnthropicMessages(messages []Message) []anthropic.MessageParam {
	// Skip system message if it's the first one — it's handled as a top-level param.
	start := 0
	if len(messages) > 0 && messages[0].Role == "system" {
		start = 1
	}

	// First pass: collect tool call IDs from assistant messages.
	toolCallIDs := collectAnthropicToolCallIDs(messages[start:])

	result := make([]anthropic.MessageParam, 0, len(messages)-start)
	toolResultIdx := 0

	for _, m := range messages[start:] {
		switch m.Role {
		case "user":
			result = append(result, anthropic.NewUserMessage(
				anthropic.NewTextBlock(m.Content),
			))
		case "assistant":
			result = append(result, toAnthropicAssistantMessage(m))
		case "tool":
			id := ""
			if toolResultIdx < len(toolCallIDs) {
				id = toolCallIDs[toolResultIdx]
				toolResultIdx++
			}
			result = append(result, anthropic.NewUserMessage(
				anthropic.NewToolResultBlock(id, m.Content, false),
			))
		default:
			result = append(result, anthropic.NewUserMessage(
				anthropic.NewTextBlock(m.Content),
			))
		}
	}

	return result
}

func collectAnthropicToolCallIDs(messages []Message) []string {
	var ids []string
	for _, m := range messages {
		if m.Role != "assistant" || len(m.ToolCalls) == 0 {
			continue
		}
		for i, tc := range m.ToolCalls {
			ids = append(ids, anthropicToolUseID(tc.Function.Name, i))
		}
	}
	return ids
}

// anthropicToolUseID produces a stable tool use ID for an Anthropic tool call.
func anthropicToolUseID(name string, index int) string {
	return fmt.Sprintf("toolu_%s_%d", name, index)
}

func toAnthropicAssistantMessage(m Message) anthropic.MessageParam {
	var blocks []anthropic.ContentBlockParamUnion
	if m.Content != "" {
		blocks = append(blocks, anthropic.NewTextBlock(m.Content))
	}
	for i, tc := range m.ToolCalls {
		argsMap := map[string]any(tc.Function.Arguments)
		blocks = append(blocks, anthropic.NewToolUseBlock(
			anthropicToolUseID(tc.Function.Name, i),
			argsMap,
			tc.Function.Name,
		))
	}
	return anthropic.NewAssistantMessage(blocks...)
}

func toAnthropicToolUnions(specs []ToolSpec) []anthropic.ToolUnionParam {
	if len(specs) == 0 {
		return nil
	}
	tools := make([]anthropic.ToolUnionParam, len(specs))
	for i, s := range specs {
		schema := anthropic.ToolInputSchemaParam{
			Properties: s.Function.Parameters["properties"],
		}
		if required, ok := s.Function.Parameters["required"].([]string); ok {
			schema.Required = required
		}
		tool := anthropic.ToolParam{
			Name:        s.Function.Name,
			Description: anthropic.String(s.Function.Description),
			InputSchema: schema,
		}
		tools[i] = anthropic.ToolUnionParam{OfTool: &tool}
	}
	return tools
}

// parseAnthropicArguments unmarshals a json.RawMessage tool input into Arguments.
func parseAnthropicArguments(raw json.RawMessage) (Arguments, error) {
	if len(raw) == 0 {
		return Arguments{}, nil
	}
	var args Arguments
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, fmt.Errorf("unmarshal arguments: %w", err)
	}
	return args, nil
}
