package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	"github.com/openai/openai-go/packages/respjson"
	"github.com/openai/openai-go/shared"
)

var (
	_ LLM                 = (*LlamaCppClient)(nil)
	_ StreamingChatClient = (*LlamaCppClient)(nil)
)

// LlamaCppClient talks to a llama-server OpenAI-compatible endpoint.
// It handles vision (images) via OpenAI content parts and delegates
// embeddings to a separate Embedder (typically OpenAIEmbedder).
type LlamaCppClient struct {
	client    *openai.Client
	baseURL   string
	model     string
	embedder  Embedder
	reasoning bool
	template  ChatTemplate
}

// LlamaCppOption customises a LlamaCppClient at construction.
type LlamaCppOption func(*LlamaCppClient)

// WithLlamaCppReasoning enables model reasoning mode. For Gemma-4 this
// prepends `<|think|>` to the system message and flips the
// chat_template_kwargs enable_thinking flag; downstream `SplitThinking`
// in the response parser keeps the reasoning out of Content.
func WithLlamaCppReasoning(v bool) LlamaCppOption {
	return func(c *LlamaCppClient) { c.reasoning = v }
}

// WithLlamaCppTemplate selects the per-model chat template strategy.
// Defaults to Gemma4Template for backwards compatibility with the
// original deployment; override to Qwen3Template (or future
// templates) when the loaded GGUF expects a different shaping.
func WithLlamaCppTemplate(t ChatTemplate) LlamaCppOption {
	return func(c *LlamaCppClient) { c.template = t }
}

// WithLlamaCppHTTPClient injects a custom *http.Client. Two
// LlamaCppClients sharing a llama-server but holding distinct
// *http.Client instances get independent connection pools and request
// state — required when the live conversation and the background task
// runner must not serialize against each other at the Go layer.
func WithLlamaCppHTTPClient(h *http.Client) LlamaCppOption {
	return func(c *LlamaCppClient) {
		client := openai.NewClient(
			option.WithBaseURL(c.baseURL),
			option.WithAPIKey("not-needed"),
			option.WithHTTPClient(h),
		)
		c.client = &client
	}
}

// NewLlamaCppClient creates a client for llama-server.
// baseURL should point to the llama-server (e.g. http://localhost:8081/v1).
func NewLlamaCppClient(baseURL, model string, embedder Embedder, opts ...LlamaCppOption) *LlamaCppClient {
	c := openai.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("not-needed"),
	)
	lc := &LlamaCppClient{
		client:   &c,
		baseURL:  baseURL,
		model:    model,
		embedder: embedder,
		template: Gemma4Template{},
	}
	for _, opt := range opts {
		opt(lc)
	}
	return lc
}

// Chat sends messages to llama-server with vision and tool support.
func (l *LlamaCppClient) Chat(ctx context.Context, messages []Message, tools []ToolSpec) (ChatResult, error) {
	shaped := l.template.ShapeMessages(messages, l.reasoning)
	params := openai.ChatCompletionNewParams{
		Model:    shared.ChatModel(l.model),
		Messages: toLlamaCppMessages(shaped),
		Tools:    toOpenAITools(tools),
	}
	thinkingKwarg := option.WithJSONSet("chat_template_kwargs", l.template.ThinkingKwargs(l.reasoning))

	resp, err := l.client.Chat.Completions.New(ctx, params, thinkingKwarg)
	if err != nil {
		return ChatResult{}, fmt.Errorf("llamacpp chat: %w", err)
	}

	if len(resp.Choices) == 0 {
		return ChatResult{}, fmt.Errorf("llamacpp chat: empty choices")
	}

	msg := resp.Choices[0].Message
	// llama.cpp's default --reasoning-format=deepseek surfaces reasoning in
	// a structured `reasoning_content` field and leaves Content clean. That
	// field isn't in the OpenAI schema so it lands in ExtraFields; read it
	// as the primary source of thinking. For any OpenAI-compatible server
	// that doesn't expose it, fall back to SplitThinking on the content
	// (handles inline <think> tags from older providers).
	thinking := extractReasoningContent(msg.JSON.ExtraFields)
	content := msg.Content
	if thinking == "" {
		content, thinking = SplitThinking(msg.Content)
	}
	result := ChatResult{
		Content:  strings.TrimSpace(content),
		Thinking: thinking,
	}

	for i, tc := range msg.ToolCalls {
		args, err := parseArguments(tc.Function.Arguments)
		if err != nil {
			return ChatResult{}, fmt.Errorf("llamacpp chat: parse tool call %d arguments: %w", i, err)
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

// ChatStream streams incremental deltas from llama-server. Reasoning and
// content are emitted as they arrive so the transport can forward them to
// the UI and (eventually) hand content chunks to TTS on sentence
// boundaries. Tool calls are emitted on the terminal delta — llama-server
// streams tool-call arguments as partial JSON fragments, which we
// accumulate via openai-go's ChatCompletionAccumulator before resolving
// them into Arguments via parseArguments.
//
// The caller must range over the returned channel until it closes.
func (l *LlamaCppClient) ChatStream(ctx context.Context, messages []Message, tools []ToolSpec) <-chan Delta {
	out := make(chan Delta, 16)
	go func() {
		defer close(out)

		shaped := l.template.ShapeMessages(messages, l.reasoning)
		params := openai.ChatCompletionNewParams{
			Model:    shared.ChatModel(l.model),
			Messages: toLlamaCppMessages(shaped),
			Tools:    toOpenAITools(tools),
		}
		thinkingKwarg := option.WithJSONSet("chat_template_kwargs", l.template.ThinkingKwargs(l.reasoning))

		stream := l.client.Chat.Completions.NewStreaming(ctx, params, thinkingKwarg)
		defer func() { _ = stream.Close() }()

		acc := openai.ChatCompletionAccumulator{}
		var contentBuf strings.Builder

		for stream.Next() {
			chunk := stream.Current()
			acc.AddChunk(chunk)
			if len(chunk.Choices) == 0 {
				continue
			}
			delta := chunk.Choices[0].Delta

			if delta.Content != "" {
				contentBuf.WriteString(delta.Content)
				if !sendDelta(ctx, out, Delta{Content: delta.Content}) {
					return
				}
			}
			if r := extractReasoningDelta(delta.JSON.ExtraFields); r != "" {
				if !sendDelta(ctx, out, Delta{Reasoning: r}) {
					return
				}
			}
		}

		if err := stream.Err(); err != nil {
			out <- Delta{Done: true, Err: fmt.Errorf("llamacpp stream: %w", err)}
			return
		}

		toolCalls, err := finalizeToolCalls(acc, contentBuf.String())
		if err != nil {
			out <- Delta{Done: true, Err: err}
			return
		}
		out <- Delta{Done: true, ToolCalls: toolCalls}
	}()
	return out
}

// sendDelta forwards d on out unless ctx is cancelled. Returns false if
// the caller should abandon the stream (context cancelled) — in that case
// a terminal error delta has already been sent.
func sendDelta(ctx context.Context, out chan<- Delta, d Delta) bool {
	select {
	case out <- d:
		return true
	case <-ctx.Done():
		out <- Delta{Done: true, Err: ctx.Err()}
		return false
	}
}

// finalizeToolCalls pulls tool calls out of the accumulated completion.
// Falls back to ParseToolCallsFromText when the accumulator has none —
// some Qwen configurations emit calls as inline `<tool_call>` JSON inside
// content rather than as native tool_calls deltas.
func finalizeToolCalls(acc openai.ChatCompletionAccumulator, content string) ([]ToolCall, error) {
	if len(acc.Choices) == 0 {
		if parsed, _ := ParseToolCallsFromText(content); len(parsed) > 0 {
			return parsed, nil
		}
		return nil, nil
	}
	msg := acc.Choices[0].Message
	if len(msg.ToolCalls) == 0 {
		if parsed, _ := ParseToolCallsFromText(content); len(parsed) > 0 {
			return parsed, nil
		}
		return nil, nil
	}
	out := make([]ToolCall, 0, len(msg.ToolCalls))
	for i, tc := range msg.ToolCalls {
		args, err := parseArguments(tc.Function.Arguments)
		if err != nil {
			return nil, fmt.Errorf("llamacpp stream: parse tool call %d arguments: %w", i, err)
		}
		out = append(out, ToolCall{Function: FunctionCall{
			Name:      tc.Function.Name,
			Arguments: args,
		}})
	}
	return out, nil
}

// Embed delegates to the underlying embedder (e.g. ollama).
func (l *LlamaCppClient) Embed(ctx context.Context, text string) ([]float32, error) {
	return l.embedder.Embed(ctx, text)
}

// toLlamaCppMessages converts internal messages to OpenAI format with vision support.
func toLlamaCppMessages(messages []Message) []openai.ChatCompletionMessageParamUnion {
	toolCallIDs := collectToolCallIDs(messages)

	result := make([]openai.ChatCompletionMessageParamUnion, 0, len(messages))
	toolResultIdx := 0

	for _, m := range messages {
		switch m.Role {
		case "system":
			result = append(result, openai.SystemMessage(m.Content))
		case "user":
			if len(m.Images) > 0 {
				result = append(result, userMessageWithImages(m.Content, m.Images))
			} else {
				result = append(result, openai.UserMessage(m.Content))
			}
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

// userMessageWithImages creates an OpenAI user message with text + base64 images.
func userMessageWithImages(text string, images []string) openai.ChatCompletionMessageParamUnion {
	parts := make([]openai.ChatCompletionContentPartUnionParam, 0, 1+len(images))
	if text != "" {
		parts = append(parts, openai.TextContentPart(text))
	}
	for _, img := range images {
		parts = append(parts, openai.ImageContentPart(openai.ChatCompletionContentPartImageImageURLParam{
			URL:    "data:image/jpeg;base64," + img,
			Detail: "low",
		}))
	}
	return openai.UserMessage(parts)
}

// extractReasoningContent pulls llama.cpp's `reasoning_content` field out
// of a *batched* response's ExtraFields map. Trims surrounding whitespace
// because batched reasoning usually arrives wrapped in a newline and we
// want it clean for display.
//
// For streaming deltas use extractReasoningDelta — trimming per-chunk
// would destroy inter-token spaces (llama-server emits chunks like
// " thinking" whose leading space is the word boundary).
//
// Note: we intentionally don't call f.Valid() — openai-go's apijson marks
// schema-unknown fields as `status=invalid` even when Raw() holds a clean
// string value, so the Valid gate would throw away every provider
// extension. Checking that the key exists and that the raw JSON unmarshals
// to a string is the correct validity signal here.
func extractReasoningContent(extras map[string]respjson.Field) string {
	return strings.TrimSpace(extractReasoningDelta(extras))
}

// extractReasoningDelta pulls a streaming reasoning chunk verbatim. Must
// not trim — the leading/trailing whitespace in a chunk is usually the
// token boundary and removing it produces "Theuserisaskinghow" soup.
func extractReasoningDelta(extras map[string]respjson.Field) string {
	f, ok := extras["reasoning_content"]
	if !ok {
		return ""
	}
	raw := f.Raw()
	if raw == "" || raw == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return ""
	}
	return s
}
