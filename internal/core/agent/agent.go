// Package agent runs the agent loop: assemble prompt, call the provider,
// parse the streaming response, record the turn.
package agent

import (
	"context"
	"fmt"
	"io"

	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/core/providers"
	"bomzh-kod/internal/core/session"
)

// Agent owns one provider + session and drives the loop.
type Agent struct {
	Provider    providers.Provider
	Session     *session.Session
	MaxTokens   int
	Temperature float64
}

func New(p providers.Provider, system string) *Agent {
	return &Agent{
		Provider:    p,
		Session:     session.New(system),
		MaxTokens:   4096,
		Temperature: 0.2,
	}
}

// Run sends one turn (userText may be empty to continue) and returns the
// decoded response. Raw streamed text is written to out as it arrives.
func (a *Agent) Run(ctx context.Context, userText string, out io.Writer) (protocol.Response, error) {
	if userText != "" {
		a.Session.AddUser(userText)
	}
	req := providers.Request{
		System:      a.Session.System,
		Messages:    a.Session.Messages,
		MaxTokens:   a.MaxTokens,
		Temperature: a.Temperature,
	}
	ch, err := a.Provider.Complete(ctx, req)
	if err != nil {
		return protocol.Response{}, err
	}

	var parser protocol.Parser
	var resp *protocol.Response
	var respErr error
	for ev := range ch {
		if ev.Err != nil {
			respErr = ev.Err
			continue
		}
		if ev.Delta != "" {
			fmt.Fprint(out, ev.Delta)
			for _, raw := range parser.Feed([]byte(ev.Delta)) {
				if resp == nil {
					r, err := a.finish(raw)
					if err != nil {
						respErr = err
					} else {
						resp = &r
					}
				}
			}
		}
	}
	if resp != nil {
		return *resp, nil
	}
	if respErr != nil {
		return protocol.Response{}, respErr
	}
	return protocol.Response{}, fmt.Errorf("agent: model returned no valid JSON response")
}

// finish decodes the raw JSON, records it as the assistant turn, returns it.
func (a *Agent) finish(raw []byte) (protocol.Response, error) {
	r, err := protocol.Decode(raw)
	if err != nil {
		return r, err
	}
	a.Session.AddAssistant(string(raw))
	return r, nil
}
