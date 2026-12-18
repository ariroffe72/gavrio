package hookrun

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ariroffe72/gavrio/internal/codex"
	"github.com/ariroffe72/gavrio/internal/paths"
)

// Only agents with gavrio's hooks give up their skills: moving Codex's
// skills while nothing picks them for Codex would just hide them.
func TestSkillDirsOnlyForHookedAgents(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("GAVRIO_HOME", filepath.Join(tmp, "gavrio"))
	repo := filepath.Join(tmp, "repo")

	if got := SkillDirs(repo); len(got) != 0 {
		t.Fatalf("nothing hooked, got %v", got)
	}

	if err := os.MkdirAll(paths.CodexHome(), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := codex.Install(filepath.Join(home, ".gavrio", "bin", "gavrio")); err != nil {
		t.Fatal(err)
	}
	want := []string{paths.AgentsGlobalSkills(), paths.CodexLegacySkills(), paths.AgentsRepoSkills(repo)}
	got := SkillDirs(repo)
	if len(got) != len(want) {
		t.Fatalf("codex hooked: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("dir %d = %s, want %s", i, got[i], want[i])
		}
	}
	for _, d := range got {
		if d == paths.ClaudeGlobalSkills() || d == paths.RepoSkills(repo) {
			t.Errorf("Claude folder %s included though Claude isn't hooked", d)
		}
	}
}
