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
		// Cache the stable prefix (system prompt + tool list) server-side.
		body["system"] = []map[string]any{{
			"type":          "text",
			"text":          req.System,
			"cache_control": map[string]string{"type": "ephemeral"},
		}}
	}
	if len(req.Tools) > 0 {
		body["tools"] = buildAnthropicTools(req.Tools)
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

// buildAnthropicTools renders native tool specs in Messages API form.
func buildAnthropicTools(specs []ToolSpec) []map[string]any {
	tools := make([]map[string]any, 0, len(specs))
	for _, s := range specs {
		tools = append(tools, map[string]any{
			"name":         s.Name,
			"description":  s.Desc,
			"input_schema": parseSchema(s.Schema),
		})
	}
	return tools
}

// parseArgs decodes a raw tool-argument object; invalid input falls back to {}.
func parseArgs(raw string) any {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil || v == nil {
		return map[string]any{}
	}
	return v
}

// buildAnthropicMessages converts the conversation to Anthropic content
// blocks. Messages without tool fields keep the simple role/content form.
func buildAnthropicMessages(req Request) []map[string]any {
	msgs := make([]map[string]any, 0, len(req.Messages))
	for i := 0; i < len(req.Messages); i++ {
		m := req.Messages[i]
		switch {
		case m.ToolCallID != "":
			// Anthropic requires all results for one assistant turn in a
			// single user message, so consecutive results are merged.
			blocks := []map[string]any{toolResultBlock(m)}
			for i+1 < len(req.Messages) && req.Messages[i+1].ToolCallID != "" {
				i++
				blocks = append(blocks, toolResultBlock(req.Messages[i]))
			}
			msgs = append(msgs, map[string]any{"role": "user", "content": blocks})
		case len(m.ToolCalls) > 0:
			blocks := make([]map[string]any, 0, len(m.ToolCalls)+1)
			if m.Content != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": m.Content})
			}
			for _, c := range m.ToolCalls {
				blocks = append(blocks, map[string]any{
					"type":  "tool_use",
					"id":    c.ID,
					"name":  c.Name,
					"input": parseArgs(c.Args),
				})
			}
			msgs = append(msgs, map[string]any{"role": m.Role, "content": blocks})
		default:
			msgs = append(msgs, map[string]any{"role": m.Role, "content": m.Content})
		}
	}
	return msgs
}

func toolResultBlock(m Message) map[string]any {
	return map[string]any{
		"type":        "tool_result",
		"tool_use_id": m.ToolCallID,
		"content":     m.Content,
	}
}

// anthropicToolUse accumulates one streamed tool_use block.
type anthropicToolUse struct {
	id   string
	name string
	args strings.Builder
}

// stream reads Anthropic's SSE events: content_block_delta carries text or
// input JSON, content_block_stop completes a tool call, message_stop ends.
func (p *AnthropicProvider) stream(r io.ReadCloser, ch chan<- Event) {
	defer close(ch)
	defer r.Close()

	blocks := map[int]*anthropicToolUse{}
	ev := ""
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			ev = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if data == "" {
				continue
			}
			kind := ev
			ev = ""
			var env struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal([]byte(data), &env); err != nil {
				continue
			}
			// Some gateways omit the event: line; the data type is the fallback.
			if kind == "" {
				kind = env.Type
			}
			switch kind {
			case "content_block_start":
				var payload struct {
					Index        int `json:"index"`
					ContentBlock struct {
						Type string `json:"type"`
						ID   string `json:"id"`
						Name string `json:"name"`
					} `json:"content_block"`
				}
				if err := json.Unmarshal([]byte(data), &payload); err != nil {
					continue
				}
				if payload.ContentBlock.Type == "tool_use" {
					blocks[payload.Index] = &anthropicToolUse{
						id:   payload.ContentBlock.ID,
						name: payload.ContentBlock.Name,
					}
				}
			case "content_block_delta":
				var payload struct {
					Index int `json:"index"`
					Delta struct {
						Type        string `json:"type"`
						Text        string `json:"text"`
						PartialJSON string `json:"partial_json"`
					} `json:"delta"`
				}
				if err := json.Unmarshal([]byte(data), &payload); err != nil {
					continue
				}
				if payload.Delta.Type == "input_json_delta" {
					if b := blocks[payload.Index]; b != nil {
						b.args.WriteString(payload.Delta.PartialJSON)
					}
					continue
				}
				if payload.Delta.Text != "" {
					ch <- Event{Delta: payload.Delta.Text}
				}
			case "content_block_stop":
				var payload struct {
					Index int `json:"index"`
				}
				if err := json.Unmarshal([]byte(data), &payload); err != nil {
					continue
				}
				b := blocks[payload.Index]
				if b == nil {
					continue
				}
				delete(blocks, payload.Index)
				args := b.args.String()
				if args == "" {
					args = "{}"
				}
				ch <- Event{ToolCall: &ToolCall{ID: b.id, Name: b.name, Args: args}}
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
