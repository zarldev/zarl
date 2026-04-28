package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	"github.com/openai/openai-go/shared"
)

var _ ChatClient = (*OpenAIClient)(nil)

// OpenAIClient talks to any OpenAI-compatible chat completions endpoint.
type OpenAIClient struct {
	client *openai.Client
	model  string
}

// NewOpenAIClient creates an OpenAI-compatible client.
// baseURL can point to OpenAI, Groq, Together, Fireworks, etc.
func NewOpenAIClient(baseURL, apiKey, model string) *OpenAIClient {
	c := openai.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey(apiKey),
	)
	return &OpenAIClient{client: &c, model: model}
}

// Chat sends messages to the OpenAI-compatible endpoint and returns the result.
func (o *OpenAIClient) Chat(ctx context.Context, messages []Message, tools []ToolSpec) (ChatResult, error) {
	params := openai.ChatCompletionNewParams{
		Model:    shared.ChatModel(o.model),
		Messages: toOpenAIMessages(messages),
		Tools:    toOpenAITools(tools),
	}

	resp, err := o.client.Chat.Completions.New(ctx, params)
	if err != nil {
		return ChatResult{}, fmt.Errorf("openai chat: %w", err)
	}

	if len(resp.Choices) == 0 {
		return ChatResult{}, fmt.Errorf("openai chat: empty choices")
	}

	msg := resp.Choices[0].Message
	// OpenAI-compatible endpoints don't have a dedicated reasoning channel
	// (reasoning tokens from o1 aren't exposed). Models hosted via
	// pass-through backends — Groq, Together, local deepseek, etc. — may
	// inline <think> tags. SplitThinking handles that at the wire boundary.
	content, thinking := SplitThinking(msg.Content)
	result := ChatResult{
		Content:  content,
		Thinking: thinking,
	}

	for i, tc := range msg.ToolCalls {
		args, err := parseArguments(tc.Function.Arguments)
		if err != nil {
			return ChatResult{}, fmt.Errorf("openai chat: parse tool call %d arguments: %w", i, err)
		}
		result.ToolCalls = append(result.ToolCalls, ToolCall{
			Function: FunctionCall{
				Name:      tc.Function.Name,
				Arguments: args,
			},
		})
	}

	if len(result.ToolCalls) == 0 && result.Content != "" {
		if parsed, remaining := ParseToolCallsFromText(result.Content); len(parsed) > 0 {
			result.ToolCalls = parsed
			result.Content = remaining
		}
	}

	return result, nil
}

func toOpenAIMessages(messages []Message) []openai.ChatCompletionMessageParamUnion {
	// First pass: collect tool call IDs from assistant messages so we can match
	// them to subsequent tool result messages.
	toolCallIDs := collectToolCallIDs(messages)

	result := make([]openai.ChatCompletionMessageParamUnion, 0, len(messages))
	toolResultIdx := 0

	for _, m := range messages {
		switch m.Role {
		case "system":
			result = append(result, openai.SystemMessage(m.Content))
		case "user":
			result = append(result, openai.UserMessage(m.Content))
		case "assistant":
			if m.Content == "" && len(m.ToolCalls) == 0 {
				continue
			}
			result = append(result, toAssistantMessage(m))
		case "tool":
			id := ""
			if toolResultIdx < len(toolCallIDs) {
				id = toolCallIDs[toolResultIdx]
				toolResultIdx++
			}
			result = append(result, openai.ToolMessage(m.Content, id))
		default:
			result = append(result, openai.UserMessage(m.Content))
		}
	}

	return result
}

// collectToolCallIDs walks messages and returns tool_call_id values in the
// order that tool result messages will reference them. Each assistant message
// with tool calls contributes one ID per call, in order.
func collectToolCallIDs(messages []Message) []string {
	var ids []string
	for _, m := range messages {
		if m.Role != "assistant" || len(m.ToolCalls) == 0 {
			continue
		}
		for i, tc := range m.ToolCalls {
			ids = append(ids, deterministicToolCallID(tc.Function.Name, i))
		}
	}
	return ids
}

// deterministicToolCallID produces a stable ID for a tool call from its name
// and position index, since our internal ToolCall type has no ID field.
func deterministicToolCallID(name string, index int) string {
	return fmt.Sprintf("call_%s_%d", name, index)
}

func toAssistantMessage(m Message) openai.ChatCompletionMessageParamUnion {
	asst := openai.ChatCompletionAssistantMessageParam{}
	if m.Content != "" {
		asst.Content = openai.ChatCompletionAssistantMessageParamContentUnion{
			OfString: openai.String(m.Content),
		}
	}
	for i, tc := range m.ToolCalls {
		argsJSON, _ := json.Marshal(tc.Function.Arguments)
		asst.ToolCalls = append(asst.ToolCalls, openai.ChatCompletionMessageToolCallParam{
			ID: deterministicToolCallID(tc.Function.Name, i),
			Function: openai.ChatCompletionMessageToolCallFunctionParam{
				Name:      tc.Function.Name,
				Arguments: string(argsJSON),
			},
		})
	}
	return openai.ChatCompletionMessageParamUnion{OfAssistant: &asst}
}

func toOpenAITools(specs []ToolSpec) []openai.ChatCompletionToolParam {
	if len(specs) == 0 {
		return nil
	}
	tools := make([]openai.ChatCompletionToolParam, len(specs))
	for i, s := range specs {
		tools[i] = openai.ChatCompletionToolParam{
			Function: shared.FunctionDefinitionParam{
				Name:        s.Function.Name,
				Description: openai.String(s.Function.Description),
				Parameters:  shared.FunctionParameters(s.Function.Parameters),
			},
		}
	}
	return tools
}

// parseArguments unmarshals the JSON string arguments from an OpenAI tool call
// into an Arguments map.
func parseArguments(raw string) (Arguments, error) {
	if raw == "" {
		return Arguments{}, nil
	}
	var args Arguments
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return nil, fmt.Errorf("unmarshal arguments %q: %w", raw, err)
	}
	return args, nil
}
