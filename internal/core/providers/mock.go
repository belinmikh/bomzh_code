package providers

import (
	"context"
	"encoding/json"
)

// MockProvider needs no network and echoes the last user message as a "say"
// response. It streams the JSON in small chunks so the parser is exercised
// end to end. Used for tests and the offline demo.
type MockProvider struct{}

func NewMock() *MockProvider { return &MockProvider{} }

func (m *MockProvider) Name() string { return "mock" }

func (m *MockProvider) Complete(ctx context.Context, req Request) (<-chan Event, error) {
	last := ""
	for _, msg := range req.Messages {
		if msg.Role == "user" {
			last = msg.Content
		}
	}
	b, err := json.Marshal(map[string]string{"a": "say", "t": "echo: " + last})
	if err != nil {
		return nil, err
	}
	script := string(b)
	ch := make(chan Event)
	go func() {
		defer close(ch)
		for i := 0; i < len(script); i += 3 {
			end := i + 3
			if end > len(script) {
				end = len(script)
			}
			select {
			case ch <- Event{Delta: script[i:end]}:
			case <-ctx.Done():
				ch <- Event{Err: ctx.Err()}
				return
			}
		}
		ch <- Event{Done: true}
	}()
	return ch, nil
}
