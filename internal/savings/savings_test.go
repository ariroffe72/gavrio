package savings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ariroffe72/gavrio/internal/skills"
	"github.com/ariroffe72/gavrio/internal/stats"
	"github.com/ariroffe72/gavrio/internal/tokens"
)

func writeSkill(t *testing.T, dir, name, desc string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: " + name + "\ndescription: " + desc + "\n---\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestComputeDedupesAndCounts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GAVRIO_HOME", filepath.Join(home, ".gavrio"))

	global := filepath.Join(home, ".claude", "skills")
	writeSkill(t, filepath.Join(global, "pdf"), "pdf", "Read, fill and merge PDF files.")
	repoA := filepath.Join(home, "a", ".claude", "skills")
	repoB := filepath.Join(home, "b", ".claude", "skills")
	// Same skill vendored into two repos: stored twice, counted once.
	writeSkill(t, filepath.Join(repoA, "deploy"), "deploy", "Deploy the app.")
	writeSkill(t, filepath.Join(repoB, "deploy"), "deploy", "Deploy the app.")
	for _, d := range []string{global, repoA, repoB} {
		if _, err := skills.MoveIntoStore(d); err != nil {
			t.Fatal(err)
		}
	}

	inv, err := Compute()
	if err != nil {
		t.Fatal(err)
	}
	if inv.Folders != 3 || inv.Unique() != 2 || inv.Global != 1 || inv.Repo != 1 {
		t.Fatalf("got folders=%d unique=%d global=%d repo=%d", inv.Folders, inv.Unique(), inv.Global, inv.Repo)
	}
	want := tokens.Count(tokens.ListingLine("pdf", "Read, fill and merge PDF files.")) +
		tokens.Count(tokens.ListingLine("deploy", "Deploy the app."))
	if inv.ListingTokens != want || want == 0 {
		t.Fatalf("listing tokens %d, want %d", inv.ListingTokens, want)
	}
}

func TestStatsSum(t *testing.T) {
	t.Setenv("GAVRIO_HOME", t.TempDir())
	for _, e := range []stats.Event{
		{Kind: stats.KindSession, Session: "a", ListingTokens: 1000},
		{Kind: stats.KindPrompt, Session: "a"},
		{Kind: stats.KindInject, Session: "a", InjectedTokens: 120},
		{Kind: stats.KindSession, Session: "b", ListingTokens: 1000},
	} {
		if err := stats.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	evs, err := stats.Read()
	if err != nil {
		t.Fatal(err)
	}
	tot := stats.Sum(evs)
	if tot.Sessions != 2 || tot.Prompts != 1 || tot.Injections != 1 || tot.ListingTokens != 2000 || tot.Net() != 1880 {
		t.Fatalf("bad totals: %+v net=%d", tot, tot.Net())
	}
}
