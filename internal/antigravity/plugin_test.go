package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ariroffe72/gavrio/internal/paths"
)

func TestInstallWritesPluginAndUninstallRemovesIt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	bin := filepath.Join(t.TempDir(), "gavrio-src")
	if err := os.WriteFile(bin, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if Installed() {
		t.Fatal("installed before Install")
	}
	if err := Install(bin, "1.2.3"); err != nil {
		t.Fatal(err)
	}
	if !Installed() {
		t.Fatal("not installed after Install")
	}
	if !samePrefix(paths.AntigravityPlugin(), home) {
		t.Fatalf("plugin outside the test home: %s", paths.AntigravityPlugin())
	}
	if b, err := os.ReadFile(Binary()); err != nil || string(b) != "binary" {
		t.Fatalf("binary not copied: %q %v", b, err)
	}

	var hooks struct {
		Hooks map[string][]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"hooks"`
	}
	raw, err := os.ReadFile(filepath.Join(paths.AntigravityPlugin(), "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &hooks); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"SessionStart": "session-start", "UserPromptSubmit": "prompt-submit", "Stop": "turn-end"}
	for ev, arg := range want {
		hs := hooks.Hooks[ev]
		if len(hs) != 1 {
			t.Fatalf("%s: %d handlers", ev, len(hs))
		}
		exe := "./bin/gavrio"
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		if hs[0].Command != exe || len(hs[0].Args) != 3 || hs[0].Args[1] != "antigravity" || hs[0].Args[2] != arg {
			t.Errorf("%s: %+v", ev, hs[0])
		}
	}

	// Reinstalling updates in place.
	if err := Install(bin, "1.2.4"); err != nil {
		t.Fatal(err)
	}
	var m struct{ Version string }
	raw, _ = os.ReadFile(filepath.Join(paths.AntigravityPlugin(), "plugin.json"))
	if json.Unmarshal(raw, &m); m.Version != "1.2.4" {
		t.Fatalf("version not updated: %q", m.Version)
	}

	if err := Uninstall(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(paths.AntigravityPlugin()); !os.IsNotExist(err) {
		t.Fatal("plugin folder still there")
	}
}

func TestUninstallLeavesSomeoneElsesPlugin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := paths.AntigravityPlugin()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{"name":"other"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(); err == nil {
		t.Fatal("removed a plugin that isn't gavrio's")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("other plugin deleted")
	}
}

func TestContextOutput(t *testing.T) {
	b, _ := json.Marshal(ContextOutput("hi"))
	if string(b) != `{"additional_context":"hi"}` {
		t.Fatalf("got %s", b)
	}
}

func samePrefix(p, root string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !filepath.IsAbs(rel) && rel[:2] != ".."
}
