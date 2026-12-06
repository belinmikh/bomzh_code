package history

import (
	"testing"

	"bomzh-kod/internal/core/providers"
)

func TestSaveListDelete(t *testing.T) {
	dir := t.TempDir()

	first := New()
	first.ID = "1"
	first.Title = "first"
	first.Messages = []providers.Message{{Role: "user", Content: "hi"}}
	first.Log = []string{"> hi", "hello"}
	if err := first.Save(dir); err != nil {
		t.Fatal(err)
	}

	second := New()
	second.ID = "2"
	second.Title = "second"
	if err := second.Save(dir); err != nil {
		t.Fatal(err)
	}

	chats, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(chats) != 2 {
		t.Fatalf("chats = %d, want 2", len(chats))
	}
	if chats[0].Title != "second" {
		t.Fatalf("first listed = %q, want second (newest)", chats[0].Title)
	}
	if len(chats[1].Messages) != 1 || chats[1].Log[1] != "hello" {
		t.Fatalf("loaded chat = %+v", chats[1])
	}

	if err := Delete(dir, first.ID); err != nil {
		t.Fatal(err)
	}
	chats, err = List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(chats) != 1 || chats[0].Title != "second" {
		t.Fatalf("after delete = %+v", chats)
	}
}

func TestListMissingDir(t *testing.T) {
	chats, err := List(t.TempDir() + "/nope")
	if err != nil {
		t.Fatal(err)
	}
	if len(chats) != 0 {
		t.Fatalf("chats = %d", len(chats))
	}
}

func TestDeleteBadID(t *testing.T) {
	if err := Delete(t.TempDir(), "../x"); err == nil {
		t.Fatal("want error for unsafe id")
	}
}
