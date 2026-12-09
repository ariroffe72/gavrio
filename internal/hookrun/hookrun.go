// Package hookrun implements what Claude Code's hooks call:
//
//	SessionStart     move global + repo skills into ~/.gavrio/skills, refresh the index
//	UserPromptSubmit nearest skills by embedding -> decision model -> copy top picks into the repo
//	SessionEnd       remove the skills this session copied into the repo
//
// Hooks must never break the user's session, so every handler logs its
// errors to ~/.gavrio/logs/hooks.log and exits 0.
package hookrun

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ariroffe72/gavrio/internal/config"
	"github.com/ariroffe72/gavrio/internal/decide"
	"github.com/ariroffe72/gavrio/internal/embed"
	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/skills"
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
	Moved   []skills.MoveResult
	Indexed int
	Rebuilt bool
}

// Sync moves the global skills (and the repo's, when repoDir is set) into the
// store and re-embeds if anything changed.
func Sync(ctx context.Context, cfg config.Config, repoDir string) (SyncResult, error) {
	var res SyncResult
	var errs []string
	moved, err := skills.MoveIntoStore(paths.ClaudeGlobalSkills())
	res.Moved = append(res.Moved, moved...)
	if err != nil {
		errs = append(errs, err.Error())
	}
	if repoDir != "" && !samePath(paths.RepoSkills(repoDir), paths.ClaudeGlobalSkills()) {
		moved, err := skills.MoveIntoStore(paths.RepoSkills(repoDir))
		res.Moved = append(res.Moved, moved...)
		if err != nil {
			errs = append(errs, err.Error())
		}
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
func SessionStart(ctx context.Context, in Input, lg *log.Logger) {
	cfg, err := config.Load()
	if err != nil {
		lg.Printf("session-start: config: %v", err)
		return
	}
	res, err := Sync(ctx, cfg, in.CWD)
	for _, m := range res.Moved {
		lg.Printf("session-start: moved %s -> %s", m.From, m.To)
	}
	if err != nil {
		lg.Printf("session-start: %v", err)
	}
	lg.Printf("session-start: session=%s cwd=%s indexed=%d rebuilt=%v", in.SessionID, in.CWD, res.Indexed, res.Rebuilt)
}

// PromptSubmit handles the UserPromptSubmit hook. It writes the hook's JSON
// output (extra context naming the skills) to w when skills were added.
func PromptSubmit(ctx context.Context, in Input, w io.Writer, lg *log.Logger) {
	start := time.Now()
	if strings.TrimSpace(in.Prompt) == "" || strings.HasPrefix(strings.TrimSpace(in.Prompt), "/") {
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
	if len(idx.Entries) == 0 {
		return
	}
	emb, err := embed.NewEmbedder(ctx, idx.Model)
	if err != nil {
		lg.Printf("prompt-submit: %v", err)
		return
	}
	vecs, err := emb.Embed(ctx, []string{in.Prompt})
	emb.Close()
	if err != nil {
		lg.Printf("prompt-submit: embed: %v", err)
		return
	}
	hits, err := idx.Search(vecs[0], cfg.Candidates)
	if err != nil {
		lg.Printf("prompt-submit: search: %v", err)
		return
	}
	embedDur := time.Since(start)

	cands := make([]decide.Candidate, len(hits))
	for i, h := range hits {
		cands[i] = decide.Candidate{Name: h.Name, Description: h.Description}
	}
	choices, err := decide.Choose(ctx, cfg, in.Prompt, cands)
	if err != nil {
		lg.Printf("prompt-submit: %v", err)
		return
	}
	if len(choices) == 0 {
		lg.Printf("prompt-submit: session=%s no skill (embed %v, total %v)", in.SessionID, embedDur, time.Since(start))
		return
	}

	st := loadState(in.SessionID)
	var added []skills.Skill
	for _, c := range choices {
		s, err := skills.Get(c.Name)
		if err != nil {
			lg.Printf("prompt-submit: %s: %v", c.Name, err)
			continue
		}
		dst, err := skills.Inject(s, in.CWD, in.SessionID)
		if err != nil {
			lg.Printf("prompt-submit: inject %s: %v", c.Name, err)
			continue
		}
		if dst == "" {
			continue // a real repo skill of that name is already present
		}
		if !slices.Contains(st.Injected, dst) {
			st.Injected = append(st.Injected, dst)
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

	var b strings.Builder
	b.WriteString("gavrio selected these skills for this prompt and added them to the project's .claude/skills folder:\n")
	for _, s := range added {
		title := s.Title
		if title == "" {
			title = s.Name
		}
		fmt.Fprintf(&b, "- %s (%s): %s\n", title, filepath.ToSlash(filepath.Join(s.Dir, "SKILL.md")), oneLine(s.Description))
	}
	b.WriteString("Use the Skill tool for them, or read the SKILL.md at the path shown, when they help with the request.")
	out := map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "UserPromptSubmit",
			"additionalContext": b.String(),
		},
	}
	_ = json.NewEncoder(w).Encode(out)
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

// ---- per-session state ----

type state struct {
	Injected []string `json:"injected"`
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

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
