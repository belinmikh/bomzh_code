package tools

import (
	"encoding/json"
	"sort"
)

// compactSchema mirrors the one-line schema format used by Tool.Schema.
type compactSchema struct {
	Name   string            `json:"name"`
	Desc   string            `json:"desc"`
	Params map[string]string `json:"params"`
}

// Split returns the description and a standard JSON Schema for a compact
// one-line tool schema. Native tool calling needs the latter.
func Split(compact string) (desc, jsonSchema string) {
	var s compactSchema
	if err := json.Unmarshal([]byte(compact), &s); err != nil {
		return "", `{"type":"object"}`
	}
	desc = s.Desc
	if len(s.Params) == 0 {
		return desc, `{"type":"object"}`
	}
	props := make(map[string]any, len(s.Params))
	required := make([]string, 0, len(s.Params))
	for k, v := range s.Params {
		props[k] = map[string]string{"type": "string", "description": v}
		required = append(required, k)
	}
	sort.Strings(required)
	b, err := json.Marshal(map[string]any{
		"type":       "object",
		"properties": props,
		"required":   required,
	})
	if err != nil {
		return desc, `{"type":"object"}`
	}
	return desc, string(b)
}
