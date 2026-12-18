package hookrun

import (
	"strings"
	"testing"

	"github.com/ariroffe72/gavrio/internal/embed"
	"github.com/ariroffe72/gavrio/internal/skills"
)

func TestAboveFloor(t *testing.T) {
	hits := []embed.Hit{
		{Entry: embed.Entry{Name: "a"}, Score: 0.6, Scored: true},
		{Entry: embed.Entry{Name: "b"}, Score: 0.1, Scored: true},
		{Entry: embed.Entry{Name: "c"}},
	}
	got := aboveFloor(hits, 0.25)
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "c" {
		t.Fatalf("got %+v", got)
	}
	if len(aboveFloor(hits, -1)) != 3 {
		t.Fatal("negative floor should keep all")
	}
}

func TestNotice(t *testing.T) {
	picked := []skills.Skill{
		{Name: "lint", Title: "lint", Description: "Run the linter", Dir: "/repo/.claude/skills/lint"},
		{Name: "vercel:deploy", Title: "vercel:deploy", Description: "Deploy to Vercel", Plugin: "vercel@mkt"},
	}
	got := notice("/repo", picked, false)
	want := "gavrio picked skills for this prompt (use if relevant):\n" +
		"- lint: .claude/skills/lint/SKILL.md\n" +
		"- vercel:deploy: plugin skill, load it with the Skill tool - Deploy to Vercel\n"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	// With the listing limit on, store skills carry their description too.
	if got := notice("/repo", picked[:1], true); !strings.Contains(got, "SKILL.md - Run the linter") {
		t.Fatalf("limited notice: %s", got)
	}
}

func TestClip(t *testing.T) {
	if got := clip("short  text", 50); got != "short text" {
		t.Fatalf("got %q", got)
	}
	got := clip(strings.Repeat("word ", 100), 30)
	if len([]rune(got)) > 31 || !strings.HasSuffix(got, "…") || strings.Contains(got, "wo…") {
		t.Fatalf("got %q", got)
	}
}
