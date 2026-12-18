package cmd

import (
	"fmt"
	"os"

	"github.com/ariroffe72/gavrio/internal/antigravity"
	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/skills"
)

// installRuntime copies the running gavrio binary to ~/.gavrio/bin, the
// stable path the installed hooks call, and returns that path. If gavrio's
// Antigravity plugin is installed, its own copy is updated too, so every
// agent runs the same version.
func installRuntime() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(paths.Bin(), 0o755); err != nil {
		return "", err
	}
	dst := paths.RuntimeBinary()
	if err := skills.ReplaceExecutable(self, dst); err != nil {
		return "", err
	}
	if antigravity.Installed() {
		if err := antigravity.RefreshBinary(dst); err != nil {
			fmt.Printf("Could not update gavrio in the Antigravity plugin: %v\n", err)
		}
	}
	return dst, nil
}
