// Package stats keeps an append-only ledger (~/.gavrio/stats.jsonl) of what
// gavrio kept out of, and put back into, each agent session's context.
package stats

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/ariroffe72/gavrio/internal/paths"
)

// Event kinds.
const (
	KindSession = "session" // a session started; ListingTokens of metadata kept out of it
	KindInject  = "inject"  // skills were added to a session; InjectedTokens put back in
	KindPrompt  = "prompt"  // a prompt was checked (whether or not skills were added)
)

// Event is one ledger line.
type Event struct {
	Time           time.Time `json:"time"`
	Kind           string    `json:"kind"`
	Agent          string    `json:"agent"`
	Session        string    `json:"session"`
	Source         string    `json:"source,omitempty"`          // KindSession: why it started (startup, resume, clear, compact)
	Skills         int       `json:"skills,omitempty"`          // KindSession: skills in the store
	ListingTokens  int       `json:"listing_tokens,omitempty"`  // KindSession: metadata the agent did not load
	Injected       []string  `json:"injected,omitempty"`        // KindInject: skill names
	InjectedTokens int       `json:"injected_tokens,omitempty"` // KindInject: metadata + notice added back
	DecisionTokens int       `json:"decision_tokens,omitempty"` // KindPrompt: estimated decision-model tokens (sent + received)
}

// SourceCompact is the SessionStart source after the agent compacts.
const SourceCompact = "compact"

// NoStatsEnv turns the ledger off, for test runs of the hooks.
const NoStatsEnv = "GAVRIO_NO_STATS"

func path() string { return filepath.Join(paths.Root(), "stats.jsonl") }

// Append adds an event to the ledger, unless GAVRIO_NO_STATS is set.
func Append(e Event) error {
	if os.Getenv(NoStatsEnv) != "" {
		return nil
	}
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	if err := os.MkdirAll(paths.Root(), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

// Read returns every event in the ledger (none if it does not exist).
// Malformed lines are skipped.
func Read() ([]Event, error) {
	f, err := os.Open(path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}

// Totals summarises the ledger.
type Totals struct {
	Sessions        int // distinct session ids
	Starts          int // session starts; resumes and compactions start again
	Prompts         int // prompts checked
	PromptsAdded    int // prompts on which gavrio added skills
	Injections      int // skills added back into sessions
	ListingTokens   int // not loaded, summed over session starts
	InjectedTokens  int // put back, summed over injections
	DecisionTokens  int // estimated tokens sent to and from the decision model
	DecisionPrompts int // prompts with a DecisionTokens estimate (older events have none)
	Compactions     int // starts after the agent compacted its context
	SourcedStarts   int // starts that record why they started (older events do not)
	SourcedPrompts  int // prompts in sessions whose starts record it
	Since           time.Time
}

// Net is the context gavrio kept out of sessions overall.
func (t Totals) Net() int { return t.ListingTokens - t.InjectedTokens }

// Sum totals a set of events.
func Sum(events []Event) Totals {
	var t Totals
	seen := map[string]bool{}
	sourced := map[string]bool{} // sessions with a start that records its source
	for _, e := range events {
		if t.Since.IsZero() || e.Time.Before(t.Since) {
			t.Since = e.Time
		}
		if e.Session != "" && !seen[e.Session] {
			seen[e.Session] = true
			t.Sessions++
		}
		switch e.Kind {
		case KindSession:
			t.Starts++
			t.ListingTokens += e.ListingTokens
			if e.Source != "" {
				t.SourcedStarts++
				sourced[e.Session] = true
				if e.Source == SourceCompact {
					t.Compactions++
				}
			}
		case KindInject:
			t.PromptsAdded++
			t.Injections += max(len(e.Injected), 1) // skills added
			t.InjectedTokens += e.InjectedTokens
		case KindPrompt:
			t.Prompts++
			if sourced[e.Session] {
				t.SourcedPrompts++
			}
			if e.DecisionTokens > 0 {
				t.DecisionPrompts++
				t.DecisionTokens += e.DecisionTokens
			}
		}
	}
	return t
}
