package tui

import tea "github.com/charmbracelet/bubbletea"

// mouse handles wheel scrolling in chat and wheel/click selection in settings.
func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	if msg.Action != tea.MouseActionPress {
		return nil
	}
	if m.mode == modeSettings || m.mode == modeEdit {
		return m.settingsMouse(msg)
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
