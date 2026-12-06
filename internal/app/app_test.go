package app

import (
	"testing"

	"bomzh-kod/internal/config"
)

func TestNewMock(t *testing.T) {
	a, err := New(config.Default(), "")
	if err != nil {
		t.Fatal(err)
	}
	if a.Agent == nil || a.Agent.Provider.Name() != "mock" {
		t.Fatal("agent not built")
	}
	if len(a.Agent.Tools.Names()) != 5 {
		t.Fatalf("tools = %v", a.Agent.Tools.Names())
	}
}

func TestApplyRollsBack(t *testing.T) {
	a, err := New(config.Default(), "")
	if err != nil {
		t.Fatal(err)
	}
	cfg := a.Cfg
	cfg.Provider = "nope"
	if err := a.Apply(cfg); err == nil {
		t.Fatal("want error for unknown provider")
	}
	if a.Cfg.Provider != config.ProviderMock {
		t.Fatalf("config not rolled back: %+v", a.Cfg)
	}
	if a.Agent.Provider.Name() != "mock" {
		t.Fatal("agent replaced on failure")
	}
}

func TestSavePathExample(t *testing.T) {
	a := &App{CfgPath: "config.example.json"}
	if got := a.savePath(); got != "config.json" {
		t.Fatalf("savePath = %q", got)
	}
	a = &App{CfgPath: ""}
	if got := a.savePath(); got != "config.json" {
		t.Fatalf("savePath = %q", got)
	}
	a = &App{CfgPath: "conf/mine.json"}
	if got := a.savePath(); got != "conf/mine.json" {
		t.Fatalf("savePath = %q", got)
	}
}
