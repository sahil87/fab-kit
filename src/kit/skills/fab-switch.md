---
name: fab-switch
description: "Switch the active change to a different one. Lists available changes when called with no argument. Pass --none to deactivate the current change."
---

# /fab-switch [change-name] [--none]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Only after that Read completes, proceed with any Bash calls.

---

## Contents

- Arguments
- Context Loading
- Behavior
- Output
- Error Handling

---

## Arguments

- **`<change-name>`** *(optional)* — full or partial name of the change to switch to. Supports full folder names, partial slug matches, or any substring. Case-insensitive.
- **`--none`** — deactivate the current change by removing the `.fab-status.yaml` symlink. Mutually exclusive with `<change-name>` (if both given, prefer `--none`).

If no argument (and no `--none`): list all active changes and ask user to pick.

---

## Context Loading

Reads the matched change's `.status.yaml`. Switching is safe to repeat and updates only the active pointer. Name resolution and switch logic are delegated to `fab change`. Requires no project config or constitution and loads no memory or specs.

---

## Behavior

### No Argument Flow

1. Run `fab change list`. Read rows as `name:display_stage:display_state:score`, with the score absent when status could not be loaded.
2. If the list is empty, show `No active changes found. Run /fab-new <description> to start one, or /fab-draft <description> to create without activating.`
3. Otherwise show numbered options with each change's stage and confidence, then wait for selection.
4. After selection, run `fab change switch "<selected>"` and follow the Argument Flow's response handling.

### Argument Flow

Delegate to `fab change switch` via a single Bash call:

```bash
fab change switch "<change-name>"
```

If the command exits 1 and stderr contains "Multiple changes match": parse the comma-separated folder names from stderr, list them with stages as numbered options, ask user to pick. After selection, run `fab change switch "<selected>"`.

If the command exits 1 and stderr contains "No change matches": inform the user and list available changes using the No Argument Flow's listing step.

### Deactivation Flow (`--none`)

Run `fab change switch --none`.

### Command Logging

After a successful switch (not `--none`), log the command invocation:

```bash
fab log command "fab-switch"
```

---

## Output

On success, display `fab change switch` stdout verbatim. Append the hint unless the operation was `--none`.

```
Tip: run /git-branch to create or switch to the matching branch
```

---

## Error Handling

| Condition | Action |
|-----------|--------|
| No changes exist | "No active changes found. Run /fab-new or /fab-draft." |
| Matched folder missing `.status.yaml` | Switch anyway, warn: "Warning: .status.yaml not found — change may be corrupted." |
| `fab/changes/` doesn't exist | "fab/changes/ not found. Run /fab-setup." |
