package tools

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
)

// ShellRun runs a shell command and returns its exit code plus combined
// stdout+stderr. A non-zero exit is a normal result, not an error: the model
// and the UI always see the real code.
type ShellRun struct{}

func (*ShellRun) Name() string { return "shell.run" }

func (*ShellRun) Schema() string {
	return `{"name":"shell.run","desc":"run shell command, returns exit code + stdout+stderr (8KB max)","params":{"c":"command"}}`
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
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			// Start failure or cancellation: not a command exit code.
			return "", err
		}
		code = ee.ExitCode()
	}
	return fmt.Sprintf("exit %d\n%s", code, truncate(string(b))), nil
}
