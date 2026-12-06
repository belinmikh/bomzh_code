package tui

import tea "github.com/charmbracelet/bubbletea"

// mouse handles wheel scrolling, confirmation buttons and session selection.
func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	if msg.Action != tea.MouseActionPress {
		return nil
	}
	switch m.mode {
	case modeSettings, modeEdit:
		return m.settingsMouse(msg)
	case modeSessions:
		return m.sessionsMouse(msg)
	}
	if m.pending != nil {
		if msg.Button == tea.MouseButtonLeft && msg.Y == m.confirmRow {
			m.answerConfirm(msg.X < 9)
		}
		return nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.scrollBy(3)
	case tea.MouseButtonWheelDown:
		m.scrollBy(-3)
	}
	return nil
}

func (m *Model) settingsMouse(msg tea.MouseMsg) tea.Cmd {
	if m.mode == modeEdit {
		return nil
	}
	last := len(m.settingsFields()) - 1
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if m.cursor > 0 {
			m.cursor--
		}
	case tea.MouseButtonWheelDown:
		if m.cursor < last {
			m.cursor++
		}
	case tea.MouseButtonLeft:
		if idx, ok := m.fieldAt[msg.Y]; ok {
			m.cursor = idx
		}
	}
	return nil
}

func (m *Model) sessionsMouse(msg tea.MouseMsg) tea.Cmd {
	last := len(m.chats) - 1
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if m.sessionCursor > 0 {
			m.sessionCursor--
			m.sessionDelete = false
		}
	case tea.MouseButtonWheelDown:
		if m.sessionCursor < last {
			m.sessionCursor++
			m.sessionDelete = false
		}
	case tea.MouseButtonLeft:
		if idx, ok := m.sessionAt[msg.Y]; ok {
			m.sessionCursor = idx
			m.sessionDelete = false
		}
	}
	return nil
}
