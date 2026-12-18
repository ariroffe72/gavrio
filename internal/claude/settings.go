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

// runMarker identifies hooks written by gavrio versions that used a single
// shell command string, so reinstalling replaces them.
const runMarker = " run claude "

// Detected reports whether Claude Code's user settings exist on this machine.
func Detected() bool {
	_, err := os.Stat(paths.ClaudeSettings())
	return err == nil
}

// Installed reports whether settings.json has gavrio's hooks.
func Installed() bool {
	raw, err := os.ReadFile(paths.ClaudeSettings())
	if err != nil {
		return false
	}
	var s struct {
		Hooks map[string][]struct {
			Hooks []map[string]any `json:"hooks"`
		} `json:"hooks"`
	}
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &s) != nil {
		return false
	}
	for _, groups := range s.Hooks {
		for _, g := range groups {
			for _, h := range g.Hooks {
				if isGavrioHook(h) {
					return true
				}
			}
		}
	}
	return false
}

// hookEntry is the hook Claude Code runs for one event. It uses exec form
// (command plus args): Claude Code starts the binary directly, with no shell,
// so the hook works whether Claude Code would have picked Git Bash or
// PowerShell, and with spaces in the path.
func hookEntry(binary, arg string, timeout int) map[string]any {
	return map[string]any{
		"type":    "command",
		"command": filepath.ToSlash(binary),
		"args":    []any{"run", "claude", arg},
		"timeout": timeout,
	}
}

// isGavrioHook reports whether a hook entry was written by gavrio, in the
// current exec form or the older single-string form.
func isGavrioHook(hm map[string]any) bool {
	cmd, _ := hm["command"].(string)
	if !strings.Contains(strings.ToLower(cmd), "gavrio") {
		return false
	}
	if strings.Contains(cmd, runMarker) {
		return true
	}
	args, _ := hm["args"].([]any)
	return len(args) >= 2 && args[0] == "run" && args[1] == "claude"
}

// ListingLimitKey caps each skill description in Claude Code's skill
// listing. gavrio sets it to ListingLimit so plugin skills, which it cannot
// move, are listed by name only; it picks them by their full description.
const (
	ListingLimitKey = "skillListingMaxDescChars"
	ListingLimit    = 1
)

// listingLimitNote records that gavrio, not the user, set the limit, so
// uninstalling removes only a limit gavrio added.
func listingLimitNote() string { return filepath.Join(paths.Root(), "listing-limit-set") }

// ListingLimited reports whether Claude Code lists skills without
// descriptions because gavrio set the limit.
func ListingLimited() bool {
	_, err := os.Stat(listingLimitNote())
	return err == nil
}

// Install merges gavrio's hooks into ~/.claude/settings.json, keeping every
// other setting and hook as is, and adds the skill listing limit unless the
// user already set one. The previous file is saved next to it first. It
// returns the backup path ("" if there was no file).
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
	updated, added, err := setListingLimit(updated, true)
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
	if err := skills.WriteFileAtomic(path, updated); err != nil {
		return "", err
	}
	if added {
		note := []byte("gavrio added " + ListingLimitKey + " to " + path + "\n")
		if err := skills.WriteFileAtomic(listingLimitNote(), note); err != nil {
			return backup, err
		}
	}
	return backup, nil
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
				if hm, ok := h.(map[string]any); ok && isGavrioHook(hm) {
					continue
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
			"hooks": []any{hookEntry(binary, h.Arg, h.Timeout)},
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
	return encodeObject(fields)
}

// setListingLimit adds the listing limit when add is true and the key is
// absent, or removes it when add is false and it still has gavrio's value. A
// limit the user set or changed is left alone. It reports whether it changed
// the key.
func setListingLimit(raw []byte, add bool) ([]byte, bool, error) {
	fields, err := decodeObject(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	if err != nil {
		return nil, false, err
	}
	pos := -1
	for i, f := range fields {
		if f.Key == ListingLimitKey {
			pos = i
		}
	}
	switch {
	case add && pos < 0:
		fields = append(fields, kv{ListingLimitKey, json.RawMessage(fmt.Sprint(ListingLimit))})
	case !add && pos >= 0 && strings.TrimSpace(string(fields[pos].Value)) == fmt.Sprint(ListingLimit):
		fields = append(fields[:pos], fields[pos+1:]...)
	default:
		return raw, false, nil
	}
	out, err := encodeObject(fields)
	return out, true, err
}

func encodeObject(fields []kv) ([]byte, error) {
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

// Uninstall removes gavrio's hooks from settings.json, and the listing
// limit if gavrio added it and it still has gavrio's value.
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
	if ListingLimited() {
		if cleaned, _, err = setListingLimit(cleaned, false); err != nil {
			return err
		}
	}
	if err := skills.WriteFileAtomic(path, cleaned); err != nil {
		return err
	}
	if err := os.Remove(listingLimitNote()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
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
