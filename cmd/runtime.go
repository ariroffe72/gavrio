package cmd

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/skills"
)

// installRuntime copies the running gavrio binary to ~/.gavrio/bin, the
// stable path the installed hooks call, and returns that path.
func installRuntime() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(self); err == nil {
		self = r
	}
	dst := paths.RuntimeBinary()
	if strings.EqualFold(filepath.Clean(self), filepath.Clean(dst)) {
		return dst, nil
	}
	if err := os.MkdirAll(paths.Bin(), 0o755); err != nil {
		return "", err
	}
	tmp := dst + ".new"
	if err := skills.CopyFile(self, tmp); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		// Windows cannot replace a running .exe, but it can rename it aside.
		old := dst + ".old"
		_ = os.Remove(old)
		if rerr := os.Rename(dst, old); rerr != nil {
			return "", err
		}
		if err := os.Rename(tmp, dst); err != nil {
			return "", err
		}
	}
	return dst, nil
}
