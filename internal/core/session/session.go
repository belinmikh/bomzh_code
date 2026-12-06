// Package session holds conversation state.
package session

import "bomzh-kod/internal/core/providers"

// Session is the full context sent to the model: a system prompt plus the
// message history. Later milestones add delta/compaction logic here.
type Session struct {
	System   string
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
