---
title: "gavrio uninstall"
slug: "gavrio_uninstall"
description: "Remove gavrio's hooks and move every skill back where it came from"
nav_order: 6
---

## gavrio uninstall

Remove gavrio's hooks and move every skill back where it came from

### Synopsis

Undo gavrio. In order:

  1. remove gavrio's hooks from ~/.claude/settings.json, and the name-only
     skill listing (skillListingMaxDescChars) if gavrio added it, from
     ~/.codex/hooks.json, and gavrio's Antigravity plugin
     (~/.gemini/config/plugins/gavrio)
  2. delete the skill copies gavrio put in repos (only folders it marked)
  3. move each skill in ~/.gavrio/skills back to the folder it came from;
     skills gavrio has no record of go to ~/.claude/skills

A skill is never put back over something already at its old path, or into a
repo that no longer exists: it stays in ~/.gavrio/skills and is listed.
Running uninstall again picks up where a stopped run left off.

~/.gavrio is kept (config, stats, logs) unless you pass --purge, which deletes
it once every skill is back. Restart open Claude Code sessions afterwards:
they keep the hooks they started with.

```
gavrio uninstall [flags]
```

### Examples

```
  # See what would happen, without changing anything
  gavrio uninstall --dry-run

  # Put everything back, asking first
  gavrio uninstall

  # Put everything back and delete ~/.gavrio, without asking
  gavrio uninstall --yes --purge
```

### Options

```
      --dry-run   show what would happen and change nothing
  -h, --help      help for uninstall
      --purge     also delete ~/.gavrio once every skill is back
  -y, --yes       don't ask before changing anything
```

### SEE ALSO

* [gavrio](gavrio.md)	 - Load the right skills into your coding agent, per prompt

