package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/core/providers"
	"bomzh-kod/internal/core/tools"
)

// scripted returns one canned model reply per Complete call.
type scripted struct {
	steps []string
	i     int
}

func (s *scripted) Name() string { return "scripted" }

func (s *scripted) Complete(ctx context.Context, req providers.Request) (<-chan providers.Event, error) {
	if s.i >= len(s.steps) {
		return nil, fmt.Errorf("script exhausted")
	}
	text := s.steps[s.i]
	s.i++
	ch := make(chan providers.Event, 2)
	ch <- providers.Event{Delta: text}
	ch <- providers.Event{Done: true}
	close(ch)
	return ch, nil
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// nativeScripted returns a canned sequence of provider events per call, for
// exercising the native tool-calling branch.
type nativeScripted struct {
	steps [][]providers.Event
	i     int
}

func (s *nativeScripted) Name() string { return "native-scripted" }

func (s *nativeScripted) Complete(ctx context.Context, req providers.Request) (<-chan providers.Event, error) {
	if s.i >= len(s.steps) {
		return nil, fmt.Errorf("script exhausted")
	}
	evs := s.steps[s.i]
	s.i++
	ch := make(chan providers.Event, len(evs))
	for _, ev := range evs {
		ch <- ev
	}
	close(ch)
	return ch, nil
}

func TestNativeToolLoop(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := tools.New()
	reg.Register(&tools.FSRead{})

	sp := &nativeScripted{steps: [][]providers.Event{
		{
			{ToolCall: &providers.ToolCall{ID: "c1", Name: "fs.read", Args: fmt.Sprintf(`{"p":%s}`, jsonString(file))}},
			{Done: true},
		},
		{
			{Delta: "read it"},
			{Done: true},
		},
	}}
	ag := New(sp, "sys")
	ag.Tools = reg
	ag.NativeTools = true

	resp, err := ag.Run(context.Background(), "read", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if resp.A != protocol.ActSay || resp.T != "read it" {
		t.Fatalf("resp = %+v", resp)
	}
	var toolMsg bool
	for _, m := range ag.Session.Messages {
		if m.Role == "tool" && m.ToolCallID == "c1" && strings.Contains(m.Content, "alpha") {
			toolMsg = true
		}
	}
	if !toolMsg {
		t.Fatalf("no native tool result in session: %+v", ag.Session.Messages)
	}
}

func TestRunDispatchesTools(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := tools.New()
	reg.Register(&tools.FSRead{})
	reg.Register(&tools.FSList{})
	reg.Register(&tools.FSWrite{})

	sp := &scripted{steps: []string{
		fmt.Sprintf(`{"a":"read","x":{"p":%s},"t":"read"}`, jsonString(file)),
		fmt.Sprintf(`{"a":"tool","x":{"n":"fs.list","a":{"p":%s}},"t":"ls"}`, jsonString(dir)),
		`{"a":"say","t":"ok"}`,
	}}
	ag := New(sp, protocol.SystemPrompt(reg.Names()))
	ag.Tools = reg

	resp, err := ag.Run(context.Background(), "go", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if resp.A != protocol.ActSay || resp.T != "ok" {
		t.Fatalf("resp = %+v", resp)
	}
	var sawRead, sawList bool
	for _, m := range ag.Session.Messages {
		if strings.HasPrefix(m.Content, "result: alpha") {
			sawRead = true
		}
		if strings.Contains(m.Content, "a.txt") {
			sawList = true
		}
	}
	if !sawRead || !sawList {
		t.Fatalf("missing tool results: %+v", ag.Session.Messages)
	}
}

func TestRunSchema(t *testing.T) {
	reg := tools.New()
	reg.Register(&tools.FSRead{})
	sp := &scripted{steps: []string{
		`{"a":"schema","x":{"n":"fs.read"},"t":"schema"}`,
		`{"a":"say","t":"ok"}`,
	}}
	ag := New(sp, "sys")
	ag.Tools = reg

	if _, err := ag.Run(context.Background(), "", io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, m := range ag.Session.Messages {
		if strings.HasPrefix(m.Content, "schema: ") && strings.Contains(m.Content, `"name":"fs.read"`) {
			return
		}
	}
	t.Fatalf("schema not injected: %+v", ag.Session.Messages)
}

func TestUnknownTool(t *testing.T) {
	sp := &scripted{steps: []string{
		`{"a":"tool","x":{"n":"nope","a":{}},"t":""}`,
		`{"a":"say","t":"ok"}`,
	}}
	ag := New(sp, "sys")
	ag.Tools = tools.New()

	if _, err := ag.Run(context.Background(), "", io.Discard); err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, m := range ag.Session.Messages {
		joined += m.Content + "\n"
	}
	if !strings.Contains(joined, "error: unknown tool nope") {
		t.Fatalf("session = %s", joined)
	}
}

func TestConfirmRejects(t *testing.T) {
	reg := tools.New()
	reg.Register(&tools.ShellRun{})
	sp := &scripted{steps: []string{
		`{"a":"run","x":{"c":"echo should-not-run"},"t":"run"}`,
		`{"a":"say","t":"ok"}`,
	}}
	ag := New(sp, "sys")
	ag.Tools = reg
	var asked []string
	ag.Confirm = func(tool, summary string) bool {
		asked = append(asked, tool+" "+summary)
		return false
	}

	if _, err := ag.Run(context.Background(), "", io.Discard); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "shell.run echo should-not-run" {
		t.Fatalf("asked = %v", asked)
	}
	joined := ""
	for _, m := range ag.Session.Messages {
		joined += m.Content + "\n"
	}
	if !strings.Contains(joined, "error: shell.run: rejected") {
		t.Fatalf("session = %s", joined)
	}
	if strings.Contains(joined, "should-not-run\n") {
		t.Fatal("rejected command was executed")
	}
}

// repeat always asks for the same missing tool, driving the step guard.
type repeat struct{}

func (repeat) Name() string { return "repeat" }

func (repeat) Complete(ctx context.Context, req providers.Request) (<-chan providers.Event, error) {
	ch := make(chan providers.Event, 2)
	ch <- providers.Event{Delta: `{"a":"tool","x":{"n":"nope","a":{}},"t":""}`}
	ch <- providers.Event{Done: true}
	close(ch)
	return ch, nil
}

func TestMaxSteps(t *testing.T) {
	ag := New(repeat{}, "sys")
	ag.Tools = tools.New()
	_, err := ag.Run(context.Background(), "", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "too many steps") {
		t.Fatalf("err = %v", err)
	}
}

func TestArgHelpers(t *testing.T) {
	x := json.RawMessage(`{"n":"fs.read","a":{"p":"x","c":"y"},"k":1}`)
	if got := arg(x, "n"); got != "fs.read" {
		t.Fatalf("arg n = %q", got)
	}
	if got := arg(x, "k"); got != "" {
		t.Fatalf("arg k (number) = %q, want empty", got)
	}
	if got := arg(x, "missing"); got != "" {
		t.Fatalf("arg missing = %q", got)
	}
	m := argsMap(x)
	if m["p"] != "x" || m["c"] != "y" || len(m) != 2 {
		t.Fatalf("argsMap = %v", m)
	}
	if len(argsMap(nil)) != 0 {
		t.Fatal("argsMap(nil) not empty")
	}
	if got := arg(nil, "n"); got != "" {
		t.Fatalf("arg(nil) = %q", got)
	}
}
