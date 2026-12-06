// Package agent runs the agent loop: assemble the prompt, call the provider,
// parse the streaming response, dispatch the requested action, record the
// result, and repeat until the model says (say) or is done.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"bomzh-kod/internal/core/protocol"
	"bomzh-kod/internal/core/providers"
	"bomzh-kod/internal/core/session"
	"bomzh-kod/internal/core/tools"
)

// maxSteps bounds one Run so a confused model cannot loop forever.
const maxSteps = 64

// Agent owns one provider + session and drives the loop.
type Agent struct {
	Provider    providers.Provider
	Session     *session.Session
	Tools       *tools.Registry
	MaxTokens   int
	Temperature float64

	// Confirm asks the UI before destructive actions (shell.run, fs.write,
	// fs.edit). nil means execute immediately (non-interactive mode).
	Confirm func(tool, summary string) bool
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
	for {
		if len(a.Session.Messages) > maxSteps {
			return protocol.Response{}, fmt.Errorf("agent: too many steps")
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
			a.exec(ctx, "shell.run", map[string]string{"c": arg(resp.X, "c")})
		case protocol.ActRead:
			a.exec(ctx, "fs.read", map[string]string{"p": arg(resp.X, "p")})
		case protocol.ActWrite:
			a.exec(ctx, "fs.write", map[string]string{"p": arg(resp.X, "p"), "c": arg(resp.X, "c")})
		case protocol.ActTool:
			a.exec(ctx, arg(resp.X, "n"), argsMap(resp.X))
		default:
			a.toolResult("", fmt.Errorf("unknown action %q", resp.A))
		}
	}
}

// ask performs one round trip: send the session, stream the reply to out,
// parse the first complete JSON object, record it, and return it.
func (a *Agent) ask(ctx context.Context, out io.Writer) (protocol.Response, error) {
	if out == nil {
		out = io.Discard
	}
	req := providers.Request{
		System:      a.Session.System,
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

// finish decodes the raw JSON, records it as the assistant turn, returns it.
func (a *Agent) finish(raw []byte) (protocol.Response, error) {
	r, err := protocol.Decode(raw)
	if err != nil {
		return r, err
	}
	a.Session.AddAssistant(string(raw))
	return r, nil
}

// exec runs one named tool, asking for confirmation when required, and
// records the outcome in the session.
func (a *Agent) exec(ctx context.Context, name string, args map[string]string) {
	t, ok := a.tool(name)
	if !ok {
		a.toolResult("", fmt.Errorf("unknown tool %s", name))
		return
	}
	if a.Confirm != nil && destructive(name) && !a.Confirm(name, summarize(name, args)) {
		a.Session.AddUser("error: rejected")
		return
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
	a.toolResult(res, err)
}

func (a *Agent) tool(name string) (tools.Tool, bool) {
	if a.Tools == nil {
		return nil, false
	}
	return a.Tools.Get(name)
}

// toolResult appends the tool outcome to the session as a user message.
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

func destructive(name string) bool {
	switch name {
	case "shell.run", "fs.write", "fs.edit":
		return true
	}
	return false
}

func summarize(name string, args map[string]string) string {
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
