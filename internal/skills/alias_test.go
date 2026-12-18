package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// A ~/.claude/skills entry that links into ~/.agents/skills is one skill.
// Whichever folder gavrio moves first, the store ends with one real copy,
// and restore puts the folder back and the link back to it.
func TestSharedSkillStoredOnceAndRestoredToBoth(t *testing.T) {
	for _, order := range []string{"link-first", "target-first"} {
		t.Run(order, func(t *testing.T) {
			tmp := restoreEnv(t)
			agentsDir := filepath.Join(tmp, "home", ".agents", "skills")
			claudeDir := filepath.Join(tmp, "home", ".claude", "skills")
			target := filepath.Join(agentsDir, "clerk-orgs")
			link := filepath.Join(claudeDir, "clerk-orgs")
			writeSkill(t, target, "clerk-orgs", "Clerk organizations.")
			if err := os.MkdirAll(claudeDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Skipf("cannot create symlinks here: %v", err)
			}

			roots := []string{claudeDir, agentsDir}
			if order == "target-first" {
				roots = []string{agentsDir, claudeDir}
			}
			for _, r := range roots {
				if _, err := MoveIntoStore(r); err != nil {
					t.Fatal(err)
				}
			}

			list, err := List()
			if err != nil || len(list) != 1 {
				t.Fatalf("store has %d skills (%v), want 1: %+v", len(list), err, list)
			}
			stored := filepath.Join(tmp, "gavrio", "skills", "clerk-orgs")
			if isLink(stored) {
				t.Error("store kept the link instead of the folder")
			}
			if _, err := os.Lstat(target); err == nil {
				t.Error("target folder still in ~/.agents/skills")
			}
			if _, err := os.Lstat(link); err == nil {
				t.Error("link still in ~/.claude/skills")
			}
			m := Manifest()["clerk-orgs"]
			if !samePath(m.Origin, target) || len(m.Aliases) != 1 || !samePath(m.Aliases[0], link) {
				t.Errorf("manifest = %+v, want origin %s and alias %s", m, target, link)
			}

			for _, it := range Restore(mustPlan(t)) {
				if !it.Done() {
					t.Fatalf("%s not restored: %s %v", it.Name, it.Action, it.Err)
				}
			}
			if !exists(filepath.Join(target, "SKILL.md")) {
				t.Error("folder not back in ~/.agents/skills")
			}
			if !exists(filepath.Join(link, "SKILL.md")) {
				t.Error("skill not back in ~/.claude/skills")
			}
			if !isLink(link) {
				t.Error("~/.claude/skills entry came back as a copy, not a link")
			}
			if len(Manifest()) != 0 {
				t.Errorf("manifest not emptied: %v", Manifest())
			}
		})
	}
}

// setupLinkedSkill makes ~/.agents/skills/clerk-orgs and a ~/.claude/skills
// link to it, then moves the link into the store the way gavrio versions
// before link recording did (no Link in the manifest).
func setupLinkedSkill(t *testing.T) (tmp, agentsDir, target, link string) {
	t.Helper()
	tmp = restoreEnv(t)
	agentsDir = filepath.Join(tmp, "home", ".agents", "skills")
	claudeDir := filepath.Join(tmp, "home", ".claude", "skills")
	target = filepath.Join(agentsDir, "clerk-orgs")
	link = filepath.Join(claudeDir, "clerk-orgs")
	writeSkill(t, target, "clerk-orgs", "Clerk organizations.")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	if _, err := MoveIntoStore(claudeDir); err != nil {
		t.Fatal(err)
	}
	m := loadManifest()
	e := m["clerk-orgs"]
	e.Link, e.LinkChecked = "", false
	m["clerk-orgs"] = e
	if err := saveManifest(m); err != nil {
		t.Fatal(err)
	}
	return tmp, agentsDir, target, link
}

func checkMergedClerk(t *testing.T, tmp, target, link string) {
	t.Helper()
	list, err := List()
	if err != nil || len(list) != 1 || list[0].Name != "clerk-orgs" {
		t.Fatalf("store = %+v (%v), want just clerk-orgs", list, err)
	}
	if isLink(filepath.Join(tmp, "gavrio", "skills", "clerk-orgs")) {
		t.Error("store kept the link instead of the folder")
	}
	m := Manifest()
	if len(m) != 1 || !samePath(m["clerk-orgs"].Origin, target) ||
		len(m["clerk-orgs"].Aliases) != 1 || !samePath(m["clerk-orgs"].Aliases[0], link) {
		t.Errorf("manifest = %+v", m)
	}
}

func TestOldUnrecordedLinkStillAdopted(t *testing.T) {
	tmp, agentsDir, target, link := setupLinkedSkill(t)
	if _, err := MoveIntoStore(agentsDir); err != nil {
		t.Fatal(err)
	}
	checkMergedClerk(t, tmp, target, link)
}

func TestMergeLinkedDuplicatesRepairsStore(t *testing.T) {
	tmp, _, target, link := setupLinkedSkill(t)
	// What the first Codex build did: the target stored again, suffixed,
	// leaving the store link dangling.
	dup := filepath.Join(tmp, "gavrio", "skills", "clerk-orgs-487dc5")
	if err := os.Rename(target, dup); err != nil {
		t.Fatal(err)
	}
	m := loadManifest()
	m["clerk-orgs-487dc5"] = ManifestEntry{Origin: target, LinkChecked: true}
	if err := saveManifest(m); err != nil {
		t.Fatal(err)
	}

	merged, err := MergeLinkedDuplicates()
	if err != nil || len(merged) != 1 {
		t.Fatalf("merged %v, %v", merged, err)
	}
	checkMergedClerk(t, tmp, target, link)

	for _, it := range Restore(mustPlan(t)) {
		if !it.Done() {
			t.Fatalf("%s not restored: %s %v", it.Name, it.Action, it.Err)
		}
	}
	if !exists(filepath.Join(target, "SKILL.md")) || !isLink(link) {
		t.Error("restore did not put back both the folder and the link")
	}
}

func mustPlan(t *testing.T) []RestoreItem {
	t.Helper()
	items, err := PlanRestore()
	if err != nil {
		t.Fatal(err)
	}
	return items
}
