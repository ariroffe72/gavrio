# gavrio

gavrio keeps all of your coding-agent skills in one place and, on every
prompt, puts only the few that fit in front of the agent.

## Why gavrio

Coding agents choose skills themselves. To do that, they load the name and
description of every installed skill into every session, whether or not the
session needs any of them. gavrio takes that choice out of the agent's context:
a separate process picks the skills that fit each prompt, and the agent only
ever sees those.

- **Less context spent on skill listings.** The agent no longer carries the
  metadata of every skill in every session and on every turn. Run
  `gavrio save` to see how much context that saves on your machine, and what it costs.
- **Less repeated compaction.** A smaller fixed context leaves more room for
  the actual work before the agent has to compact.
- **Hundreds of skills, no per-repo management.** All skills live in one
  store (`~/.gavrio/skills`). Install as many as you like; the context cost
  stays the same, and you never curate which skills each repo carries.
- **A few focused skills work better than a long menu.** gavrio hands the
  agent two or three relevant skills for the task at hand. The SkillsBench
  paper reports that a small set of well-chosen skills is more effective than
  a large catalogue.
- **Good for smaller models.** On a small context window, a long skill
  listing takes a large share of what's available. gavrio removes that cost.
- **Consistent across agents.** Every agent hooked into gavrio gives up its
  own skill selection, so the same prompt gets the same skills whichever
  coding harness you use it in.

## Install

**macOS / Linux** (also Git Bash on Windows):

```sh
curl -fsSL https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.sh | sh
```

**Windows** (PowerShell):

```powershell
irm https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.ps1 | iex
```

**Go** (1.27+; builds from source):

```sh
go install github.com/ariroffe72/gavrio@latest
```

**Prebuilt binaries:** download the archive for your platform from
[Releases](https://github.com/ariroffe72/gavrio/releases/latest) and check it
against `checksums.txt`.

| Platform | Archive |
| --- | --- |
| macOS, Apple Silicon | `gavrio_darwin_arm64.tar.gz` |
| macOS, Intel | `gavrio_darwin_amd64.tar.gz` |
| Linux x86_64 | `gavrio_linux_amd64.tar.gz` |
| Linux ARM64 | `gavrio_linux_arm64.tar.gz` |
| Windows x86_64 | `gavrio_windows_amd64.zip` |
| Windows ARM64 | `gavrio_windows_arm64.zip` |

The scripts verify the download against the release's `checksums.txt` and
install to `~/.local/bin` (override with `GAVRIO_INSTALL_DIR`; pin a version
with `GAVRIO_VERSION=v0.1.0`). The shell script leaves your PATH alone and
tells you if the folder is missing from it; the PowerShell script adds it to
your user PATH (set `GAVRIO_NO_MODIFY_PATH=1` to skip that). Check the install
with `gavrio --version`.

### Releasing

Push a version tag and GitHub Actions builds every platform with
[GoReleaser](.goreleaser.yaml) and publishes the archives and `checksums.txt`:

```sh
git tag v0.1.0 && git push origin v0.1.0
```

## Setup

```sh
gavrio init
```

Then restart your coding agent. `init`:

1. Asks for the decision-model provider, model and API key and saves them to
   `~/.gavrio/config.json` (owner-only). Defaults: OpenRouter, `jev-latest`.
   The decision model is a System One API: gavrio POSTs to
   `<base_url>/systemone` (`openrouter` → `https://openrouter.ai/api/v1`,
   `typesafe` → `https://api.typesafe.ai/v1`, or `--provider custom --base-url ...`).
   Each candidate skill is one `noul` (yes/no) question; skills whose
   probability clears the threshold are kept.
   Non-interactive: `gavrio init --provider openrouter --model jev-latest --api-key sk-... --yes`.
   `GAVRIO_API_KEY` overrides the stored key.
2. Copies the gavrio binary to `~/.gavrio/bin/`, the fixed path the hooks call.
3. Downloads the local embedding model (`minishlab/potion-base-8M`, a
   ~30 MB model2vec static model) to `~/.gavrio/models/`.
4. Detects coding agents (for now Claude Code, via `~/.claude/settings.json`)
   and runs `gavrio hook <agent>` for each.
5. Moves your global skills (`~/.claude/skills/*`) into `~/.gavrio/skills/`
   and builds the index.

## Uninstall

```sh
gavrio uninstall
```

Puts everything back: removes gavrio's hooks, deletes the skill copies it put
in repos, and moves every skill in `~/.gavrio/skills` back to the folder it
came from (skills with no recorded origin go to `~/.claude/skills`). A skill
that was a symlink or junction comes back as a link when its stored copy is
unchanged. Nothing is put back over a folder that already exists, or into a
repo that's gone; those stay in the store and are listed. Run it again to pick
up where a stopped run left off.

`--dry-run` shows the plan and changes nothing, `--yes` skips the question,
and `--purge` also deletes `~/.gavrio` once every skill is back. Restart open
Claude Code sessions afterwards: they keep the hooks they started with.

## `gavrio hook claude`

Asks before editing `~/.claude/settings.json`, backs it up, then adds three
user-level hooks (so they apply to every project). Other settings and hooks are
kept; running it again replaces gavrio's hooks instead of duplicating them.
`gavrio hook claude --uninstall` removes only the hooks and leaves your skills
in the store; use `gavrio uninstall` to put the skills back too.

| Event | What it does |
| --- | --- |
| `SessionStart` | Moves global skills and the session folder's `.claude/skills/*` into `~/.gavrio/skills/`, then re-embeds if the skill set changed. |
| `UserPromptSubmit` | Embeds the prompt, takes the 10 nearest skills, asks the decision model to pick at most 3 above the threshold (or none), copies them into `<repo>/.claude/skills/` and tells the agent about them. |
| `SessionEnd` | Removes the skills that session copied into the repo. |

## `gavrio save`

Shows how much context gavrio saves your agent, and what it costs:

- **Per session start:** the listing lines (`- name: description`) of every
  unique skill in the store, which the agent no longer loads. The same skill
  moved in from several repos is counted once.
- **Since install:** the hooks log each session start, prompt and injection to
  `~/.gavrio/stats.jsonl`. The report shows sessions (and starts, since a
  resume or compaction starts again), prompts checked, how often skills were
  added, context saved (not loaded minus what gavrio added back: its notice
  plus the listing lines of added skills), the tokens sent to and from
  the decision model, which runs outside your agent, and how often the agent
  compacted. Compactions come with an estimate of how many fewer gavrio
  causes: the context it frees on each start as a share of the context
  window (200K by default; set yours with `--context`).

`gavrio save --json` gives the same report as JSON. The largest skill listings
are shown from 20 skills on; `--top N` sets how many (0 hides them). Context
counts use the `o200k_base` tokenizer, since Claude's isn't public; Claude
usually counts somewhat more. Decision-model tokens are estimated from request
and response size (about 4 bytes per token), so the prompt hook needn't load a
tokenizer. Set `GAVRIO_NO_STATS=1` to run the hooks without recording stats,
for example when testing.

## How search works

Skill names and descriptions are embedded locally with a
[model2vec](https://github.com/MinishLab/model2vec) static model: text is split
into WordPiece tokens and its vector is the normalised mean of those tokens'
rows in the model's embedding table. gavrio reads only the rows it needs
straight from `model.safetensors`, so there is no ML runtime and a prompt hook
uses a few MB of memory. Vectors are saved with `encoding/gob` to
`~/.gavrio/skills.idx` alongside a content hash, so unchanged skills are never
re-embedded. A prompt is matched by dot product against every vector; when the
whole store fits in `candidates`, every skill goes to the decision model and
the prompt is not embedded at all.

## Files

```
~/.gavrio/
  config.json      provider, model, API key, threshold (0.5), candidates (10), max_skills (3)
  bin/gavrio(.exe) the binary the hooks run
  models/          embedding model
  skills/          every skill
  skills.idx       embeddings index
  manifest.json    where each stored skill was moved from
  sessions/        skills each live session copied into a repo
  stats.jsonl      sessions, prompts and injections, for `gavrio save`
  logs/hooks.log   hook log (hooks never fail the agent; errors land here)
```

Skills gavrio copies into a repo carry a `.gavrio-injected` marker; gavrio
never moves or deletes a skill folder without it.
