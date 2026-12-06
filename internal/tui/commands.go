package tui

import (
	"math"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"bomzh-kod/internal/config"
)

const helpText = `Команды (выполняются из строки ввода):
/config, /settings — настройки (также Ctrl+O или F2)
/resume, /sessions — сохранённые чаты
/new — новый чат (текущий сохраняется)
/provider <openai|anthropic|mock> — без аргумента показывает текущий
/model <имя>
/url <base_url>
/key <api_key>
/set max_tokens <n>
/set temperature <x>
/set native_tools on|off
/set system <текст>
/save — сохранить конфиг
/quit — выход
Прокрутка чата: ↑/↓, PgUp/PgDn, колесо мыши.`

func (m *Model) command(line string) tea.Cmd {
	parts := strings.Fields(line)
	if len(parts) == 0 {
		return nil
	}

	switch parts[0] {
	case "/help", "/?":
		m.say(helpText)
		return nil
	case "/quit", "/exit":
		m.quit()
		return tea.Quit
	}
	if m.busy {
		m.notice = "дождитесь ответа модели"
		return nil
	}

	switch parts[0] {
	case "/config", "/settings":
		m.openSettings()
	case "/resume", "/sessions":
		m.openSessions()
	case "/provider":
		if len(parts) < 2 {
			m.say("provider: " + string(m.app.Cfg.Provider))
			return nil
		}
		cfg := m.app.Cfg
		cfg.Provider = config.Provider(parts[1])
		m.applyConfig(cfg, "provider: "+parts[1])
	case "/model":
		if len(parts) < 2 {
			m.say("model: " + m.app.Cfg.Model)
			return nil
		}
		cfg := m.app.Cfg
		cfg.Model = parts[1]
		m.applyConfig(cfg, "model: "+parts[1])
	case "/url", "/base_url":
		if len(parts) < 2 {
			m.say("base_url: " + m.app.Cfg.BaseURL)
			return nil
		}
		cfg := m.app.Cfg
		cfg.BaseURL = parts[1]
		m.applyConfig(cfg, "base_url обновлён")
	case "/key", "/api_key":
		if len(parts) < 2 {
			m.say("ключ: " + maskSecret(m.app.Cfg.APIKey))
			return nil
		}
		cfg := m.app.Cfg
		cfg.APIKey = parts[1]
		m.applyConfig(cfg, "ключ обновлён")
	case "/set":
		m.set(parts[1:])
	case "/new":
		if !m.commitChat() {
			return nil
		}
		if err := m.app.NewChat(); err != nil {
			m.say("ошибка: " + err.Error())
			return nil
		}
		m.app.Agent.Confirm = m.confirm
		m.chat = nil
		m.scroll = 0
		m.notice = ""
		m.say("— новый чат —")
	case "/save":
		if err := m.app.Save(); err != nil {
			m.say("ошибка сохранения: " + err.Error())
		} else {
			m.say("конфиг сохранён")
		}
	default:
		m.say("неизвестная команда " + parts[0] + " (см. /help)")
	}
	return nil
}

func (m *Model) set(args []string) {
	if len(args) < 2 {
		m.say("формат: /set <параметр> <значение> (см. /help)")
		return
	}
	cfg := m.app.Cfg
	switch args[0] {
	case "max_tokens":
		n, err := strconv.Atoi(args[1])
		if err != nil || n <= 0 {
			m.say("max_tokens: нужно целое > 0")
			return
		}
		cfg.MaxTokens = n
	case "temperature":
		f, err := strconv.ParseFloat(args[1], 64)
		if err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
			m.say("temperature: нужно число >= 0")
			return
		}
		cfg.Temperature = f
	case "native_tools":
		switch args[1] {
		case "on", "1", "true":
			cfg.NativeTools = true
		case "off", "0", "false":
			cfg.NativeTools = false
		default:
			m.say("native_tools: on или off")
			return
		}
	case "system":
		cfg.System = strings.Join(args[1:], " ")
	default:
		m.say("неизвестный параметр " + args[0])
		return
	}
	m.applyConfig(cfg, args[0]+" обновлён")
}

// applyConfig saves the current chat, rebuilds the agent with cfg and starts a
// new chat.
func (m *Model) applyConfig(cfg config.Config, msg string) {
	if !m.commitChat() {
		return
	}
	if err := m.app.Apply(cfg); err != nil {
		m.say("ошибка: " + err.Error())
		return
	}
	m.app.Agent.Confirm = m.confirm
	m.chat = nil
	m.scroll = 0
	m.notice = ""
	if err := m.app.Save(); err != nil {
		m.say(msg + " (не сохранено: " + err.Error() + ")")
		return
	}
	m.say(msg + "; начат новый чат")
}
