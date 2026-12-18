package codex

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMergeKeepsOtherHooksAndReplacesOurs(t *testing.T) {
	existing := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"python3 mine.py"}]}]}}`
	once, err := Merge([]byte(existing), "/home/me/.gavrio/bin/gavrio", true)
	if err != nil {
		t.Fatal(err)
	}
	twice, err := Merge(once, "/home/me/.gavrio/bin/gavrio", true)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []map[string]any `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(twice, &doc); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{"SessionStart", "UserPromptSubmit", "SessionEnd"} {
		n := 0
		for _, g := range doc.Hooks[ev] {
			for _, h := range g.Hooks {
				if strings.Contains(h["command"].(string), runMarker) {
					n++
				}
			}
		}
		if n != 1 {
			t.Errorf("%s: %d gavrio hooks, want 1", ev, n)
		}
	}
	if !strings.Contains(string(twice), "python3 mine.py") {
		t.Error("user's own hook lost")
	}

	removed, err := Merge(twice, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(removed), runMarker) {
		t.Errorf("gavrio hooks left after uninstall: %s", removed)
	}
	if !strings.Contains(string(removed), "python3 mine.py") {
		t.Error("user's own hook lost on uninstall")
	}
}

func TestCommandsQuoteOnlyPathsWithSpaces(t *testing.T) {
	cmd, win := Commands("C:/Users/me/.gavrio/bin/gavrio.exe", "prompt-submit")
	if cmd != "C:/Users/me/.gavrio/bin/gavrio.exe run codex prompt-submit" || strings.Contains(win, `"`) {
		t.Errorf("bare path quoted: %q / %q", cmd, win)
	}
	cmd, win = Commands("C:/Users/My Name/.gavrio/bin/gavrio.exe", "session-end")
	if !strings.HasPrefix(cmd, `"C:/Users/My Name/`) || !strings.HasPrefix(win, `& "`) {
		t.Errorf("path with spaces not quoted: %q / %q", cmd, win)
	}
}
