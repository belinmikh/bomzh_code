package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFSWriteReadEdit(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "a.txt")
	if _, err := (&FSWrite{}).Execute(map[string]string{"p": p, "c": "hello world\nsecond"}); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := (&FSRead{}).Execute(map[string]string{"p": p})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got != "hello world\nsecond" {
		t.Fatalf("read = %q", got)
	}
	msg, err := (&FSEdit{}).Execute(map[string]string{"p": p, "o": "world", "n": "there"})
	if err != nil {
		t.Fatalf("edit: %v", err)
	}
	if !strings.Contains(msg, "modified") {
		t.Fatalf("edit result = %q", msg)
	}
	got, err = (&FSRead{}).Execute(map[string]string{"p": p})
	if err != nil {
		t.Fatalf("read after edit: %v", err)
	}
	if got != "hello there\nsecond" {
		t.Fatalf("after edit = %q", got)
	}
}

func TestFSEditOnlyFirstMatch(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(p, []byte("a a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (&FSEdit{}).Execute(map[string]string{"p": p, "o": "a", "n": "b"}); err != nil {
		t.Fatal(err)
	}
	got, _ := (&FSRead{}).Execute(map[string]string{"p": p})
	if got != "b a" {
		t.Fatalf("got %q", got)
	}
}

func TestFSEditNotFound(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(p, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (&FSEdit{}).Execute(map[string]string{"p": p, "o": "zzz", "n": "x"}); err == nil {
		t.Fatal("want error for missing match")
	}
}

func TestFSReadTruncates(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.txt")
	content := strings.Repeat("x", maxOutput+100)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := (&FSRead{}).Execute(map[string]string{"p": p})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "... truncated") {
		t.Fatal("want truncation marker")
	}
	if len(got) > maxOutput+len("\n... truncated") {
		t.Fatalf("not truncated: %d bytes", len(got))
	}
}

func TestFSList(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := (&FSList{}).Execute(map[string]string{"p": dir})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "a.txt\n") || !strings.Contains(got, "sub/\n") {
		t.Fatalf("list = %q", got)
	}
}

func TestFSMissingArg(t *testing.T) {
	if _, err := (&FSRead{}).Execute(nil); err == nil {
		t.Fatal("want error for missing path")
	}
}

func TestResolveTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	got, err := resolvePath("~/sub/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "sub", "a.txt")
	if got != want {
		t.Fatalf("resolvePath = %q, want %q", got, want)
	}
	got, err = resolvePath("~")
	if err != nil {
		t.Fatal(err)
	}
	if got != home {
		t.Fatalf("resolvePath(~) = %q", got)
	}
}

func TestFSWriteReportsAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	msg, err := (&FSWrite{}).Execute(map[string]string{"p": p, "c": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, p) || !strings.Contains(msg, "created") {
		t.Fatalf("result = %q, want created + absolute path %q", msg, p)
	}
	msg, err = (&FSWrite{}).Execute(map[string]string{"p": p, "c": "xy"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "overwrote") {
		t.Fatalf("second write = %q", msg)
	}
}

func TestFSDelete(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if _, err := (&FSWrite{}).Execute(map[string]string{"p": p, "c": "x"}); err != nil {
		t.Fatal(err)
	}
	msg, err := (&FSDelete{}).Execute(map[string]string{"p": p})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "deleted") || !strings.Contains(msg, p) {
		t.Fatalf("delete result = %q", msg)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("file still exists: %v", err)
	}
}
