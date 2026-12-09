package claude

import (
	"encoding/json"
	"strings"
	"testing"
)

const existing = `{
  "env": {"A": "1"},
  "hooks": {
    "UserPromptSubmit": [
      {"matcher": "", "hooks": [{"type": "command", "command": "node other.mjs"}]}
    ],
    "PostToolUse": [
      {"matcher": "Skill", "hooks": [{"type": "command", "command": "x && y"}]}
    ]
  },
  "model": "opus"
}`

func TestMergeHooksKeepsOtherSettings(t *testing.T) {
	out, err := MergeHooks([]byte(existing), "C:/Users/me/.gavrio/bin/gavrio.exe")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	// Top-level order preserved.
	if !(strings.Index(s, `"env"`) < strings.Index(s, `"hooks"`) && strings.Index(s, `"hooks"`) < strings.Index(s, `"model"`)) {
		t.Fatalf("top-level order changed:\n%s", s)
	}
	if strings.Contains(s, `\u0026`) {
		t.Fatalf("HTML-escaped command:\n%s", s)
	}
	var parsed struct {
		Hooks map[string][]struct {
			Hooks []struct{ Command string } `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatal(err)
	}
	ups := parsed.Hooks["UserPromptSubmit"]
	if len(ups) != 2 || ups[0].Hooks[0].Command != "node other.mjs" {
		t.Fatalf("existing UserPromptSubmit hook lost: %+v", ups)
	}
	if !strings.Contains(ups[1].Hooks[0].Command, "run claude prompt-submit") {
		t.Fatalf("gavrio hook missing: %+v", ups)
	}
	for _, ev := range []string{"SessionStart", "SessionEnd", "PostToolUse"} {
		if len(parsed.Hooks[ev]) != 1 {
			t.Fatalf("%s: want 1 group, got %d", ev, len(parsed.Hooks[ev]))
		}
	}

	// Reinstalling is idempotent.
	again, err := MergeHooks(out, "C:/Users/me/.gavrio/bin/gavrio.exe")
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != s {
		t.Fatalf("reinstall changed output:\n%s\n---\n%s", s, again)
	}

	// Uninstall removes only gavrio's entries.
	clean, err := rewriteHooks(out, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(clean), "gavrio") || !strings.Contains(string(clean), "node other.mjs") {
		t.Fatalf("bad uninstall:\n%s", clean)
	}
}

func TestMergeHooksEmptyFile(t *testing.T) {
	out, err := MergeHooks(nil, "/home/me/.gavrio/bin/gavrio")
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(out) || !strings.Contains(string(out), "SessionStart") {
		t.Fatalf("bad output:\n%s", out)
	}
}
