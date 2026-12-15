package hookrun

import (
	"strings"
	"testing"

	"github.com/ariroffe72/gavrio/internal/skills"
)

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
