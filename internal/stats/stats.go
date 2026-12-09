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
	KindPrompt  = "prompt"  // a prompt was routed (whether or not skills were added)
)

// Event is one ledger line.
type Event struct {
	Time           time.Time `json:"time"`
	Kind           string    `json:"kind"`
	Agent          string    `json:"agent"`
	Session        string    `json:"session"`
	Skills         int       `json:"skills,omitempty"`          // KindSession: skills in the store
	ListingTokens  int       `json:"listing_tokens,omitempty"`  // KindSession: metadata the agent did not load
	Injected       []string  `json:"injected,omitempty"`        // KindInject: skill names
	InjectedTokens int       `json:"injected_tokens,omitempty"` // KindInject: metadata + notice added back
}

func path() string { return filepath.Join(paths.Root(), "stats.jsonl") }

// Append adds an event to the ledger.
func Append(e Event) error {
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
	Sessions       int
	Prompts        int
	Injections     int // skills added back into sessions
	ListingTokens  int // kept out, summed over sessions
	InjectedTokens int // put back, summed over injections
	Since          time.Time
}

// Net is the context gavrio kept out of sessions overall.
func (t Totals) Net() int { return t.ListingTokens - t.InjectedTokens }

// Sum totals a set of events.
func Sum(events []Event) Totals {
	var t Totals
	for _, e := range events {
		if t.Since.IsZero() || e.Time.Before(t.Since) {
			t.Since = e.Time
		}
		switch e.Kind {
		case KindSession:
			t.Sessions++
			t.ListingTokens += e.ListingTokens
		case KindInject:
			t.Injections += max(len(e.Injected), 1) // skills added
			t.InjectedTokens += e.InjectedTokens
		case KindPrompt:
			t.Prompts++
		}
	}
	return t
}
