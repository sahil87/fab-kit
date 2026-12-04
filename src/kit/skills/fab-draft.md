---
name: fab-draft
description: "Create a change intake without activating it."
helpers: [_generation, _srad, _intake]
---

# /fab-draft <description>

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

---

## Purpose

`/fab-draft` creates a change folder and generates an intake without activating the change. This is the "queue for later" path — use `/fab-new` instead if you want to immediately start working on the change.

---

## Behavior

Follow `_intake.md` § Pre-flight and § Arguments before the procedure.

### Steps 0–9: Create the Intake

Read `.agents/skills/_intake/SKILL.md` and execute the **Create-Intake Procedure** (Steps 0–9) with:

- **`{questioning-mode} = interactive`** — Step 8 asks the user via SRAD (no fixed cap; conversational mode when 5+ Unresolved). Same intake-creation behavior as `/fab-new`.
- Pass `--skill fab-draft` in Step 3.

Then **STOP after the procedure's Step 9** (intake at `ready`):

- Do **NOT** activate the change — there is no Step 10. The `.fab-status.yaml` symlink is NOT created; the user must run `/fab-switch {name}` to make it active before proceeding.
- Do **NOT** create a git branch — there is no Step 11. Run no `fab change switch` and no `git` command.

`/fab-draft` ends at ready; `/fab-new` alone owns the activation and branch tail.

### Output

Use `_intake.md` § Output without the `Activated:` and `Branch:` lines. Render its `Next:` line using `_preamble.md` § Activation Preamble for `{name}` at intake state.

### Error Handling

Use `_intake.md` § Error Handling. This skill adds no activation or git error rows.

---

## Key Properties

| Property | Value |
|----------|-------|
| Idempotent? | Partially — re-running with the same backlog/Linear ID routes to resume (`/fab-switch {name}` + `/fab-continue`) instead of creating a duplicate; a natural-language re-run intentionally creates a new change each run |
| Advances stage? | Yes — intake to `ready` |
| Modifies `.fab-status.yaml`? | No — change is not activated |
| Modifies git state? | No |
