// Package protocol defines the compact JSON contract between the agent and
// the model, plus an incremental parser for streaming responses.
package protocol

import (
	"encoding/json"
	"strings"
)

// Action is what the model asks the agent to do in a turn.
type Action string

const (
	ActSay    Action = "say"    // text to the user, then wait for input
	ActRun    Action = "run"    // execute a shell command
	ActRead   Action = "read"   // read a file
	ActWrite  Action = "write"  // write a file
	ActSchema Action = "schema" // request a tool schema
	ActTool   Action = "tool"   // call a named tool
	ActDone   Action = "done"   // task finished
)

// Response is one compact turn from the model.
// Wire format: {"a":"<action>","x":{...},"t":"<short text>"}
type Response struct {
	A Action          `json:"a"`
	X json.RawMessage `json:"x"` // raw args; decoded per action
	T string          `json:"t"` // short user-facing message
}

// SystemPrompt builds the minimal prompt. English costs fewer tokens and is
// more reliable on small/local models than Russian. Tool schemas are NOT
// included: the model asks for one via {"a":"schema","x":{"n":"name"}}.
func SystemPrompt(toolNames []string) string {
	base := `You are a coding agent. Reply with exactly one JSON object per turn, no markdown.
Format: {"a":"<action>","x":{...},"t":"<short text>"}
Actions: say|done|run|read|write|schema|tool.
run: {"c":"cmd"} read: {"p":"path"} write: {"p":"path","c":"content"} schema: {"n":"name"} tool: {"n":"name","a":{...}}.`
	if len(toolNames) == 0 {
		return base
	}
	return base + "\nTools: " + strings.Join(toolNames, " ")
}

// NativeSystemPrompt is used with provider-side tool calling: the API already
// describes the tools, so only behaviour is stated.
const NativeSystemPrompt = `You are a coding agent. Use the provided tools to inspect and change files. Keep replies short.`

// Parser incrementally extracts complete top-level JSON values from a byte
// stream. Feed it each chunk as it arrives; it returns any full objects.
// String/escape/nesting state carries across Feed calls, so a value may be
// split over any number of chunks.
type Parser struct {
	buf     []byte
	pos     int  // next byte index to scan in buf
	depth   int  // brace/bracket nesting depth
	inStr   bool // inside a JSON string
	esc     bool // previous char was a backslash inside a string
	start   int  // buf index where the current top-level value began
	started bool // whether a top-level value is currently open
}

// Feed appends chunk and returns every complete top-level JSON value found.
func (p *Parser) Feed(chunk []byte) [][]byte {
	p.buf = append(p.buf, chunk...)
	var out [][]byte
	for ; p.pos < len(p.buf); p.pos++ {
		c := p.buf[p.pos]
		if p.inStr {
			if p.esc {
				p.esc = false
				continue
			}
			switch c {
			case '\\':
				p.esc = true
			case '"':
				p.inStr = false
			}
			continue
		}
		switch c {
		case '"':
			p.inStr = true
		case '{', '[':
			if p.depth == 0 {
				p.start = p.pos
				p.started = true
			}
			p.depth++
		case '}', ']':
			if p.depth > 0 {
				p.depth--
			}
			if p.depth == 0 && p.started {
				out = append(out, p.buf[p.start:p.pos+1])
				p.started = false
			}
		}
	}

	// Drop everything before the currently open value (or everything, if
	// nothing is open), so the buffer never grows without bound.
	if p.started {
		p.buf = p.buf[p.start:]
		p.pos -= p.start
		p.start = 0
	} else {
		p.buf = nil
		p.pos = 0
	}
	return out
}

// Decode parses one raw JSON value into a Response.
func Decode(raw []byte) (Response, error) {
	var r Response
	err := json.Unmarshal(raw, &r)
	return r, err
}
