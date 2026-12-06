// Package protocol defines the compact JSON contract between the agent and
// the model, plus an incremental parser for streaming responses.
package protocol

import (
	"encoding/json"
)

// Action is what the model asks the agent to do in a turn.
type Action string

const (
	ActSay   Action = "say"   // text to the user, then wait for input
	ActRun   Action = "run"   // execute a shell command (M1)
	ActRead  Action = "read"  // read a file (M1)
	ActWrite Action = "write" // write a file (M1)
	ActDone  Action = "done"  // task finished
)

// Response is one compact turn from the model.
// Wire format: {"a":"<action>","x":{...},"t":"<short text>"}
type Response struct {
	A Action          `json:"a"`
	X json.RawMessage `json:"x"` // raw args; decoded per action
	T string          `json:"t"` // short user-facing message
}

// SystemPrompt is the minimal prompt. English costs fewer tokens and is more
// reliable on small/local models than Russian.
const SystemPrompt = `You are a coding agent. Reply with exactly one JSON object per turn, no markdown.
Format: {"a":"<action>","x":{...},"t":"<short text>"}
Actions: say|run|read|write|done. Fetch a tool's schema with tool("<name>") before using it.`

// Parser incrementally extracts complete top-level JSON values from a byte
// stream. Feed it each chunk as it arrives; it returns any full objects.
type Parser struct {
	buf   []byte
	depth int
	inStr bool
	esc   bool
}

// Feed appends chunk and returns every complete top-level JSON value found.
func (p *Parser) Feed(chunk []byte) [][]byte {
	p.buf = append(p.buf, chunk...)
	var out [][]byte
	start := -1

	for i := 0; i < len(p.buf); i++ {
		c := p.buf[i]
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
			if p.depth == 0 {
				start = i
			}
		case '{', '[':
			if p.depth == 0 {
				start = i
			}
			p.depth++
		case '}', ']':
			if p.depth > 0 {
				p.depth--
			}
			if p.depth == 0 && start >= 0 {
				out = append(out, p.buf[start:i+1])
				start = -1
			}
		}
	}

	// Keep only the unclosed tail; drop everything already emitted.
	if p.depth > 0 && start >= 0 {
		p.buf = p.buf[start:]
	} else {
		p.buf = nil
	}
	return out
}

// Decode parses one raw JSON value into a Response.
func Decode(raw []byte) (Response, error) {
	var r Response
	err := json.Unmarshal(raw, &r)
	return r, err
}
