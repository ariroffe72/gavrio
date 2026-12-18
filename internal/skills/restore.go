package skills

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/ariroffe72/gavrio/internal/paths"
)

// Restore outcomes.
const (
	RestoreMove     = "move"     // move the stored folder back to its origin
	RestoreRelink   = "relink"   // recreate the link the origin used to be
	RestoreConflict = "conflict" // something already exists at the origin
	RestoreMissing  = "missing"  // the folder that held .claude is gone
	RestoreChanged  = "changed"  // a linked skill's stored copy differs from the link target
)

// RestoreItem is one stored skill and where it goes back to.
type RestoreItem struct {
	Name   string // folder name in the store
	Store  string // its path in the store
	Origin string // where it goes back to
	Link   string // for RestoreRelink: the folder the origin pointed to
	// Aliases are links to Origin that are recreated after it is restored.
	Aliases []string
	// Copies get a copy of Origin after it is restored.
	Copies []string
	Action string // one of the Restore* outcomes
	Known  bool   // the manifest recorded its origin
	// Unchecked: moved by a gavrio that did not record links, so the origin
	// may have been a link whose target still holds the original.
	Unchecked bool
	Err       error // set by Restore when it failed
}

// Done reports whether the item was (or will be) put back.
func (it RestoreItem) Done() bool {
	return it.Err == nil && (it.Action == RestoreMove || it.Action == RestoreRelink)
}

// PlanRestore lists every folder in the store and where it would go back to.
// It changes nothing. Folders with no manifest entry go to the global skills
// folder, so they stay available to the agent.
func PlanRestore() ([]RestoreItem, error) {
	entries, err := os.ReadDir(paths.Skills())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	manifest := loadManifest()
	var items []RestoreItem
	for _, e := range entries {
		store := filepath.Join(paths.Skills(), e.Name())
		if info, err := os.Stat(store); err != nil || !info.IsDir() {
			continue
		}
		it := RestoreItem{Name: e.Name(), Store: store}
		if m, ok := manifest[e.Name()]; ok && m.Origin != "" {
			it.Origin, it.Link, it.Known, it.Unchecked = m.Origin, m.Link, true, !m.LinkChecked
			it.Aliases = m.Aliases
			it.Copies = m.Copies
		} else {
			it.Origin = filepath.Join(paths.ClaudeGlobalSkills(), e.Name())
		}
		it.Action = planAction(it)
		items = append(items, it)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, nil
}

func planAction(it RestoreItem) string {
	if _, err := os.Lstat(it.Origin); err == nil {
		return RestoreConflict
	}
	// <root>/.claude/skills/<name>: put it back only if <root> still exists.
	root := filepath.Dir(filepath.Dir(filepath.Dir(it.Origin)))
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return RestoreMissing
	}
	// The store holds a copy of what the origin linked to. Relink only if the
	// copy still matches the target, so no edit made in the store is lost.
	if it.Link != "" && !isLink(it.Store) {
		if info, err := os.Stat(it.Link); err == nil && info.IsDir() {
			if same, err := sameTree(it.Store, it.Link); err == nil && same {
				return RestoreRelink
			}
			return RestoreChanged
		}
	}
	return RestoreMove
}

// Restore carries out a plan. Each skill is put back and dropped from the
// manifest before the next, so a run that stops partway can be run again.
func Restore(items []RestoreItem) []RestoreItem {
	out := make([]RestoreItem, len(items))
	for i, it := range items {
		if it.Action == RestoreMove || it.Action == RestoreRelink {
			it.Err = restoreOne(it)
		}
		out[i] = it
	}
	return out
}

func restoreOne(it RestoreItem) error {
	if _, err := os.Lstat(it.Origin); err == nil {
		return fmt.Errorf("%s already exists", it.Origin)
	}
	if err := os.MkdirAll(filepath.Dir(it.Origin), 0o755); err != nil {
		return err
	}
	switch it.Action {
	case RestoreRelink:
		if err := os.Symlink(it.Link, it.Origin); err != nil {
			// Windows needs Developer Mode or admin rights for symlinks.
			// The store copy matches the target, so a real folder is safe.
			if err := moveDir(it.Store, it.Origin); err != nil {
				return err
			}
		} else if err := os.RemoveAll(it.Store); err != nil {
			return err
		}
	default:
		if err := moveDir(it.Store, it.Origin); err != nil {
			return err
		}
	}
	if err := restoreAliases(it.Origin, it.Aliases); err != nil {
		return err
	}
	if err := restoreCopies(it.Origin, it.Copies); err != nil {
		return err
	}
	m := loadManifest()
	delete(m, it.Name)
	return saveManifest(m)
}

// restoreAliases recreates each alias as a link to origin, or as a copy where
// links aren't allowed (Windows without Developer Mode). An alias whose place
// is taken, or whose parent folder is gone, is skipped.
func restoreAliases(origin string, aliases []string) error {
	var errs []error
	for _, a := range aliases {
		if _, err := os.Lstat(a); err == nil {
			continue
		}
		if info, err := os.Stat(filepath.Dir(filepath.Dir(a))); err != nil || !info.IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(a), 0o755); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := os.Symlink(origin, a); err != nil {
			if err := copyDir(origin, a); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", a, err))
			}
		}
	}
	return errors.Join(errs...)
}

// restoreCopies puts a copy of origin back at each place that held an
// identical copy. A place that's taken, or whose parent folder is gone, is
// skipped.
func restoreCopies(origin string, copies []string) error {
	var errs []error
	for _, c := range copies {
		if _, err := os.Lstat(c); err == nil {
			continue
		}
		if info, err := os.Stat(filepath.Dir(filepath.Dir(c))); err != nil || !info.IsDir() {
			continue
		}
		if err := copyDir(origin, c); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c, err))
		}
	}
	return errors.Join(errs...)
}

// RemoveInjected deletes a copy gavrio put in a repo, whichever sessions use
// it, and the repo's .claude/skills if that leaves it empty. Folders without
// the marker are never touched.
func RemoveInjected(dir string) (bool, error) {
	if !IsInjected(dir) {
		return false, nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return false, err
	}
	pruneEmpty(filepath.Dir(dir))
	return true, nil
}

// sameTree reports whether two folders hold the same files with the same
// contents (gavrio's marker file aside).
func sameTree(a, b string) (bool, error) {
	ha, err := treeHash(a)
	if err != nil {
		return false, err
	}
	hb, err := treeHash(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(ha, hb), nil
}

func treeHash(root string) ([]byte, error) {
	h := sha256.New()
	var walk func(dir, rel string) error
	walk = func(dir, rel string) error {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range ents { // ReadDir sorts by name
			if e.Name() == InjectedMarker {
				continue
			}
			p, r := filepath.Join(dir, e.Name()), filepath.ToSlash(filepath.Join(rel, e.Name()))
			info, err := os.Stat(p) // follow links, as copyDir does
			if err != nil {
				return err
			}
			if info.IsDir() {
				fmt.Fprintf(h, "d %s\n", r)
				if err := walk(p, r); err != nil {
					return err
				}
				continue
			}
			fmt.Fprintf(h, "f %s %d\n", r, info.Size())
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			_, err = io.Copy(h, f)
			f.Close()
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, ""); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}
