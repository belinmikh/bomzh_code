// Command bomzh is the entrypoint: TUI when stdout is a terminal, otherwise a
// line-based loop for pipes and scripts.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"bomzh-kod/internal/config"
	"bomzh-kod/internal/core/agent"
	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/core/providers"
	"bomzh-kod/internal/core/tools"
	"bomzh-kod/internal/logo"
	"bomzh-kod/internal/tui"
)

func main() {
	cfgPath := flag.String("config", "", "path to JSON config")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}

	p, err := providerFor(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "provider:", err)
		os.Exit(1)
	}

	reg := tools.New()
	reg.Register(&tools.FSRead{})
	reg.Register(&tools.FSWrite{})
	reg.Register(&tools.FSList{})
	reg.Register(&tools.FSEdit{})
	reg.Register(&tools.ShellRun{})

	sys := cfg.System
	if sys == "" {
		if cfg.NativeTools {
			sys = protocol.NativeSystemPrompt
		} else {
			sys = protocol.SystemPrompt(reg.Names())
		}
	}

	ag := agent.New(p, sys)
	ag.Tools = reg
	ag.MaxTokens = cfg.MaxTokens
	ag.Temperature = cfg.Temperature
	ag.NativeTools = cfg.NativeTools

	if isTTY(os.Stdin) && isTTY(os.Stdout) {
		if err := tui.Run(ag); err != nil {
			fmt.Fprintln(os.Stderr, "tui:", err)
			os.Exit(1)
		}
		return
	}
	runLines(ag)
}

// runLines is the non-interactive fallback: one request per line, no confirm.
func runLines(ag *agent.Agent) {
	fmt.Println(logo.Render())
	fmt.Println("бомж-код. Пустая строка — выход.")
	ctx := context.Background()
	sc := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !sc.Scan() {
			break
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			break
		}
		resp, err := ag.Run(ctx, line, io.Discard)
		if err != nil {
			fmt.Fprintln(os.Stderr, "agent:", err)
			continue
		}
		if resp.T != "" {
			fmt.Println(resp.T)
		}
		if resp.A == protocol.ActDone {
			return
		}
	}
}

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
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
