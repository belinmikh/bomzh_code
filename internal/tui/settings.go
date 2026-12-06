package tui

import (
	"math"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"bomzh-kod/internal/config"
)

type fieldKind int

const (
	kindText fieldKind = iota
	kindInt
	kindFloat
	kindBool
	kindSecret
	kindChoice
)

type settingField struct {
	label string
	key   string
	kind  fieldKind
	value string
}

func boolText(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func maskSecret(k string) string {
	if k == "" {
		return "(не задан)"
	}
	r := []rune(k)
	if len(r) <= 8 {
		return "••••••"
	}
	return "…" + string(r[len(r)-4:])
}

func (m *Model) settingsFields() []settingField {
	d := m.draft
	return []settingField{
		{"provider", "provider", kindChoice, string(d.Provider)},
		{"base_url", "base_url", kindText, d.BaseURL},
		{"api_key", "api_key", kindSecret, d.APIKey},
		{"model", "model", kindText, d.Model},
		{"max_tokens", "max_tokens", kindInt, strconv.Itoa(d.MaxTokens)},
		{"temperature", "temperature", kindFloat, strconv.FormatFloat(d.Temperature, 'f', -1, 64)},
		{"native_tools", "native_tools", kindBool, boolText(d.NativeTools)},
	}
}

func (m *Model) openSettings() {
	m.draft = m.app.Cfg
	m.cursor = 0
	m.edit = ""
	m.mode = modeSettings
	m.notice = ""
}

func (m *Model) settingsKey(msg tea.KeyMsg) tea.Cmd {
	if msg.Type == tea.KeyCtrlC {
		m.quit()
		return tea.Quit
	}
	if m.mode == modeEdit {
		switch msg.Type {
		case tea.KeyEsc:
			m.mode = modeSettings
			m.edit = ""
			m.notice = ""
		case tea.KeyEnter:
			if m.commitEdit() {
				m.mode = modeSettings
				m.edit = ""
			}
		case tea.KeyBackspace:
			if r := []rune(m.edit); len(r) > 0 {
				m.edit = string(r[:len(r)-1])
			}
		case tea.KeyRunes:
			m.edit += printable(msg.Runes)
		case tea.KeySpace:
			m.edit += " "
		}
		return nil
	}
	switch msg.Type {
	case tea.KeyEsc:
		m.leaveSettings()
	case tea.KeyUp:
		if m.cursor > 0 {
			m.cursor--
		}
	case tea.KeyDown:
		if m.cursor < len(m.settingsFields())-1 {
			m.cursor++
		}
	case tea.KeyEnter:
		m.activateField()
	}
	return nil
}

func (m *Model) activateField() {
	fs := m.settingsFields()
	if m.cursor < 0 || m.cursor >= len(fs) {
		return
	}
	f := fs[m.cursor]
	switch f.kind {
	case kindBool:
		m.draft.NativeTools = !m.draft.NativeTools
		m.notice = ""
	case kindChoice:
		order := []config.Provider{config.ProviderOpenAI, config.ProviderAnthropic, config.ProviderMock}
		next := 0
		for i, p := range order {
			if p == m.draft.Provider {
				next = (i + 1) % len(order)
				break
			}
		}
		m.draft.Provider = order[next]
		m.notice = ""
	case kindSecret:
		m.edit = m.draft.APIKey
		m.mode = modeEdit
	default:
		m.edit = f.value
		m.mode = modeEdit
	}
}

// commitEdit stores the edit buffer into the draft; false keeps editing.
func (m *Model) commitEdit() bool {
	fs := m.settingsFields()
	if m.cursor < 0 || m.cursor >= len(fs) {
		return false
	}
	v := strings.TrimSpace(stripControl(m.edit))
	switch fs[m.cursor].key {
	case "base_url":
		m.draft.BaseURL = v
	case "api_key":
		m.draft.APIKey = v
	case "model":
		m.draft.Model = v
	case "max_tokens":
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			m.notice = "max_tokens: нужно целое > 0"
			return false
		}
		m.draft.MaxTokens = n
	case "temperature":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
			m.notice = "temperature: нужно число >= 0"
			return false
		}
		m.draft.Temperature = f
	}
	m.notice = ""
	return true
}

// leaveSettings applies and saves the draft, then returns to chat. The agent
// is rebuilt and a new chat starts; the old chat is saved first.
func (m *Model) leaveSettings() {
	if m.draft == m.app.Cfg {
		m.mode = modeChat
		m.say("настройки: без изменений")
		return
	}
	if !m.commitChat() {
		return
	}
	if err := m.app.Apply(m.draft); err != nil {
		m.notice = "ошибка: " + err.Error()
		return
	}
	m.app.Agent.Confirm = m.confirm
	m.mode = modeChat
	m.chat = nil
	m.scroll = 0
	m.notice = ""
	if err := m.app.Save(); err != nil {
		m.say("настройки применены, но не сохранены: " + err.Error())
	} else {
		m.say("настройки применены, начат новый чат")
	}
}

func (m *Model) settingsView() string {
	m.fieldAt = make(map[int]int)
	var b strings.Builder
	b.WriteString(boldStyle.Render("Настройки"))
	b.WriteString(dimStyle.Render("  ↑/↓, мышь — выбор; Enter — изменить; Esc — применить"))
	b.WriteString("\n\n") // rows 0 and 1

	row := 2
	b.WriteString(dimStyle.Render("Подключение"))
	b.WriteString("\n")
	row++

	for i, f := range m.settingsFields() {
		if f.key == "max_tokens" {
			b.WriteString("\n")
			row++
			b.WriteString(dimStyle.Render("Параметры"))
			b.WriteString("\n")
			row++
		}
		m.fieldAt[row] = i
		marker := "  "
		if i == m.cursor {
			marker = promptStyle.Render("> ")
		}
		val := clip(f.value, 60)
		if f.kind == kindSecret && !(m.mode == modeEdit && i == m.cursor) {
			val = maskSecret(f.value)
		}
		if m.mode == modeEdit && i == m.cursor {
			val = clip(m.edit, 60) + cursorBlock(m.cursorOn)
		}
		b.WriteString(marker + f.label + ": " + val + "\n")
		row++
	}

	if m.mode == modeEdit {
		b.WriteString("\n")
		b.WriteString(dimStyle.Render("Enter — сохранить поле, Esc — отмена"))
		b.WriteString("\n")
	}
	if m.notice != "" {
		b.WriteString("\n")
		b.WriteString(m.notice)
		b.WriteString("\n")
	}
	return b.String()
}
