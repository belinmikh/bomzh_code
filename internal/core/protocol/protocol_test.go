package protocol

import (
	"strings"
	"testing"
)

func TestFeedCompleteObject(t *testing.T) {
	p := &Parser{}
	got := p.Feed([]byte(`{"a":"say","t":"hi"}`))
	if len(got) != 1 {
		t.Fatalf("want 1, got %d", len(got))
	}
	r, err := Decode(got[0])
	if err != nil {
		t.Fatal(err)
	}
	if r.A != ActSay || r.T != "hi" {
		t.Fatalf("bad decode: %+v", r)
	}
}

func TestFeedSplitAcrossChunks(t *testing.T) {
	p := &Parser{}
	s := `{"a":"run","x":{"c":"ls"},"t":"r"}`
	mid := len(s) / 2
	if got := p.Feed([]byte(s[:mid])); len(got) != 0 {
		t.Fatalf("partial emitted: %v", got)
	}
	got := p.Feed([]byte(s[mid:]))
	if len(got) != 1 {
		t.Fatalf("want 1, got %d", len(got))
	}
}

func TestFeedTwoObjects(t *testing.T) {
	p := &Parser{}
	got := p.Feed([]byte(`{"a":"say","t":"1"}{"a":"done","t":"2"}`))
	if len(got) != 2 {
		t.Fatalf("want 2, got %d", len(got))
	}
}

func TestBracesInString(t *testing.T) {
	p := &Parser{}
	got := p.Feed([]byte(`{"a":"say","t":"a {b} c"}`))
	if len(got) != 1 {
		t.Fatalf("want 1, got %d", len(got))
	}
}

func TestLeadingWhitespaceAndFence(t *testing.T) {
	p := &Parser{}
	got := p.Feed([]byte("```json\n{\"a\":\"say\",\"t\":\"x\"}\n```"))
	if len(got) != 1 {
		t.Fatalf("want 1, got %d", len(got))
	}
}

func TestDecodeToolAction(t *testing.T) {
	r, err := Decode([]byte(`{"a":"tool","x":{"n":"fs.read","a":{"p":"x"}},"t":"t"}`))
	if err != nil {
		t.Fatal(err)
	}
	if r.A != ActTool {
		t.Fatalf("action = %q", r.A)
	}
	if len(r.X) == 0 {
		t.Fatal("empty args")
	}
}

func TestSystemPromptListsNamesOnly(t *testing.T) {
	p := SystemPrompt([]string{"fs.read", "shell.run"})
	if !strings.Contains(p, "fs.read shell.run") {
		t.Fatalf("tool names missing: %q", p)
	}
	if strings.Contains(p, "params") {
		t.Fatal("schemas leaked into the system prompt")
	}
}

func TestSystemPromptNoTools(t *testing.T) {
	if strings.Contains(SystemPrompt(nil), "Tools:") {
		t.Fatal("unexpected Tools line for empty registry")
	}
}
