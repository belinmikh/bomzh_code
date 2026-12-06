// Package tui is the bubbletea frontend. It only uses public Agent methods;
// the core knows nothing about the terminal.
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"bomzh-kod/internal/core/agent"
	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/logo"
)

// streamMsg carries a raw chunk of the model stream (progress only; the
// user never sees raw JSON).
type streamMsg string

// runDoneMsg ends one agent.Run round trip.
type runDoneMsg struct {
	resp protocol.Response
	err  error
}

// confirmMsg asks the user to approve a destructive tool call.
type confirmMsg struct {
	tool    string
	summary string
	answer  chan bool
}

var (
	promptStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	dimStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	confirmStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
)

// Model is the bubbletea model.
type Model struct {
	ag       *agent.Agent
	ctx      context.Context
	send     func(tea.Msg)
	width    int
	height   int
	input    string
	chat     []string
	busy     bool
	pending  *confirmMsg
	quitting bool
	done     bool
}

// New builds a model and installs its confirmation callback into the agent.
func New(ag *agent.Agent) *Model {
	m := &Model{ag: ag, ctx: context.Background()}
	ag.Confirm = m.confirm
	return m
}

// Run starts the program; blocks until the user quits.
func Run(ag *agent.Agent) error {
	m := New(ag)
	p := tea.NewProgram(m, tea.WithAltScreen())
	m.send = p.Send
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}

func (m *Model) Init() tea.Cmd { return nil }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		return m, m.key(msg)
	case confirmMsg:
		m.pending = &msg
	case streamMsg:
		// Streaming is used only as a liveness signal; content is resp.T.
	case runDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.chat = append(m.chat, "ошибка: "+msg.err.Error())
		} else if msg.resp.T != "" {
			m.chat = append(m.chat, msg.resp.T)
		}
		if msg.resp.A == protocol.ActDone {
			m.done = true
		}
	}
	return m, nil
}

func (m *Model) key(msg tea.KeyMsg) tea.Cmd {
	if msg.Type == tea.KeyCtrlC || msg.Type == tea.KeyEsc {
		if m.pending != nil {
			m.pending.answer <- false
			m.pending = nil
		}
		m.quitting = true
		return tea.Quit
	}
	if m.pending != nil {
		ok := msg.String() == "y" || msg.String() == "Y" || msg.String() == "д" || msg.String() == "Д"
		m.pending.answer <- ok
		m.pending = nil
		return nil
	}
	switch msg.Type {
	case tea.KeyEnter:
		line := strings.TrimSpace(m.input)
		m.input = ""
		if line == "" || m.busy || m.done {
			return nil
		}
		m.chat = append(m.chat, "> "+line)
		m.busy = true
		return m.run(line)
	case tea.KeyBackspace:
		if r := []rune(m.input); len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	case tea.KeyRunes:
		m.input += string(msg.Runes)
	case tea.KeySpace:
		m.input += " "
	}
	return nil
}

func (m *Model) run(line string) tea.Cmd {
	return func() tea.Msg {
		resp, err := m.ag.Run(m.ctx, line, writer{m.send})
		return runDoneMsg{resp: resp, err: err}
	}
}

func (m *Model) confirm(tool, summary string) bool {
	if m.send == nil {
		// Not wired to a program: fail closed rather than run blindly.
		return false
	}
	reply := make(chan bool, 1)
	m.send(confirmMsg{tool: tool, summary: summary, answer: reply})
	return <-reply
}

func (m *Model) View() string {
	if m.quitting {
		return ""
	}
	var b strings.Builder
	b.WriteString(logo.Render())
	b.WriteString("\n\n")

	maxChat := m.height - 14
	if maxChat < 8 {
		maxChat = 8
	}
	chat := m.chat
	if len(chat) > maxChat {
		chat = chat[len(chat)-maxChat:]
	}
	for _, line := range chat {
		b.WriteString(line)
		b.WriteString("\n")
	}

	if m.pending != nil {
		b.WriteString("\n")
		b.WriteString(confirmStyle.Render(fmt.Sprintf("выполнить %s?", m.pending.tool)))
		b.WriteString("\n")
		b.WriteString(m.pending.summary)
		b.WriteString("\n")
		b.WriteString(promptStyle.Render("y/n: "))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(promptStyle.Render("> "))
	b.WriteString(m.input)
	if m.busy {
		b.WriteString(dimStyle.Render(" …"))
	}
	b.WriteString("\n")
	if m.done {
		b.WriteString(dimStyle.Render("задача завершена (done). Esc — выход."))
	} else {
		b.WriteString(dimStyle.Render("Enter — отправить, Esc/Ctrl+C — выход"))
	}
	return b.String()
}

// writer forwards streamed chunks to the UI without blocking the agent.
type writer struct{ send func(tea.Msg) }

func (w writer) Write(p []byte) (int, error) {
	if w.send != nil {
		w.send(streamMsg(string(p)))
	}
	return len(p), nil
}
