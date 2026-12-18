# gavrio

Coding agents send a line for every installed skill (`- name: description`)
with every request they make to the model. gavrio removes the burden of skill selection from the harness and only loads the relevant skills on-demand, providing consistency and saving context. On each prompt, a small
decision model picks the two or three skills the prompt needs, and only
those are reachable from the harness. You trade a few decision-model tokens
per prompt for a listing that no longer grows with your library, so you can
install thousands of skills and each session carries the same small context.
It helps most with plugins that ship dozens of skills: gavrio picks the ones
a prompt needs.

**Supported today: Claude Code, Codex and Antigravity CLI.** gavrio works
with any harness that runs hooks on session start and prompt submit; more
are coming. Every agent shares one skill store, so a skill installed for one
can be picked in the others, and a skill pack installed for two agents is
stored once.

Why two or three, picked outside the agent:

- **Fewer, targeted skills work better.** In [SkillsBench](https://arxiv.org/pdf/2602.12670),
  tasks given 2–3 skills gained 19.0 points, while tasks given 4 or more
  gained only 10.1 (Finding 6).
- **The same skills in every harness.** SkillsBench also found that harnesses
  differ: some reliably retrieve and use skills, others read them and carry
  on without using them (Section 6). gavrio pre-fetches the skills before the
  agent sees the prompt, so any harness with prompt hooks starts from the
  same skills for the same prompt, and still decides how to use them.
- **Fewer compactions.** The listing takes room in every session's context
  window. Without it, the context fills more slowly and the agent compacts
  less often, however many skills you install.

The idea comes from TypeSafe's [Skill suggestion](https://docs.typesafe.ai/cookbooks/skill_suggestion)
cookbook, where their `jev` model chooses skills for an agent. On their
benchmark of 452 requests over 194 skills, wrong skill loads fell from
15.7% to 7.9%, and needless loads from 14.0% to 5.2%. gavrio takes that
approach and runs it inside your agent as hooks.

![gavrio init moves 60 skills out of Claude Code; a Clerk prompt gets clerk-orgs and clerk-setup; gavrio save shows 6,106 listing tokens no longer loaded](docs/demo/gavrio-demo.gif)

<sub>A real run: setup, one prompt in Claude Code, and the savings. To replay it in a terminal, run
`asciinema play docs/demo/gavrio-demo.cast`.</sub>

## How it works

1. **Store.** `gavrio init` moves your skills out of the agent's skill
   folders into `~/.gavrio/skills`, where the agent can't see them. At each
   session start, gavrio moves in any new ones discovered mid-session into `~/.gavrio/skills` for future use.
2. **Search.** On each prompt, a local embedding search
   ([model2vec](https://github.com/MinishLab/model2vec)) finds up to 10
   close skills. Weak matches are dropped, and a prompt with none skips the
   next step.
3. **Decide.** A decision model reads the prompt and those skills and keeps
   at most 3.
4. **Hand over.** gavrio puts those skills where the agent can reach them
   and tells it which ones it added. Most prompts get none. At session end,
   gavrio removes them again.

Picking takes about half a second. If anything fails, the prompt goes through
without skills; hooks never block the agent.

### Claude Code

- **Hooks:** `SessionStart`, `UserPromptSubmit` (where skills are picked) and
  `SessionEnd`, added to `~/.claude/settings.json`, which `gavrio init` backs
  up first.
- **Skill folders:** skills are moved from `~/.claude/skills` and the
  session repo's `.claude/skills`, and picked ones are copied into the
  repo's `.claude/skills` for the session.
- **Plugin skills and built-in skills stay available.** gavrio sets
  `skillListingMaxDescChars: 1`, so Claude Code lists them by name only and
  the agent can still use them as usual, slash commands included. gavrio
  can also pick plugin skills, and then tells the agent to load them.
  Built-in skills aren't indexed; the agent picks those itself.
- Prompts that start with `/` skip gavrio.

### Codex

- **Hooks:** the same three, added to `~/.codex/hooks.json`. Codex runs new
  hooks only after you trust them: run `/hooks` in Codex once after
  `gavrio init`.
- **Skill folders:** skills are moved from `~/.agents/skills`,
  `~/.codex/skills` and the session repo's `.agents/skills`, and picked ones
  are copied into the repo's `.agents/skills`, with their descriptions passed
  to the agent.
- **Skills shared with Claude Code** (a `~/.claude/skills` link into
  `~/.agents/skills`) are stored once, and `gavrio uninstall` puts back both
  the folder and the link.
- Prompts that start with `/` or `$` skip gavrio. Codex plugin skills aren't
  picked yet; Codex keeps listing them itself.

### Antigravity CLI

- **A plugin, not hooks.json:** Antigravity's prompt-submit event exists only
  for plugins, so gavrio installs one at `~/.gemini/config/plugins/gavrio`
  with `SessionStart`, `UserPromptSubmit` and `Stop` hooks. The plugin carries
  its own copy of gavrio (plugin hooks run only programs inside the plugin),
  and every `gavrio hook` refreshes it.
- **Skill folders:** skills are moved from `~/.agents/skills`,
  `~/.gemini/config/skills`, `~/.gemini/antigravity-cli/skills`,
  `~/.gemini/skills` and the session repo's `.agents/skills`, and picked ones
  are copied into the repo's `.agents/skills`, with their descriptions passed
  to the agent.
- **No session end:** Antigravity has none, so gavrio removes its copies at
  the end of each turn and copies a skill back, silently, if a later prompt
  in the conversation picks it again.
- **Why it matters here:** Antigravity fits skills, subagents, workflows and
  MCP tools into one 20,000-token budget and cuts skills to their names when
  it fills. A short listing keeps every skill whole.
- Antigravity runs a session's first prompt hook before its `SessionStart`,
  so skills installed since the last session are picked from the second
  prompt on. Antigravity plugin skills aren't picked yet.

### Shared repos

gavrio never changes what git sees, so teammates who don't use it are
unaffected:

- **Committed skills stay put.** Skills tracked by git in a repo's skill
  folder are never moved. gavrio indexes them in place, like plugin skills,
  and picks them when a prompt needs them. Only skills git doesn't track
  (yours alone) go into the store.
- **Copies ignore themselves.** Each skill gavrio copies into a repo carries
  its own `.gitignore`, so it never shows up in `git status` and can't be
  committed by `git add -A`.
- **Upgrading from v0.2.0 or earlier?** Those versions moved committed
  skills too, so git showed them as deleted. The next session start in that
  repo puts them back.

## Install

You need a supported agent (Claude Code, Codex or Antigravity CLI) and an API key for a System
One provider, [OpenRouter](https://openrouter.ai) (default) or Typesafe,
with access to `jev-latest`.

```sh
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.sh | sh
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.ps1 | iex
```

```sh
gavrio init    # pick a provider, paste your key
```

`gavrio init` finds the agents you have and installs hooks for each; add
one later with `gavrio hook claude`, `gavrio hook codex` or
`gavrio hook antigravity`. Restart your agent (in Codex, trust the hooks
with `/hooks`) and work as usual.
`gavrio upgrade` installs the latest release, checked against its
checksums, for gavrio and for the copies your agents' hooks run.
(From v0.4.1 or earlier, re-run the install script once, then run `gavrio upgrade`.)
`gavrio uninstall` removes the hooks
and puts every skill back where it came from (`--dry-run` to preview).
Every command and flag: [CLI reference](https://ariroffe72.github.io/gavrio/cli/).

Also available: `go install github.com/ariroffe72/gavrio@latest` (Go 1.27+),
or a binary from [Releases](https://github.com/ariroffe72/gavrio/releases/latest).

## Tradeoffs

- **Trading decision-model tokens for context tokens.** Each prompt spends
  about 1,000 tokens on the decision model to save the skill listing on
  every request (6,106 tokens for the 60 skills in the demo).
  Whether you come out ahead depends on how many skills you have, your
  agent's pricing and prompt caching. `gavrio save` shows both sides for
  your machine. On a flat-rate plan the saving is context room, not money.
- **One more service.** If the decision model's provider is down or your
  key fails, prompts still go through, just without skills. Errors go to
  `~/.gavrio/logs/hooks.log`.
- **Plugin skills stay listed (Claude Code).** A plugin needs its skills in
  place, so they still cost their names in every session, and the
  name-only setting also strips descriptions from Claude Code's built-in
  skills.
- **No explicit calls for stored skills.** A skill in the store isn't in the
  agent's skill folder, so you can't call it as `/skill-name` in Claude Code
  or Antigravity, or `$skill-name` in Codex.
- **Codex's first start after new skills arrive.** Codex reads its skill
  folders while gavrio moves them, so it may warn once that a few skills
  failed to load. Later starts find them in the store.

## Configuration

`~/.gavrio/config.json`:

| Field | Default | Meaning |
| --- | --- | --- |
| `provider`, `model`, `api_key` | OpenRouter, `jev-latest` | The decision model |
| `threshold` | `0.5` | Minimum confidence to add a skill |
| `candidates` | `10` | Most skills sent to the decision model |
| `min_score` | `0.25` | Embedding similarity a skill needs to be sent; `-1` sends all |
| `max_skills` | `3` | Most skills added per prompt |
