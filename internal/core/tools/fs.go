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

// resolvePath expands a leading ~ to the home directory and returns an
// absolute path, so tool results tell the model exactly where a file went.
func resolvePath(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		rest := strings.TrimLeft(p[1:], `/\`)
		if rest == "" {
			return home, nil
		}
		p = filepath.Join(home, rest)
	}
	return filepath.Abs(p)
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
	abs, err := resolvePath(p)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(abs)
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
	abs, err := resolvePath(p)
	if err != nil {
		return "", err
	}
	if dir := filepath.Dir(abs); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	content := args["c"]
	existed := false
	if _, statErr := os.Stat(abs); statErr == nil {
		existed = true
	} else if !os.IsNotExist(statErr) {
		return "", statErr
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		return "", err
	}
	verb := "created"
	if existed {
		verb = "overwrote"
	}
	return fmt.Sprintf("%s %s (%d bytes)", verb, abs, len(content)), nil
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
	abs, err := resolvePath(p)
	if err != nil {
		return "", err
	}
	ents, err := os.ReadDir(abs)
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
	abs, err := resolvePath(p)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	src := string(b)
	if !strings.Contains(src, old) {
		return "", fmt.Errorf("fs.edit: text not found in %s", abs)
	}
	out := strings.Replace(src, old, args["n"], 1)
	if out == src {
		return "unchanged " + abs, nil
	}
	if err := os.WriteFile(abs, []byte(out), 0o644); err != nil {
		return "", err
	}
	return "modified " + abs, nil
}

// FSDelete removes a file.
type FSDelete struct{}

func (*FSDelete) Name() string { return "fs.delete" }

func (*FSDelete) Schema() string {
	return `{"name":"fs.delete","desc":"delete a file","params":{"p":"file path"}}`
}

func (*FSDelete) Execute(args map[string]string) (string, error) {
	p, err := need(args, "p", "fs.delete")
	if err != nil {
		return "", err
	}
	abs, err := resolvePath(p)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if fi.IsDir() {
		return "", fmt.Errorf("fs.delete: is a directory: %s", abs)
	}
	if err := os.Remove(abs); err != nil {
		return "", err
	}
	return "deleted " + abs, nil
}
