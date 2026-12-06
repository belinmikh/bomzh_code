package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func need(args map[string]string, key, tool string) (string, error) {
	v := args[key]
	if v == "" {
		return "", fmt.Errorf("%s: missing %q", tool, key)
	}
	return v, nil
}

// FSRead reads a file as text, truncated to maxOutput bytes.
type FSRead struct{}

func (*FSRead) Name() string { return "fs.read" }

func (*FSRead) Schema() string {
	return `{"name":"fs.read","desc":"read file text (8KB max)","params":{"p":"file path"}}`
}

func (*FSRead) Execute(args map[string]string) (string, error) {
	p, err := need(args, "p", "fs.read")
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return truncate(string(b)), nil
}

// FSWrite writes a file, creating parent directories.
type FSWrite struct{}

func (*FSWrite) Name() string { return "fs.write" }

func (*FSWrite) Schema() string {
	return `{"name":"fs.write","desc":"write file (creates dirs)","params":{"p":"file path","c":"content"}}`
}

func (*FSWrite) Execute(args map[string]string) (string, error) {
	p, err := need(args, "p", "fs.write")
	if err != nil {
		return "", err
	}
	if dir := filepath.Dir(p); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(p, []byte(args["c"]), 0o644); err != nil {
		return "", err
	}
	return "ok", nil
}

// FSList lists directory entries, one per line; directories end with "/".
type FSList struct{}

func (*FSList) Name() string { return "fs.list" }

func (*FSList) Schema() string {
	return `{"name":"fs.list","desc":"list dir entries","params":{"p":"dir path (default .)"}}`
}

func (*FSList) Execute(args map[string]string) (string, error) {
	p := args["p"]
	if p == "" {
		p = "."
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, e := range ents {
		b.WriteString(e.Name())
		if e.IsDir() {
			b.WriteByte('/')
		}
		b.WriteByte('\n')
	}
	return truncate(b.String()), nil
}

// FSEdit replaces the first occurrence of "o" with "n" in a file.
type FSEdit struct{}

func (*FSEdit) Name() string { return "fs.edit" }

func (*FSEdit) Schema() string {
	return `{"name":"fs.edit","desc":"replace first match in file","params":{"p":"file path","o":"old text","n":"new text"}}`
}

func (*FSEdit) Execute(args map[string]string) (string, error) {
	p, err := need(args, "p", "fs.edit")
	if err != nil {
		return "", err
	}
	old := args["o"]
	if old == "" {
		return "", fmt.Errorf("fs.edit: missing %q", "o")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	src := string(b)
	if !strings.Contains(src, old) {
		return "", fmt.Errorf("fs.edit: text not found in %s", p)
	}
	out := strings.Replace(src, old, args["n"], 1)
	if err := os.WriteFile(p, []byte(out), 0o644); err != nil {
		return "", err
	}
	return "ok", nil
}
