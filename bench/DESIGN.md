# gavrio benchmark design

Status: design only, no harness code yet. Researched 2026-12-09.

This document describes how to test, with verifiable runs, whether gavrio's
per-prompt skill selection beats native skill loading when about 1000 skills
are installed. It tests two hypotheses separately, because they fail or
succeed for different reasons:

- **H1, selection.** With ~1000 skills installed, an agent that sees only
  gavrio's top 3 picks solves more tasks than the same agent and model with
  all 1000 skills installed natively.
- **H2, context pressure.** On long, token-heavy tasks, removing the native
  skill listing reduces compactions and context use, most of all for models
  with small context windows.

## 1. What the prior work actually says

### SkillsBench

SkillsBench ([arXiv:2602.12670](https://arxiv.org/abs/2602.12670), latest
version v4, June 2026; code at
[benchflow-ai/skillsbench](https://github.com/benchflow-ai/skillsbench);
data at [huggingface.co/datasets/benchflow/skillsbench](https://huggingface.co/datasets/benchflow/skillsbench))
is the closest prior work. Facts that matter for this design:

- 87 tasks in 8 domains (software engineering 16; industrial and physical
  systems 14; natural science 14; office work 14; finance 9; maths and OR 8;
  cybersecurity 7; media 5), drawn from 400 community submissions. Earlier
  versions say 84 or 86 tasks, so cite the version you use.
- Each task is a container: instruction, Dockerfile environment, the task's
  curated skills in `environment/skills/`, a reference solution in `oracle/`,
  and a deterministic pytest verifier in `verifier/` (no LLM judge).
- Three conditions: no skills, curated skills (the task's own
  `environment/skills/`), and self-generated skills. Skills are exposed
  "using each harness's native loading mechanism".
- 18 model and harness pairs (OpenHands, Claude Code, Codex CLI, Gemini CLI;
  models such as GPT-5.5, Opus 4.7/4.8, Sonnet 4.6, Gemini 3.1 Pro, GLM 5.1,
  DeepSeek V4, Kimi K2.6, MiniMax M2.7/M3). Claude Code was run with Opus 4.7
  only. **No Haiku model was tested.** Three trials per (pair, task,
  condition), temperature 0, task-macro pass rate, binomial (Wald)
  confidence intervals per configuration, no paired test.
- Headline: curated skills raise the average pass rate from 33.9% to 50.5%
  (+16.6 points). Self-generated skills give little or no benefit.

**The "2 to 3 skills" claim, as the paper makes it.** The abstract says
focused skills "with at most three modules outperform larger or exhaustive
bundles". The supporting analysis (Finding 6, Table 8 / App. F.1) buckets
tasks by how many curated skills they ship with: 1 skill +18.0 points
(N=23 tasks), 2 to 3 skills +19.0 (N=43), 4 or more +10.1 (N=21). A second
table (Table 9 / App. F.2) buckets by SKILL.md length; the 5 "comprehensive"
tasks gain only +0.7.

What this does and does not support:

- It is **observational across different tasks**, not a controlled
  manipulation of skill count. Tasks that need 4+ skills may simply be harder
  to help.
- Every skill in every condition was **relevant to its task**. The paper has
  no large pool, no distractor skills and no retrieval or selection
  experiment; its own limitations list "automatically selected Skills" and
  irrelevant-text controls as future work. Finding 4 ("skill discovery is
  usually not the bottleneck") is about finding the task's own bundled
  skills, not one skill among 1000.
- The paper notes its skills are higher quality than the public ecosystem
  (10.1/12 vs 6.2/12 on its rubric) and calls its setting "optimistic".

So gavrio's README line ("a small set of well-chosen skills is more
effective than a large catalogue") is a reasonable reading but is **not
what SkillsBench tested**. This benchmark fills exactly that gap; the
README wording should be softened until it has run.

**How SkillsBench can still carry over to gavrio.** Once gavrio has
picked, the agent starts the task with 2 to 3 skills, just like a SkillsBench
task with 2 to 3 curated skills. The two are equivalent only when gavrio's
picks are as good as the curated ones. That splits gavrio's claim into two
parts:

1. **Selection accuracy.** Does gavrio pick the skills a curator would
   have, and does it avoid near-duplicates that look right but are wrong?
   SkillsBench says nothing about this. It is measured here by precision and
   recall against per-task labels, plus the harmful-pick rate.
2. **Few right skills vs the native setup.** Do 2 to 3 relevant skills beat
   what the agent gets natively with 1000 installed? SkillsBench never ran
   this comparison either: its "4+" bucket was still a handful of relevant
   skills, and the buckets compare different tasks.

Native loading is itself a selection process. The agent sees names, plus
whatever descriptions fit the listing budget, and opens one or two skills
when it needs them. So the real comparison is between two selectors:
gavrio (embedding plus decision model, reading full descriptions) and the
agent choosing from a mostly name-only list.

The conditions in section 3 map onto this argument:

- **C3 oracle vs C2 gavrio** measures how much gavrio loses to imperfect
  picks. If C2 is close to C3, the equivalence holds and SkillsBench's
  curated-skill gain can be cited for gavrio through this result.
- **C2 gavrio vs C1 native** is the comparison SkillsBench lacks.
- **C2 gavrio vs C4 random3** rules out "fewer skills" alone as the cause. Extracted numbers above
came partly from a model-summarised fetch of the paper; re-check Tables 8
and 9 against the PDF before quoting them publicly.

### How harnesses load skill listings at scale

This changes what "all 1000 skills installed natively" means, and it differs
per harness.

| Harness | Where skills load from | Listing at scale | Third-party models | Hooks gavrio needs |
| --- | --- | --- | --- | --- |
| Claude Code | `~/.claude/skills`, `.claude/skills` | Budget of ~1% of the context window (`skillListingBudgetFraction`, default 0.01; `SLASH_COMMAND_TOOL_CHAR_BUDGET` sets a fixed character count). Per-skill description capped at 1,536 chars (`skillListingMaxDescChars`). **Every skill name is always listed**; over budget, descriptions of the least-invoked skills are dropped. | Through a gateway (`ANTHROPIC_BASE_URL`, `ANTHROPIC_MODEL`); Anthropic does not support non-Claude models this way | UserPromptSubmit, SessionStart (`source=compact`), PreCompact / PostCompact (`trigger=auto|manual`), SessionEnd |
| Codex CLI | `.agents/skills` (up to repo root), `~/.agents/skills`, `/etc/codex/skills` | At most 2% of the context window, or 8,000 chars if unknown; `skills.max_context_tokens` caps it at 10,000 tokens. Descriptions shortened first, then skills omitted with a warning. | `[model_providers.*]`, Responses API only | `hooks` exist in `config.toml`; event names not verified |
| OpenCode | `.opencode/skills`, `.claude/skills`, `.agents/skills`, global equivalents | Lists every permitted skill's id, name and description at each step. **No cap found.** | Any OpenAI-compatible endpoint, Ollama, vLLM | Plugin system; event names not verified. gavrio has no OpenCode adapter. |
| Gemini CLI | `.gemini/skills`, `.agents/skills`, user equivalents | Injects name and description of all enabled skills into the system prompt. **No cap found.** Replaced by Antigravity CLI in June 2026. | Not verified | BeforeAgent (additionalContext), SessionStart, PreCompress (advisory), SessionEnd |

Consequences:

1. **In Claude Code, the native 1000-skill baseline is not "36k tokens of
   metadata in context". It is "1000 names plus descriptions for however
   many fit in ~1% of the window".** With a 200K window and 1000 names of
   ~25 characters, the names alone may already fill the budget, so most
   skills are visible by name only. H1 in Claude Code therefore tests
   gavrio against a truncated, name-mostly listing, and H2 has a ceiling of
   roughly 1% of the window plus names. Codex is similar (2%, 10k-token
   cap). The large context effect that H2 predicts can only appear in
   harnesses with no cap (OpenCode, Gemini CLI) or in Claude Code with the
   budget raised.
2. So the design runs two native baselines in Claude Code: `native-default`
   (what users actually get) and `native-uncapped` (budget raised so every
   description is listed, the README's "36k tokens" scenario). The pilot
   must measure both listings with `/context` before any agent run.
3. `gavrio save` currently estimates savings as the full listing
   (`listing_tokens`). For Claude Code that over-states savings when the
   native budget truncates; worth a follow-up in gavrio, out of scope here.

Sources for this table: [Claude Code skills](https://code.claude.com/docs/en/skills),
[settings reference](https://code.claude.com/docs/en/settings-reference),
[hooks](https://code.claude.com/docs/en/hooks),
[env vars](https://code.claude.com/docs/en/env-vars),
[model config](https://code.claude.com/docs/en/model-config),
[LLM gateway](https://code.claude.com/docs/en/llm-gateway),
[Codex skills](https://learn.chatgpt.com/docs/build-skills),
[Codex config reference](https://learn.chatgpt.com/docs/config-file/config-reference),
[OpenCode skills](https://opencode.ai/docs/skills/),
[OpenCode models](https://opencode.ai/docs/models/),
[OpenCode compaction](https://opencode.ai/docs/compaction),
[Gemini CLI skills](https://geminicli.com/docs/cli/skills),
[Gemini CLI hooks](https://geminicli.com/docs/hooks/reference/).
Third-party write-ups of the Claude Code budget
([classmethod](https://dev.classmethod.jp/en/articles/claude-code-skill-context-budget/),
[DEV](https://dev.to/rulestack/too-many-claude-code-skills-how-the-listing-budget-decides-which-descriptions-claude-sees-4a6m))
disagree on past defaults (15,000 / 16,000 chars, 2%), because the default
changed across versions: **pin the Claude Code version** and measure.

## 2. Harness: BenchFlow

[BenchFlow](https://github.com/benchflow-ai/benchflow) (Apache-2.0, docs for
0.10, PyPI `benchflow`, CLI `bench`) is the framework SkillsBench runs on. It
fits well:

- **Task format.** `task.md` (YAML header with `agent.timeout_sec`,
  `verifier.timeout_sec`, `sandbox.cpus/memory_mb`, then the instruction),
  `environment/Dockerfile`, `verifier/test.sh` writing
  `/logs/verifier/reward.txt`, `oracle/solve.sh`. The older Harbor layout
  (`task.toml` + `instruction.md` + `tests/` + `solution/`) is still read;
  `bench import` converts. SkillsBench tasks run as-is.
- **Agents.** `-a claude | codex | opencode | gemini | openhands | pi | ...`,
  `-m` per agent; Claude Code can be routed to other providers through
  BenchFlow's LiteLLM gateway (`OPENROUTER_API_KEY`, `DEEPSEEK_API_KEY`,
  `--agent-env BENCHFLOW_PROVIDER_BASE_URL=...` with `-m vllm/<model>`).
  `--harness acp` (default, Claude Code through `claude-agent-acp`) or
  `--harness native` (the real CLI). Pin the agent version through the
  BenchFlow release.
- **Skills.** `--skill-mode no-skill|with-skill|self-gen`, `--skills-dir PATH`
  (deployed to `/skills` in the sandbox, linked into the agent's skills
  folder), `--task-skills` for the task's own skills.
- **Runs.** `--trials N`, `-j` concurrency, `--sandbox docker|daytona|modal`,
  budgets (`--max-cost-usd`, `--token-budget`, `--turn-budget`), resume.
  Each trial writes `result.json` (reward, cost, tokens),
  `trajectory/acp_trajectory.jsonl` (tool calls) and
  `trajectory/llm_trajectory.jsonl` (every model call, captured at the
  proxy). `bench eval metrics --json` and `bench eval compare` summarise.

**Plugging gavrio in.** BenchFlow has no gavrio-style "pick skills per
prompt" mode, so gavrio runs inside the sandbox as the agent would use it:

- Bake `gavrio` and the model2vec model into the task image (a shared base
  image layer, via `environment/Dockerfile` or a wrapper image), install the
  1000-skill store at `~/.gavrio/skills`, and run `gavrio init` so the hooks
  land in the agent's settings. Pass the decision-model key with
  `--agent-env` or `--secrets-file`.
- Unknowns to settle in a pre-flight (P-checks in section 9):
  whether `claude-agent-acp` loads project/user `settings.json` hooks (the
  Agent SDK only loads settings sources it is told to); if not, use
  `--harness native`. Whether `claude -p` fires UserPromptSubmit (it does
  unless `--bare`; `--bare` skips hooks *and* skills, so it must not be
  used). Whether a skill copied into `.claude/skills` during
  UserPromptSubmit is visible on that same turn.
- How the docs on `your-own-agent` adapters, `.claude/settings.json`
  injection and pre-agent setup scripts work was not found in the pages
  read; if baking into the image is awkward, a thin custom agent wrapper is
  the fallback.

Alternatives considered: Harbor directly (same task format, fewer agent
adapters), Terminal-Bench harness (narrower), or a home-grown runner over
`claude -p --output-format stream-json` (most control, no verifier or
sandbox infra). BenchFlow is the recommended base because the SkillsBench
tasks, verifiers and skill-injection flags already exist there, and results
are directly comparable to the paper's no-skill and curated-skill numbers.

## 3. Conditions

All conditions use the same task, model, harness version, sandbox image,
seed set and timeouts. Only what skills the agent can see changes.

| ID | Condition | What the agent sees | Purpose |
| --- | --- | --- | --- |
| C0 | `none` | No skills | Floor; links to SkillsBench's no-skill number |
| C1 | `native-default` | All ~1000 skills installed, harness default listing (truncated in Claude Code / Codex) | **H1 baseline**, what users get |
| C1u | `native-uncapped` | All ~1000, listing budget raised so every description fits (Claude Code: `skillListingBudgetFraction` or `SLASH_COMMAND_TOOL_CHAR_BUDGET`) | H2 worst case; the README's scenario |
| C2 | `gavrio` | gavrio hook; only its picks (≤3, p≥0.5, from 10 embedding candidates) are copied in | **The system under test** |
| C3 | `oracle` | The task's labelled relevant skills only (SkillsBench curated set) | Upper bound for any selector |
| C4 | `random3` | 3 skills drawn uniformly from the pool per trial (seeded) | "Just fewer skills" control |
| C5 | `embed3` | Top 3 by model2vec similarity, no decision model, no threshold | Ablation: what the decision model adds |

Notes:

- C2 can select zero skills. That is part of the system and is kept; report
  how often it happens and the pass rate on those trials.
- C3 vs C2 measures selection loss; C2 vs C5 measures the decision model's
  contribution; C2 vs C4 separates "the right skills" from "fewer skills";
  C2 vs C1 is H1; C1 vs C0 shows whether a 1000-skill listing helps or hurts
  at all.
- C3, C4 and C5 are static: skills are copied in before the agent starts.
  To keep the delivery mechanism identical, implement them as the same hook
  with a fixed pick list, so only the choice differs from C2.
- Selection quality for C2, C4 and C5 can be computed **offline, without
  running the agent**, for every task and many prompt variants. Do this
  first; it is nearly free and tells you whether the agent runs are worth it.

## 4. The 1000-skill pool

The pool must be realistic (what someone actually installs) and adversarial
(near-duplicates that an embedding ranks highly but that are wrong).

Composition (target ~1000):

| Layer | Count | Source | Label role |
| --- | --- | --- | --- |
| Task-relevant | ~200–250 | SkillsBench curated skills from the chosen tasks' `environment/skills/` | `relevant` for their task |
| Real ecosystem | ~450 | Public SKILL.md collections ([anthropics/skills](https://github.com/anthropics/skills), plugin marketplaces, popular community packs), deduplicated, licence-checked | `irrelevant` unless a reviewer marks one `acceptable` for a task |
| Near-duplicate distractors | ~250 | Generated from each relevant skill: (a) **paraphrase** with same procedure (label `acceptable`); (b) **adjacent tool** (same domain, different library or format, e.g. pandas vs polars, xlsx vs csv) (`irrelevant`); (c) **plausible but wrong** (same name pattern and description, an outdated API or a wrong step) (`harmful`); (d) **generic umbrella** ("data analysis best practices") (`irrelevant`) | Tests precision |
| Long tail | ~100 | Very short or vague descriptions, as in the real ecosystem | Realism |

Rules:

- Freeze the pool as a versioned directory with a manifest (name, source,
  licence, hash, layer, generator prompt). Every condition uses the same
  frozen pool.
- **Per-task labels**: `relevant` (curated), `acceptable` (paraphrases and
  reviewer-approved ecosystem skills), `harmful`, `irrelevant` (default).
  Two reviewers label a sample of 200 task-skill pairs to measure agreement
  (Cohen's kappa); disagreements resolved and the rule written down.
- Generated distractors are produced by a model *different* from both the
  agent model and gavrio's decision model, so neither recognises its own
  phrasing.
- Name collisions: Claude Code dedupes by name, so give near-duplicates
  distinct names, as real packs do.
- Strip any skill content that names a benchmark task or embeds a solution.

## 5. Tasks

Two task sets, one per hypothesis.

**H1 set (selection).** SkillsBench tasks, because they come with curated
relevant skills (oracle labels for free), deterministic verifiers and the
paper's no-skill/curated baselines. Use tasks where curated skills helped in
the paper (curated minus no-skill > 0 for the model family used); a task no
skill can help adds only noise to H1. Expect ~50–60 of 87 to qualify.

**H2 set (context pressure).** Long-horizon tasks that run for dozens of
turns and read large files or logs, so that compaction actually happens:

- SkillsBench "Extreme" tasks (28 of 87) and software-engineering tasks with
  long agent timeouts.
- [Terminal-Bench](https://www.tbench.ai/) 2.x tasks with long expected
  durations (also Harbor format).
- Optional: long SWE-bench Pro instances, repackaged with a test verifier.
- Screen every candidate with one C0 run on the target model; keep tasks
  where the transcript reaches at least ~60% of the window or compacts at
  least once. Report the screening rule and the drop-outs.

**Forcing pressure for smaller windows.** Run H2 on genuinely smaller-window
models (section 7) and, separately, on one strong model with an artificially
reduced window (`CLAUDE_CODE_MAX_CONTEXT_TOKENS`, e.g. 64000;
`CLAUDE_AUTO_COMPACT_WINDOW` cannot go below 100000). The second isolates
"window size" from "model quality".

**Multi-turn variant (optional).** BenchFlow supports multi-turn tasks with a
simulated user (`## user-persona`, scenes). In single-prompt headless runs
gavrio selects once from the task instruction; a multi-turn variant tests
its per-prompt reselection, which is the feature that most differs from a
static pick.

## 6. Metrics

Per trial, from BenchFlow output plus small hook loggers baked into the
image:

| Metric | Source | Notes |
| --- | --- | --- |
| **Pass** (0/1) and partial reward | `verifier/reward.txt`, `result.json` | Primary H1 outcome |
| **Compaction count** | Logging hook on PreCompact (`trigger=auto` vs `manual`) and SessionStart `source=compact` in Claude Code; `session.compaction.*` events in OpenCode; PreCompress in Gemini CLI | Primary H2 outcome |
| **Peak context** (tokens) | Max over calls of input + cache-read + cache-creation tokens, from `llm_trajectory.jsonl` | H2 |
| **Total input tokens** | Sum over calls, split uncached / cache-read / cache-write | H2, cost |
| **Fixed overhead** | First-call system prompt + tools size; listing size measured with `/context` once per condition | Sanity check that conditions differ as intended |
| **Decision-model tokens** | gavrio `stats.jsonl` `decision_tokens` (an estimate today) plus the gateway's real usage if available | Added to C2 cost; not in agent context |
| **Cost** (USD) | `result.json` cost + decision-model cost | Report per solved task too |
| **Wall time** | Trial start to verifier end; gavrio hook latency separately | Hook latency should be <1–2 s |
| **Skill-open rate** | Skill tool calls or reads of `*/SKILL.md` in `acp_trajectory.jsonl` | Fraction of trials opening ≥1 skill; which ones |
| **Opened-relevant rate** | Opened skills vs labels | Did the agent use the right one, and did it open a `harmful` one |
| **Selection precision / recall** | Picks vs `relevant ∪ acceptable` labels | C2, C4, C5 offline and per trial; also recall@10 of the embedding stage |
| **Harmful-pick rate** | Picks labelled `harmful` | Distractor robustness |
| **Errors** | Timeouts, infra failures, hook failures | Excluded from pass rate only if infra; listed |

## 7. Models and harnesses

Primary harness: **Claude Code**, because gavrio's hooks exist for it and it
is the harness the user runs. Secondary: **OpenCode** (no listing cap, so the
H2 effect should be largest there), but gavrio has no OpenCode adapter yet
(open decision). Codex is a useful third point only if its hook events can
run gavrio and the model speaks the Responses API.

Candidate models (verify current pricing and limits before the run):

| Model | Window | Why | Source |
| --- | --- | --- | --- |
| Claude Haiku 4.5 (or the current Haiku) | 200K | Native Claude Code path, skill-aware training, cheap; not covered by SkillsBench | Anthropic model docs |
| Claude Sonnet (current) | 200K / 1M | Strong reference; tests whether gains shrink for strong models | Anthropic model docs |
| gpt-oss-20b | 131,072 | Small open-weight, smallest window here, strong tool use | [OpenAI model page](https://developers.openai.com/api/docs/models/gpt-oss-20b), [announcement](https://openai.com/index/introducing-gpt-oss/) |
| Qwen3-Coder-30B-A3B-Instruct | 256K native (some hosts cap at 160K) | Agentic-coding tuned, 3B active, cheap | [Hugging Face card](https://huggingface.co/Qwen/Qwen3-Coder-30B-A3B-Instruct) |
| Devstral Small 2 (24B) | 256K | Agentic-coding tuned, Apache-2.0 | [Mistral announcement](https://mistral.ai/news/devstral-2-vibe-cli/), [HF card](https://huggingface.co/mistralai/Devstral-Small-2-24B-Instruct-2512) |
| DeepSeek V4 Flash / MiniMax M2.7 | varies | Already in SkillsBench, so results compare directly with the paper | SkillsBench Tables 14–15 |

Non-Claude models in Claude Code go through BenchFlow's gateway, which
Anthropic does not support or test; check tool-call fidelity in the
pre-flight and report any model whose C0 tool-call error rate is high. Set
`CLAUDE_CODE_MAX_CONTEXT_TOKENS` to the model's real window so autocompact
triggers correctly for unknown model IDs.

## 8. Runs and statistics

- **Seeds.** At least 3 trials per (task, condition, model); 5 for the final
  H1 comparison. Temperature 0 where the provider allows it (it is still not
  deterministic). `random3` uses the trial seed for its draw.
- **Pairing.** Every condition runs on the same tasks and seeds. Analyse
  per-task mean pass rate (over seeds) as the unit, so each task contributes
  one paired difference per condition pair.
- **Primary H1 test.** Mean paired difference C2 − C1 (native-default) over
  tasks, with a **task-clustered bootstrap** 95% CI (resample tasks, keep
  their seeds), plus an exact sign / Wilcoxon signed-rank test on per-task
  differences. Confirm with a mixed-effects logistic regression
  (pass ~ condition + (1|task)), which uses trial-level outcomes.
- **Secondary H1.** C2 vs C4, C2 vs C5, C3 vs C2, C1u vs C1. Holm-correct
  across these.
- **Primary H2 test.** Compactions per trial, C2 vs C1 and C2 vs C1u,
  paired by task: Wilcoxon on per-task means and a Poisson / negative
  binomial mixed model (compactions ~ condition × window + (1|task)) with
  log(turns) as offset. Peak and total tokens: paired differences with
  bootstrap CIs. The interaction with window size is the "especially for
  smaller models" claim.
- **Power.** If per-task paired differences have SD ≈ 0.3 (typical for
  binary agent outcomes averaged over 3 seeds), 20 tasks detect about a
  19-point difference at 80% power; 60 tasks about 11 points; 80 tasks about
  9.5 points. Use the pilot's observed SD to fix the final task count.
- **Pre-register** the primary comparisons, task filter, exclusion rules and
  metrics before the main run, and report every condition run.

## 9. Pre-flight checks (before any paid runs)

- P1: In the pinned Claude Code version inside the BenchFlow sandbox, the
  gavrio UserPromptSubmit hook fires, completes within its timeout, and a
  skill it copies into `.claude/skills` is invocable on the same turn. Test
  both `--harness acp` and `--harness native`.
- P2: SessionEnd cleanup runs (or is irrelevant because sandboxes are
  discarded), so no skills leak across trials.
- P3: `/context` sizes of the skill listing for C1, C1u and C2 with the
  frozen 1000-skill pool, per model window. This number decides how large
  H2 can be in Claude Code.
- P4: The compaction logger records a forced `/compact` and an automatic
  compaction.
- P5: Offline selection metrics (section 3) for C2, C4, C5 on all tasks.
- P6: The oracle agent passes every chosen task (`bench run --agent
  oracle`), so verifiers are sound.

## 10. Threats to validity

- **Delivery mechanism confound.** gavrio copies skills in and adds a
  notice; native loading lists them. Mitigated by running C3–C5 through the
  same hook. The notice text itself could help; an ablation with the notice
  but random skills (C4) covers part of this.
- **Native baseline depends on settings.** Claude Code's listing budget and
  per-description cap changed across versions. Pin the version, report the
  measured listing, and run C1u so a "you misconfigured native" objection is
  answered.
- **Pool construction bias.** Distractors generated by the authors may be
  easier or harder for embeddings than real ones. Report results separately
  for the real-ecosystem and generated layers.
- **Label leakage.** The oracle labels come from the same curated skills the
  tasks were built around; this flatters C3 and any selector that matches on
  task wording. Paraphrase-acceptable labels reduce this.
- **Contamination.** SkillsBench and Terminal-Bench are public; models may
  have seen tasks or solutions. It affects all conditions equally but
  compresses differences near the ceiling.
- **Decision model drift.** `jev-latest` is a moving alias on a remote
  service. Pin a specific version for the whole study and record it.
- **Non-determinism.** Temperature 0 is not deterministic across providers;
  hence seeds and clustered CIs.
- **Gateway fidelity.** Non-Claude models through a Claude-Code gateway can
  fail on tool formats unrelated to skills. Report C0 errors per model.
- **Single-prompt tasks.** Headless tasks exercise only one selection.
  Per-prompt reselection is tested only by the multi-turn variant.
- **Generalisation.** Results hold for this pool size, these harness
  versions and these task types; SkillsBench itself warns that results are
  per model-harness pair.
- **Cost accounting.** gavrio's `decision_tokens` is an estimate; prefer
  the provider's billed usage where available.

## 11. Cost estimate

Assumptions (replace with measured pilot numbers): a long task averages 60
model calls at ~60K tokens of context, so ~3.6M input tokens per trial,
~95% cache reads, ~40K output tokens. Prices must be checked on the day; the
figures below use Haiku 4.5 list prices ($1 / $5 per M input / output,
cache reads $0.10, cache writes $1.25).

| Item | Per trial | Notes |
| --- | --- | --- |
| Haiku-class agent | ~$0.80 | 3.4M cache reads $0.34 + 0.2M cache writes $0.25 + output $0.20 |
| Sonnet-class agent | ~$2.40 | ~3× Haiku |
| Open model via OpenRouter | ~$0.10–0.40 | Caching is provider-dependent; can be higher without it |
| gavrio decision model | <$0.01 | One call per prompt, ~10 candidates; price of `jev-latest` to confirm |
| Sandbox (Daytona / Modal) | ~$0.05–0.15 | ~30 min at small CPU sizes |

Totals:

- **Pilot** (20 tasks × 3 conditions × 3 seeds = 180 trials, Haiku): about
  **$150–200**, plus one-off pool generation (~250 generated skills, ~$20)
  and P-checks (~$20).
- **Full H1** (60 tasks × 7 conditions × 5 seeds = 2,100 trials, Haiku):
  about **$1.8–2.1K**; adding an open model roughly +$0.5K.
- **Full H2** (30 long tasks × 3 conditions (C1, C1u, C2) × 3 seeds × 3
  windows/models = 810 trials): about **$0.5–0.8K** at Haiku and open-model
  prices.

## 12. Recommended minimal pilot

Goal: validate the pipeline, measure variance, and see whether there is any
effect worth a full study. Not for claims.

1. Build and freeze the 1000-skill pool with labels (section 4).
2. Run P1–P6. **Stop if P3 shows the Claude Code native listing is so
   truncated that C1 is effectively "names only"**: that is itself a result
   to report, and it reframes H2 around OpenCode or C1u.
3. Compute offline selection precision/recall for C2, C5, C4 on all 87
   SkillsBench tasks.
4. Agent runs: **20 SkillsBench tasks** (curated skills helped in the paper;
   mix of 10 long and 10 normal), **3 conditions: C1 native-default, C2
   gavrio, C3 oracle**, **3 seeds**, Claude Code + Haiku, compaction logger
   on. That is 180 trials. C3 tells you the headroom: if oracle ≈ native,
   no selector can win and the full study should change tasks.
5. If budget allows, add C4 random3 (60 more trials, ~$50): it is the one
   control a reviewer will ask for first.
6. Read out: pass-rate differences with clustered CIs, per-task SD (to size
   the full study), compactions and peak tokens per condition, hook latency,
   selection precision/recall, and every failure category.

## 13. Open decisions

- Which harness besides Claude Code: OpenCode (no listing cap, needs a
  gavrio adapter) or none.
- Which models: Haiku only for the pilot, or also one open model through
  the gateway.
- Whether to run `native-uncapped` (C1u) in the main study or only report
  the measured listing sizes.
- Pool sources and licences for the ~450 real ecosystem skills.
- Pinning `jev-latest` to a fixed version for the study.
- Budget ceiling and sandbox backend (local Docker vs Daytona / Modal).
- Whether to soften the README's SkillsBench claim now or after results.

## Sources

- SkillsBench: [arXiv:2602.12670](https://arxiv.org/abs/2602.12670) ([HTML](https://arxiv.org/html/2602.12670)), [GitHub](https://github.com/benchflow-ai/skillsbench), [dataset](https://huggingface.co/datasets/benchflow/skillsbench), [site](https://www.skillsbench.ai)
- Commentary on SkillsBench's evidence base: [SoK: Agentic Skills, arXiv:2602.20867](https://arxiv.org/abs/2602.20867); follow-up for SWE tasks: [SWE-Skills-Bench, arXiv:2603.15401](https://arxiv.org/abs/2603.15401)
- BenchFlow: [GitHub](https://github.com/benchflow-ai/benchflow), [PyPI](https://pypi.org/project/benchflow/)
- Claude Code: [skills](https://code.claude.com/docs/en/skills), [settings reference](https://code.claude.com/docs/en/settings-reference), [hooks](https://code.claude.com/docs/en/hooks), [env vars](https://code.claude.com/docs/en/env-vars), [model config](https://code.claude.com/docs/en/model-config), [LLM gateway](https://code.claude.com/docs/en/llm-gateway), [headless](https://code.claude.com/docs/en/headless)
- Claude Code listing budget, third-party analyses: [classmethod](https://dev.classmethod.jp/en/articles/claude-code-skill-context-budget/), [DEV: listing budget](https://dev.to/rulestack/too-many-claude-code-skills-how-the-listing-budget-decides-which-descriptions-claude-sees-4a6m), [DEV: 1,536-char cap](https://dev.to/rulestack/your-claude-code-skills-description-is-being-cut-the-1536-char-cap-and-the-shared-listing-budget-4a77)
- Codex: [skills](https://learn.chatgpt.com/docs/build-skills), [config reference](https://learn.chatgpt.com/docs/config-file/config-reference)
- OpenCode: [skills](https://opencode.ai/docs/skills/), [models](https://opencode.ai/docs/models/), [compaction](https://opencode.ai/docs/compaction), [plugins](https://opencode.ai/docs/plugins/)
- Gemini CLI: [skills](https://geminicli.com/docs/cli/skills), [hooks](https://geminicli.com/docs/hooks/reference/)
- Models: [gpt-oss-20b](https://developers.openai.com/api/docs/models/gpt-oss-20b), [Qwen3-Coder-30B-A3B](https://huggingface.co/Qwen/Qwen3-Coder-30B-A3B-Instruct), [Devstral Small 2](https://huggingface.co/mistralai/Devstral-Small-2-24B-Instruct-2512)
- Terminal-Bench: [tbench.ai](https://www.tbench.ai/)
