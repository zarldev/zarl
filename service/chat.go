package service

import "context"

// ChatClient is the interface for LLM chat providers.
type ChatClient interface {
	Chat(ctx context.Context, messages []Message, tools []ToolSpec) (ChatResult, error)
}

// Embedder converts text to a vector embedding.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

// LLM combines chat and embedding capabilities.
// Consumers that need both (e.g. the conversation server) depend on this.
type LLM interface {
	ChatClient
	Embedder
}

// Delta is one increment of a streamed LLM response. Non-terminal deltas
// carry at most one of Reasoning or Content (whichever the server just
// emitted). The terminal delta (Done=true) carries the final resolved
// ToolCalls and, if the stream aborted, a non-nil Err. A terminal delta
// always arrives and the channel always closes after it.
type Delta struct {
	Reasoning string
	Content   string
	ToolCalls []ToolCall
	Done      bool
	Err       error
}

// StreamingChatClient streams an LLM response incrementally. The returned
// channel yields Deltas until a terminal Delta{Done: true} is sent, after
// which it closes. Consumers should range over the channel and handle
// d.Err on terminal deltas.
//
// Not every provider needs to support streaming — callers that want a
// batched response continue to use ChatClient.Chat. Conversation paths
// sensitive to time-to-first-speech prefer ChatStream.
type StreamingChatClient interface {
	ChatStream(ctx context.Context, messages []Message, tools []ToolSpec) <-chan Delta
}
