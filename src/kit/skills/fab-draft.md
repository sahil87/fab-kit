---
name: fab-draft
description: "Create a change intake without activating it."
helpers: [_srad, _intake]
---

# /fab-draft <description>

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

---

## Purpose

Create an intake for later. Use `/fab-new` to start work immediately.

---

## Behavior

Follow `_intake.md` § Pre-flight and § Arguments before the procedure.

### Steps 0–9: Create the Intake

Read `.agents/skills/_intake/SKILL.md` and execute the **Create-Intake Procedure** (Steps 0–9) with:

- **`{questioning-mode} = interactive`** (see `_intake.md` Step 8).
- Pass `--skill fab-draft` in Step 3.

**STOP after Step 9** with intake at `ready`. Leave `.fab-status.yaml` and git state untouched. Run no `fab change switch` and no `git` commands. The user activates the draft later with `/fab-switch {name}`.

### Output

Use `_intake.md` § Output without the `Activated:` and `Branch:` lines. Render its `Next:` line using `_preamble.md` § Activation Preamble for `{name}` at intake state.

### Error Handling

Use `_intake.md` § Error Handling. This skill adds no activation or git error rows.
