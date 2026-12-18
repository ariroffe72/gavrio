package skills

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitRepo makes a git repo at dir, or skips the test when git is missing.
func gitRepo(t *testing.T, dir string) func(args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.autocrlf=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	run("init", "-q")
	return run
}

func TestTrackedSkillsStayAndCopiesAreIgnored(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GAVRIO_HOME", filepath.Join(tmp, "gavrio"))
	repo := filepath.Join(tmp, "repo")
	git := gitRepo(t, repo)
	repoSkills := filepath.Join(repo, ".claude", "skills")

	writeSkill(t, filepath.Join(repoSkills, "deploy"), "deploy", "Deploy this app.")
	git("add", ".")
	git("commit", "-q", "-m", "team skill")
	writeSkill(t, filepath.Join(repoSkills, "scratch"), "scratch", "My own notes.")

	moved, err := MoveIntoStore(repoSkills)
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 1 || !strings.HasSuffix(filepath.ToSlash(moved[0].From), "/scratch") {
		t.Fatalf("want only the untracked skill moved, got %+v", moved)
	}
	if _, err := os.Stat(filepath.Join(repoSkills, "deploy", "SKILL.md")); err != nil {
		t.Fatal("tracked skill was moved out of the repo")
	}

	// The tracked skill is indexed in place.
	if err := RecordRepo(repoSkills); err != nil {
		t.Fatal(err)
	}
	kept := KeptSkills()
	if len(kept) != 1 || kept[0].Name != "deploy" || !samePath(kept[0].Repo, repoSkills) {
		t.Fatalf("kept skills: %+v", kept)
	}

	// A copy gavrio puts in the repo is invisible to git.
	s, err := Get("scratch")
	if err != nil {
		t.Fatal(err)
	}
	dst, err := Inject(s, repo, "s1")
	if err != nil || dst == "" {
		t.Fatalf("inject: %q %v", dst, err)
	}
	if st := git("status", "--porcelain", "--untracked-files=all"); st != "" {
		t.Fatalf("git sees changes after inject:\n%s", st)
	}
	git("add", "-A")
	if st := git("status", "--porcelain"); st != "" {
		t.Fatalf("git add -A staged gavrio's copy:\n%s", st)
	}
	if err := Release(dst, "s1"); err != nil {
		t.Fatal(err)
	}
	if st := git("status", "--porcelain", "--untracked-files=all"); st != "" {
		t.Fatalf("git sees changes after release:\n%s", st)
	}

	// The injected copy isn't counted as a kept skill.
	if _, err := Inject(s, repo, "s2"); err != nil {
		t.Fatal(err)
	}
	if kept := KeptSkills(); len(kept) != 1 {
		t.Fatalf("injected copy counted as kept: %+v", kept)
	}
}

func TestRestoreTrackedPutsBackOldMoves(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GAVRIO_HOME", filepath.Join(tmp, "gavrio"))
	repo := filepath.Join(tmp, "repo")
	git := gitRepo(t, repo)
	repoSkills := filepath.Join(repo, ".claude", "skills")

	writeSkill(t, filepath.Join(repoSkills, "deploy"), "deploy", "Deploy this app.")
	git("add", ".")
	git("commit", "-q", "-m", "team skill")

	// What an older gavrio did: move it out regardless of git.
	dst := filepath.Join(tmp, "gavrio", "skills", "deploy")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := moveDir(filepath.Join(repoSkills, "deploy"), dst); err != nil {
		t.Fatal(err)
	}
	if err := saveManifest(map[string]ManifestEntry{"deploy": {Origin: filepath.Join(repoSkills, "deploy"), LinkChecked: true}}); err != nil {
		t.Fatal(err)
	}
	if st := git("status", "--porcelain"); !strings.Contains(st, "deploy") {
		t.Fatalf("setup: expected a deletion, got %q", st)
	}

	back, err := RestoreTracked(repoSkills)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 1 {
		t.Fatalf("want 1 skill put back, got %+v", back)
	}
	if st := git("status", "--porcelain"); st != "" {
		t.Fatalf("repo not clean after restore:\n%s", st)
	}
	if _, ok := Manifest()["deploy"]; ok {
		t.Fatal("restored skill still in the manifest")
	}
}

func TestTrackedSkillsOutsideGit(t *testing.T) {
	if got := TrackedSkills(t.TempDir()); len(got) != 0 {
		t.Fatalf("want nothing tracked outside git, got %v", got)
	}
}
