// Package session holds conversation state.
package session

import (
	"strings"

	"bomzh-kod/internal/core/providers"
)

// Session is the full context sent to the model: a system prompt, an optional
// summary of compacted history, and the recent message history.
type Session struct {
	System   string
	Summary  string
	Messages []providers.Message
}

func New(system string) *Session {
	return &Session{System: system}
}

func (s *Session) AddUser(text string) {
	s.Messages = append(s.Messages, providers.Message{Role: "user", Content: text})
}

func (s *Session) AddAssistant(text string) {
	s.Messages = append(s.Messages, providers.Message{Role: "assistant", Content: text})
}

// Compact drops most old messages and replaces them with a summary produced
// by summarize. The summarizer receives the previous summary (if any) plus the
// dropped turns. The cut is moved back to a user turn so the kept window never
// starts with an assistant reply or an orphaned tool result (Anthropic rejects
// both). On error the session is left unchanged.
func (s *Session) Compact(keepLast int, summarize func(string) (string, error)) error {
	if keepLast < 0 {
		keepLast = 0
	}
	if len(s.Messages) <= keepLast {
		return nil
	}
	cut := len(s.Messages) - keepLast
	for cut > 0 && cut < len(s.Messages) && !isUserTurn(s.Messages[cut]) {
		cut--
	}
	if cut == 0 {
		return nil
	}
	dropped := s.Messages[:cut]

	var b strings.Builder
	if s.Summary != "" {
		b.WriteString("Context so far: ")
		b.WriteString(s.Summary)
		b.WriteString("\n")
	}
	for _, m := range dropped {
		b.WriteString(m.Role)
		b.WriteString(": ")
		b.WriteString(m.Content)
		b.WriteString("\n")
	}

	sum, err := summarize(b.String())
	if err != nil {
		return err
	}
	s.Summary = sum
	s.Messages = s.Messages[cut:]
	return nil
}

// isUserTurn reports whether m is a plain user message: a safe first message
// for a retained window.
func isUserTurn(m providers.Message) bool {
	return m.Role == "user" && m.ToolCallID == ""
}
