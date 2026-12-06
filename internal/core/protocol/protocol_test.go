package protocol

import "testing"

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
