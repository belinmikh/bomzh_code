// Package history stores chat transcripts and agent context on disk so chats
// can be resumed or deleted later.
package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"bomzh-kod/internal/core/providers"
)

// seq makes ids unique when two chats are created within one clock tick.
var seq atomic.Int64

// Chat is one saved conversation: the agent context, its summary, and the
// human-readable chat log.
type Chat struct {
	ID       string              `json:"id"`
	Created  time.Time           `json:"created"`
	Updated  time.Time           `json:"updated"`
	Title    string              `json:"title"`
	Messages []providers.Message `json:"messages"`
	Summary  string              `json:"summary,omitempty"`
	Log      []string            `json:"log,omitempty"`
}

// New returns an empty chat with a unique id (nanoseconds).
func New() *Chat {
	now := time.Now()
	return &Chat{
		ID:      fmt.Sprintf("%d%06d", now.UnixNano(), seq.Add(1)%1000000),
		Created: now,
		Updated: now,
	}
}

// Save writes the chat to dir/<id>.json.
func (c *Chat) Save(dir string) error {
	if !safeID(c.ID) {
		return fmt.Errorf("history: bad chat id %q", c.ID)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	c.Updated = time.Now()
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, c.ID+".json"), append(b, '\n'), 0o600)
}

// List returns saved chats, most recently updated first. A missing dir is not
// an error.
func List(dir string) ([]*Chat, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var chats []*Chat
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var c Chat
		if json.Unmarshal(b, &c) != nil || !safeID(c.ID) {
			continue
		}
		// Skip renamed files: Delete looks the id up by filename.
		if e.Name() != c.ID+".json" {
			continue
		}
		chats = append(chats, &c)
	}
	sort.Slice(chats, func(i, j int) bool {
		if chats[i].Updated.Equal(chats[j].Updated) {
			return chats[i].ID > chats[j].ID
		}
		return chats[i].Updated.After(chats[j].Updated)
	})
	return chats, nil
}

// Delete removes one saved chat.
func Delete(dir, id string) error {
	if !safeID(id) {
		return fmt.Errorf("history: bad chat id %q", id)
	}
	return os.Remove(filepath.Join(dir, id+".json"))
}

// safeID keeps ids filename-safe: our ids are decimal nanoseconds.
func safeID(id string) bool {
	if id == "" || len(id) > 32 {
		return false
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
