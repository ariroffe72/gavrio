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
			Hooks []struct {
				Command string
				Args    []string
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatal(err)
	}
	ups := parsed.Hooks["UserPromptSubmit"]
	if len(ups) != 2 || ups[0].Hooks[0].Command != "node other.mjs" {
		t.Fatalf("existing UserPromptSubmit hook lost: %+v", ups)
	}
	if g := ups[1].Hooks[0]; g.Command != "C:/Users/me/.gavrio/bin/gavrio.exe" || strings.Join(g.Args, " ") != "run claude prompt-submit" {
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

// Hooks written by older versions as one shell string are replaced, not
// duplicated, when gavrio is reinstalled.
func TestMergeHooksReplacesOldForm(t *testing.T) {
	old := `{"hooks": {"SessionEnd": [{"hooks": [{"type": "command", "command": "\"C:/Users/me/.gavrio/bin/gavrio.exe\" run claude session-end", "timeout": 30}]}]}}`
	out, err := MergeHooks([]byte(old), "C:/Users/me/.gavrio/bin/gavrio.exe")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `\"C:/Users`) {
		t.Fatalf("old shell-form hook kept:\n%s", out)
	}
	if n := strings.Count(string(out), `"session-end"`); n != 1 {
		t.Fatalf("want 1 session-end hook, got %d:\n%s", n, out)
	}
}

func TestSetListingLimit(t *testing.T) {
	// Added when absent, keeping other keys.
	out, changed, err := setListingLimit([]byte(`{"model": "opus"}`), true)
	if err != nil || !changed {
		t.Fatalf("add: changed=%v err=%v", changed, err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m[ListingLimitKey] != float64(ListingLimit) || m["model"] != "opus" {
		t.Fatalf("bad settings after add: %s", out)
	}
	// Removed again when it still has gavrio's value.
	back, changed, err := setListingLimit(out, false)
	if err != nil || !changed || strings.Contains(string(back), ListingLimitKey) {
		t.Fatalf("remove: changed=%v err=%v\n%s", changed, err, back)
	}
	// A value the user chose is never added over or removed.
	user := []byte(`{"` + ListingLimitKey + `": 200}`)
	for _, add := range []bool{true, false} {
		got, changed, err := setListingLimit(user, add)
		if err != nil || changed || string(got) != string(user) {
			t.Fatalf("add=%v touched the user's value: %s", add, got)
		}
	}
}
