package tools

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
)

// ShellRun runs a shell command and returns combined stdout+stderr.
type ShellRun struct{}

func (*ShellRun) Name() string { return "shell.run" }

func (*ShellRun) Schema() string {
	return `{"name":"shell.run","desc":"run shell command, returns stdout+stderr (8KB max)","params":{"c":"command"}}`
}

func (s *ShellRun) Execute(args map[string]string) (string, error) {
	return s.ExecuteContext(context.Background(), args)
}

func (*ShellRun) ExecuteContext(ctx context.Context, args map[string]string) (string, error) {
	cmd := args["c"]
	if cmd == "" {
		return "", fmt.Errorf("shell.run: missing %q", "c")
	}
	var c *exec.Cmd
	if runtime.GOOS == "windows" {
		c = exec.CommandContext(ctx, "cmd", "/C", cmd)
	} else {
		c = exec.CommandContext(ctx, "sh", "-c", cmd)
	}
	b, err := c.CombinedOutput()
	return truncate(string(b)), err
}
