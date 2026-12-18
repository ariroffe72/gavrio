---
title: "gavrio hook"
slug: "gavrio_hook"
description: "Install gavrio's hooks into a coding agent (supported: claude, codex, antigravity)"
nav_order: 3
---

## gavrio hook

Install gavrio's hooks into a coding agent (supported: claude, codex, antigravity)

### Synopsis

Install gavrio's hooks into a coding agent's user-level settings so they
apply to every project on this machine.

For Claude Code this edits ~/.claude/settings.json (after asking, and after
saving a backup next to it) and adds:

- SessionStart: move global and repo skills into ~/.gavrio/skills and re-index
  them, along with the skills of installed plugins. Skills git tracks stay in
  the repo and are indexed in place
- UserPromptSubmit: pick the best skills for the prompt, copy store skills into
  the repo (each copy ignored by git) and name plugin and repo skills for the
  agent to load
- SessionEnd: remove the skills gavrio copied into the repo

It also sets skillListingMaxDescChars to 1, so Claude Code lists skills by
name only, unless you have already set it. Hooks run gavrio directly, with no
shell, so they work whether Claude Code uses Git Bash or PowerShell.

For Codex this edits ~/.codex/hooks.json ($CODEX_HOME/hooks.json) and adds
the same three hooks. Sessions then move skills from ~/.agents/skills,
~/.codex/skills and each repo's .agents/skills into the store, and picked
skills are copied into the repo's .agents/skills. Codex runs new or changed
hooks only after you trust them in /hooks. Codex plugin skills aren't picked
yet; Codex still lists them itself.

For Antigravity CLI this installs a plugin, ~/.gemini/config/plugins/gavrio,
because UserPromptSubmit exists only for Antigravity plugins. The plugin
carries its own copy of gavrio (plugin hooks run only programs inside the
plugin), which every 'gavrio hook' updates. Its hooks are SessionStart,
UserPromptSubmit and Stop: Antigravity has no session-end event, so picked
skills are removed at the end of each turn and copied back if a later prompt
picks them again. Sessions move skills from ~/.agents/skills,
~/.gemini/config/skills, ~/.gemini/antigravity-cli/skills, ~/.gemini/skills
and each repo's .agents/skills into the store. Antigravity plugin skills
aren't picked yet.

All agents share one store, so a skill installed for one agent can be picked
for the other. A skill linked from ~/.claude/skills into ~/.agents/skills is
stored once, and 'gavrio uninstall' puts back both the folder and the link.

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

  # Install the Codex hooks, then trust them in Codex with /hooks
  gavrio hook codex

  # Install the Antigravity CLI plugin
  gavrio hook antigravity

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

