// Package paths resolves every location gavrio reads or writes.
package paths

import (
	"os"
	"path/filepath"
	"runtime"
)

// Home returns the user's home directory.
func Home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

// Root is ~/.gavrio (override with GAVRIO_HOME).
func Root() string {
	if v := os.Getenv("GAVRIO_HOME"); v != "" {
		return v
	}
	return filepath.Join(Home(), ".gavrio")
}

func Skills() string   { return filepath.Join(Root(), "skills") }
func Models() string   { return filepath.Join(Root(), "models") }
func Bin() string      { return filepath.Join(Root(), "bin") }
func Sessions() string { return filepath.Join(Root(), "sessions") }
func Logs() string     { return filepath.Join(Root(), "logs") }
func Config() string   { return filepath.Join(Root(), "config.json") }
func Index() string    { return filepath.Join(Root(), "skills.idx") }
func Manifest() string { return filepath.Join(Root(), "manifest.json") }

// Repos lists the repo skill folders whose git-tracked skills gavrio indexes
// in place.
func Repos() string { return filepath.Join(Root(), "repos.json") }

// RuntimeBinary is the copy of gavrio that installed hooks invoke.
func RuntimeBinary() string {
	name := "gavrio"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(Bin(), name)
}

// ClaudeDir is ~/.claude.
func ClaudeDir() string          { return filepath.Join(Home(), ".claude") }
func ClaudeSettings() string     { return filepath.Join(ClaudeDir(), "settings.json") }
func ClaudeGlobalSkills() string { return filepath.Join(ClaudeDir(), "skills") }

// RepoSkills is <dir>/.claude/skills.
func RepoSkills(dir string) string { return filepath.Join(dir, ".claude", "skills") }

// CodexHome is ~/.codex (override with CODEX_HOME, as Codex does).
func CodexHome() string {
	if v := os.Getenv("CODEX_HOME"); v != "" {
		return v
	}
	return filepath.Join(Home(), ".codex")
}

// CodexHooks is the user-level hooks file Codex loads.
func CodexHooks() string { return filepath.Join(CodexHome(), "hooks.json") }

// AgentsGlobalSkills is ~/.agents/skills, Codex's user skill folder (also
// used by other agents and skill installers).
func AgentsGlobalSkills() string { return filepath.Join(Home(), ".agents", "skills") }

// CodexLegacySkills is ~/.codex/skills, the user skill folder of older Codex
// versions. Its .system folder holds Codex's bundled skills and is not a skill.
func CodexLegacySkills() string { return filepath.Join(CodexHome(), "skills") }

// AgentsRepoSkills is <dir>/.agents/skills, where Codex reads repo skills.
func AgentsRepoSkills(dir string) string { return filepath.Join(dir, ".agents", "skills") }
