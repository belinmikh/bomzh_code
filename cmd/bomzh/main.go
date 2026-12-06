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
	"path/filepath"
	"strings"

	"bomzh-kod/internal/app"
	"bomzh-kod/internal/config"
	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/tui"
	"bomzh-kod/internal/version"
)

func main() {
	cfgPath := flag.String("config", "", "path to JSON config (default ./config.json)")
	flag.Parse()

	path := effectivePath(*cfgPath)
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}

	a, err := app.New(cfg, path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "app:", err)
		os.Exit(1)
	}

	if isTTY(os.Stdin) && isTTY(os.Stdout) {
		if err := tui.Run(a); err != nil {
			fmt.Fprintln(os.Stderr, "tui:", err)
			os.Exit(1)
		}
		return
	}
	runLines(a)
}

// effectivePath treats config.example.json as a template: once ./config.json
// exists (written by the settings screen), it wins over the example.
func effectivePath(path string) string {
	if filepath.Base(config.ResolvePath(path)) != "config.example.json" {
		return path
	}
	if _, err := os.Stat("config.json"); err == nil {
		return "config.json"
	}
	return path
}

// runLines is the non-interactive fallback: one request per line, no confirm.
// No logo here: ANSI art must not leak into pipes and log files.
func runLines(a *app.App) {
	a.Agent.OnTool = func(s string) { fmt.Println(s) }
	fmt.Println("бомж-код v" + version.Version + ". Пустая строка — выход.")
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
		resp, err := a.Agent.Run(ctx, line, io.Discard)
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
