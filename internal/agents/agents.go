// Package agents describes the coding agents gavrio hooks into: where each
// keeps its user and repo skills, and whether gavrio's hooks are installed.
//
// All agents share one skill store (~/.gavrio/skills), so a skill installed
// for one agent can be picked for a prompt in any of them.
package agents

import (
	"github.com/ariroffe72/gavrio/internal/antigravity"
	"github.com/ariroffe72/gavrio/internal/claude"
	"github.com/ariroffe72/gavrio/internal/codex"
	"github.com/ariroffe72/gavrio/internal/paths"
)

// Agent is one supported coding agent.
type Agent struct {
	Name  string // as in `gavrio hook <name>` and `gavrio run <name>`
	Title string // for messages, e.g. "Claude Code"

	// GlobalSkills are the user-level skill folders gavrio moves into the store.
	GlobalSkills func() []string
	// RepoSkills is the repo skill folder for a session started in dir: gavrio
	// moves skills in from it and copies picked skills into it.
	RepoSkills func(dir string) string
	// Hooked reports whether gavrio's hooks are installed for this agent.
	Hooked func() bool
	// Detected reports whether the agent is set up on this machine.
	Detected func() bool
	// Described reports whether the agent's own skill listing includes
	// descriptions; when it doesn't, gavrio's notice carries them.
	Described func() bool
	// Plugins reports whether gavrio indexes this agent's plugin skills.
	Plugins bool
	// Output wraps the text a prompt hook adds to the model's context in the
	// JSON the agent expects. nil means Claude Code's hookSpecificOutput.
	Output func(text string) any
}

// ContextOutput is the prompt hook's JSON output for a.
func (a Agent) ContextOutput(text string) any {
	if a.Output != nil {
		return a.Output(text)
	}
	return map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "UserPromptSubmit",
			"additionalContext": text,
		},
	}
}

var Claude = Agent{
	Name: "claude", Title: "Claude Code",
	GlobalSkills: func() []string { return []string{paths.ClaudeGlobalSkills()} },
	RepoSkills:   paths.RepoSkills,
	Hooked:       claude.Installed,
	Detected:     claude.Detected,
	Described:    func() bool { return !claude.ListingLimited() },
	Plugins:      true,
}

// Codex reads ~/.agents/skills, and ~/.codex/skills on older versions. Newer
// versions list skills by name and path only, so gavrio always passes the
// description along. Codex plugin skills are not indexed yet.
var Codex = Agent{
	Name: "codex", Title: "Codex",
	GlobalSkills: func() []string { return []string{paths.AgentsGlobalSkills(), paths.CodexLegacySkills()} },
	RepoSkills:   paths.AgentsRepoSkills,
	Hooked:       codex.Installed,
	Detected:     codex.Detected,
	Described:    func() bool { return false },
}

// Antigravity is Google's Antigravity CLI. gavrio runs as an Antigravity
// plugin, whose UserPromptSubmit hook answers {"additional_context": ...}.
// The CLI reads user skills from ~/.agents/skills and several ~/.gemini
// folders, and repo skills from .agents/skills (as Codex does). Skills
// added mid-session aren't listed until /skills reload, so gavrio's notice
// carries descriptions. Antigravity plugin skills are not indexed yet.
var Antigravity = Agent{
	Name: "antigravity", Title: "Antigravity CLI",
	GlobalSkills: func() []string {
		return append([]string{paths.AgentsGlobalSkills()}, paths.AntigravityGlobalSkills()...)
	},
	RepoSkills: paths.AgentsRepoSkills,
	Hooked:     antigravity.Installed,
	Detected:   antigravity.Detected,
	Described:  func() bool { return false },
	Output:     antigravity.ContextOutput,
}

// All lists every supported agent.
func All() []Agent { return []Agent{Claude, Codex, Antigravity} }

// Get returns the agent with this name.
func Get(name string) (Agent, bool) {
	for _, a := range All() {
		if a.Name == name {
			return a, true
		}
	}
	return Agent{}, false
}

// Names lists the supported agent names.
func Names() []string {
	var out []string
	for _, a := range All() {
		out = append(out, a.Name)
	}
	return out
}
