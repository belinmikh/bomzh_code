package app

import (
	"path/filepath"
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

func TestCommitResumeDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	a, err := New(config.Default(), path)
	if err != nil {
		t.Fatal(err)
	}
	a.Agent.Session.AddUser("hi")
	a.Agent.Session.AddAssistant(`{"a":"say","t":"ok"}`)
	log := []string{"> hi", "ok"}
	if err := a.Commit(log); err != nil {
		t.Fatal(err)
	}
	if a.Chat.Title != "hi" {
		t.Fatalf("title = %q", a.Chat.Title)
	}
	saved, err := a.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 {
		t.Fatalf("sessions = %d", len(saved))
	}

	b, err := New(config.Default(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Resume(saved[0]); err != nil {
		t.Fatal(err)
	}
	if len(b.Agent.Session.Messages) != 2 || b.Agent.Session.Messages[0].Content != "hi" {
		t.Fatalf("resumed messages = %+v", b.Agent.Session.Messages)
	}
	if b.Chat.Title != "hi" {
		t.Fatalf("resumed title = %q", b.Chat.Title)
	}

	if err := b.DeleteChat(saved[0].ID); err == nil {
		t.Fatal("want error deleting the active chat")
	}
	if err := b.NewChat(); err != nil {
		t.Fatal(err)
	}
	if err := b.DeleteChat(saved[0].ID); err != nil {
		t.Fatal(err)
	}
	left, err := b.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("sessions after delete = %d", len(left))
	}
}

func TestCommitEmptyChatNotSaved(t *testing.T) {
	a, err := New(config.Default(), filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Commit(nil); err != nil {
		t.Fatal(err)
	}
	saved, err := a.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 0 {
		t.Fatalf("empty chat was saved: %d", len(saved))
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
