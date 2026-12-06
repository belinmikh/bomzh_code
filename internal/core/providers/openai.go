package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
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
	if len(req.Tools) > 0 {
		body["tools"] = buildOpenAITools(req.Tools)
		body["tool_choice"] = "auto"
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

// buildOpenAITools renders native tool specs in Chat Completions form.
func buildOpenAITools(specs []ToolSpec) []map[string]any {
	tools := make([]map[string]any, 0, len(specs))
	for _, s := range specs {
		tools = append(tools, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        s.Name,
				"description": s.Desc,
				"parameters":  parseSchema(s.Schema),
			},
		})
	}
	return tools
}

// parseSchema decodes a JSON Schema string; invalid input falls back to an
// empty object schema. Shared by the OpenAI and Anthropic encoders.
func parseSchema(schema string) any {
	var v any
	if err := json.Unmarshal([]byte(schema), &v); err != nil || v == nil {
		return map[string]any{"type": "object"}
	}
	return v
}

// buildOpenAIMessages renders the conversation, including native tool calls
// and tool results when present.
func buildOpenAIMessages(req Request) []map[string]any {
	msgs := make([]map[string]any, 0, len(req.Messages)+1)
	if req.System != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": req.System})
	}
	for _, m := range req.Messages {
		msg := map[string]any{"role": m.Role, "content": m.Content}
		switch {
		case m.ToolCallID != "":
			msg = map[string]any{
				"role":         "tool",
				"tool_call_id": m.ToolCallID,
				"content":      m.Content,
			}
		case len(m.ToolCalls) > 0:
			calls := make([]map[string]any, 0, len(m.ToolCalls))
			for _, c := range m.ToolCalls {
				calls = append(calls, map[string]any{
					"id":   c.ID,
					"type": "function",
					"function": map[string]any{
						"name":      c.Name,
						"arguments": c.Args,
					},
				})
			}
			msg["tool_calls"] = calls
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

// openAIToolCall accumulates one streamed tool call across SSE chunks.
type openAIToolCall struct {
	id   string
	name string
	args strings.Builder
}

// stream reads an SSE body and emits text deltas, completed native tool
// calls, then a Done event.
func (p *OpenAIProvider) stream(r io.ReadCloser, ch chan<- Event) {
	defer close(ch)
	defer r.Close()

	calls := map[int]*openAIToolCall{}
	var order []int
	emitCalls := func() {
		sort.Ints(order)
		for _, idx := range order {
			c := calls[idx]
			if c == nil || c.name == "" {
				continue
			}
			args := c.args.String()
			if args == "" {
				args = "{}"
			}
			ch <- Event{ToolCall: &ToolCall{ID: c.id, Name: c.name, Args: args}}
		}
	}

	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			emitCalls()
			ch <- Event{Done: true}
			return
		}
		var payload struct {
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Delta        struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &payload); err != nil {
			ch <- Event{Err: err}
			return
		}
		if len(payload.Choices) == 0 {
			continue
		}
		choice := payload.Choices[0]
		if choice.Delta.Content != "" {
			ch <- Event{Delta: choice.Delta.Content}
		}
		for _, d := range choice.Delta.ToolCalls {
			c := calls[d.Index]
			if c == nil {
				c = &openAIToolCall{}
				calls[d.Index] = c
				order = append(order, d.Index)
			}
			if d.ID != "" {
				c.id = d.ID
			}
			if d.Function.Name != "" {
				c.name = d.Function.Name
			}
			c.args.WriteString(d.Function.Arguments)
		}
		if choice.FinishReason == "tool_calls" {
			emitCalls()
			ch <- Event{Done: true}
			return
		}
	}
	if err := sc.Err(); err != nil {
		ch <- Event{Err: err}
		return
	}
	emitCalls()
	ch <- Event{Done: true}
}
