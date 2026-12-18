// Package codex installs gavrio's hooks into OpenAI Codex's user hooks file
// (~/.codex/hooks.json, or $CODEX_HOME/hooks.json).
//
// Codex runs non-managed hooks only after the user trusts them in /hooks,
// and asks again whenever a hook's command changes.
package codex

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

// Hook events gavrio installs, mapped to the `gavrio run codex <arg>`
// handler. Timeouts are seconds; Codex caps SessionEnd at 3.
var hookEvents = []struct {
	Event, Arg string
	Timeout    int
}{
	{"SessionStart", "session-start", 120},
	{"UserPromptSubmit", "prompt-submit", 45},
	{"SessionEnd", "session-end", 3},
}

// runMarker identifies gavrio's hooks in hooks.json.
const runMarker = " run codex "

// Detected reports whether Codex is set up on this machine.
func Detected() bool {
	info, err := os.Stat(paths.CodexHome())
	return err == nil && info.IsDir()
}

// Installed reports whether hooks.json has gavrio's hooks.
func Installed() bool {
	raw, err := os.ReadFile(paths.CodexHooks())
	if err != nil {
		return false
	}
	return bytes.Contains(raw, []byte(runMarker))
}

// Commands returns the shell command Codex runs for one gavrio hook, and the
// Windows variant (Codex runs hook commands through a shell). A path with no
// spaces is left bare, which every shell accepts.
func Commands(binary, arg string) (command, windows string) {
	args := "run codex " + arg
	unix := filepath.ToSlash(binary)
	win := filepath.FromSlash(binary)
	if strings.ContainsAny(binary, " \t") {
		return `"` + unix + `" ` + args, `& "` + win + `" ` + args
	}
	return unix + " " + args, win + " " + args
}

func hookEntry(binary, arg string, timeout int) map[string]any {
	cmd, win := Commands(binary, arg)
	return map[string]any{
		"type":           "command",
		"command":        cmd,
		"commandWindows": win,
		"timeout":        timeout,
	}
}

func isGavrioHook(hm map[string]any) bool {
	cmd, _ := hm["command"].(string)
	return strings.Contains(strings.ToLower(cmd), "gavrio") && strings.Contains(cmd, runMarker)
}

// Install merges gavrio's hooks into hooks.json, keeping every other hook,
// after saving the previous file next to it. It returns the backup path ("" if
// there was no file).
func Install(binary string) (string, error) {
	path := paths.CodexHooks()
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	updated, err := Merge(raw, binary, true)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	backup := ""
	if len(bytes.TrimSpace(raw)) > 0 {
		backup = path + ".gavrio-backup-" + time.Now().Format("20060102-150405")
		if err := os.WriteFile(backup, raw, 0o600); err != nil {
			return "", err
		}
	}
	return backup, skills.WriteFileAtomic(path, updated)
}

// Uninstall removes gavrio's hooks from hooks.json. A file left with no hooks
// at all is deleted.
func Uninstall() error {
	path := paths.CodexHooks()
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	cleaned, err := Merge(raw, "", false)
	if err != nil {
		return err
	}
	var doc map[string]any
	if json.Unmarshal(cleaned, &doc) == nil && len(doc) == 0 {
		return os.Remove(path)
	}
	return skills.WriteFileAtomic(path, cleaned)
}

// Merge drops gavrio's hooks from a hooks.json document and, when install is
// true, adds the current ones. Every other key and hook is kept.
func Merge(raw []byte, binary string, install bool) ([]byte, error) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	doc := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, err
		}
	}
	hooks := map[string]any{}
	if h, ok := doc["hooks"]; ok {
		m, ok := h.(map[string]any)
		if !ok {
			return nil, errors.New(`"hooks" is not an object`)
		}
		hooks = m
	}

	for event, v := range hooks {
		groups, ok := v.([]any)
		if !ok {
			continue
		}
		var kept []any
		for _, g := range groups {
			gm, ok := g.(map[string]any)
			if !ok {
				kept = append(kept, g)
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
			kept = append(kept, gm)
		}
		if len(kept) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = kept
		}
	}

	if install {
		for _, h := range hookEvents {
			groups, _ := hooks[h.Event].([]any)
			hooks[h.Event] = append(groups, map[string]any{
				"hooks": []any{hookEntry(binary, h.Arg, h.Timeout)},
			})
		}
	}
	if len(hooks) > 0 {
		doc["hooks"] = hooks
	} else {
		delete(doc, "hooks")
	}

	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
