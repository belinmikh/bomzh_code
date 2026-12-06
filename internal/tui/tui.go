// Package tui is the bubbletea frontend. It only uses the public App/Agent
// API; the core knows nothing about the terminal.
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"bomzh-kod/internal/app"
	"bomzh-kod/internal/config"
	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/logo"
	"bomzh-kod/internal/version"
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

type mode int

const (
	modeChat mode = iota
	modeSettings
	modeEdit
)

var (
	promptStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	dimStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	confirmStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	boldStyle    = lipgloss.NewStyle().Bold(true)
)

// Model is the bubbletea model.
type Model struct {
	app      *app.App
	ctx      context.Context
	send     func(tea.Msg)
	width    int
	height   int
	mode     mode
	input    string
	chat     []string
	busy     bool
	pending  *confirmMsg
	quitting bool
	done     bool
	notice   string

	// chat scrolling: lines from the bottom
	scroll int

	// settings screen
	draft   config.Config
	cursor  int
	edit    string
	fieldAt map[int]int // screen row -> field index (for mouse clicks)
}

// New builds a model and installs its confirmation callback into the agent.
func New(a *app.App) *Model {
	m := &Model{app: a, ctx: context.Background(), fieldAt: map[int]int{}}
	a.Agent.Confirm = m.confirm
	return m
}

// Run starts the program; blocks until the user quits.
func Run(a *app.App) error {
	m := New(a)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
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
		m.scrollBy(0) // re-clamp after a resize
	case tea.KeyMsg:
		if m.mode == modeSettings || m.mode == modeEdit {
			return m, m.settingsKey(msg)
		}
		return m, m.key(msg)
	case tea.MouseMsg:
		return m, m.mouse(msg)
	case confirmMsg:
		m.pending = &msg
	case streamMsg:
		// Streaming is used only as a liveness signal; content is resp.T.
	case runDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.say("ошибка: " + msg.err.Error())
		} else if msg.resp.T != "" {
			m.say(msg.resp.T)
		}
		if msg.resp.A == protocol.ActDone {
			m.done = true
		}
	}
	return m, nil
}

func (m *Model) View() string {
	if m.quitting {
		return ""
	}
	if m.mode == modeSettings || m.mode == modeEdit {
		return m.settingsView()
	}
	return m.chatView()
}

// header shows the logo next to the app name, version and current connection.
func (m *Model) header() string {
	cfg := m.app.Cfg
	base := cfg.BaseURL
	if base == "" {
		base = "(по умолчанию)"
	}
	proto := "json"
	if cfg.NativeTools {
		proto = "native tools"
	}
	info := boldStyle.Render("бомж-код v"+version.Version) + "\n" +
		dimStyle.Render("подключение: ") + string(cfg.Provider) + "\n" +
		dimStyle.Render("модель: ") + clip(cfg.Model, 44) + "\n" +
		dimStyle.Render("base_url: ") + clip(base, 44) + "\n" +
		dimStyle.Render("протокол: ") + proto
	return lipgloss.JoinHorizontal(lipgloss.Top, strings.TrimRight(logo.Render(), "\n"), "   ", info)
}

// clip shortens s to n runes, adding an ellipsis when cut.
func clip(s string, n int) string {
	r := []rune(s)
	if n <= 0 || len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func (m *Model) chatHeight() int {
	h := m.height - 20
	if h < 3 {
		h = 3
	}
	return h
}

// chatLines flattens chat entries (some are multi-line) into screen lines.
func (m *Model) chatLines() []string {
	var out []string
	for _, e := range m.chat {
		out = append(out, strings.Split(e, "\n")...)
	}
	return out
}

func (m *Model) maxScroll() int {
	if n := len(m.chatLines()) - m.chatHeight(); n > 0 {
		return n
	}
	return 0
}

func (m *Model) scrollBy(n int) {
	m.scroll += n
	if m.scroll < 0 {
		m.scroll = 0
	}
	if mx := m.maxScroll(); m.scroll > mx {
		m.scroll = mx
	}
}

// say appends a line (or block) to the chat and follows the bottom.
func (m *Model) say(text string) {
	text = sanitize(text)
	if text == "" {
		return
	}
	m.chat = append(m.chat, text)
	// Keep memory bounded on long sessions.
	if len(m.chat) > 400 {
		m.chat = append([]string(nil), m.chat[len(m.chat)-300:]...)
	}
	m.scroll = 0
}

func (m *Model) chatView() string {
	var b strings.Builder
	b.WriteString(m.header())
	b.WriteString("\n\n")

	lines := m.chatLines()
	maxChat := m.chatHeight()
	start := len(lines) - maxChat - m.scroll
	if start < 0 {
		start = 0
	}
	end := start + maxChat
	if end > len(lines) {
		end = len(lines)
	}
	for _, line := range lines[start:end] {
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
	if m.notice != "" {
		b.WriteString(dimStyle.Render(m.notice))
		b.WriteString("\n")
	} else if m.done {
		b.WriteString(dimStyle.Render("задача завершена (done). Ctrl+O — настройки, Esc — выход."))
	} else {
		b.WriteString(dimStyle.Render("Enter — отправить, Ctrl+O — настройки, /help — команды, Esc — выход"))
	}
	return b.String()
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
		switch msg.String() {
		case "y", "Y", "д", "Д":
			m.pending.answer <- true
			m.pending = nil
		case "n", "N", "н", "Н":
			m.pending.answer <- false
			m.pending = nil
		default:
			// Ignore stray key events (some terminals emit control runes).
			m.notice = "ответьте y или n"
		}
		return nil
	}
	switch msg.Type {
	case tea.KeyF2, tea.KeyCtrlO:
		if m.busy {
			m.notice = "дождитесь ответа модели"
		} else {
			m.openSettings()
		}
	case tea.KeyUp:
		if m.input == "" {
			m.scrollBy(1)
		}
	case tea.KeyDown:
		if m.input == "" {
			m.scrollBy(-1)
		}
	case tea.KeyPgUp:
		m.scrollBy(10)
	case tea.KeyPgDown:
		m.scrollBy(-10)
	case tea.KeyHome:
		if m.input == "" {
			m.scroll = m.maxScroll()
		}
	case tea.KeyEnd:
		if m.input == "" {
			m.scroll = 0
		}
	case tea.KeyEnter:
		line := strings.TrimSpace(stripControl(m.input))
		if line == "" {
			return nil
		}
		// Slash commands work even while a request is running (/help, /quit).
		if strings.HasPrefix(line, "/") {
			m.input = ""
			m.notice = ""
			m.say("> " + line)
			return m.command(line)
		}
		if m.busy {
			m.notice = "дождитесь ответа модели"
			return nil
		}
		if m.done {
			m.notice = "сессия завершена; /new — начать заново"
			return nil
		}
		m.input = ""
		m.notice = ""
		m.say("> " + line)
		m.busy = true
		return m.run(line)
	case tea.KeyBackspace:
		if r := []rune(m.input); len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	case tea.KeyRunes:
		m.input += printable(msg.Runes)
	case tea.KeySpace:
		m.input += " "
	}
	return nil
}

func (m *Model) run(line string) tea.Cmd {
	return func() tea.Msg {
		resp, err := m.app.Agent.Run(m.ctx, line, writer{m.send})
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

// printable drops control runes that some terminals deliver for key releases.
func printable(rs []rune) string {
	var b strings.Builder
	for _, r := range rs {
		if r >= 32 && r != 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// stripControl removes control characters anywhere in s.
func stripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
}

// sanitize drops control characters but keeps newlines and tabs (for blocks
// rendered in the chat, including model output).
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
}

// writer forwards streamed chunks to the UI without blocking the agent.
type writer struct{ send func(tea.Msg) }

func (w writer) Write(p []byte) (int, error) {
	if w.send != nil {
		w.send(streamMsg(string(p)))
	}
	return len(p), nil
}
