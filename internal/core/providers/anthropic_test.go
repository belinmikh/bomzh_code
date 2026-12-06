package providers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnthropicNativeToolCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("path = %q, want /v1/messages", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, "event: message_start")
		fmt.Fprintln(w, `data: {"type":"message_start","message":{"id":"msg_1"}}`)
		fmt.Fprintln(w)
		fmt.Fprintln(w, "event: content_block_start")
		fmt.Fprintln(w, `data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"fs.read","input":{}}}`)
		fmt.Fprintln(w)
		fmt.Fprintln(w, "event: content_block_delta")
		fmt.Fprintln(w, `data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"p\":"}}`)
		fmt.Fprintln(w)
		fmt.Fprintln(w, "event: content_block_delta")
		fmt.Fprintln(w, `data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"\"a.txt\"}"}}`)
		fmt.Fprintln(w)
		fmt.Fprintln(w, "event: content_block_stop")
		fmt.Fprintln(w, `data: {"type":"content_block_stop","index":0}`)
		fmt.Fprintln(w)
		fmt.Fprintln(w, "event: message_stop")
		fmt.Fprintln(w, `data: {"type":"message_stop"}`)
	}))
	defer srv.Close()

	p := NewAnthropic("m", srv.URL, "k")
	ch, err := p.Complete(context.Background(), Request{
		Messages: []Message{{Role: "user", Content: "read a.txt"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	events := collectEvents(t, ch)

	var calls []ToolCall
	done := false
	for _, ev := range events {
		if ev.ToolCall != nil {
			calls = append(calls, *ev.ToolCall)
		}
		if ev.Done {
			done = true
		}
	}
	if len(calls) != 1 {
		t.Fatalf("tool calls = %d, want 1", len(calls))
	}
	if calls[0].ID != "toolu_1" || calls[0].Name != "fs.read" {
		t.Errorf("call = %+v", calls[0])
	}
	if calls[0].Args != `{"p":"a.txt"}` {
		t.Errorf("args = %s", calls[0].Args)
	}
	if !done {
		t.Error("no Done event")
	}
}

func TestAnthropicMergesParallelToolResults(t *testing.T) {
	msgs := buildAnthropicMessages(Request{Messages: []Message{
		{Role: "assistant", ToolCalls: []ToolCall{
			{ID: "a", Name: "x", Args: "{}"},
			{ID: "b", Name: "y", Args: "{}"},
		}},
		{Role: "tool", Content: "ra", ToolCallID: "a"},
		{Role: "tool", Content: "rb", ToolCallID: "b"},
	}})
	if len(msgs) != 2 {
		t.Fatalf("messages = %d, want 2", len(msgs))
	}
	blocks, ok := msgs[1]["content"].([]map[string]any)
	if !ok {
		t.Fatalf("content = %#v", msgs[1]["content"])
	}
	if len(blocks) != 2 {
		t.Fatalf("blocks = %d, want 2", len(blocks))
	}
	if blocks[0]["tool_use_id"] != "a" || blocks[1]["tool_use_id"] != "b" {
		t.Fatalf("blocks = %#v", blocks)
	}
}

func TestAnthropicToolRequest(t *testing.T) {
	bodies := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("path = %q, want /v1/messages", r.URL.Path)
		}
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		bodies <- string(b)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, "event: message_stop")
		fmt.Fprintln(w, `data: {"type":"message_stop"}`)
	}))
	defer srv.Close()

	p := NewAnthropic("m", srv.URL, "k")
	req := Request{
		System: "sys",
		Messages: []Message{
			{Role: "user", Content: "read a.txt"},
			{Role: "assistant", Content: "", ToolCalls: []ToolCall{{
				ID:   "toolu_1",
				Name: "fs.read",
				Args: `{"p":"a.txt"}`,
			}}},
			{Role: "tool", Content: "alpha", ToolCallID: "toolu_1"},
		},
		Tools: []ToolSpec{{
			Name:   "fs.read",
			Desc:   "read a file",
			Schema: `{"type":"object","properties":{"p":{"type":"string"}}}`,
		}},
	}
	ch, err := p.Complete(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	collectEvents(t, ch)
	body := <-bodies

	for _, want := range []string{
		`"tools"`,
		`"input_schema"`,
		`"cache_control":{"type":"ephemeral"}`,
		`"type":"tool_use"`,
		`"id":"toolu_1"`,
		`"name":"fs.read"`,
		`"input":{"p":"a.txt"}`,
		`"type":"tool_result"`,
		`"tool_use_id":"toolu_1"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s: %s", want, body)
		}
	}
}
