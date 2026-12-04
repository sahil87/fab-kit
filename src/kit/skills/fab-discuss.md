---
name: fab-discuss
description: "Prime the agent with project context for a discussion session — loads the always-load layer and orients to the repo landscape."
---

# /fab-discuss

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

---

## Purpose

Prime the agent with project context for an exploratory discussion session. Loads the standard always-load layer (`_preamble.md` §1), presents an orientation summary of the project landscape, and signals readiness for open-ended conversation. No artifact generation, no stage advancement — purely read-only.

> **See also**: for a *redesign* discussion that should not be anchored on present-truth memory, use `/fab-incognito` — it loads the kit's process helpers and skill catalog instead of the doc indexes.

---

## Arguments

None.

---

## Context Loading

Load the full **always-load layer** per `_preamble.md` §1, skipping missing optional files. Skip preflight and leave change artifacts unopened.

---

## Command Logging

After context loading, log the command invocation:

```bash
fab log command "fab-discuss"
```

---

## Behavior

1. Load the project context above.
2. Run `fab resolve --folder --or-none`. If it prints `(none)`, note "No active change". Otherwise run `fab status display-stage <change>` with the returned folder name to get `stage:state`. If it returns `review-pr:done` or `review-pr:skipped`, use `fab status progress-map <change>` to check that every stage is `done` or `skipped` before reporting completion. Surface any non-zero exit per `_preamble.md`'s failure rule.
3. Log the invocation and show the orientation summary.

---

## Output

### Orientation Summary

```
Project: {name} — {description}

Memory domains:
  {domain} ({N} files)
  ...

Specs:
  {spec-name} — {description}
  ...

{Optional files loaded / not found}

Active change: {name} (stage: {stage})  — or "No active change"

Ready to discuss. What would you like to explore?
```

The summary:
- Lists memory domains and file counts from `docs/memory/index.md`
- Lists specs and descriptions from `docs/specs/index.md`
- Notes which optional project files were loaded or not found
- Shows the active change name and display stage with its state. Use "complete" for the stage only when the progress check confirms completion.
- Ends with the ready signal, not a `Next:` pipeline command
