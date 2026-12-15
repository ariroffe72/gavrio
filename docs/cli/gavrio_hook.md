---
title: "gavrio hook"
slug: "gavrio_hook"
description: "Install gavrio's hooks into a coding agent (supported: claude)"
---

## gavrio hook

Install gavrio's hooks into a coding agent (supported: claude)

### Synopsis

Install gavrio's hooks into a coding agent's user-level settings so they
apply to every project on this machine.

For Claude Code this edits ~/.claude/settings.json (after asking, and after
saving a backup next to it) and adds:

- SessionStart: move global and repo skills into ~/.gavrio/skills and re-index
- UserPromptSubmit: pick the best skills for the prompt and copy them into the repo
- SessionEnd: remove the skills gavrio copied into the repo

Running it again replaces gavrio's hooks instead of adding them twice, and
updates the copy of gavrio the hooks run (~/.gavrio/bin). --uninstall removes
only the hooks and leaves your skills in ~/.gavrio/skills; to put the skills
back too, use 'gavrio uninstall'.

```
gavrio hook <agent> [flags]
```

### Examples

```
  # Install or update the Claude Code hooks, asking first
  gavrio hook claude

  # Same, without the question (for scripts)
  gavrio hook claude --yes

  # Remove only the hooks
  gavrio hook claude --uninstall
```

### Options

```
  -h, --help        help for hook
      --uninstall   remove gavrio's hooks instead
  -y, --yes         edit the agent's settings without asking
```

### SEE ALSO

* [gavrio](gavrio.md)	 - Load the right skills into your coding agent, per prompt

