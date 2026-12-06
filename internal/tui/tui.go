// Package tui is the bubbletea frontend. It only uses the public App/Agent
// API; the core knows nothing about the terminal.
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"bomzh-kod/internal/app"
	"bomzh-kod/internal/config"
	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/history"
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

// blinkMsg toggles the text cursor.
type blinkMsg struct{}

// toolMsg is a factual tool report from the agent (command/exit code or file
// operation) shown in the chat.
type toolMsg string

type mode int

const (
	modeChat mode = iota
	modeSettings
	modeEdit
	modeSessions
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
	cancel   context.CancelFunc
	send     func(tea.Msg)
	width    int
	height   int
	mode     mode
	input    string
	chat     []string
	busy     bool
	pending  *confirmMsg
	quitting bool
	notice   string

	// chat scrolling: lines from the bottom
	scroll   int
	cursorOn bool
	actions  int // tool calls in the current turn

	// confirmation selector
	confirmYes bool
	confirmRow int

	// settings screen
	draft   config.Config
	cursor  int
	edit    string
	fieldAt map[int]int // screen row -> field index (mouse clicks)

	// sessions screen
	chats         []*history.Chat
	sessionCursor int
	sessionDelete bool
	sessionAt     map[int]int // screen row -> chat index (mouse clicks)
}

// New builds a model and installs its confirmation callback into the agent.
func New(a *app.App) *Model {
	m := &Model{
		app:       a,
		ctx:       context.Background(),
		fieldAt:   map[int]int{},
		sessionAt: map[int]int{},
	}
	m.bindAgent()
	return m
}

// bindAgent installs UI callbacks into the current agent; call it after every
// rebuild.
func (m *Model) bindAgent() {
	if m.app.Agent == nil {
		return
	}
	m.app.Agent.Confirm = m.confirm
	m.app.Agent.OnTool = func(s string) {
		if m.send != nil {
			m.send(toolMsg(s))
		}
	}
}

// Run starts the program; blocks until the user quits.
func Run(a *app.App) error {
	m := New(a)
	ctx, cancel := context.WithCancel(context.Background())
	m.ctx, m.cancel = ctx, cancel
	defer cancel()
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	m.send = p.Send
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}

func (m *Model) Init() tea.Cmd { return blink() }

// blink schedules the next cursor toggle.
func blink() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return blinkMsg{} })
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.scrollBy(0) // re-clamp after a resize
	case tea.KeyMsg:
		switch m.mode {
		case modeSettings, modeEdit:
			return m, m.settingsKey(msg)
		case modeSessions:
			return m, m.sessionsKey(msg)
		default:
			return m, m.key(msg)
		}
	case tea.MouseMsg:
		return m, m.mouse(msg)
	case blinkMsg:
		m.cursorOn = !m.cursorOn
		return m, blink()
	case confirmMsg:
		m.pending = &msg
		m.confirmYes = false
	case toolMsg:
		m.actions++
		m.say(string(msg))
	case streamMsg:
		// Streaming is used only as a liveness signal; content is resp.T.
	case runDoneMsg:
		m.busy = false
		m.notice = ""
		if msg.err != nil {
			m.say("ошибка: " + msg.err.Error())
		} else if msg.resp.T != "" {
			m.say(msg.resp.T)
		}
		if msg.resp.A == protocol.ActDone {
			if m.actions == 0 {
				m.say("[done] действий за этот ход: 0 — модель ничего не выполняла")
			} else {
				m.say(fmt.Sprintf("[done] действий за этот ход: %d", m.actions))
			}
			m.actions = 0
		}
		if err := m.app.Commit(m.chat); err != nil {
			m.notice = "чат не сохранён: " + err.Error()
		}
	}
	return m, nil
}

func (m *Model) View() string {
	if m.quitting {
		return ""
	}
	switch m.mode {
	case modeSettings, modeEdit:
		return m.settingsView()
	case modeSessions:
		return m.sessionsView()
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

func cursorBlock(on bool) string {
	if on {
		return "▌"
	}
	return " "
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
	if m.pending != nil {
		// The confirmation block needs five rows; keep the view in the terminal.
		maxChat -= 5
		if maxChat < 3 {
			maxChat = 3
		}
	}
	start := len(lines) - maxChat - m.scroll
	if start < 0 {
		start = 0
	}
	end := start + maxChat
	if end > len(lines) {
		end = len(lines)
	}
	rendered := 0
	for _, line := range lines[start:end] {
		b.WriteString(line)
		b.WriteString("\n")
		rendered++
	}

	if m.pending != nil {
		b.WriteString("\n")
		b.WriteString(confirmStyle.Render(fmt.Sprintf("выполнить %s?", m.pending.tool)))
		b.WriteString("\n")
		b.WriteString(clip(stripControl(m.pending.summary), 60))
		b.WriteString("\n")
		// Header is 15 rows; chat starts at row 16.
		m.confirmRow = 16 + rendered + 3
		yes := dimStyle.Render("[ Да ]")
		no := dimStyle.Render("[ Нет ]")
		if m.confirmYes {
			yes = confirmStyle.Render("[ Да ]")
		} else {
			no = confirmStyle.Render("[ Нет ]")
		}
		b.WriteString("  " + yes + "   " + no)
		b.WriteString("\n")
		b.WriteString(dimStyle.Render("←/→ — выбор, Enter — подтвердить, y/n — быстрый ответ"))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(promptStyle.Render("> "))
	b.WriteString(m.input)
	if m.busy {
		b.WriteString(dimStyle.Render(" …"))
	} else {
		b.WriteString(cursorBlock(m.cursorOn))
	}
	b.WriteString("\n")
	if m.notice != "" {
		b.WriteString(dimStyle.Render(m.notice))
		b.WriteString("\n")
	} else {
		b.WriteString(dimStyle.Render("Enter — отправить, Ctrl+O — настройки, /help — команды, Esc — выход"))
	}
	return b.String()
}

func (m *Model) key(msg tea.KeyMsg) tea.Cmd {
	if msg.Type == tea.KeyCtrlC {
		m.quit()
		return tea.Quit
	}
	if m.pending != nil {
		return m.confirmKey(msg)
	}
	if msg.Type == tea.KeyEsc {
		m.quit()
		return tea.Quit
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
		m.input = ""
		m.notice = ""
		m.actions = 0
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

// confirmKey handles the yes/no selector. Keys are matched by physical
// position where possible: Russian "н" is the Y key, "т" is the N key.
func (m *Model) confirmKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyEsc:
		m.answerConfirm(false)
	case tea.KeyLeft, tea.KeyRight, tea.KeyTab, tea.KeyShiftTab:
		m.confirmYes = !m.confirmYes
	case tea.KeyEnter:
		m.answerConfirm(m.confirmYes)
	case tea.KeySpace:
		m.confirmYes = !m.confirmYes
	case tea.KeyRunes:
		// Physical keys: Y => "y"/"н", N => "n"/"т" on a Russian layout.
		switch msg.String() {
		case "y", "Y", "н", "Н":
			m.answerConfirm(true)
		case "n", "N", "т", "Т":
			m.answerConfirm(false)
		}
	}
	return nil
}

func (m *Model) answerConfirm(ok bool) {
	if m.pending == nil {
		return
	}
	m.pending.answer <- ok
	m.pending = nil
}

func (m *Model) quit() {
	if m.pending != nil {
		m.pending.answer <- false
		m.pending = nil
	}
	if m.cancel != nil {
		m.cancel() // stop an in-flight request
	}
	// Do not touch the session while the agent goroutine may still write it.
	if !m.busy {
		_ = m.app.Commit(m.chat)
	}
	m.quitting = true
}

// commitChat saves the current chat; false means the caller must not discard
// the visible log (the save failed).
func (m *Model) commitChat() bool {
	if err := m.app.Commit(m.chat); err != nil {
		m.notice = "чат не сохранён: " + err.Error()
		return false
	}
	return true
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
	select {
	case ok := <-reply:
		return ok
	case <-m.ctx.Done():
		return false
	}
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
