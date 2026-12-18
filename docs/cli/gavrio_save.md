---
title: "gavrio save"
slug: "gavrio_save"
description: "Show how much context gavrio saves your agent, and what it costs"
nav_order: 5
---

## gavrio save

Show how much context gavrio saves your agent, and what it costs

### Synopsis

Show how much context gavrio saves your agent, and what it costs.

Without gavrio, a coding agent loads the name and description of every
installed skill at the start of each session so it can pick skills itself.
gavrio keeps those skills in ~/.gavrio/skills instead, asks a decision model
which ones each prompt needs, and adds back only those. This reports:

- Per session start: the skill list the agent no longer loads.
- Since install: sessions and prompts checked, how often skills were added,
  context saved (not loaded minus added back), the tokens spent on the
  decision model, and how often the agent compacted, with an estimate of
  how many fewer compactions gavrio causes.

Context figures use the o200k_base tokenizer; Claude's usually counts somewhat
more. Decision-model figures are estimated from request and response size.
The compaction estimate is the context freed per session start as a share of
the context window; set yours with --context.

```
gavrio save [flags]
```

### Examples

```
  # Show the report
  gavrio save

  # Machine-readable report
  gavrio save --json

  # Estimate compactions for a 1M-token context window
  gavrio save --context 1000000
```

### Options

```
      --context int   your agent's context window in tokens, for the compaction estimate (default 200000)
  -h, --help          help for save
      --json          print the report as JSON
      --top int       list the N skills with the largest listings (shown by default from 20 skills; 0 hides it) (default 5)
```

### SEE ALSO

* [gavrio](gavrio.md)	 - Load the right skills into your coding agent, per prompt

