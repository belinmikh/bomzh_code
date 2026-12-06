package tools

import (
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	desc, js := Split((&FSRead{}).Schema())
	if desc == "" {
		t.Fatal("empty description")
	}
	for _, want := range []string{`"type":"object"`, `"p"`, `"required":["p"]`} {
		if !strings.Contains(js, want) {
			t.Fatalf("schema %q missing %q", js, want)
		}
	}
}

func TestSplitInvalid(t *testing.T) {
	_, js := Split("not json")
	if js != `{"type":"object"}` {
		t.Fatalf("fallback = %q", js)
	}
}
