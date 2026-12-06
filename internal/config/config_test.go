package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")

	cfg := Default()
	cfg.Provider = ProviderOpenAI
	cfg.Model = "m1"
	cfg.BaseURL = "http://example/v1"
	cfg.APIKey = "secret-key"
	cfg.Temperature = 0.5
	cfg.NativeTools = true
	if err := Save(p, cfg); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "secret-key") {
		t.Fatal("api key leaked into config.json")
	}
	sb, err := os.ReadFile(filepath.Join(dir, SecretsName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sb), "secret-key") {
		t.Fatalf("api key missing in %s: %s", SecretsName, sb)
	}

	t.Setenv("BOMZH_API_KEY", "")
	t.Setenv("BOMZH_MODEL", "")
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != ProviderOpenAI || got.Model != "m1" || got.BaseURL != "http://example/v1" {
		t.Fatalf("config = %+v", got)
	}
	if got.APIKey != "secret-key" {
		t.Fatalf("api key = %q", got.APIKey)
	}
	if !got.NativeTools || got.Temperature != 0.5 {
		t.Fatalf("settings = %+v", got)
	}
}

func TestLoadCleansControlChars(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	raw := `{"provider":"openai","model":"deep\u0000seek-chat","base_url":"\u0000https://api.deepseek.com/v1\n"}`
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BOMZH_API_KEY", "")
	t.Setenv("BOMZH_MODEL", "")
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "deepseek-chat" {
		t.Fatalf("model = %q", got.Model)
	}
	if got.BaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("base_url = %q", got.BaseURL)
	}
}

func TestLoadExplicitMissing(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("want error for explicit missing path")
	}
}

func TestEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	if err := Save(p, Default()); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BOMZH_API_KEY", "env-key")
	t.Setenv("BOMZH_MODEL", "env-model")
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.APIKey != "env-key" || got.Model != "env-model" {
		t.Fatalf("env overrides not applied: %+v", got)
	}
}
