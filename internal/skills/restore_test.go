package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// restoreEnv points gavrio and the home folder at a temp dir.
func restoreEnv(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	t.Setenv("GAVRIO_HOME", filepath.Join(tmp, "gavrio"))
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	return tmp
}

func planFor(t *testing.T) map[string]RestoreItem {
	t.Helper()
	items, err := PlanRestore()
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]RestoreItem{}
	for _, it := range items {
		m[it.Name] = it
	}
	return m
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestRestoreRoundTrip(t *testing.T) {
	tmp := restoreEnv(t)
	global := filepath.Join(tmp, "home", ".claude", "skills")
	repoA := filepath.Join(tmp, "a", ".claude", "skills")
	repoB := filepath.Join(tmp, "b", ".claude", "skills")
	writeSkill(t, filepath.Join(global, "deploy"), "deploy", "Deploy things.")
	writeSkill(t, filepath.Join(repoA, "lint"), "lint", "Lint repo a.")
	writeSkill(t, filepath.Join(repoB, "lint"), "lint", "Lint repo b.") // clashes: stored as lint-<hash>
	for _, root := range []string{global, repoA, repoB} {
		if _, err := MoveIntoStore(root); err != nil {
			t.Fatal(err)
		}
	}
	// A skill added straight into the store goes to the global folder.
	writeSkill(t, filepath.Join(tmp, "gavrio", "skills", "loose"), "loose", "No record.")

	items, err := PlanRestore()
	if err != nil || len(items) != 4 {
		t.Fatalf("plan: %d items, %v", len(items), err)
	}
	for _, it := range Restore(items) {
		if !it.Done() {
			t.Errorf("%s not restored: %s %v", it.Name, it.Action, it.Err)
		}
	}
	for _, p := range []string{
		filepath.Join(global, "deploy"), filepath.Join(repoA, "lint"),
		filepath.Join(repoB, "lint"), filepath.Join(global, "loose"),
	} {
		if !exists(filepath.Join(p, "SKILL.md")) {
			t.Errorf("%s not back", p)
		}
	}
	if len(Manifest()) != 0 {
		t.Errorf("manifest not emptied: %v", Manifest())
	}
	if items, _ := PlanRestore(); len(items) != 0 {
		t.Errorf("store not empty after restore: %v", items)
	}
}

func TestRestoreLeavesConflictsAndMissingRepos(t *testing.T) {
	tmp := restoreEnv(t)
	repoA := filepath.Join(tmp, "a", ".claude", "skills")
	repoGone := filepath.Join(tmp, "gone", ".claude", "skills")
	writeSkill(t, filepath.Join(repoA, "fmt"), "fmt", "Format.")
	writeSkill(t, filepath.Join(repoGone, "old"), "old", "Old repo.")
	for _, root := range []string{repoA, repoGone} {
		if _, err := MoveIntoStore(root); err != nil {
			t.Fatal(err)
		}
	}
	writeSkill(t, filepath.Join(repoA, "fmt"), "fmt", "Recreated by the user.")
	if err := os.RemoveAll(filepath.Join(tmp, "gone")); err != nil {
		t.Fatal(err)
	}

	plan := planFor(t)
	if plan["fmt"].Action != RestoreConflict || plan["old"].Action != RestoreMissing {
		t.Fatalf("plan = %+v", plan)
	}
	for _, it := range Restore([]RestoreItem{plan["fmt"], plan["old"]}) {
		if it.Done() || it.Err != nil {
			t.Errorf("%s should be left alone: %+v", it.Name, it)
		}
	}
	title, desc, _ := ParseSkillFile(filepath.Join(repoA, "fmt", "SKILL.md"))
	if title != "fmt" || desc != "Recreated by the user." {
		t.Errorf("user's skill overwritten: %q", desc)
	}
	if !exists(filepath.Join(tmp, "gavrio", "skills", "fmt")) || !exists(filepath.Join(tmp, "gavrio", "skills", "old")) {
		t.Error("left skills must stay in the store")
	}
	if _, ok := Manifest()["fmt"]; !ok {
		t.Error("left skills must keep their manifest entry")
	}
}

func TestRestoreIsResumable(t *testing.T) {
	tmp := restoreEnv(t)
	repo := filepath.Join(tmp, "a", ".claude", "skills")
	writeSkill(t, filepath.Join(repo, "one"), "one", "One.")
	writeSkill(t, filepath.Join(repo, "two"), "two", "Two.")
	if _, err := MoveIntoStore(repo); err != nil {
		t.Fatal(err)
	}
	plan := planFor(t)
	Restore([]RestoreItem{plan["one"]}) // a run that stopped after one skill
	plan = planFor(t)
	if len(plan) != 1 || plan["two"].Action != RestoreMove {
		t.Fatalf("second plan = %+v", plan)
	}
	Restore([]RestoreItem{plan["two"]})
	if !exists(filepath.Join(repo, "one", "SKILL.md")) || !exists(filepath.Join(repo, "two", "SKILL.md")) {
		t.Error("not every skill came back")
	}
}

func TestRestoreRelinksAndKeepsChangedCopies(t *testing.T) {
	tmp := restoreEnv(t)
	global := filepath.Join(tmp, "home", ".claude", "skills")
	shared := filepath.Join(tmp, "shared")
	writeSkill(t, filepath.Join(shared, "same"), "same", "Unchanged.")
	writeSkill(t, filepath.Join(shared, "edited"), "edited", "Original.")
	if err := os.MkdirAll(global, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"same", "edited"} {
		if err := os.Symlink(filepath.Join(shared, n), filepath.Join(global, n)); err != nil {
			t.Skipf("cannot create symlinks here: %v", err)
		}
	}
	if _, err := MoveIntoStore(global); err != nil {
		t.Fatal(err)
	}
	m := Manifest()
	if !samePath(m["same"].Link, filepath.Join(shared, "same")) || !m["same"].LinkChecked {
		t.Fatalf("link not recorded: %+v", m["same"])
	}
	// A rename moves the link itself into the store; simulate the copy
	// fallback (another drive) by replacing the stored links with copies.
	for _, n := range []string{"same", "edited"} {
		store := filepath.Join(tmp, "gavrio", "skills", n)
		if err := os.Remove(store); err != nil {
			t.Fatal(err)
		}
		if err := copyDir(filepath.Join(shared, n), store); err != nil {
			t.Fatal(err)
		}
	}
	writeSkill(t, filepath.Join(tmp, "gavrio", "skills", "edited"), "edited", "Edited in the store.")

	plan := planFor(t)
	if plan["same"].Action != RestoreRelink || plan["edited"].Action != RestoreChanged {
		t.Fatalf("plan = %+v", plan)
	}
	if it := Restore([]RestoreItem{plan["same"]})[0]; !it.Done() {
		t.Fatalf("relink failed: %v", it.Err)
	}
	if !exists(filepath.Join(global, "same", "SKILL.md")) || exists(filepath.Join(tmp, "gavrio", "skills", "same")) {
		t.Error("relinked skill not back, or store copy kept")
	}
	if !exists(filepath.Join(tmp, "gavrio", "skills", "edited")) {
		t.Error("changed copy must stay in the store")
	}
}

func TestRemoveInjectedOnlyTouchesMarkedCopies(t *testing.T) {
	tmp := restoreEnv(t)
	repo := filepath.Join(tmp, "a")
	writeSkill(t, filepath.Join(tmp, "gavrio", "skills", "x"), "x", "X.")
	writeSkill(t, filepath.Join(repo, ".claude", "skills", "mine"), "mine", "User's own.")
	s, err := Get("x")
	if err != nil {
		t.Fatal(err)
	}
	dst, err := Inject(s, repo, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Inject(s, repo, "s2"); err != nil { // two sessions share it
		t.Fatal(err)
	}
	if gone, err := RemoveInjected(dst); !gone || err != nil || exists(dst) {
		t.Fatalf("copy not removed: %v %v", gone, err)
	}
	if gone, _ := RemoveInjected(filepath.Join(repo, ".claude", "skills", "mine")); gone {
		t.Error("removed a skill gavrio did not put there")
	}
}
