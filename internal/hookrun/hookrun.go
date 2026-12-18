// Package hookrun implements what the agents' hooks call (Claude Code and
// Codex use the same three events; Antigravity uses Stop as turn-end in place
// of SessionEnd):
//
//	SessionStart     move global + repo skills into ~/.gavrio/skills, refresh the index
//	UserPromptSubmit nearest skills by embedding -> decision model -> copy top picks into the repo
//	SessionEnd       remove the skills this session copied into the repo
//	Stop (turn-end)  remove them, keeping the record so a re-pick isn't announced again
//
// Hooks must never break the user's session, so every handler logs its
// errors to ~/.gavrio/logs/hooks.log and exits 0.
package hookrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ariroffe72/gavrio/internal/agents"
	"github.com/ariroffe72/gavrio/internal/claude"
	"github.com/ariroffe72/gavrio/internal/config"
	"github.com/ariroffe72/gavrio/internal/decide"
	"github.com/ariroffe72/gavrio/internal/embed"
	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/plugins"
	"github.com/ariroffe72/gavrio/internal/savings"
	"github.com/ariroffe72/gavrio/internal/skills"
	"github.com/ariroffe72/gavrio/internal/stats"
	"github.com/ariroffe72/gavrio/internal/tokens"
)

// Input is the JSON Claude Code sends a hook on stdin (fields gavrio uses).
type Input struct {
	SessionID     string `json:"session_id"`
	CWD           string `json:"cwd"`
	HookEventName string `json:"hook_event_name"`
	Prompt        string `json:"prompt"`
	Source        string `json:"source"`
	Reason        string `json:"reason"`
}

// Logger writes to ~/.gavrio/logs/hooks.log.
func Logger() (*log.Logger, func()) {
	_ = os.MkdirAll(paths.Logs(), 0o755)
	f, err := os.OpenFile(filepath.Join(paths.Logs(), "hooks.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return log.New(io.Discard, "", 0), func() {}
	}
	return log.New(f, "", log.LstdFlags), func() { f.Close() }
}

// ReadInput parses the hook payload.
func ReadInput(r io.Reader) (Input, error) {
	var in Input
	b, err := io.ReadAll(r)
	if err != nil {
		return in, err
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return in, err
	}
	if in.CWD == "" {
		in.CWD, _ = os.Getwd()
	}
	if in.SessionID == "" {
		in.SessionID = "unknown"
	}
	return in, nil
}

// SyncResult summarises a skill sync.
type SyncResult struct {
	Moved    []skills.MoveResult
	Restored []skills.MoveResult // tracked skills put back in their repo
	Indexed  int
	Rebuilt  bool
}

// SkillDirs lists the folders Sync moves skills in from: the global and,
// when repoDir is set, repo skill folders of every agent gavrio is hooked
// into. An agent without gavrio's hooks keeps its skills, since nothing would
// pick them for it.
func SkillDirs(repoDir string) []string {
	var dirs []string
	add := func(d string) {
		for _, x := range dirs {
			if samePath(x, d) {
				return
			}
		}
		dirs = append(dirs, d)
	}
	for _, a := range agents.All() {
		if !a.Hooked() {
			continue
		}
		for _, d := range a.GlobalSkills() {
			add(d)
		}
		if repoDir != "" {
			add(a.RepoSkills(repoDir))
		}
	}
	return dirs
}

// RepoSkillDirs lists the repo skill folders of every hooked agent for a
// session started in repoDir.
func RepoSkillDirs(repoDir string) []string {
	var dirs []string
	for _, a := range agents.All() {
		if !a.Hooked() {
			continue
		}
		d := a.RepoSkills(repoDir)
		if !slices.ContainsFunc(dirs, func(x string) bool { return samePath(x, d) }) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// Sync moves skills from SkillDirs into the store and re-embeds if anything
// changed. Skills git tracks stay where they are: any an older gavrio moved
// are put back first, and the repo's are indexed in place.
func Sync(ctx context.Context, cfg config.Config, repoDir string) (SyncResult, error) {
	var res SyncResult
	var errs []string
	for _, dir := range SkillDirs(repoDir) {
		back, err := skills.RestoreTracked(dir)
		res.Restored = append(res.Restored, back...)
		if err != nil {
			errs = append(errs, "put back tracked skills: "+err.Error())
		}
		moved, err := skills.MoveIntoStore(dir)
		res.Moved = append(res.Moved, moved...)
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	if repoDir != "" {
		for _, dir := range RepoSkillDirs(repoDir) {
			if err := skills.RecordRepo(dir); err != nil {
				errs = append(errs, "record repo skills: "+err.Error())
			}
		}
	}
	merged, err := skills.MergeLinkedDuplicates()
	res.Moved = append(res.Moved, merged...)
	if err != nil {
		errs = append(errs, "merge duplicates: "+err.Error())
	}
	same, err := skills.MergeIdenticalCopies()
	res.Moved = append(res.Moved, same...)
	if err != nil {
		errs = append(errs, "merge identical copies: "+err.Error())
	}
	if _, err := embed.RemoveLegacy(); err != nil {
		errs = append(errs, "remove old embedding model: "+err.Error())
	}
	rebuilt, n, err := embed.Rebuild(ctx, cfg.EmbeddingModel)
	res.Rebuilt, res.Indexed = rebuilt, n
	if err != nil {
		errs = append(errs, err.Error())
	}
	if len(errs) > 0 {
		return res, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return res, nil
}

// SessionStart handles the SessionStart hook.
func SessionStart(ctx context.Context, ag agents.Agent, in Input, lg *log.Logger) {
	cfg, err := config.Load()
	if err != nil {
		lg.Printf("session-start: config: %v", err)
		return
	}
	res, err := Sync(ctx, cfg, in.CWD)
	for _, m := range res.Restored {
		lg.Printf("session-start: put back tracked skill %s -> %s", m.From, m.To)
	}
	for _, m := range res.Moved {
		lg.Printf("session-start: moved %s -> %s", m.From, m.To)
	}
	if err != nil {
		lg.Printf("session-start: %v", err)
	}
	lg.Printf("session-start: session=%s source=%s cwd=%s indexed=%d rebuilt=%v", in.SessionID, in.Source, in.CWD, res.Indexed, res.Rebuilt)

	// Record the skill metadata this session no longer loads. A resumed or
	// compacted session reloads its context too, so each start counts.
	inv, err := savings.Compute()
	if err != nil {
		lg.Printf("session-start: savings: %v", err)
		return
	}
	listing, n := inv.ListingTokens, inv.Unique()
	if ag.Plugins && claude.ListingLimited() {
		pt, pn := pluginSaving(in.CWD)
		listing, n = listing+pt, n+pn
	}
	record(lg, stats.Event{
		Kind: stats.KindSession, Agent: ag.Name, Session: in.SessionID, Source: in.Source,
		Skills: n, ListingTokens: listing,
	})
}

// pluginSaving is what the listing limit keeps out of a session started in
// cwd: for each skill of an enabled plugin, its full listing line minus the
// name-only line Claude Code shows instead. Claude Code's built-in skills are
// shortened too but aren't counted.
func pluginSaving(cwd string) (tok, n int) {
	ps, err := plugins.Installed()
	if err != nil {
		return 0, 0
	}
	on := plugins.Enabled(cwd)
	for _, p := range ps {
		if !on[p.ID] {
			continue
		}
		for _, s := range plugins.Skills(p) {
			full := tokens.Count(tokens.ListingLine(s.Name, s.Description))
			short := tokens.Count(tokens.ListingLine(s.Name, "…"))
			if full > short {
				tok += full - short
			}
			n++
		}
	}
	return tok, n
}

// PromptSubmit handles the UserPromptSubmit hook. It writes the hook's JSON
// output (extra context naming the skills) to w when skills were added.
func PromptSubmit(ctx context.Context, ag agents.Agent, in Input, w io.Writer, lg *log.Logger) {
	start := time.Now()
	// A prompt that calls a skill or command itself (/name, or $name in
	// Codex) already says what it wants.
	if p := strings.TrimSpace(in.Prompt); p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "$") {
		return
	}
	cfg, err := config.Load()
	if err != nil {
		lg.Printf("prompt-submit: config: %v", err)
		return
	}
	idx, err := embed.Load()
	if err != nil {
		lg.Printf("prompt-submit: index: %v", err)
		return
	}
	// Plugin skills count only if their plugin is on for this session, and
	// only in the agent they belong to.
	on := map[string]bool{}
	if ag.Plugins {
		on = plugins.Enabled(in.CWD)
	}
	// Kept (git-tracked) repo skills count only in their own repo.
	here := RepoSkillDirs(in.CWD)
	idx = idx.Filter(func(e embed.Entry) bool {
		if e.Repo != "" {
			return slices.ContainsFunc(here, func(d string) bool { return samePath(d, e.Repo) })
		}
		return e.Plugin == "" || on[e.Plugin]
	})
	if len(idx.Entries) == 0 {
		return
	}
	hits, err := nearest(ctx, idx, in.Prompt, cfg.Candidates)
	if err != nil {
		lg.Printf("prompt-submit: %v", err)
		return
	}
	embedDur := time.Since(start)
	hits = aboveFloor(hits, cfg.MinScore)
	if len(hits) == 0 {
		lg.Printf("prompt-submit: session=%s no candidate above %.2f (embed %v)", in.SessionID, cfg.MinScore, embedDur)
		return
	}

	// A store skill and a kept repo skill can share a name; the repo's own
	// wins, since a copy can't be put over it anyway.
	var cands []decide.Candidate
	byName := map[string]embed.Entry{}
	for _, h := range hits {
		if prev, ok := byName[h.Name]; ok {
			if h.Repo != "" && prev.Repo == "" {
				byName[h.Name] = h.Entry
			}
			continue
		}
		cands = append(cands, decide.Candidate{Name: h.Name, Description: h.Description})
		byName[h.Name] = h.Entry
	}
	choices, used, err := decide.Choose(ctx, cfg, in.Prompt, cands)
	if err != nil {
		lg.Printf("prompt-submit: %v", err)
		return
	}
	record(lg, stats.Event{Kind: stats.KindPrompt, Agent: ag.Name, Session: in.SessionID, DecisionTokens: used})
	if len(choices) == 0 {
		lg.Printf("prompt-submit: session=%s no skill (embed %v, total %v)", in.SessionID, embedDur, time.Since(start))
		return
	}

	limited := !ag.Described()
	st := loadState(in.SessionID)
	var added []skills.Skill
	listingBack := 0 // listing lines the agent gains for skills new to this session
	for _, c := range choices {
		if e := byName[c.Name]; e.Plugin != "" {
			// Plugin skills are already in the agent's list by name: nothing
			// to copy, just name them once per session.
			if slices.Contains(st.Named, c.Name) {
				lg.Printf("prompt-submit: session=%s %s already named (confidence %.2f)", in.SessionID, c.Name, c.Confidence)
				continue
			}
			st.Named = append(st.Named, c.Name)
			added = append(added, skills.Skill{Name: e.Name, Title: e.Title, Description: e.Description, Plugin: e.Plugin})
			lg.Printf("prompt-submit: session=%s named plugin skill %s (confidence %.2f)", in.SessionID, c.Name, c.Confidence)
			continue
		}
		if e := byName[c.Name]; e.Repo != "" {
			// Kept repo skills are already in the repo: point at them once
			// per session.
			dir := filepath.Join(e.Repo, e.Name)
			if slices.Contains(st.Named, dir) {
				lg.Printf("prompt-submit: session=%s %s already named (confidence %.2f)", in.SessionID, c.Name, c.Confidence)
				continue
			}
			st.Named = append(st.Named, dir)
			added = append(added, skills.Skill{Name: e.Name, Title: e.Title, Description: e.Description, Dir: dir, Repo: e.Repo})
			lg.Printf("prompt-submit: session=%s named repo skill %s (confidence %.2f)", in.SessionID, dir, c.Confidence)
			continue
		}
		s, err := skills.Get(c.Name)
		if err != nil {
			lg.Printf("prompt-submit: %s: %v", c.Name, err)
			continue
		}
		dst, err := skills.InjectInto(s, ag.RepoSkills(in.CWD), in.SessionID)
		if err != nil {
			lg.Printf("prompt-submit: inject %s: %v", c.Name, err)
			continue
		}
		if dst == "" {
			continue // a real repo skill of that name is already present
		}
		if slices.Contains(st.Injected, dst) {
			// Already in the repo and announced earlier this session.
			lg.Printf("prompt-submit: session=%s %s already added (confidence %.2f)", in.SessionID, c.Name, c.Confidence)
			continue
		}
		st.Injected = append(st.Injected, dst)
		title := s.Title
		if title == "" {
			title = s.Name
		}
		if limited {
			listingBack += tokens.Count(tokens.ListingLine(title, "…"))
		} else {
			listingBack += tokens.Count(tokens.ListingLine(title, s.Description))
		}
		s.Dir = dst
		added = append(added, s)
		lg.Printf("prompt-submit: session=%s injected %s (confidence %.2f)", in.SessionID, c.Name, c.Confidence)
	}
	if err := saveState(in.SessionID, st); err != nil {
		lg.Printf("prompt-submit: state: %v", err)
	}
	lg.Printf("prompt-submit: embed %v, total %v", embedDur, time.Since(start))
	if len(added) == 0 {
		return
	}

	b := notice(in.CWD, added, limited)
	_ = json.NewEncoder(w).Encode(ag.ContextOutput(b))

	// What this put back into the session: the notice above plus the
	// listing lines of newly added skills.
	names := make([]string, len(added))
	for i, s := range added {
		names[i] = s.Name
	}
	record(lg, stats.Event{
		Kind: stats.KindInject, Agent: ag.Name, Session: in.SessionID,
		Injected: names, InjectedTokens: tokens.Count(b) + listingBack,
	})
}

// nearest returns the k skills closest to the prompt. When the whole store
// fits in k, every skill goes to the decision model anyway, so it skips
// opening the embedding model at all.
func nearest(ctx context.Context, idx *embed.Index, prompt string, k int) ([]embed.Hit, error) {
	if len(idx.Entries) <= k {
		hits := make([]embed.Hit, len(idx.Entries))
		for i, e := range idx.Entries {
			hits[i] = embed.Hit{Entry: e}
		}
		return hits, nil
	}
	emb, err := embed.NewEmbedder(ctx, idx.Model)
	if err != nil {
		return nil, err
	}
	vecs, err := emb.Embed(ctx, []string{prompt})
	emb.Close()
	if err != nil {
		return nil, fmt.Errorf("embed: %w", err)
	}
	hits, err := idx.Search(vecs[0], k)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	return hits, nil
}

// aboveFloor drops candidates whose embedding similarity is below floor:
// the decision model almost never picks them, and each one costs tokens.
// Hits from a store small enough to skip the search have no score and are
// all kept.
func aboveFloor(hits []embed.Hit, floor float64) []embed.Hit {
	if floor <= 0 {
		return hits
	}
	keep := hits[:0:0]
	for _, h := range hits {
		if !h.Scored || float64(h.Score) >= floor {
			keep = append(keep, h)
		}
	}
	return keep
}

// notice is the context the agent gets about the skills gavrio picked.
// Store skills point at their copy in the repo. Plugin skills are already in
// the agent's skill list by name, so the notice says to load them with the
// Skill tool. Descriptions are included wherever the agent's own list leaves
// them out: always for plugin skills, and for store skills when the listing
// limit is on.
func notice(cwd string, picked []skills.Skill, limited bool) string {
	var b strings.Builder
	b.WriteString("gavrio picked skills for this prompt (use if relevant):\n")
	for _, s := range picked {
		title := s.Title
		if title == "" {
			title = s.Name
		}
		desc := ""
		if s.Plugin != "" || limited {
			desc = " - " + clip(s.Description, 300)
		}
		if s.Plugin != "" {
			fmt.Fprintf(&b, "- %s: plugin skill, load it with the Skill tool%s\n", title, desc)
		} else {
			fmt.Fprintf(&b, "- %s: %s%s\n", title, skillPath(cwd, s.Dir), desc)
		}
	}
	return b.String()
}

// clip shortens s to at most n runes, at a word boundary where it can.
func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndex(cut, " "); i > len(cut)/2 {
		cut = cut[:i]
	}
	return cut + "…"
}

// skillPath is the SKILL.md path relative to the session folder when
// possible (shorter, fewer tokens), else absolute.
func skillPath(cwd, dir string) string {
	p := filepath.Join(dir, "SKILL.md")
	if rel, err := filepath.Rel(cwd, p); err == nil && !strings.HasPrefix(rel, "..") {
		p = rel
	}
	return filepath.ToSlash(p)
}

func record(lg *log.Logger, e stats.Event) {
	if err := stats.Append(e); err != nil {
		lg.Printf("stats: %v", err)
	}
}

// SessionEnd handles the SessionEnd hook.
func SessionEnd(in Input, lg *log.Logger) {
	st := loadState(in.SessionID)
	for _, dir := range st.Injected {
		if err := skills.Release(dir, in.SessionID); err != nil {
			lg.Printf("session-end: %s: %v", dir, err)
		} else {
			lg.Printf("session-end: session=%s released %s", in.SessionID, dir)
		}
	}
	_ = os.Remove(statePath(in.SessionID))
}

// TurnEnd handles the end of a turn for agents with no session-end event
// (Antigravity's Stop). It removes the copies this session made but keeps
// the session's record of them: a later prompt that picks the same skill
// copies it back without announcing it again, since the agent was told
// about it earlier in the conversation.
func TurnEnd(in Input, lg *log.Logger) {
	st := loadState(in.SessionID)
	for _, dir := range st.Injected {
		if err := skills.Release(dir, in.SessionID); err != nil {
			lg.Printf("turn-end: %s: %v", dir, err)
		} else {
			lg.Printf("turn-end: session=%s released %s", in.SessionID, dir)
		}
	}
}

// RemoveAllInjected deletes every copy that live or crashed sessions put in a
// repo, then their session state. Only folders with gavrio's marker go.
func RemoveAllInjected() (int, error) {
	files, err := filepath.Glob(filepath.Join(paths.Sessions(), "*.json"))
	if err != nil {
		return 0, err
	}
	removed := 0
	var errs []error
	for _, f := range files {
		var st state
		if b, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(b, &st)
		}
		ok := true
		for _, dir := range st.Injected {
			gone, err := skills.RemoveInjected(dir)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", dir, err))
				ok = false
				continue
			}
			if gone {
				removed++
			}
		}
		if ok {
			_ = os.Remove(f)
		}
	}
	return removed, errors.Join(errs...)
}

// ---- per-session state ----

type state struct {
	Injected []string `json:"injected"`        // copies put in the repo
	Named    []string `json:"named,omitempty"` // plugin skills already named
}

func statePath(sessionID string) string {
	safe := strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return r
		}
		return '_'
	}, sessionID)
	return filepath.Join(paths.Sessions(), safe+".json")
}

func loadState(sessionID string) state {
	var st state
	if b, err := os.ReadFile(statePath(sessionID)); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func saveState(sessionID string, st state) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return skills.WriteFileAtomic(statePath(sessionID), b)
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
