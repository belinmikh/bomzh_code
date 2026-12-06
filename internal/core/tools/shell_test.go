package tools

import (
	"context"
	"strings"
	"testing"
)

func TestShellRunEcho(t *testing.T) {
	out, err := (&ShellRun{}).ExecuteContext(context.Background(), map[string]string{"c": "echo hi"})
	if err != nil {
		t.Fatalf("shell: %v (%q)", err, out)
	}
	if !strings.Contains(out, "exit 0") || !strings.Contains(out, "hi") {
		t.Fatalf("out = %q", out)
	}
}

// A failing command is a normal result: the exit code and output are returned
// so the model and the UI can see what really happened.
func TestShellRunFailureReturnsExitCode(t *testing.T) {
	out, err := (&ShellRun{}).Execute(map[string]string{"c": "echo boom && exit 3"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(out, "exit 3\n") {
		t.Fatalf("missing exit code header: %q", out)
	}
	if !strings.Contains(out, "boom") {
		t.Fatalf("out = %q", out)
	}
}

func TestShellRunMissingCommand(t *testing.T) {
	if _, err := (&ShellRun{}).Execute(nil); err == nil {
		t.Fatal("want error for missing command")
	}
}
