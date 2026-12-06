// Package providers defines the provider-agnostic interface every model
// backend implements.
package providers

import "context"

// Message is one turn in the conversation.
type Message struct {
	Role    string `json:"role"` // system | user | assistant
	Content string `json:"content"`
}

// Request is a provider-agnostic completion request.
type Request struct {
	System      string
	Messages    []Message
	MaxTokens   int
	Temperature float64
	Stop        []string
}

// Event is one streaming event. Exactly one field is meaningful per event.
type Event struct {
	Delta string // incremental text (streaming)
	Done  bool   // final event of the stream
	Err   error  // terminal error
}

// Provider talks to a model backend. Complete returns a channel of events;
// the channel is always closed by the provider.
type Provider interface {
	Complete(ctx context.Context, req Request) (<-chan Event, error)
	Name() string
}
