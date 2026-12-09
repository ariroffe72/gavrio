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
