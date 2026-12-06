package session

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestCompact(t *testing.T) {
	s := New("sys")
	for i := 0; i < 10; i++ {
		s.AddUser(fmt.Sprintf("m%d", i))
	}
	var got string
	err := s.Compact(4, func(text string) (string, error) {
		got = text
		return "SUM", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Messages) != 4 {
		t.Fatalf("messages = %d, want 4", len(s.Messages))
	}
	if s.Summary != "SUM" {
		t.Fatalf("summary = %q", s.Summary)
	}
	if s.Messages[0].Content != "m6" {
		t.Fatalf("first kept = %q", s.Messages[0].Content)
	}
	if !strings.Contains(got, "user: m0") || !strings.Contains(got, "user: m5") {
		t.Fatalf("dropped text = %q", got)
	}
	if strings.Contains(got, "m6") {
		t.Fatalf("kept message leaked into summary input: %q", got)
	}
}

func TestCompactNoop(t *testing.T) {
	s := New("sys")
	s.AddUser("a")
	err := s.Compact(4, func(string) (string, error) {
		t.Fatal("summarize must not be called")
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.Summary != "" || len(s.Messages) != 1 {
		t.Fatalf("session changed: %+v", s)
	}
}

func TestCompactErrorKeepsState(t *testing.T) {
	s := New("sys")
	for i := 0; i < 5; i++ {
		s.AddUser("x")
	}
	err := s.Compact(2, func(string) (string, error) { return "", errors.New("boom") })
	if err == nil {
		t.Fatal("want error")
	}
	if len(s.Messages) != 5 || s.Summary != "" {
		t.Fatalf("state changed on error: %+v", s)
	}
}

func TestCompactKeepsUserBoundary(t *testing.T) {
	s := New("sys")
	s.AddUser("u0")
	s.AddAssistant("a0")
	s.AddUser("u1")
	s.AddAssistant("a1")
	s.AddUser("u2")
	s.AddAssistant("a2")
	// keepLast=3 would cut at a1 (assistant); the cut moves back to u1.
	err := s.Compact(3, func(string) (string, error) { return "S", nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Messages) != 4 {
		t.Fatalf("messages = %d, want 4", len(s.Messages))
	}
	if s.Messages[0].Role != "user" || s.Messages[0].Content != "u1" {
		t.Fatalf("first kept = %+v", s.Messages[0])
	}
}

func TestCompactIncludesOldSummary(t *testing.T) {
	s := New("sys")
	s.Summary = "OLD"
	s.AddUser("x")
	var got string
	err := s.Compact(0, func(text string) (string, error) {
		got = text
		return "NEW", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Context so far: OLD") {
		t.Fatalf("old summary missing: %q", got)
	}
	if len(s.Messages) != 0 || s.Summary != "NEW" {
		t.Fatalf("session = %+v", s)
	}
}
