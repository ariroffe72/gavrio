// Package antigravity installs gavrio into Google's Antigravity CLI.
//
// Antigravity's own hooks.json has no prompt-submit event, but its Agent
// Plugins format (1.1.0) does: UserPromptSubmit gets the prompt and returns
// {"additional_context": ...}. So gavrio installs itself as a plugin in
// ~/.gemini/config/plugins/gavrio. Plugin hooks only run executables inside
// the plugin (or on PATH), so the plugin carries its own copy of gavrio in
// bin/, refreshed whenever gavrio's runtime is.
//
// Antigravity has no session-end event: Stop fires at the end of every turn,
// and gavrio releases the turn's skill copies there.
package antigravity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/skills"
)

// PluginName is the plugin's name in Antigravity (/plugin, agy plugin list).
const PluginName = "gavrio"

// Hook events gavrio installs, mapped to the `gavrio run antigravity <arg>`
// handler. Plugin hooks have a fixed 30 s timeout.
var hookEvents = []struct{ Event, Arg string }{
	{"SessionStart", "session-start"},
	{"UserPromptSubmit", "prompt-submit"},
	{"Stop", "turn-end"},
}

// Detected reports whether the Antigravity CLI has run on this machine.
func Detected() bool {
	info, err := os.Stat(paths.AntigravityCLIDir())
	return err == nil && info.IsDir()
}

// Installed reports whether gavrio's plugin is in place.
func Installed() bool {
	raw, err := os.ReadFile(filepath.Join(paths.AntigravityPlugin(), "plugin.json"))
	if err != nil {
		return false
	}
	var m struct{ Name string }
	return json.Unmarshal(raw, &m) == nil && m.Name == PluginName
}

// binaryName is gavrio's file name inside the plugin's bin folder.
func binaryName() string {
	if runtime.GOOS == "windows" {
		return "gavrio.exe"
	}
	return "gavrio"
}

// Binary is the copy of gavrio the plugin's hooks run.
func Binary() string { return filepath.Join(paths.AntigravityPlugin(), "bin", binaryName()) }

// Manifest is the plugin's plugin.json.
func Manifest(version string) []byte {
	return encode(map[string]any{
		"$schema":     "https://agent-plugins.org/schemas/1.1.0/plugin.schema.json",
		"name":        PluginName,
		"version":     version,
		"description": "gavrio: picks the two or three skills each prompt needs from your skill store.",
	})
}

// Hooks is the plugin's hooks.json.
func Hooks() []byte {
	hooks := map[string]any{}
	for _, h := range hookEvents {
		hooks[h.Event] = []any{map[string]any{
			"command": "./bin/" + binaryName(),
			"args":    []string{"run", "antigravity", h.Arg},
		}}
	}
	return encode(map[string]any{
		"$schema": "https://agent-plugins.org/schemas/1.1.0/hooks.schema.json",
		"hooks":   hooks,
	})
}

// Install writes the plugin and copies binary (gavrio's runtime) into it.
// Running it again updates the plugin in place.
func Install(binary, version string) error {
	dir := paths.AntigravityPlugin()
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		return err
	}
	if err := RefreshBinary(binary); err != nil {
		return err
	}
	if err := skills.WriteFileAtomic(filepath.Join(dir, "hooks.json"), Hooks()); err != nil {
		return err
	}
	// The manifest goes last: Installed() is true only once the plugin is whole.
	return skills.WriteFileAtomic(filepath.Join(dir, "plugin.json"), Manifest(version))
}

// RefreshBinary replaces the plugin's copy of gavrio with binary.
func RefreshBinary(binary string) error {
	if err := skills.ReplaceExecutable(binary, Binary()); err != nil {
		return fmt.Errorf("copy gavrio into the plugin: %w", err)
	}
	return nil
}

// Uninstall deletes gavrio's plugin folder. A folder that isn't gavrio's is
// left alone.
func Uninstall() error {
	dir := paths.AntigravityPlugin()
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if !Installed() {
		return fmt.Errorf("%s is not gavrio's plugin; left it alone", dir)
	}
	return os.RemoveAll(dir)
}

// ContextOutput is the UserPromptSubmit output that adds text to the
// model's context.
func ContextOutput(text string) any {
	return map[string]any{"additional_context": text}
}

func encode(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return b.Bytes()
}
