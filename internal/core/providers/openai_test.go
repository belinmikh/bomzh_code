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

// collectEvents drains ch, fails the test on a provider error, and returns all
// events. Shared by the provider tests.
func collectEvents(t *testing.T, ch <-chan Event) []Event {
	t.Helper()
	var (
		events []Event
		errs   []error
	)
	for ev := range ch {
		if ev.Err != nil {
			errs = append(errs, ev.Err)
			continue
		}
		events = append(events, ev)
	}
	if len(errs) > 0 {
		t.Fatalf("provider error: %v", errs[0])
	}
	return events
}

func TestOpenAIRequestTools(t *testing.T) {
	bodies := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %q, want /v1/chat/completions", r.URL.Path)
		}
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		bodies <- string(b)
		w.Header().Set("Content-Type", "text/event-stream")
		// No space after "data:" on purpose: some gateways emit this form.
		fmt.Fprintln(w, `data:{"choices":[{"delta":{"content":"hi"}}]}`)
		fmt.Fprintln(w, "data:[DONE]")
	}))
	defer srv.Close()

	p := NewOpenAI("m", srv.URL+"/v1", "k")

	withTools := Request{
		Messages: []Message{{Role: "user", Content: "hi"}},
		Tools: []ToolSpec{{
			Name:   "fs.read",
			Desc:   "read a file",
			Schema: `{"type":"object","properties":{"p":{"type":"string"}}}`,
		}},
	}
	ch, err := p.Complete(context.Background(), withTools)
	if err != nil {
		t.Fatal(err)
	}
	collectEvents(t, ch)
	body := <-bodies
	if !strings.Contains(body, `"tools"`) {
		t.Errorf("body missing tools: %s", body)
	}
	if !strings.Contains(body, `"name":"fs.read"`) {
		t.Errorf("body missing function name: %s", body)
	}
	if !strings.Contains(body, `"tool_choice":"auto"`) {
		t.Errorf("body missing tool_choice: %s", body)
	}

	noTools := Request{
		Messages: []Message{{Role: "user", Content: "hi"}},
	}
	ch, err = p.Complete(context.Background(), noTools)
	if err != nil {
		t.Fatal(err)
	}
	collectEvents(t, ch)
	body = <-bodies
	if strings.Contains(body, `"tools"`) {
		t.Errorf("JSON-protocol body contains tools: %s", body)
	}
	if strings.Contains(body, `"tool_choice"`) {
		t.Errorf("JSON-protocol body contains tool_choice: %s", body)
	}
}

func TestOpenAINativeToolCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"fs.read","arguments":""}}]}}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"p\":"}}]}}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"a.txt\"}"}}]}}]}`)
		fmt.Fprintln(w, "data: [DONE]")
	}))
	defer srv.Close()

	p := NewOpenAI("m", srv.URL+"/v1", "k")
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
	if calls[0].ID != "call_1" || calls[0].Name != "fs.read" {
		t.Errorf("call = %+v", calls[0])
	}
	if calls[0].Args != `{"p":"a.txt"}` {
		t.Errorf("args = %s", calls[0].Args)
	}
	if !done {
		t.Error("no Done event")
	}
}
