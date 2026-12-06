// Package app wires config, providers, tools and the agent, and rebuilds the
// agent when settings change.
package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"bomzh-kod/internal/config"
	"bomzh-kod/internal/core/agent"
	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/core/providers"
	"bomzh-kod/internal/core/tools"
	"bomzh-kod/internal/history"
)

// App owns the current config, the agent built from it, and the chat that is
// being written to disk.
type App struct {
	Cfg         config.Config
	CfgPath     string
	Agent       *agent.Agent
	Chat        *history.Chat
	SessionsDir string
}

// New builds an App and its first agent.
func New(cfg config.Config, path string) (*App, error) {
	a := &App{Cfg: cfg, CfgPath: path}
	a.SessionsDir = filepath.Join(filepath.Dir(a.savePath()), "sessions")
	a.Chat = history.New()
	if err := a.Rebuild(); err != nil {
		return nil, err
	}
	return a, nil
}

// Apply switches to cfg, rebuilds the agent and starts a fresh chat. On
// failure the previous config, agent and chat are kept.
func (a *App) Apply(cfg config.Config) error {
	prevCfg := a.Cfg
	a.Cfg = cfg
	if err := a.Rebuild(); err != nil {
		a.Cfg = prevCfg
		return err
	}
	a.Chat = history.New()
	return nil
}

// NewChat starts an empty chat (the previous one should be committed first).
func (a *App) NewChat() error {
	prev := a.Chat
	a.Chat = history.New()
	if err := a.Rebuild(); err != nil {
		a.Chat = prev
		return err
	}
	return nil
}

// Commit stores the current agent context and chat log. Empty chats are not
// written.
func (a *App) Commit(log []string) error {
	if a.Chat == nil || a.Agent == nil || a.Agent.Session == nil {
		return nil
	}
	if len(a.Agent.Session.Messages) == 0 {
		return nil
	}
	a.Chat.Log = append([]string(nil), log...)
	a.Chat.Messages = append([]providers.Message(nil), a.Agent.Session.Messages...)
	a.Chat.Summary = a.Agent.Session.Summary
	if a.Chat.Title == "" {
		a.Chat.Title = titleFromLog(log)
	}
	return a.Chat.Save(a.SessionsDir)
}

// Resume restores a saved chat into the agent.
func (a *App) Resume(c *history.Chat) error {
	if err := a.Rebuild(); err != nil {
		return err
	}
	a.Chat = c
	a.Agent.Session.Messages = append([]providers.Message(nil), c.Messages...)
	a.Agent.Session.Summary = c.Summary
	return nil
}

// Sessions lists saved chats, newest first.
func (a *App) Sessions() ([]*history.Chat, error) {
	return history.List(a.SessionsDir)
}

// DeleteChat removes a saved chat; the active chat cannot be deleted.
func (a *App) DeleteChat(id string) error {
	if a.Chat != nil && id == a.Chat.ID {
		return fmt.Errorf("app: cannot delete the active chat")
	}
	return history.Delete(a.SessionsDir, id)
}

func titleFromLog(log []string) string {
	for _, line := range log {
		if !strings.HasPrefix(line, "> ") {
			continue
		}
		t := strings.TrimSpace(strings.TrimPrefix(line, "> "))
		if t == "" || strings.HasPrefix(t, "/") {
			continue
		}
		r := []rune(t)
		if len(r) > 60 {
			return string(r[:60]) + "…"
		}
		return t
	}
	return "чат"
}

// Rebuild recreates the provider, tool registry and agent from Cfg.
func (a *App) Rebuild() error {
	p, err := providerFor(a.Cfg)
	if err != nil {
		return err
	}
	reg := tools.New()
	reg.Register(&tools.FSRead{})
	reg.Register(&tools.FSWrite{})
	reg.Register(&tools.FSList{})
	reg.Register(&tools.FSEdit{})
	reg.Register(&tools.FSDelete{})
	reg.Register(&tools.ShellRun{})

	sys := a.Cfg.System
	if sys == "" {
		if a.Cfg.NativeTools {
			sys = protocol.NativeSystemPrompt
		} else {
			sys = protocol.SystemPrompt(reg.Names())
		}
	}
	ag := agent.New(p, sys)
	ag.Tools = reg
	ag.MaxTokens = a.Cfg.MaxTokens
	ag.Temperature = a.Cfg.Temperature
	ag.NativeTools = a.Cfg.NativeTools
	if a.Agent != nil {
		// Keep the UI hooks across rebuilds.
		ag.Confirm = a.Agent.Confirm
		ag.OnTool = a.Agent.OnTool
	}
	a.Agent = ag
	return nil
}

// Save persists the current config. config.example.json is never overwritten:
// settings go to ./config.json instead.
func (a *App) Save() error {
	return config.Save(a.savePath(), a.Cfg)
}

func (a *App) savePath() string {
	p := config.ResolvePath(a.CfgPath)
	if filepath.Base(p) == "config.example.json" {
		return "config.json"
	}
	return p
}

func providerFor(cfg config.Config) (providers.Provider, error) {
	switch cfg.Provider {
	case config.ProviderOpenAI:
		return providers.NewOpenAI(cfg.Model, cfg.BaseURL, cfg.APIKey), nil
	case config.ProviderAnthropic:
		return providers.NewAnthropic(cfg.Model, cfg.BaseURL, cfg.APIKey), nil
	case config.ProviderMock:
		return providers.NewMock(), nil
	default:
		return nil, fmt.Errorf("unknown provider %q", cfg.Provider)
	}
}
