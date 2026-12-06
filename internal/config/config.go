// Package config loads and saves the app configuration. Secrets live in a
// separate file so config.json can be shared or committed.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Provider is a supported model backend.
type Provider string

const (
	ProviderOpenAI    Provider = "openai"    // OpenAI-compatible endpoint
	ProviderAnthropic Provider = "anthropic" // Anthropic Messages API
	ProviderMock      Provider = "mock"      // no network, echoes input
)

// SecretsName is the file next to the config that keeps the API key.
const SecretsName = "secrets.json"

// Config holds all settings. APIKey is never written to config.json.
type Config struct {
	Provider    Provider `json:"provider"`
	Model       string   `json:"model"`
	BaseURL     string   `json:"base_url"`
	APIKey      string   `json:"-"`
	MaxTokens   int      `json:"max_tokens"`
	Temperature float64  `json:"temperature"`
	System      string   `json:"system"`       // override system prompt; empty = default
	NativeTools bool     `json:"native_tools"` // use provider-side tool calling
}

// Secrets is the content of secrets.json (mode 0600).
type Secrets struct {
	APIKey string `json:"api_key"`
}

// Default returns a working offline config.
func Default() Config {
	return Config{
		Provider:    ProviderMock,
		Model:       "mock",
		MaxTokens:   4096,
		Temperature: 0.2,
	}
}

// ResolvePath maps an empty path to ./config.json.
func ResolvePath(path string) string {
	if path == "" {
		return "config.json"
	}
	return path
}

func secretsPath(path string) string {
	return filepath.Join(filepath.Dir(ResolvePath(path)), SecretsName)
}

// Load reads config.json (missing default file = defaults) and the adjacent
// secrets.json, then applies BOMZH_API_KEY / BOMZH_MODEL env overrides. An
// explicitly given path must exist; the default ./config.json may be absent.
func Load(path string) (Config, error) {
	cfg := Default()
	p := ResolvePath(path)
	b, err := os.ReadFile(p)
	if err != nil {
		if path != "" || !errors.Is(err, fs.ErrNotExist) {
			return cfg, err
		}
	} else if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, err
	}

	if cfg.APIKey == "" {
		if sb, err := os.ReadFile(secretsPath(path)); err == nil {
			var s Secrets
			if json.Unmarshal(sb, &s) == nil {
				cfg.APIKey = s.APIKey
			}
		}
	}
	// Legacy: older config.json kept api_key inline.
	if cfg.APIKey == "" && len(b) > 0 {
		var legacy struct {
			APIKey string `json:"api_key"`
		}
		if json.Unmarshal(b, &legacy) == nil {
			cfg.APIKey = legacy.APIKey
		}
	}
	if v := os.Getenv("BOMZH_API_KEY"); v != "" {
		cfg.APIKey = v
	}
	if v := os.Getenv("BOMZH_MODEL"); v != "" {
		cfg.Model = v
	}
	// Heal control characters (e.g. a stray NUL from a terminal paste).
	cfg.Provider = Provider(cleanLine(string(cfg.Provider)))
	cfg.Model = cleanLine(cfg.Model)
	cfg.BaseURL = cleanLine(cfg.BaseURL)
	cfg.APIKey = cleanLine(cfg.APIKey)
	cfg.System = clean(cfg.System)
	return cfg, nil
}

// cleanLine strips control characters anywhere in a single-line value and
// trims surrounding space.
func cleanLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s))
}

// clean keeps inner newlines and tabs (the system prompt may contain them)
// but drops other control characters and trims surrounding space.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// Save writes config.json (without the API key) and secrets.json, both with
// mode 0600.
func Save(path string, cfg Config) error {
	p := ResolvePath(path)
	if dir := filepath.Dir(p); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(p, append(b, '\n'), 0o600); err != nil {
		return err
	}
	sb, err := json.MarshalIndent(Secrets{APIKey: cfg.APIKey}, "", "  ")
	if err != nil {
		return err
	}
	sec := secretsPath(path)
	if err := os.WriteFile(sec, append(sb, '\n'), 0o600); err != nil {
		return err
	}
	// WriteFile keeps an existing file's mode; tighten it explicitly.
	_ = os.Chmod(sec, 0o600)
	_ = os.Chmod(p, 0o600)
	return nil
}
