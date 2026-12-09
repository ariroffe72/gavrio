package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSkill(t *testing.T, dir, name, desc string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: " + name + "\ndescription: >\n  " + desc + "\n---\n\n# " + name + "\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSymlinkedSkill(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GAVRIO_HOME", filepath.Join(tmp, "gavrio"))
	shared := filepath.Join(tmp, "agents", "clerk-orgs")
	writeSkill(t, shared, "clerk-orgs", "Clerk Organizations for B2B SaaS.")
	global := filepath.Join(tmp, "global")
	if err := os.MkdirAll(global, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared, filepath.Join(global, "clerk-orgs")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	if _, err := MoveIntoStore(global); err != nil {
		t.Fatal(err)
	}
	list, err := List()
	if err != nil || len(list) != 1 || list[0].Title != "clerk-orgs" {
		t.Fatalf("symlinked skill not listed: %+v %v", list, err)
	}
	repo := filepath.Join(tmp, "repo")
	dst, err := Inject(list[0], repo, "s1")
	if err != nil || dst == "" {
		t.Fatalf("inject: %q %v", dst, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "SKILL.md")); err != nil {
		t.Fatal("SKILL.md not copied from symlinked skill")
	}
}

func TestMoveInjectRelease(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GAVRIO_HOME", filepath.Join(tmp, "gavrio"))
	global := filepath.Join(tmp, "global")
	repo := filepath.Join(tmp, "repo")
	repoSkills := filepath.Join(repo, ".claude", "skills")

	writeSkill(t, filepath.Join(global, "pdf"), "pdf", "Work with PDF files.")
	writeSkill(t, filepath.Join(repoSkills, "pdf"), "pdf", "Repo-specific PDF rules.")
	writeSkill(t, filepath.Join(repoSkills, "deploy"), "deploy", "Deploy this app.")

	if _, err := MoveIntoStore(global); err != nil {
		t.Fatal(err)
	}
	if _, err := MoveIntoStore(repoSkills); err != nil {
		t.Fatal(err)
	}
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("want 3 stored skills (name clash suffixed), got %+v", list)
	}
	if _, err := os.Stat(filepath.Join(global, "pdf")); !os.IsNotExist(err) {
		t.Fatal("global skill was not moved")
	}
	if list[1].Description != "Deploy this app." && list[0].Description != "Deploy this app." {
		t.Fatalf("frontmatter not parsed: %+v", list)
	}

	// Inject for two sessions, release one: copy stays; release both: gone.
	s, _ := Get("deploy")
	dst, err := Inject(s, repo, "s1")
	if err != nil || dst == "" {
		t.Fatal(err)
	}
	if _, err := Inject(s, repo, "s2"); err != nil {
		t.Fatal(err)
	}
	// SessionStart must not move injected copies back.
	if moved, _ := MoveIntoStore(repoSkills); len(moved) != 0 {
		t.Fatalf("injected copy was moved: %+v", moved)
	}
	if err := Release(dst, "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatal("copy removed while another session still uses it")
	}
	if err := Release(dst, "s2"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("copy not removed")
	}

	// A real repo skill is never overwritten or released.
	writeSkill(t, filepath.Join(repoSkills, "deploy"), "deploy", "mine")
	if dst, _ := Inject(s, repo, "s3"); dst != "" {
		t.Fatal("injected over a real repo skill")
	}
	_ = Release(filepath.Join(repoSkills, "deploy"), "s3")
	if _, err := os.Stat(filepath.Join(repoSkills, "deploy", "SKILL.md")); err != nil {
		t.Fatal("real repo skill deleted")
	}
}
