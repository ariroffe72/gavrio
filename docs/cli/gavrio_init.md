---
title: "gavrio init"
slug: "gavrio_init"
description: "Set up gavrio: decision model, embedding model, agent hooks, skill store"
nav_order: 4
---

## gavrio init

Set up gavrio: decision model, embedding model, agent hooks, skill store

### Synopsis

Set up gavrio on this machine:

  1. Choose the decision model provider, model and API key (saved to ~/.gavrio/config.json).
  2. Install the gavrio runtime the hooks call (~/.gavrio/bin).
  3. Download the local embedding model (model2vec static embeddings, ~30 MB).
  4. Detect your coding agents and run 'gavrio hook <agent>' for each.
  5. Move your global skills into ~/.gavrio/skills and build the search index.

Restart your coding agent afterwards. init asks for each choice a flag
doesn't give; with --yes it asks nothing and uses defaults. GAVRIO_API_KEY, if
set, overrides the stored key. Undo it all with 'gavrio uninstall'.

```
gavrio init [flags]
```

### Examples

```
  # Set up interactively
  gavrio init

  # Set up without questions (for scripts)
  gavrio init --provider openrouter --model jev-latest --api-key "$KEY" --yes

  # Use your own System One endpoint
  gavrio init --provider custom --base-url https://example.com/v1 --api-key "$KEY"
```

### Options

```
      --api-key string    decision model API key
      --base-url string   System One base URL, e.g. https://api.typesafe.ai/v1 (for a custom provider)
  -h, --help              help for init
      --model string      decision model id (default "jev-latest")
      --provider string   decision model provider: openrouter, typesafe or custom (default "openrouter")
  -y, --yes               accept defaults and edit agent settings without asking
```

### SEE ALSO

* [gavrio](gavrio.md)	 - Load the right skills into your coding agent, per prompt

