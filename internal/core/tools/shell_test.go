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
	if !strings.Contains(out, "hi") {
		t.Fatalf("out = %q", out)
	}
}

// A failing command is not fatal for the agent: output is returned along with
// the error so the model can read stderr.
func TestShellRunFailureReturnsOutput(t *testing.T) {
	out, err := (&ShellRun{}).Execute(map[string]string{"c": "echo boom && exit 3"})
	if err == nil {
		t.Fatal("want error")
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
