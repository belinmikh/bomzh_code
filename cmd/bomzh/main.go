// Command bomzh is the M0 entrypoint: a minimal line-based loop proving the
// whole pipeline (config -> provider -> agent -> protocol -> response).
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"bomzh-kod/internal/config"
	"bomzh-kod/internal/core/agent"
	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/core/providers"
	"bomzh-kod/internal/logo"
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

	sys := cfg.System
	if sys == "" {
		sys = protocol.SystemPrompt
	}

	ag := agent.New(p, sys)
	ag.MaxTokens = cfg.MaxTokens
	ag.Temperature = cfg.Temperature

	fmt.Println(logo.Render())
	fmt.Println("бомж-код (M0). Пустая строка — выход.")
	fmt.Println("provider:", p.Name(), "model:", cfg.Model)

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
		resp, err := ag.Run(ctx, line, os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, "agent:", err)
			continue
		}
		fmt.Println() // newline after the streamed JSON
		switch resp.A {
		case protocol.ActDone:
			return
		case protocol.ActSay:
			// keep looping for the next user line
		default:
			fmt.Printf("[инструмент %q не реализован до M1]\n", resp.A)
		}
	}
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
