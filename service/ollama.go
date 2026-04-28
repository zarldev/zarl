package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Message is a single message in a conversation.
type Message struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	Images    []string   `json:"images,omitempty"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
}

// ToolCall is a tool invocation requested by the model.
type ToolCall struct {
	Function FunctionCall `json:"function"`
}

// FunctionCall contains the name and arguments of a tool call.
type FunctionCall struct {
	Name      string    `json:"name"`
	Arguments Arguments `json:"arguments"`
}

// ChatResult is the response from an LLM chat call. Thinking is the model's
// internal reasoning, separated from Content so it never leaks into TTS or
// session history. Each provider client parses thinking out of its own wire
// format — Anthropic reads native thinking blocks, ollama/llama.cpp extract
// `<think>…</think>` tags inside their response parsers. Transport and
// task-runner layers treat both fields as already-separated strings.
type ChatResult struct {
	Content   string
	Thinking  string
	ToolCalls []ToolCall
}

var _ LLM = (*OllamaClient)(nil)

// OllamaClient talks to the Ollama /api/chat endpoint and delegates
// embeddings to a separate Embedder (typically OpenAIEmbedder pointed
// at /v1/embeddings on the same Ollama instance).
type OllamaClient struct {
	baseURL   string
	model     string
	embedder  Embedder
	client    *http.Client
	reasoning bool
	template  ChatTemplate
}

// OllamaOption customises an OllamaClient at construction.
type OllamaOption func(*OllamaClient)

// WithOllamaReasoning enables reasoning mode on outgoing chat
// requests. The selected ChatTemplate (default Gemma4Template)
// decides how to signal that to the model (sentinel, kwargs, both).
func WithOllamaReasoning(v bool) OllamaOption {
	return func(c *OllamaClient) { c.reasoning = v }
}

// WithOllamaTemplate selects the per-model chat template strategy.
// Defaults to Gemma4Template — historically the only model path
// that used reasoning through Ollama. Override for any future model
// family served via Ollama's /api/chat endpoint.
func WithOllamaTemplate(t ChatTemplate) OllamaOption {
	return func(c *OllamaClient) { c.template = t }
}

// NewOllamaClient creates a new Ollama API client. The embedder may be
// nil for callers that only need chat (the resulting client will then
// fail any Embed call with a clear error).
func NewOllamaClient(baseURL, model string, embedder Embedder, opts ...OllamaOption) *OllamaClient {
	c := &OllamaClient{
		baseURL:  baseURL,
		model:    model,
		embedder: embedder,
		client: &http.Client{
			Timeout: 120 * time.Second,
		},
		template: Gemma4Template{},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Embed delegates to the injected Embedder so OllamaClient satisfies
// the LLM interface (chat + embed) the same way LlamaCppClient does.
func (o *OllamaClient) Embed(ctx context.Context, text string) ([]float32, error) {
	if o.embedder == nil {
		return nil, fmt.Errorf("ollama client: no embedder configured")
	}
	return o.embedder.Embed(ctx, text)
}

type chatRequest struct {
	Model    string     `json:"model"`
	Messages []Message  `json:"messages"`
	Stream   bool       `json:"stream"`
	Tools    []ToolSpec `json:"tools,omitempty"`
}

type chatResponse struct {
	Message struct {
		Role      string     `json:"role"`
		Content   string     `json:"content"`
		ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	} `json:"message"`
}

// Chat sends messages to Ollama and returns the result.
// Pass nil for tools to make a tool-free call.
func (o *OllamaClient) Chat(ctx context.Context, messages []Message, tools []ToolSpec) (ChatResult, error) {
	messages = o.template.ShapeMessages(messages, o.reasoning)
	body, err := json.Marshal(chatRequest{
		Model:    o.model,
		Messages: messages,
		Stream:   false,
		Tools:    tools,
	})
	if err != nil {
		return ChatResult{}, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return ChatResult{}, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return ChatResult{}, fmt.Errorf("ollama request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ChatResult{}, fmt.Errorf("ollama status %d: %w", resp.StatusCode, ErrOllamaUnavailable)
	}

	var result chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return ChatResult{}, fmt.Errorf("decode response: %w", err)
	}

	content := result.Message.Content
	toolCalls := result.Message.ToolCalls
	if len(toolCalls) == 0 && content != "" {
		if parsed, remaining := ParseToolCallsFromText(content); len(parsed) > 0 {
			toolCalls = parsed
			content = remaining
		}
	}

	// Ollama's wire format has no dedicated thinking channel — models like
	// qwen3/deepseek emit `<think>…</think>` inline. Pull those out here so
	// downstream code always sees clean Content + separate Thinking.
	content, thinking := SplitThinking(content)

	return ChatResult{
		Content:   content,
		Thinking:  thinking,
		ToolCalls: toolCalls,
	}, nil
}
