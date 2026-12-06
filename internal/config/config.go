// Package config loads the app configuration.
package config

import (
	"encoding/json"
	"os"
)

// Provider is a supported model backend.
type Provider string

const (
	ProviderOpenAI    Provider = "openai"    // OpenAI-compatible endpoint
	ProviderAnthropic Provider = "anthropic" // Anthropic Messages API
	ProviderMock      Provider = "mock"      // no network, echoes input
)

// Config holds all settings. Fields are JSON-tagged; unknown keys are ignored.
type Config struct {
	Provider    Provider `json:"provider"`
	Model       string   `json:"model"`
	BaseURL     string   `json:"base_url"`
	APIKey      string   `json:"api_key"`
	MaxTokens   int      `json:"max_tokens"`
	Temperature float64  `json:"temperature"`
	System      string   `json:"system"`       // override system prompt; empty = default
	NativeTools bool     `json:"native_tools"` // use provider-side tool calling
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

// Load reads a JSON config file (empty path = defaults) and applies
// BOMZH_API_KEY / BOMZH_MODEL env overrides so secrets stay out of the file.
func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return cfg, err
		}
		if err := json.Unmarshal(b, &cfg); err != nil {
			return cfg, err
		}
	}
	if v := os.Getenv("BOMZH_API_KEY"); v != "" {
		cfg.APIKey = v
	}
	if v := os.Getenv("BOMZH_MODEL"); v != "" {
		cfg.Model = v
	}
	return cfg, nil
}
