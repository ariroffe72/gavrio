# gavrio

gavrio keeps your coding agent's skills out of its context and, on each
prompt, adds back only the two or three that prompt needs.

## Why

Claude Code puts a line for every installed skill (`- name: description`)
into every session so the agent can pick skills itself. With a few skills
that costs nothing. With dozens or hundreds, it's thousands of tokens spent
before you type anything, a context that fills and compacts sooner, and an
agent choosing from a long menu. The SkillsBench paper reports that a few
well-chosen skills beat a large catalogue.

So I moved the choice out of the agent, and fixed what came up along the way:

| Problem | Solution |
| --- | --- |
| Every session loads a line for every installed skill, needed or not | Skills live in one store outside the agent; each prompt gets only the few that fit |
| The agent picks from a long menu | A local search narrows to 10 candidates and a decision model keeps at most 3 |
| Skills scattered across repos, duplicated and curated by hand | One store for all of them; same-named skills from different repos are kept apart |
| A hook that crashes or runs out of memory can block your prompt | The work runs in a child process; any failure is logged and the prompt goes ahead |
| A neural embedder used ~350 MB per prompt | A static model2vec embedder reads only the rows it needs: a few MB |
| Skills copied into a repo for one session could be left behind | Copies are marked, removed when the session ends, and cleaned up by `gavrio uninstall` |
| Once skills are moved, there was no way back | `gavrio uninstall` puts every skill back where it came from |
| No way to tell whether it's worth it | `gavrio save` shows context saved, decision-model tokens spent, and compactions |

Install as many skills as you like, in any repo, and what each session
carries stays the same.

## Quickstart

You need Claude Code (the only agent supported so far) and an API key for a
System One provider, [OpenRouter](https://openrouter.ai) (default) or
Typesafe, with access to `jev-latest`.

```sh
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.sh | sh
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.ps1 | iex
```

```sh
gavrio init     # pick a provider, paste your key; hooks and skills are set up
```

Restart Claude Code and work as usual. When a prompt matches skills, gavrio
copies them into the repo and tells the agent which ones it added; most
prompts get none. Check what it's doing with `gavrio save`.

## What it changes on your machine

- **Moves your skills** from `~/.claude/skills` and from each repo's
  `.claude/skills` into `~/.gavrio/skills`, at `init` and whenever a session
  starts. `~/.gavrio/manifest.json` records where each came from. If a repo
  commits its skills to git, git will show them as deleted.
- **Adds three hooks** to `~/.claude/settings.json` (backed up first).
- **Copies chosen skills into the repo** for the session, marked with a
  `.gavrio-injected` file, and removes them when the session ends.
- **Sends each prompt to the decision model**, along with the names and
  descriptions of the candidate skills. Prompts starting with `/` aren't sent.
- **Adds about 0.4 s to each prompt** (local search plus one API call).

To undo all of it, run `gavrio uninstall`. It removes the hooks and moves
every skill back where it came from; `--dry-run` shows the plan first.

## Commands

| Command | What it does |
| --- | --- |
| `gavrio init` | Set up: provider and key, hooks, embedding model, skill store |
| `gavrio save` | How much context gavrio saves, what the decision model costs, how often you compact |
| `gavrio uninstall` | Remove the hooks and put every skill back |
| `gavrio hook claude` | Install or update just the hooks (`--uninstall` removes only the hooks) |

Full reference, with flags and examples: [docs/cli](docs/cli/gavrio.md).

## Configuration

`~/.gavrio/config.json` is read on every prompt, so edits apply right away.

| Field | Default | Meaning |
| --- | --- | --- |
| `provider`, `base_url`, `model`, `api_key` | OpenRouter, `jev-latest` | The decision model |
| `threshold` | `0.5` | Minimum confidence for a skill to be added |
| `candidates` | `10` | Nearest skills sent to the decision model |
| `max_skills` | `3` | Most skills added per prompt |

Environment: `GAVRIO_API_KEY` overrides the stored key, `GAVRIO_HOME` moves
`~/.gavrio`, and `GAVRIO_NO_STATS=1` stops the hooks recording stats.

## How it works

| Hook | What it does |
| --- | --- |
| `SessionStart` | Moves new global and repo skills into the store and re-embeds any that changed |
| `UserPromptSubmit` | Finds the nearest skills, asks the decision model which fit, copies those into the repo and tells the agent |
| `SessionEnd` | Removes the skills that session copied in |

**Search** runs locally. Skill names and descriptions are embedded with a
[model2vec](https://github.com/MinishLab/model2vec) static model
(`potion-base-8M`, about 30 MB), read straight from its safetensors file, so
there's no ML runtime and the hook uses a few MB of memory. Unchanged skills
are never re-embedded. If the whole store fits in `candidates`, the prompt
isn't embedded at all.

**Selection** is one call to a System One API (`<base_url>/systemone`). Each
candidate is a yes/no question; skills above `threshold` are kept, up to
`max_skills`.

Hooks never block or fail your agent: a crash or API error is written to
`~/.gavrio/logs/hooks.log` and the prompt goes ahead without skills.

## Troubleshooting

- **No skills are ever added.** Check `~/.gavrio/logs/hooks.log`. A missing
  or invalid API key shows up there, and `gavrio save` shows how many
  prompts got skills.
- **A change in a new gavrio version isn't taking effect.** The hooks run a
  copy in `~/.gavrio/bin`; run `gavrio hook claude` after upgrading.
- **A skill is missing from a repo.** It's in `~/.gavrio/skills` and is added
  back when a prompt needs it. `gavrio uninstall` returns them all.

## Other ways to install

- **Go 1.27+:** `go install github.com/ariroffe72/gavrio@latest`
- **Prebuilt archives:** `gavrio_<os>_<arch>.tar.gz` (`.zip` on Windows) for
  macOS, Linux and Windows on amd64 and arm64, from
  [Releases](https://github.com/ariroffe72/gavrio/releases/latest), with
  `checksums.txt`.

The install scripts verify the checksum and install to `~/.local/bin`
(`GAVRIO_INSTALL_DIR` to change it, `GAVRIO_VERSION=v0.1.0` to pin a
version). The PowerShell script adds that folder to your PATH unless
`GAVRIO_NO_MODIFY_PATH=1`; the shell script only tells you if it's missing.

## Files

```
~/.gavrio/
  config.json      decision model and tuning
  bin/             the gavrio the hooks run
  models/          embedding model
  skills/          every skill
  skills.idx       embeddings index
  manifest.json    where each skill was moved from
  sessions/        skills each live session copied into a repo
  stats.jsonl      what gavrio save reports on
  logs/hooks.log   hook errors and activity
```
