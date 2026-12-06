// Package tools holds the executable tool tree. Names are dotted
// ("fs.read", "shell.run") so the dots form a tree. Schemas are one compact
// JSON line each and are only shown to the model on request.
package tools

import "context"

// Tool is one executable tool.
type Tool interface {
	Name() string // dotted name
	Schema() string // compact JSON schema, one line
	Execute(args map[string]string) (string, error)
}

// ContextTool is implemented by tools that need cancellation (shell.run).
// The agent type-asserts it and passes the run context.
type ContextTool interface {
	ExecuteContext(ctx context.Context, args map[string]string) (string, error)
}

// maxOutput caps tool output forwarded to the model (bytes). Large files and
// command output would otherwise eat the whole context.
const maxOutput = 8192

// truncate caps s at maxOutput bytes and marks the cut.
func truncate(s string) string {
	if len(s) <= maxOutput {
		return s
	}
	return s[:maxOutput] + "\n... truncated"
}
