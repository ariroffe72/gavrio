// Package claude installs gavrio's hooks into Claude Code's user settings.
package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/skills"
)

// Hook events gavrio installs, mapped to the `gavrio run claude <arg>` handler.
var hookEvents = []struct {
	Event, Arg string
	Timeout    int
}{
	{"SessionStart", "session-start", 120},
	{"UserPromptSubmit", "prompt-submit", 45},
	{"SessionEnd", "session-end", 30},
}

// runMarker identifies gavrio's own hook commands so reinstalling replaces
// them instead of adding duplicates.
const runMarker = " run claude "

// Detected reports whether Claude Code's user settings exist on this machine.
func Detected() bool {
	_, err := os.Stat(paths.ClaudeSettings())
	return err == nil
}

// HookCommand is the shell command Claude Code runs for one event.
func HookCommand(binary, arg string) string {
	return fmt.Sprintf("\"%s\"%s%s", filepath.ToSlash(binary), runMarker, arg)
}

// Install merges gavrio's hooks into ~/.claude/settings.json, keeping every
// other setting and hook as is. The previous file is saved next to it first.
// It returns the backup path ("" if there was no file).
func Install(binary string) (string, error) {
	path := paths.ClaudeSettings()
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	updated, err := MergeHooks(raw, binary)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	backup := ""
	if len(raw) > 0 {
		backup = path + ".gavrio-backup-" + time.Now().Format("20060102-150405")
		if err := os.WriteFile(backup, raw, 0o600); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return backup, skills.WriteFileAtomic(path, updated)
}

type kv struct {
	Key   string
	Value json.RawMessage
}

// MergeHooks returns settings JSON with gavrio's hooks added. Top-level key
// order and every value other than "hooks" are preserved byte for byte.
func MergeHooks(raw []byte, binary string) ([]byte, error) {
	return rewriteHooks(raw, binary, true)
}

// rewriteHooks drops gavrio's existing hook entries and, when install is
// true, adds the current ones.
func rewriteHooks(raw []byte, binary string, install bool) ([]byte, error) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	fields, err := decodeObject(raw)
	if err != nil {
		return nil, err
	}

	hooks := map[string][]any{}
	hookPos := -1
	for i, f := range fields {
		if f.Key == "hooks" {
			hookPos = i
			if err := json.Unmarshal(f.Value, &hooks); err != nil {
				return nil, fmt.Errorf("\"hooks\" is not an object of arrays: %w", err)
			}
		}
	}

	// Drop gavrio's previous entries.
	for event, groups := range hooks {
		var keptGroups []any
		for _, g := range groups {
			gm, ok := g.(map[string]any)
			if !ok {
				keptGroups = append(keptGroups, g)
				continue
			}
			list, _ := gm["hooks"].([]any)
			var keptHooks []any
			for _, h := range list {
				if hm, ok := h.(map[string]any); ok {
					if cmd, _ := hm["command"].(string); strings.Contains(cmd, runMarker) && strings.Contains(strings.ToLower(cmd), "gavrio") {
						continue
					}
				}
				keptHooks = append(keptHooks, h)
			}
			if len(list) > 0 && len(keptHooks) == 0 {
				continue
			}
			if len(list) > 0 {
				gm["hooks"] = keptHooks
			}
			keptGroups = append(keptGroups, gm)
		}
		if len(keptGroups) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = keptGroups
		}
	}

	// Add the current ones.
	for _, h := range hookEvents {
		if !install {
			break
		}
		hooks[h.Event] = append(hooks[h.Event], map[string]any{
			"hooks": []any{map[string]any{
				"type":    "command",
				"command": HookCommand(binary, h.Arg),
				"timeout": h.Timeout,
			}},
		})
	}

	hooksJSON, err := marshalNoEscape(hooks)
	if err != nil {
		return nil, err
	}
	if hookPos >= 0 {
		fields[hookPos].Value = hooksJSON
	} else {
		fields = append(fields, kv{"hooks", hooksJSON})
	}

	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, _ := marshalNoEscape(f.Key)
		buf.Write(k)
		buf.WriteByte(':')
		buf.Write(f.Value)
	}
	buf.WriteByte('}')
	var out bytes.Buffer
	if err := json.Indent(&out, buf.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// Uninstall removes gavrio's hooks from settings.json.
func Uninstall() error {
	path := paths.ClaudeSettings()
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cleaned, err := rewriteHooks(raw, "", false)
	if err != nil {
		return err
	}
	return skills.WriteFileAtomic(path, cleaned)
}

func decodeObject(raw []byte) ([]kv, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("settings is not a JSON object")
	}
	var fields []kv
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := tok.(string)
		if !ok {
			return nil, errors.New("invalid object key")
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		fields = append(fields, kv{key, v})
	}
	return fields, nil
}

func marshalNoEscape(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}
