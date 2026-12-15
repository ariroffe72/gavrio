# gavrio

gavrio keeps your coding agent's skills out of its context and, on each
prompt, adds back only the two or three that prompt needs.

## Why

Claude Code puts a line for every installed skill (`- name: description`)
into every session so the agent can pick skills itself. With a few skills
that costs nothing. With dozens or hundreds, it's thousands of tokens spent
before you type anything, a context that fills and compacts sooner, and an
agent choosing from a long menu. The [SkillsBench paper](https://arxiv.org/pdf/2602.12670) reports that a few
well-chosen skills beat a large catalogue: tasks given 2–3 skills gained
+19.0 points, while 4 or more gained only +10.1 (Finding 6).

How skills get used also depends on the agent's harness, not just on the
skills. SkillsBench's discussion, "Harnesses mediate Skills use" (Section 6),
reports that some harnesses reliably retrieve and use skills while others
read them and carry on without invoking them.

`gavrio` moves the choice out of the agent, and fixed what came up along the way:

| Problem | Solution |
| --- | --- |
| Every session loads a line for every installed skill, needed or not | Skills live in a folder not discoverable by the agent; each prompt gets only the relevant few that fit the prompts task |
| The agent picks from a long menu | A local search narrows to 10 candidates and a decision model keeps at most 3 |
| Each harness selects and uses skills differently, so the same prompt can get different skills in different agents | Selection happens outside the harness, so every agent gavrio hooks into gets the same skills for the same prompt (Claude Code today; more agents to come) |
| Skills scattered across repos, duplicated and curated by hand | One store for all of them; same-named skills from different repos are kept apart |
| No way to tell whether it's worth it | `gavrio save` shows context saved, decision-model tokens spent, and compactions |

Install as many skills as you like, in any repo, and what each session
carries stays the same (see [Tradeoffs](#tradeoffs) for what it costs).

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

## What happens when

| When you... | gavrio... |
| --- | --- |
| Run `gavrio init` | Saves your provider and key to `~/.gavrio/config.json`, downloads a ~30 MB embedding model, edits `~/.claude/settings.json` (backed up first) to add three hooks and list skills by name only, and moves `~/.claude/skills/*` into `~/.gavrio/skills` |
| Start a Claude Code session | Moves any new skills from `~/.claude/skills`, and from `.claude/skills` in the folder the session started in, into the store, and indexes your plugins' skills where they are. Repos you never open a session in are left alone |
| Send a prompt | Finds the 10 closest skills locally, sends your prompt with their names and descriptions to the decision model, and tells the agent about the up to 3 it picks: your skills are copied into `.claude/skills`, plugin skills are named for the agent to load. Takes about 0.4 s; prompts starting with `/` are skipped |
| End the session | Deletes the copies it made |
| Run `gavrio save` | Changes nothing; reports context saved, decision-model tokens spent, and compactions |
| Run `gavrio uninstall` | Removes the hooks and the name-only setting, deletes any copies, and moves every skill back where it came from (`--dry-run` to preview) |

- `~/.gavrio/manifest.json` records where each skill came from. If a repo
  commits its skills to git, git will show them as deleted once moved.
- **Plugin skills stay in their plugin**, since a plugin's commands, MCP
  servers and hooks need it intact. gavrio sets `skillListingMaxDescChars`
  to `1`, so Claude Code lists every skill as just its name, and gives the
  agent the full description only for the skills a prompt needs. If you
  already set that key, gavrio leaves it alone.
- Hooks never block your agent. Any error goes to `~/.gavrio/logs/hooks.log`
  and the prompt carries on without skills.
- Every command, flag and example: [docs/cli](docs/cli/gavrio.md).

## Tradeoffs

- **Tokens for tokens.** Each prompt spends tokens on the decision model
  (about 2,300 on the author's setup) to save the skill listing on every
  turn of your agent. The decision model is far cheaper per token, but
  whether you come out ahead depends on how many skills you have, your
  agent's pricing and prompt caching. `gavrio save` shows both sides for
  your machine. On a flat-rate plan the saving is context room, not money.
- **Skills you didn't write.** Skill packs often bring dozens of skills you
  never chose individually. Moved into the store, they cost a session
  nothing until a prompt needs one, so you needn't prune them. Plugin
  skills still cost their names in every session, a few tokens each.
- **Every listed skill loses its description.** The name-only setting also
  applies to Claude Code's built-in skills, which gavrio doesn't index, so
  the agent sees those by name alone.
- **A little time, and one more service.** Each prompt waits on a local
  search plus one API call, about 0.4 s typically and at most 20 s before
  gavrio gives up. If the decision model's provider (OpenRouter by default)
  is down or your key fails, prompts still go through, just without skills.
- **No slash commands for moved skills.** A skill in the store isn't in
  `.claude/skills`, so you can't call it as `/skill-name`, and prompts that
  start with `/` skip gavrio. A router for calling stored skills directly
  is planned.

## Configuration

`~/.gavrio/config.json`, read on every prompt:

| Field | Default | Meaning |
| --- | --- | --- |
| `provider`, `base_url`, `model`, `api_key` | OpenRouter, `jev-latest` | The decision model |
| `threshold` | `0.5` | Minimum confidence for a skill to be added |
| `candidates` | `10` | Closest skills sent to the decision model |
| `max_skills` | `3` | Most skills added per prompt |

`GAVRIO_API_KEY` overrides the stored key, `GAVRIO_HOME` moves `~/.gavrio`,
and `GAVRIO_NO_STATS=1` stops stats being recorded.

Search runs locally with a [model2vec](https://github.com/MinishLab/model2vec)
static model, with no ML runtime and a few MB of memory per prompt. Selection
is one call to a System One API (`<base_url>/systemone`): each candidate is a
yes/no question, and those above `threshold` are kept.

## Troubleshooting

- **No skills are ever added:** check `~/.gavrio/logs/hooks.log` (a bad API
  key shows up there) and `gavrio save`.
- **An upgrade isn't taking effect:** the hooks run a copy in
  `~/.gavrio/bin`; run `gavrio hook claude` to update it.
- **A skill is missing from a repo:** it's in `~/.gavrio/skills` and comes
  back when a prompt needs it, or for good with `gavrio uninstall`.

## Other ways to install

`go install github.com/ariroffe72/gavrio@latest` (Go 1.27+), or download
`gavrio_<os>_<arch>` for macOS, Linux or Windows from
[Releases](https://github.com/ariroffe72/gavrio/releases/latest). The install
scripts check the download's checksum and install to `~/.local/bin` (set
`GAVRIO_INSTALL_DIR` to change it, `GAVRIO_VERSION` to pin a version).
