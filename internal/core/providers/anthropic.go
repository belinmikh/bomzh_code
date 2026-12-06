package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// AnthropicProvider talks to the Anthropic Messages API (also Claude via
// third-party gateways that mirror it).
type AnthropicProvider struct {
	model      string
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewAnthropic builds a provider. Empty baseURL defaults to api.anthropic.com.
func NewAnthropic(model, baseURL, apiKey string) *AnthropicProvider {
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	return &AnthropicProvider{
		model:      model,
		baseURL:    baseURL,
		apiKey:     apiKey,
		httpClient: &http.Client{},
	}
}

func (p *AnthropicProvider) Name() string { return "anthropic" }

func (p *AnthropicProvider) Complete(ctx context.Context, req Request) (<-chan Event, error) {
	body := map[string]any{
		"model":       p.model,
		"max_tokens":  req.MaxTokens,
		"stream":      true,
		"temperature": req.Temperature,
		"messages":    buildAnthropicMessages(req),
	}
	if req.System != "" {
		body["system"] = req.System
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(p.baseURL, "/") + "/v1/messages"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		return nil, fmt.Errorf("anthropic: status %d: %s", resp.StatusCode, body)
	}
	ch := make(chan Event)
	go p.stream(resp.Body, ch)
	return ch, nil
}

func buildAnthropicMessages(req Request) []map[string]string {
	msgs := make([]map[string]string, 0, len(req.Messages))
	for _, m := range req.Messages {
		msgs = append(msgs, map[string]string{"role": m.Role, "content": m.Content})
	}
	return msgs
}

// stream reads Anthropic's SSE events: content_block_delta carries text,
// message_stop ends the stream.
func (p *AnthropicProvider) stream(r io.ReadCloser, ch chan<- Event) {
	defer close(ch)
	defer r.Close()
	sc := bufio.NewScanner(r)
	ev := ""
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			ev = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data := strings.TrimPrefix(line, "data: ")
			switch ev {
			case "content_block_delta":
				var payload struct {
					Delta struct {
						Text string `json:"text"`
					} `json:"delta"`
				}
				if err := json.Unmarshal([]byte(data), &payload); err == nil && payload.Delta.Text != "" {
					ch <- Event{Delta: payload.Delta.Text}
				}
			case "message_stop":
				ch <- Event{Done: true}
				return
			}
		}
	}
	if err := sc.Err(); err != nil {
		ch <- Event{Err: err}
		return
	}
	ch <- Event{Done: true}
}
