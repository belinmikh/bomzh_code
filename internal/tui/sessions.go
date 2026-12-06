package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"bomzh-kod/internal/history"
)

func (m *Model) openSessions() {
	if !m.commitChat() {
		return
	}
	chats, err := m.app.Sessions()
	if err != nil {
		m.say("ошибка: " + err.Error())
		return
	}
	m.chats = chats
	m.sessionCursor = 0
	m.sessionDelete = false
	m.mode = modeSessions
	m.notice = ""
}

func (m *Model) sessionsKey(msg tea.KeyMsg) tea.Cmd {
	if msg.Type == tea.KeyCtrlC {
		m.quit()
		return tea.Quit
	}
	last := len(m.chats) - 1
	move := func(d int) {
		if last < 0 {
			return
		}
		m.sessionCursor += d
		if m.sessionCursor < 0 {
			m.sessionCursor = 0
		}
		if m.sessionCursor > last {
			m.sessionCursor = last
		}
		m.sessionDelete = false
	}
	switch msg.Type {
	case tea.KeyEsc:
		if m.sessionDelete {
			m.sessionDelete = false
			m.notice = ""
			return nil
		}
		m.mode = modeChat
		m.notice = ""
	case tea.KeyUp:
		move(-1)
	case tea.KeyDown:
		move(1)
	case tea.KeyPgUp:
		move(-10)
	case tea.KeyPgDown:
		move(10)
	case tea.KeyHome:
		if last >= 0 {
			m.sessionCursor = 0
			m.sessionDelete = false
		}
	case tea.KeyEnd:
		if last >= 0 {
			m.sessionCursor = last
			m.sessionDelete = false
		}
	case tea.KeyEnter:
		if last >= 0 {
			m.resumeChat(m.chats[m.sessionCursor])
		}
	case tea.KeyDelete:
		m.deleteChat()
	case tea.KeyRunes:
		switch msg.String() {
		case "d", "D", "в", "В":
			m.deleteChat()
		}
	}
	return nil
}

func (m *Model) resumeChat(c *history.Chat) {
	if err := m.app.Resume(c); err != nil {
		m.notice = "ошибка: " + err.Error()
		return
	}
	m.app.Agent.Confirm = m.confirm
	m.chat = append([]string(nil), c.Log...)
	m.scroll = 0
	m.mode = modeChat
	m.notice = ""
	m.sessionDelete = false
}

// deleteChat needs two presses: the first arms, the second deletes.
func (m *Model) deleteChat() {
	if len(m.chats) == 0 {
		return
	}
	c := m.chats[m.sessionCursor]
	if c.ID == m.app.Chat.ID {
		m.notice = "нельзя удалить текущий чат"
		m.sessionDelete = false
		return
	}
	if !m.sessionDelete {
		m.sessionDelete = true
		m.notice = "ещё раз Delete или d — удалить, Esc — отмена"
		return
	}
	if err := m.app.DeleteChat(c.ID); err != nil {
		m.notice = "ошибка: " + err.Error()
		return
	}
	chats, err := m.app.Sessions()
	if err != nil {
		m.notice = "ошибка: " + err.Error()
		return
	}
	m.chats = chats
	if m.sessionCursor >= len(m.chats) && m.sessionCursor > 0 {
		m.sessionCursor = len(m.chats) - 1
	}
	m.sessionDelete = false
	m.notice = "чат удалён"
}

func (m *Model) sessionsView() string {
	m.sessionAt = make(map[int]int)
	var b strings.Builder
	b.WriteString(boldStyle.Render("Сохранённые чаты"))
	b.WriteString(dimStyle.Render("  ↑/↓, мышь — выбор; Enter — открыть; Delete/d — удалить; Esc — назад"))
	b.WriteString("\n\n")

	visible := m.height - 8
	if visible < 3 {
		visible = 3
	}
	n := len(m.chats)
	start := 0
	if m.sessionCursor >= visible {
		start = m.sessionCursor - visible + 1
	}
	if start+visible > n {
		start = n - visible
	}
	if start < 0 {
		start = 0
	}
	end := start + visible
	if end > n {
		end = n
	}

	row := 2
	if n == 0 {
		b.WriteString(dimStyle.Render("нет сохранённых чатов"))
		b.WriteString("\n")
	} else {
		for i := start; i < end; i++ {
			c := m.chats[i]
			m.sessionAt[row] = i
			marker := "  "
			if i == m.sessionCursor {
				marker = promptStyle.Render("> ")
			}
			title := c.Title
			if title == "" {
				title = "(без названия)"
			}
			line := marker + c.Updated.Local().Format("02.01 15:04") + "  " + clip(title, 60)
			if c.ID == m.app.Chat.ID {
				line += dimStyle.Render("  (текущий)")
			}
			b.WriteString(line)
			b.WriteString("\n")
			row++
		}
	}
	if m.sessionDelete {
		b.WriteString("\n")
		b.WriteString(confirmStyle.Render("удалить выбранный чат? ещё раз Delete/d — да, Esc — отмена"))
		b.WriteString("\n")
	}
	if m.notice != "" {
		b.WriteString("\n")
		b.WriteString(m.notice)
		b.WriteString("\n")
	}
	return b.String()
}
