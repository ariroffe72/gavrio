# gavrio

gavrio keeps all of your coding-agent skills in one place and, on every
prompt, puts only the few that fit in front of the agent.

## Install

**macOS / Linux** (also Git Bash on Windows):

```sh
curl -fsSL https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.sh | sh
```

**Windows** (PowerShell):

```powershell
irm https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.ps1 | iex
```

**Go** (1.27+; builds from source, needs a few GB of free RAM for the embedding backend):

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
3. Downloads the local embedding model (`KnightsAnalytics/all-MiniLM-L6-v2`,
   ONNX) to `~/.gavrio/models/`.
4. Detects coding agents (for now Claude Code, via `~/.claude/settings.json`)
   and runs `gavrio hook <agent>` for each.
5. Moves your global skills (`~/.claude/skills/*`) into `~/.gavrio/skills/`
   and builds the index.

## `gavrio hook claude`

Asks before editing `~/.claude/settings.json`, backs it up, then adds three
user-level hooks (so they apply to every project). Other settings and hooks are
kept; running it again replaces gavrio's hooks instead of duplicating them.
`gavrio hook claude --uninstall` removes them.

| Event | What it does |
| --- | --- |
| `SessionStart` | Moves global skills and the session folder's `.claude/skills/*` into `~/.gavrio/skills/`, then re-embeds if the skill set changed. |
| `UserPromptSubmit` | Embeds the prompt, takes the 10 nearest skills, asks the decision model to pick at most 3 above the threshold (or none), copies them into `<repo>/.claude/skills/` and tells the agent about them. |
| `SessionEnd` | Removes the skills that session copied into the repo. |

## How search works

Skill names and descriptions are batch-embedded locally with Hugot's pure Go
backend, L2-normalised, and saved with `encoding/gob` to `~/.gavrio/skills.idx`
alongside a content hash, so unchanged skills are never re-embedded. A prompt is
matched by dot product against every vector.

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
  logs/hooks.log   hook log (hooks never fail the agent; errors land here)
```

Skills gavrio copies into a repo carry a `.gavrio-injected` marker; gavrio
never moves or deletes a skill folder without it.
