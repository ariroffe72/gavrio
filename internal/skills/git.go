package skills

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ariroffe72/gavrio/internal/paths"
)

// gavrio never changes what git sees in a repo:
//
//   - Skill folders git tracks are never moved into the store. They stay in
//     the repo, where teammates expect them, and are indexed in place ("kept"
//     skills), the way plugin skills are.
//   - Copies gavrio puts in a repo carry a .gitignore that ignores the whole
//     folder, so they never show up in git status.

// copyIgnore is written into every copy gavrio puts in a repo. "*" matches
// every file in the folder, the .gitignore included, so git ignores it all.
const copyIgnore = "# Added by gavrio for one session; removed when the session ends.\n*\n"

// TrackedSkills returns the names of the folders directly under root that
// hold at least one file git tracks, including files deleted from the working
// tree. It returns nil when root isn't inside a git work tree or git isn't
// installed.
func TrackedSkills(root string) map[string]bool {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// ls-files prints paths relative to the folder it runs in.
	out, err := exec.CommandContext(ctx, "git", "-C", root, "ls-files", "-z", "--", ".").Output()
	if err != nil {
		return nil
	}
	tracked := map[string]bool{}
	for _, p := range bytes.Split(out, []byte{0}) {
		if len(p) == 0 {
			continue
		}
		name, _, _ := strings.Cut(string(p), "/")
		tracked[name] = true
	}
	return tracked
}

// RestoreTracked puts back skills that an older gavrio moved from root into
// the store although git tracks them, so the repo stops showing them as
// deleted. A skill whose place in the repo is taken is left in the store.
func RestoreTracked(root string) ([]MoveResult, error) {
	tracked := TrackedSkills(root)
	if len(tracked) == 0 {
		return nil, nil
	}
	var back []MoveResult
	var errs []error
	for name, m := range loadManifest() {
		if !samePath(filepath.Dir(m.Origin), root) || !tracked[filepath.Base(m.Origin)] {
			continue
		}
		it := RestoreItem{
			Name: name, Store: filepath.Join(paths.Skills(), name), Origin: m.Origin,
			Link: m.Link, Aliases: m.Aliases, Copies: m.Copies, Known: true, Unchecked: !m.LinkChecked,
		}
		if _, err := os.Stat(it.Store); err != nil {
			continue
		}
		it.Action = planAction(it)
		if it.Action != RestoreMove && it.Action != RestoreRelink {
			continue
		}
		if err := restoreOne(it); err != nil {
			errs = append(errs, err)
			continue
		}
		back = append(back, MoveResult{From: it.Store, To: it.Origin})
	}
	return back, errors.Join(errs...)
}

// ---- kept skills: repo skills indexed where they are ----

func loadRepos() []string {
	var dirs []string
	if b, err := os.ReadFile(paths.Repos()); err == nil {
		_ = json.Unmarshal(b, &dirs)
	}
	return dirs
}

func saveRepos(dirs []string) error {
	sort.Strings(dirs)
	b, err := json.MarshalIndent(dirs, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(paths.Repos(), b)
}

// RecordRepo remembers a repo skill folder that still holds skills of its
// own after a sync (the ones git tracks), so they are indexed, and forgets it
// once it holds none.
func RecordRepo(skillsDir string) error {
	has := len(keptIn(skillsDir)) > 0
	dirs := loadRepos()
	for i, d := range dirs {
		if samePath(d, skillsDir) {
			if has {
				return nil
			}
			return saveRepos(append(dirs[:i], dirs[i+1:]...))
		}
	}
	if !has {
		return nil
	}
	return saveRepos(append(dirs, filepath.Clean(skillsDir)))
}

// KeptSkills lists the skills left in place in every recorded repo skill
// folder. Each has Repo set to its folder. Folders that are gone are
// forgotten.
func KeptSkills() []Skill {
	var out []Skill
	dirs := loadRepos()
	live := dirs[:0:0]
	for _, d := range dirs {
		if info, err := os.Stat(d); err != nil || !info.IsDir() {
			continue
		}
		live = append(live, d)
		out = append(out, keptIn(d)...)
	}
	if len(live) != len(dirs) {
		_ = saveRepos(live)
	}
	return out
}

// keptIn lists the real (not gavrio-copied) skills in a repo skill folder.
func keptIn(skillsDir string) []Skill {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil
	}
	var out []Skill
	for _, e := range entries {
		dir := filepath.Join(skillsDir, e.Name())
		if info, err := os.Stat(dir); err != nil || !info.IsDir() || !isSkillDir(dir) || IsInjected(dir) {
			continue
		}
		title, desc, err := ParseSkillFile(filepath.Join(dir, "SKILL.md"))
		if err != nil {
			continue
		}
		out = append(out, Skill{Name: e.Name(), Title: title, Description: desc, Dir: dir, Repo: filepath.Clean(skillsDir)})
	}
	return out
}
