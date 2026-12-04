---
name: fab-help
description: "Show the fab workflow overview and a quick summary of all available commands."
---

# /fab-help

---

## Purpose

Show how the workflow stages fit together and list the deployed skills by category, `fab batch` operations, and the companion packages (wt, idea).

---

## Behavior

When invoked, log the command and execute the help subcommand:

```bash
fab log command "fab-help"
fab fab-help
```

Display the subcommand's help text verbatim. It lists the commands from skill frontmatter and reads the kit version from the cache, falling back to "unknown" if missing.

---

## Context Loading

This informational skill requires no active change or project setup. Load no project config, constitution, or change artifacts.
