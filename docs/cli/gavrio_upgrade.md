---
title: "gavrio upgrade"
slug: "gavrio_upgrade"
description: "Update gavrio and the copies your agents' hooks run"
nav_order: 7
---

## gavrio upgrade

Update gavrio and the copies your agents' hooks run

### Synopsis

upgrade downloads the latest gavrio release for this machine, checks it
against the release's checksums.txt, and replaces this gavrio binary.

The hooks don't run that binary: they run their own copy in ~/.gavrio/bin,
and Antigravity's plugin has another. upgrade updates those too, so every
agent runs the new version from its next session. Your settings, hooks
and skills are left as they are.

```
gavrio upgrade [flags]
```

### Examples

```
  # Update to the latest release
  gavrio upgrade

  # See whether there is one, without installing it
  gavrio upgrade --check

  # Install a specific release
  gavrio upgrade --version v0.4.1
```

### Options

```
      --check            only report whether a newer release exists
  -h, --help             help for upgrade
      --version string   install this release (e.g. v0.4.1) instead of the latest
```

### SEE ALSO

* [gavrio](gavrio.md)	 - Load the right skills into your coding agent, per prompt

