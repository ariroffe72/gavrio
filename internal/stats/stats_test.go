package stats

import (
	"testing"
	"time"
)

func TestSum(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	events := []Event{
		// An older session, recorded before starts kept their source.
		{Time: t0, Kind: KindSession, Session: "old", ListingTokens: 1000},
		{Time: t0, Kind: KindPrompt, Session: "old", DecisionTokens: 0},
		// A session that compacted once.
		{Time: t0.Add(time.Hour), Kind: KindSession, Session: "a", Source: "startup", ListingTokens: 1500},
		{Time: t0.Add(time.Hour), Kind: KindPrompt, Session: "a", DecisionTokens: 2000},
		{Time: t0.Add(time.Hour), Kind: KindInject, Session: "a", Injected: []string{"x", "y"}, InjectedTokens: 100},
		{Time: t0.Add(time.Hour), Kind: KindPrompt, Session: "a", DecisionTokens: 2000},
		{Time: t0.Add(2 * time.Hour), Kind: KindSession, Session: "a", Source: SourceCompact, ListingTokens: 1500},
		{Time: t0.Add(2 * time.Hour), Kind: KindPrompt, Session: "a", DecisionTokens: 2000},
	}
	got := Sum(events)
	want := Totals{
		Sessions: 2, Starts: 3, Prompts: 4, PromptsAdded: 1, Injections: 2,
		ListingTokens: 4000, InjectedTokens: 100,
		DecisionTokens: 6000, DecisionPrompts: 3,
		Compactions: 1, SourcedStarts: 2, SourcedPrompts: 3,
		Since: t0,
	}
	if got != want {
		t.Errorf("Sum =\n %+v\nwant\n %+v", got, want)
	}
	if got.Net() != 3900 {
		t.Errorf("Net = %d, want 3900", got.Net())
	}
}
