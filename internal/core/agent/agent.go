// Package agent runs the agent loop: assemble the prompt, call the provider,
// parse the streaming response, dispatch the requested action, record the
// result, and repeat until the model says (say) or is done.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/core/providers"
	"bomzh-kod/internal/core/session"
	"bomzh-kod/internal/core/tools"
)

const (
	// maxSteps bounds one Run so a confused model cannot loop forever.
	maxSteps = 64
	// Compaction: above compactAfter messages drop all but the last
	// compactKeep and replace them with a model-written summary.
	compactAfter = 40
	compactKeep  = 20
)

var errRejected = errors.New("rejected")

// summarizePrompt is English to keep token cost low and work on local models.
const summarizePrompt = `Summarize the coding session below in at most 6 short lines. Keep file paths, commands, decisions and unfinished work. No markdown.`

// Agent owns one provider + session and drives the loop.
type Agent struct {
	Provider    providers.Provider
	Session     *session.Session
	Tools       *tools.Registry
	MaxTokens   int
	Temperature float64

	// NativeTools switches to provider-side tool calling. The compact JSON
	// protocol stays the default for weak and local models.
	NativeTools bool

	// Confirm asks the UI before destructive actions (shell.run, fs.write,
	// fs.edit, fs.delete). nil means execute immediately (non-interactive).
	Confirm func(tool, summary string) bool

	// OnTool, when set, receives a factual report after every tool call:
	// command and exit code, or file created/modified/deleted with its path.
	// The UI shows it so the user sees what actually happened.
	OnTool func(string)
}

func New(p providers.Provider, system string) *Agent {
	return &Agent{
		Provider:    p,
		Session:     session.New(system),
		MaxTokens:   4096,
		Temperature: 0.2,
	}
}

// Run sends the user turn (may be empty to continue) and loops over tool
// actions until the model returns say or done.
func (a *Agent) Run(ctx context.Context, userText string, out io.Writer) (protocol.Response, error) {
	if userText != "" {
		a.Session.AddUser(userText)
	}
	for steps := 0; ; steps++ {
		// Count rounds, not messages: compaction keeps the history small, so a
		// message count would never trip.
		if steps >= maxSteps {
			return protocol.Response{}, fmt.Errorf("agent: too many steps")
		}
		a.maybeCompact(ctx)

		if a.NativeTools {
			text, calls, err := a.askNative(ctx, out)
			if err != nil {
				return protocol.Response{}, err
			}
			if len(calls) == 0 {
				return protocol.Response{A: protocol.ActSay, T: text}, nil
			}
			for _, c := range calls {
				args := decodeArgs(c.Args)
				res, err := a.exec(ctx, c.Name, args)
				a.report(c.Name, args, res, err)
				a.addToolMessage(c.ID, res, err)
			}
			continue
		}

		resp, err := a.ask(ctx, out)
		if err != nil {
			return resp, err
		}
		switch resp.A {
		case protocol.ActSay, protocol.ActDone:
			return resp, nil
		case protocol.ActSchema:
			name := arg(resp.X, "n")
			t, ok := a.tool(name)
			if !ok {
				a.toolResult("", fmt.Errorf("unknown tool %s", name))
				continue
			}
			a.Session.AddUser("schema: " + t.Schema())
		case protocol.ActRun:
			a.runTool(ctx, "shell.run", map[string]string{"c": arg(resp.X, "c")})
		case protocol.ActRead:
			a.runTool(ctx, "fs.read", map[string]string{"p": arg(resp.X, "p")})
		case protocol.ActWrite:
			a.runTool(ctx, "fs.write", map[string]string{"p": arg(resp.X, "p"), "c": arg(resp.X, "c")})
		case protocol.ActTool:
			a.runTool(ctx, arg(resp.X, "n"), argsMap(resp.X))
		default:
			a.toolResult("", fmt.Errorf("unknown action %q", resp.A))
		}
	}
}

// ask performs one JSON-protocol round trip: send the session, stream the
// reply to out, parse the first complete JSON object, record it, return it.
func (a *Agent) ask(ctx context.Context, out io.Writer) (protocol.Response, error) {
	if out == nil {
		out = io.Discard
	}
	req := providers.Request{
		System:      a.system(),
		Messages:    a.Session.Messages,
		MaxTokens:   a.MaxTokens,
		Temperature: a.Temperature,
	}
	ch, err := a.Provider.Complete(ctx, req)
	if err != nil {
		return protocol.Response{}, err
	}

	var parser protocol.Parser
	var resp *protocol.Response
	var respErr error
	// The channel is always drained to Done/close; returning early would
	// leak the provider goroutine.
	for ev := range ch {
		if ev.Err != nil {
			respErr = ev.Err
			continue
		}
		if ev.Delta == "" {
			continue
		}
		fmt.Fprint(out, ev.Delta)
		for _, raw := range parser.Feed([]byte(ev.Delta)) {
			if resp == nil {
				r, err := a.finish(raw)
				if err != nil {
					respErr = err
				} else {
					resp = &r
				}
			}
		}
	}
	if resp != nil {
		return *resp, nil
	}
	if respErr != nil {
		return protocol.Response{}, respErr
	}
	return protocol.Response{}, fmt.Errorf("agent: model returned no valid JSON response")
}

// askNative performs one native-tool-calling round trip. It records the
// assistant turn (text + tool calls) and returns both.
func (a *Agent) askNative(ctx context.Context, out io.Writer) (string, []providers.ToolCall, error) {
	if out == nil {
		out = io.Discard
	}
	req := providers.Request{
		System:      a.system(),
		Messages:    a.Session.Messages,
		Tools:       a.toolSpecs(),
		MaxTokens:   a.MaxTokens,
		Temperature: a.Temperature,
	}
	ch, err := a.Provider.Complete(ctx, req)
	if err != nil {
		return "", nil, err
	}
	var text strings.Builder
	var calls []providers.ToolCall
	var outErr error
	for ev := range ch {
		if ev.Err != nil {
			outErr = ev.Err
			continue
		}
		if ev.Delta != "" {
			text.WriteString(ev.Delta)
			fmt.Fprint(out, ev.Delta)
		}
		if ev.ToolCall != nil {
			calls = append(calls, *ev.ToolCall)
		}
	}
	if outErr != nil {
		return text.String(), nil, outErr
	}
	msg := providers.Message{Role: "assistant", Content: text.String()}
	if len(calls) > 0 {
		msg.ToolCalls = calls
	}
	a.Session.Messages = append(a.Session.Messages, msg)
	return text.String(), calls, nil
}

// finish decodes the raw JSON, records it as the assistant turn, returns it.
func (a *Agent) finish(raw []byte) (protocol.Response, error) {
	r, err := protocol.Decode(raw)
	if err != nil {
		return r, err
	}
	a.Session.AddAssistant(string(raw))
	return r, nil
}

// system appends the compacted-history summary, when present.
func (a *Agent) system() string {
	if a.Session.Summary == "" {
		return a.Session.System
	}
	return a.Session.System + "\nContext so far: " + a.Session.Summary
}

// maybeCompact bounds the history. Best effort: a failed summary keeps the
// old history (maxSteps still caps the run).
func (a *Agent) maybeCompact(ctx context.Context) {
	if len(a.Session.Messages) <= compactAfter {
		return
	}
	_ = a.Session.Compact(compactKeep, func(text string) (string, error) {
		return a.summarize(ctx, text)
	})
}

// summarize asks the same model for a short context summary (cheap call).
func (a *Agent) summarize(ctx context.Context, text string) (string, error) {
	ch, err := a.Provider.Complete(ctx, providers.Request{
		System:    summarizePrompt,
		Messages:  []providers.Message{{Role: "user", Content: text}},
		MaxTokens: 512,
	})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	var outErr error
	for ev := range ch {
		if ev.Err != nil {
			outErr = ev.Err
			continue
		}
		b.WriteString(ev.Delta)
	}
	if outErr != nil {
		return "", outErr
	}
	sum := strings.TrimSpace(b.String())
	if sum == "" {
		return "", fmt.Errorf("agent: empty summary")
	}
	return sum, nil
}

// exec runs one named tool, asking for confirmation when required. It does
// not record anything; callers add the outcome to the session.
func (a *Agent) exec(ctx context.Context, name string, args map[string]string) (string, error) {
	t, ok := a.tool(name)
	if !ok {
		return "", fmt.Errorf("unknown tool %s", name)
	}
	if a.Confirm != nil && destructive(name) && !a.Confirm(name, summarizeCall(name, args)) {
		return "", fmt.Errorf("%s: %w", name, errRejected)
	}
	var (
		res string
		err error
	)
	if ct, ok := t.(tools.ContextTool); ok {
		res, err = ct.ExecuteContext(ctx, args)
	} else {
		res, err = t.Execute(args)
	}
	if err != nil {
		// Avoid double prefixes: many tools already name themselves.
		if strings.HasPrefix(err.Error(), name+": ") {
			return res, err
		}
		return res, fmt.Errorf("%s: %w", name, err)
	}
	return res, nil
}

func (a *Agent) runTool(ctx context.Context, name string, args map[string]string) {
	res, err := a.exec(ctx, name, args)
	a.report(name, args, res, err)
	a.toolResult(res, err)
}

// report forwards a factual, client-generated summary to the UI.
func (a *Agent) report(name string, args map[string]string, res string, err error) {
	if a.OnTool == nil {
		return
	}
	a.OnTool(auditLine(name, args, res, err))
}

// auditLine describes what really happened, independent of the model's words.
func auditLine(name string, args map[string]string, res string, err error) string {
	switch name {
	case "shell.run":
		head := "[run] " + args["c"]
		if err != nil {
			return head + "\n" + err.Error()
		}
		return head + "\n" + res
	case "fs.read":
		if err != nil {
			return "[read] " + args["p"] + "\n" + err.Error()
		}
		if body, ok := strings.CutSuffix(res, "\n... truncated"); ok {
			return fmt.Sprintf("[read] %s (truncated at %d bytes)", args["p"], len(body))
		}
		return fmt.Sprintf("[read] %s (%d bytes)", args["p"], len(res))
	case "fs.list":
		p := args["p"]
		if p == "" {
			p = "."
		}
		if err != nil {
			return "[list] " + p + "\n" + err.Error()
		}
		body, truncated := strings.CutSuffix(res, "\n... truncated")
		n := 0
		if strings.TrimSpace(body) != "" {
			n = strings.Count(strings.TrimRight(body, "\n"), "\n") + 1
		}
		more := ""
		if truncated {
			more = "+"
		}
		return fmt.Sprintf("[list] %s (%d%s entries)", p, n, more)
	case "fs.write":
		return "[write] " + resultOrErr(res, err)
	case "fs.edit":
		return "[edit] " + resultOrErr(res, err)
	case "fs.delete":
		return "[delete] " + resultOrErr(res, err)
	}
	return "[" + name + "] " + resultOrErr(res, err)
}

func resultOrErr(res string, err error) string {
	if err != nil {
		return err.Error()
	}
	return res
}

// toolSpecs converts the compact registry schemas to native tool specs.
func (a *Agent) toolSpecs() []providers.ToolSpec {
	if a.Tools == nil {
		return nil
	}
	names := a.Tools.Names()
	specs := make([]providers.ToolSpec, 0, len(names))
	for _, name := range names {
		t, ok := a.Tools.Get(name)
		if !ok {
			continue
		}
		desc, schema := tools.Split(t.Schema())
		specs = append(specs, providers.ToolSpec{Name: name, Desc: desc, Schema: schema})
	}
	return specs
}

func (a *Agent) tool(name string) (tools.Tool, bool) {
	if a.Tools == nil {
		return nil, false
	}
	return a.Tools.Get(name)
}

// toolResult appends a JSON-protocol tool outcome as a user message.
func (a *Agent) toolResult(res string, err error) {
	switch {
	case err != nil && res != "":
		a.Session.AddUser("error: " + err.Error() + "\n" + res)
	case err != nil:
		a.Session.AddUser("error: " + err.Error())
	default:
		a.Session.AddUser("result: " + res)
	}
}

// addToolMessage appends a native tool result (role "tool").
func (a *Agent) addToolMessage(id, res string, err error) {
	content := res
	switch {
	case err != nil && res != "":
		content = "error: " + err.Error() + "\n" + res
	case err != nil:
		content = "error: " + err.Error()
	}
	a.Session.Messages = append(a.Session.Messages, providers.Message{
		Role:       "tool",
		Content:    content,
		ToolCallID: id,
	})
}

func destructive(name string) bool {
	switch name {
	case "shell.run", "fs.write", "fs.edit", "fs.delete":
		return true
	}
	return false
}

func summarizeCall(name string, args map[string]string) string {
	if name == "shell.run" {
		return args["c"]
	}
	return args["p"]
}

// arg returns a string field from a raw JSON object; "" if absent.
func arg(x json.RawMessage, key string) string {
	var m map[string]json.RawMessage
	if len(x) == 0 || json.Unmarshal(x, &m) != nil {
		return ""
	}
	var s string
	if v, ok := m[key]; ok {
		_ = json.Unmarshal(v, &s)
	}
	return s
}

// argsMap decodes x["a"] as the tool argument object.
func argsMap(x json.RawMessage) map[string]string {
	out := map[string]string{}
	var m map[string]json.RawMessage
	if len(x) == 0 || json.Unmarshal(x, &m) != nil {
		return out
	}
	raw, ok := m["a"]
	if !ok {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

// decodeArgs decodes a native tool-call argument object.
func decodeArgs(raw string) map[string]string {
	out := map[string]string{}
	if raw == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}
