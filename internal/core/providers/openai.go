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

// OpenAIProvider talks to any OpenAI-compatible Chat Completions endpoint:
// OpenAI, OpenRouter, Groq, DeepSeek, Together, vLLM, LM Studio, llama.cpp
// server, Ollama, and so on. Only the base URL differs.
type OpenAIProvider struct {
	model      string
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewOpenAI builds a provider. Empty baseURL defaults to api.openai.com/v1.
func NewOpenAI(model, baseURL, apiKey string) *OpenAIProvider {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	return &OpenAIProvider{
		model:      model,
		baseURL:    baseURL,
		apiKey:     apiKey,
		httpClient: &http.Client{},
	}
}

func (p *OpenAIProvider) Name() string { return "openai" }

func (p *OpenAIProvider) Complete(ctx context.Context, req Request) (<-chan Event, error) {
	body := map[string]any{
		"model":       p.model,
		"messages":    buildOpenAIMessages(req),
		"stream":      true,
		"max_tokens":  req.MaxTokens,
		"temperature": req.Temperature,
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(p.baseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		return nil, fmt.Errorf("openai: status %d: %s", resp.StatusCode, body)
	}
	ch := make(chan Event)
	go p.stream(resp.Body, ch)
	return ch, nil
}

func buildOpenAIMessages(req Request) []map[string]string {
	msgs := make([]map[string]string, 0, len(req.Messages)+1)
	if req.System != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": req.System})
	}
	for _, m := range req.Messages {
		msgs = append(msgs, map[string]string{"role": m.Role, "content": m.Content})
	}
	return msgs
}

// stream reads an SSE body and emits text deltas then a Done event.
func (p *OpenAIProvider) stream(r io.ReadCloser, ch chan<- Event) {
	defer close(ch)
	defer r.Close()
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			ch <- Event{Done: true}
			return
		}
		var payload struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &payload); err != nil {
			ch <- Event{Err: err}
			return
		}
		if len(payload.Choices) > 0 && payload.Choices[0].Delta.Content != "" {
			ch <- Event{Delta: payload.Choices[0].Delta.Content}
		}
	}
	if err := sc.Err(); err != nil {
		ch <- Event{Err: err}
		return
	}
	ch <- Event{Done: true}
}
