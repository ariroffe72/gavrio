---
title: "gavrio"
slug: "gavrio"
description: "Load the right skills into your coding agent, per prompt"
nav_order: 1
redirect_from: "/cli/gavrio.html"
---

## gavrio

Load the right skills into your coding agent, per prompt

### Synopsis

gavrio keeps all your agent skills in one place (~/.gavrio/skills) and,
on every prompt, picks the few that fit and puts them in front of your agent.

Run 'gavrio init' to set it up, 'gavrio save' to see what it saves,
'gavrio upgrade' to update it, and 'gavrio uninstall' to put everything back.

Environment:

- GAVRIO_HOME: where gavrio keeps its files (default ~/.gavrio)
- GAVRIO_API_KEY: decision-model API key; overrides the one in config.json
- GAVRIO_NO_STATS: set to any value to run the hooks without recording stats

### Examples

```
  # Set up gavrio, then restart your coding agent
  gavrio init

  # See how much context it saves, and what it costs
  gavrio save

  # Undo everything
  gavrio uninstall
```

### Options

```
  -h, --help   help for gavrio
```

### SEE ALSO

* [gavrio hook](gavrio_hook.md)	 - Install gavrio's hooks into a coding agent (supported: claude, codex, antigravity)
* [gavrio init](gavrio_init.md)	 - Set up gavrio: decision model, embedding model, agent hooks, skill store
* [gavrio save](gavrio_save.md)	 - Show how much context gavrio saves your agent, and what it costs
* [gavrio uninstall](gavrio_uninstall.md)	 - Remove gavrio's hooks and move every skill back where it came from
* [gavrio upgrade](gavrio_upgrade.md)	 - Update gavrio and the copies your agents' hooks run

