// Package decide asks a System One decision model (TypeSafe's Jev, directly
// or through OpenRouter) which candidate skills fit a prompt.
//
// Every candidate becomes one "noul" (yes/no) question in a single
// POST <base_url>/systemone request, with the user's prompt as the state.
// Each answer is an independent probability that the skill helps, so several
// relevant skills can all clear the threshold, and "no skill" is simply the
// case where none does.
package decide

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ariroffe72/gavrio/internal/config"
)

// Candidate is a skill offered to the decision model.
type Candidate struct {
	Name        string
	Description string
}

// Choice is a skill the model picked, with the probability it helps.
type Choice struct {
	Name       string
	Confidence float64
}

type noulQuestion struct {
	Type         string            `json:"type"`
	Instructions string            `json:"instructions"`
	Criteria     map[string]string `json:"criteria"`
}

type request struct {
	Model     string                  `json:"model"`
	State     string                  `json:"state"`
	Questions map[string]noulQuestion `json:"questions"`
}

type answer struct {
	Type string   `json:"type"`
	Noul *float64 `json:"noul"`
}

type response struct {
	Model   string            `json:"model"`
	Answers map[string]answer `json:"answers"`
}

// questionKey names the question for candidate i ("skill_0", "skill_1", ...).
// Skill names are not used as keys because they may contain any character.
func questionKey(i int) string { return fmt.Sprintf("skill_%d", i) }

// descLimit caps each candidate's description in the request. Skill
// descriptions put their "when to use" first; the rest rarely changes the
// answer and is sent on every prompt.
const descLimit = 250

// shared is the criteria every question uses.
var shared = map[string]string{
	"true":  "Directly relevant to the request.",
	"false": "Unrelated, loosely related, or not needed.",
}

func buildRequest(model, prompt string, cands []Candidate) request {
	qs := make(map[string]noulQuestion, len(cands))
	for i, c := range cands {
		qs[questionKey(i)] = noulQuestion{
			Type: "noul",
			Instructions: fmt.Sprintf("Would loading the skill %q help the agent with this request? %s",
				c.Name, clip(oneLine(c.Description), descLimit)),
			Criteria: shared,
		}
	}
	return request{Model: model, State: "A user's request to an AI coding agent:\n\n" + prompt, Questions: qs}
}

// Request is the request Choose sends, for tools that compare formats.
func Request(model, prompt string, cands []Candidate) any {
	return buildRequest(model, prompt, cands)
}

// LegacyRequest is the request format of gavrio v0.4.0 and earlier.
func LegacyRequest(model, prompt string, cands []Candidate) any {
	qs := make(map[string]noulQuestion, len(cands))
	for i, c := range cands {
		qs[questionKey(i)] = noulQuestion{
			Type: "noul",
			Instructions: fmt.Sprintf(
				"The state is a request a user just sent to an AI coding agent. "+
					"Would loading the skill %q help the agent carry out this request? "+
					"Skill description: %s",
				c.Name, oneLine(c.Description)),
			Criteria: map[string]string{
				"true":  "The skill is directly relevant to what the request asks for.",
				"false": "The skill is unrelated, only loosely related, or not needed for this request.",
			},
		}
	}
	return request{Model: model, State: prompt, Questions: qs}
}

// Choose returns at most cfg.MaxSkills candidates whose probability is at
// least cfg.Threshold, highest first. An empty result means "no skill".
func Choose(ctx context.Context, cfg config.Config, prompt string, cands []Candidate) ([]Choice, int, error) {
	if len(cands) == 0 {
		return nil, 0, nil
	}
	if cfg.APIKey == "" {
		return nil, 0, errors.New("no API key configured (run `gavrio init` or set GAVRIO_API_KEY)")
	}
	body, err := json.Marshal(buildRequest(cfg.Model, prompt, cands))
	if err != nil {
		return nil, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	url := strings.TrimRight(cfg.BaseURL, "/") + "/systemone"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Set("X-Title", "gavrio") // OpenRouter app attribution; ignored elsewhere

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return nil, 0, fmt.Errorf("system one %s: HTTP %d: %s", url, resp.StatusCode, truncate(string(raw), 300))
	}
	var out response
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, 0, fmt.Errorf("system one: unexpected response: %s", truncate(string(raw), 300))
	}
	return pick(out, cands, cfg), EstimateTokens(len(body) + len(raw)), nil
}

// pick maps answers back to candidates and applies threshold and limit.
// Refusals and missing answers count as "no".
func pick(out response, cands []Candidate, cfg config.Config) []Choice {
	var keep []Choice
	for i, c := range cands {
		a, ok := out.Answers[questionKey(i)]
		if !ok || a.Type != "noul" || a.Noul == nil {
			continue
		}
		if *a.Noul >= cfg.Threshold {
			keep = append(keep, Choice{Name: c.Name, Confidence: *a.Noul})
		}
	}
	sort.SliceStable(keep, func(i, j int) bool { return keep[i].Confidence > keep[j].Confidence })
	if len(keep) > cfg.MaxSkills {
		keep = keep[:cfg.MaxSkills]
	}
	return keep
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// clip shortens s to at most n bytes at a word boundary.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	if i := strings.LastIndexByte(s, ' '); i > n/2 {
		s = s[:i]
	}
	return s + "…"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// EstimateTokens approximates tokens from bytes (about 4 per token for
// English and JSON). The prompt hook avoids loading a real tokenizer, which
// would cost tens of MB of memory on every prompt.
func EstimateTokens(bytes int) int { return (bytes + 3) / 4 }
