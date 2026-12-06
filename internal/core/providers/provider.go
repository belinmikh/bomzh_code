// Package providers defines the provider-agnostic interface every model
// backend implements.
package providers

import "context"

// ToolCall is a native tool invocation requested by the model.
type ToolCall struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Args string `json:"args"` // raw JSON object of arguments
}

// ToolSpec is a native tool schema for providers with tool calling.
type ToolSpec struct {
	Name   string // dotted tool name, e.g. "fs.read"
	Desc   string
	Schema string // JSON Schema of the arguments object, as a JSON string
}

// Message is one turn in the conversation.
type Message struct {
	Role       string     `json:"role"`                  // system | user | assistant | tool
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`   // assistant: calls it made
	ToolCallID string     `json:"tool_call_id,omitempty"` // tool: result for this call
}

// Request is a provider-agnostic completion request.
type Request struct {
	System      string
	Messages    []Message
	Tools       []ToolSpec // empty => JSON protocol, no native tools
	MaxTokens   int
	Temperature float64
	Stop        []string
}

// Event is one streaming event. Exactly one field is meaningful per event.
type Event struct {
	Delta    string    // incremental text (streaming)
	ToolCall *ToolCall // emitted once per completed native tool call
	Done     bool      // final event of the stream
	Err      error     // terminal error
}

// Provider talks to a model backend. Complete returns a channel of events;
// the channel is always closed by the provider.
type Provider interface {
	Complete(ctx context.Context, req Request) (<-chan Event, error)
	Name() string
}
