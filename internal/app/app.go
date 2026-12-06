// Package app wires config, providers, tools and the agent, and rebuilds the
// agent when settings change.
package app

import (
	"fmt"
	"path/filepath"

	"bomzh-kod/internal/config"
	"bomzh-kod/internal/core/agent"
	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/core/providers"
	"bomzh-kod/internal/core/tools"
)

// App owns the current config and the agent built from it.
type App struct {
	Cfg     config.Config
	CfgPath string
	Agent   *agent.Agent
}

// New builds an App and its first agent.
func New(cfg config.Config, path string) (*App, error) {
	a := &App{Cfg: cfg, CfgPath: path}
	if err := a.Rebuild(); err != nil {
		return nil, err
	}
	return a, nil
}

// Apply switches to cfg and rebuilds the agent (the session is reset). On
// failure the previous config and agent are kept.
func (a *App) Apply(cfg config.Config) error {
	prev := a.Cfg
	a.Cfg = cfg
	if err := a.Rebuild(); err != nil {
		a.Cfg = prev
		return err
	}
	return nil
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
		// Keep the UI confirmation hook across rebuilds.
		ag.Confirm = a.Agent.Confirm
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
