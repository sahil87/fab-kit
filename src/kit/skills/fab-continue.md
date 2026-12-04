---
name: fab-continue
description: "Advance the active change one pipeline stage — intake, apply, review, hydrate, ship, or review-pr — or reset to a given stage."
---

# /fab-continue [<change-name>] [<stage>]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

## Contents

- [Purpose](#purpose)
- [Arguments](#arguments)
- [Pre-flight](#pre-flight)
- [Normal Flow](#normal-flow)
- [Apply Behavior](#apply-behavior)
- [Review Behavior](#review-behavior)
- [Hydrate Behavior](#hydrate-behavior)
- [Reset Flow (with stage argument)](#reset-flow-with-stage-argument)
- [Error Handling](#error-handling)

---

## Purpose

Advance through the 6-stage Fab pipeline one step at a time. Each invocation handles the current stage's work and transitions to the next. When called with a stage argument, resets to that stage and re-runs from there.

Use `/fab-switch --none` to deactivate the change and `/fab-archive` to archive it.

---

## Arguments

- **`<change-name>`** *(optional)* — target a specific change instead of the active one resolved via `.fab-status.yaml`. Passed to preflight as `$1` (see `_preamble.md` §2).
- **`<stage>`** *(optional)* — reset target: `intake`, `apply`, `review`, `hydrate`, `ship`, `review-pr`. The legacy `tasks` and `spec` targets error with a pointer to the `apply` and `intake` reset routes (see Error Handling).

Both may be provided in any order. Stage names are treated as reset targets; all others as change-name overrides.

---

## Pre-flight

1. Classify arguments: stage name vs. change-name override (stage names take priority)
2. Run preflight per `_preamble.md` § 2. Change Context
3. Use preflight's `stage` and `progress` fields for all subsequent logic

---

## Normal Flow

### Step 1: Determine Current Stage

Run `fab status start <change> <stage> fab-continue` before dispatch when the stage is pending. Check `progress.review` and `progress.review-pr` for `failed` before routing on the derived stage and display state. A failure takes its table row below, even if the derived stage points at a later stage or the run looks complete.

**State-based dispatch.** Run intake in the main session. Before dispatching any post-intake stage, read `.agents/skills/_dispatch/SKILL.md`. For apply, review, and hydrate, send the matching Behavior block to a fresh worker per `_dispatch.md` § Stage Dispatch Procedure. Skip recursive `/fab-continue` calls. The block returns its result and runs no `fab status` transitions. The sequencer interprets the result and takes the transition. The automatic drivers use the same block contract, with inline apply and hydrate in `_pipeline.md` § Light Lane.

Ship and review-pr follow `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr). The sequencer reconciles outstanding transitions using the active-state guards below.

| Derived stage | State | Action |
|---------------|-------|--------|
| `intake` | `ready` | finish intake (auto-activates apply) → dispatch Apply Behavior (Plan Generation as needed, then Task Execution) → on success `finish <change> apply fab-continue` (auto-activates review) |
| `intake` | `active` | generate intake if missing (read `.agents/skills/_srad/SKILL.md` and `.agents/skills/_intake/SKILL.md` first, then follow `_intake.md` § Intake Generation Procedure) → advance to `ready` (main session — no dispatch) |
| `apply` | `active`/`ready` | Dispatch Apply Behavior (Plan Generation as needed, then Task Execution) → on completion run `finish <change> apply fab-continue` (auto-activates review) |
| `review` | `active`/`ready` | Dispatch Review Behavior → handle the result per § Verdict |
| `review` | `failed` | Run `fab status reset <change> apply fab-continue`, present the § Verdict rework menu, and stop for the user's choice. Skip review. |
| `hydrate` | `active`/`ready` | Run the existing-record check for hydrate, then take any deferred pane reap still due per `_dispatch.md` § CLI-Adapter Dispatch → dispatch fresh Hydrate Behavior → on success run `finish <change> hydrate fab-continue` |
| `ship` | `active` | *(`ready` is unreachable — ship's AllowedStates are `{pending, active, done, skipped}`.)* Dispatch `/git-pr {name}` per `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr). Git-pr finishes ship internally (its Step 4b). Only if the stage is still `active` after it returns, run `finish <change> ship fab-continue` (ship is terminal). |
| `review-pr` | `active` | *(`ready` is unreachable — review-pr's AllowedStates are `{pending, active, done, failed, skipped}`.)* Dispatch `/git-pr-review {name}` per `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr). It routes terminal outcomes through its Step 6. Only if the stage is still `active` after return, run `finish <change> review-pr fab-continue` on success or no reviews, or `fail <change> review-pr` on failure. |
| `review-pr` | `failed` | Dispatch as in the active row. In Step 0, `/git-pr-review` uses `fab status start <change> review-pr` to recover `failed → active`. Skip reset on failure. |
| all `done` | — | Block: "Change is complete." |

> **PR boundary actions.** After a successful apply, review, or hydrate finish, run the matching boundary inline per `_pipeline.md` § PR Boundary Procedure.

### Step 2: Load Context

Load per `_preamble.md` layers. Stage-specific additions: intake loads memory files; apply loads intake + plan (if it already exists) + source code; review adds plan + memory; hydrate loads memory index + target files.

### Step 3: SRAD + Generation

For intake regeneration, apply SRAD using the helper in the active-intake row. Budget 1–2 unresolved questions and mark Tentative decisions with `<!-- assumed: ... -->`. For apply assumptions, see `_generation.md` § Plan Generation Procedure. Skip scoring throughout this skill.

### Step 4: Update `.status.yaml`

Use the transition commands in `_preamble.md` § Common fab Commands and the state guards in Step 1. Attribute sequencer finishes with `fab status finish <change> <completed-stage> fab-continue`.

### Step 5: Output

Display summary. Include Assumptions summary for planning stages. End with `Next:` per state table in `_preamble.md`.

---

## Apply Behavior

> See Normal Flow Step 1 for the block contract.

Apply runs Plan Generation followed by Task Execution in the same dispatch.

### Preconditions

- `intake.md` MUST exist (used as input to plan generation — requirements are derived from the intake design)

### Plan Generation (entry sub-step)

1. **If `plan.md` already exists** with at least a `## Tasks` heading: keep the existing plan, including user edits. The user can force regeneration by deleting `plan.md` before rerunning `/fab-continue`.
2. **Otherwise**: read `.agents/skills/_srad/SKILL.md` and `.agents/skills/_generation/SKILL.md` if not already loaded, then use `_generation.md` § Plan Generation Procedure to write `plan.md` in the change folder. Plan metadata recomputes at the next `advance`, `finish`, or `preflight` without a manual refresh.

### Pattern Extraction

Before the first task, read neighboring source to identify naming, error handling, structure, and reusable utilities. Apply those patterns throughout the run, along with `fab/project/code-quality.md` § Principles when the file exists. Use its § Test Strategy when defined. Default to `test-alongside` if the file or section is absent. When tasks are already checked, derive the patterns from each task's relevant files as you resume.

### Task Execution (main sub-step)

1. Read `## Tasks` and optional `## Execution Order` in `plan.md`, each through the next top-level `##` heading. Leave `## Acceptance` to review.
2. Skip checked tasks. Run unchecked tasks in phase order and obey the Execution Order. Within each phase, run unmarked tasks sequentially. `[P]` tasks may run in parallel.
3. For each unchecked task, read its source files and implement against the requirements, constitution, and extracted patterns. Reuse utilities and keep functions focused. Write tests per the strategy in § Pattern Extraction, run them, fix failures, and mark the task `[x]` immediately.
4. Return completion once all tasks are checked or return failure with the task ID and reason.

### Resumability

See § Plan Generation (entry sub-step) and § Task Execution (main sub-step) for the plan and task checkpoints.

---

## Review Behavior

> See Normal Flow Step 1 for the block contract. Manual review always starts a fresh worker with `mode: full` and `pass: initial`, including after manual rework.

Read `.agents/skills/_review/SKILL.md` and execute its procedure with the supplied `mode`, `pass`, and `change_type`. Use the same procedure regardless of caller.

### Verdict

The sequencer follows `_pipeline.md` § Review Result Handling and uses the rule in `_review.md` § Findings & Verdict. For automated rework, see `_pipeline.md` § Auto-Rework Loop.

**Pass**: Run `fab status finish <change> review fab-continue` (auto-activates hydrate). Update acceptance progress via `fab status set-acceptance <change> acceptance_completed <N>`. Take any deferred review reap still due per `_dispatch.md` § CLI-Adapter Dispatch step 3. Output report + `Next: {per state table}`.

**Fail** (manual `/fab-continue` rework): Run `fab status fail <change> review` then `fab status reset <change> apply fab-continue`. Update acceptance progress via `fab status set-acceptance <change> acceptance_completed <N>`. Present the returned findings with priority annotations, then offer rework options:

| Option | When | Action |
|--------|------|--------|
| Fix code | Implementation bug (must-fix / should-fix items) | Uncheck affected tasks in `plan.md` `## Tasks` with `<!-- rework: {reason} -->`, run `/fab-continue` |
| Revise plan | Missing/wrong tasks or acceptance items | Edit `plan.md` directly, run `/fab-continue` |
| Revise requirements | Requirements wrong | Edit `plan.md` `## Requirements` plus the downstream `## Tasks`/`## Acceptance` it affects, then re-run `/fab-continue` (apply). For a fundamentally wrong intake, run `/fab-continue intake` first (resets to intake and regenerates it), refine via `/fab-clarify`, and delete `plan.md` so apply re-derives `## Requirements` from the revised intake. |

Address every must-fix finding during rework. Should-fix and scope entries remain in `## Deferred Findings` unless the user chooses to act on them.

---

## Hydrate Behavior

> See Normal Flow Step 1 for the block contract. Full-lane hydrate may run in the continued apply worker per `_dispatch.md` § Worker Continuation.

### Preconditions

- `progress.review` MUST be `done`. If not: STOP.
- All items in `plan.md` `## Tasks` and `## Acceptance` MUST be `[x]`

### Steps

1. Validate § Preconditions.
2. Concurrent change check: warn on overlap with other changes referencing same memory paths
3. **Read `## Deletion Candidates`** from `plan.md` when present — informational only. Hydrate MAY reference candidates in memory updates (e.g., a Design Decision noting follow-up cleanup). Hydrate MUST NOT generate or modify the section (generation is review's responsibility) and MUST treat an absent section as "no findings" without error
4. Hydrate `docs/memory/` (including new domains as needed). Read `$(fab kit-path)/templates/memory.md` for the canonical shape and FKF writer rules. Follow those rules for every new or edited memory file. Record the change once via `fab status set-summary {change} "<one-line what-changed>"`, the hydrate-authored C-lite source that the indexer joins with git history for each folder's generated `log.md` (FKF §6.3).
5. **Post-hydrate self-check**: Before index regeneration, re-read each file touched this run. Use the template's body rules to clean up only this run's writes. Confirm each touched `description:` still routes accurately. Use `/docs-distill-memory` for existing debt across the tree.
6. **Regenerate indexes**: run `fab docs-index docs/memory` to regenerate the root (domains-only), domain, and sub-domain indexes — never hand-edit index rows. The hand-managed `manual` block in generated primary landings is likewise preserved verbatim, not edited; its rule is owned by `_cli-fab-docs.md` § fab docs-index. On any merge conflict in a generated `docs/memory/**/index.md` or `log.md`, do **not** hand-merge: resolve the topic files, re-run `fab docs-index docs/memory`, take its output wholesale (FKF §5, `$(fab kit-path)/reference/fkf.md`).
   - **Refuse-before-regen guard (defense-in-depth)**: before that regen, consult `fab docs-index docs/memory --check`; on **exit 2** (destructive loss) refuse to regenerate and surface the pointer `→ run /docs-reorg-memory to remediate ...` (the coordinating skill that relocates tombstone rows and dispatches `/docs-hydrate-memory` backfill mode for descriptions; backfill alone does not relocate tombstones). For first-run adoption semantics, consult `_cli-fab-docs.md` § fab docs-index; retain the guard for subsequent navigation losses.
   - **Shape SHOULD guidance**: aim for ~5–12 files/folder, depth ≤3, introduce a sub-domain only for a cohesive ≥8-file cluster; `_shared/` and `_unsorted/` are width-exempt. Heed any non-fatal shape warnings `fab docs-index docs/memory` prints (advisory only).
7. Return completion status.
8. **Pattern capture** (optional): Record new, non-obvious implementation patterns in the relevant file's `## Design Decisions` using the template's guidance. Skip when the implementation follows existing patterns.

---

## Reset Flow (with stage argument)

1. **Validate** the target against § Arguments. For legacy or unknown targets, use § Error Handling.
2. **Load context** for the target stage
3. **Reset `.status.yaml`**: Reset's From-set is `{done, ready, skipped}` — handle the non-resettable current states first:
   - Target already **`active`**: skip the reset and execute step 4.
   - Target **`failed`**: stop the Reset Flow and follow the matching failed row in Normal Flow Step 1.
   - Target **`pending`**: error — `Stage '{stage}' has not run yet — nothing to reset. Run /fab-continue to advance to it.`
   Otherwise run `fab status reset <change> <stage> fab-continue`. This atomically sets the target stage → `active` and cascades all downstream stages → `pending`. Stages before the target are preserved.
4. **Execute**: Regenerate intake or rerun the target execution stage. Preserve `plan.md` and task checkmarks per § Apply Behavior.
5. **Post-execution**: For the **intake reset**, after regenerating the artifact, use `fab status advance <change> <stage>` to move intake back to `ready` and stop there — **do not** run `finish`, to avoid auto-activating apply. For **execution resets**, use the normal `finish` commands, which will auto-activate the next pending stage.

---

## Error Handling

| Condition | Action |
|-----------|--------|
| `intake.md` missing for apply entry | "No intake.md found. Run /fab-continue intake to regenerate the intake first." *(the intake reset route — plain `/fab-continue` would re-enter apply and hit this same error)* |
| `plan.md` missing `## Acceptance` for review | "plan.md missing Acceptance section." |
| Incomplete tasks for review | "{N} of {total} tasks incomplete." |
| Review not passed for hydrate | "Review has not passed." |
| Reset target `tasks` or `spec` | `"tasks"/"spec" stages were removed — use /fab-continue apply to re-run apply (delete plan.md first to force regeneration), or /fab-continue intake then /fab-clarify to rework the intake.` |
| Unknown reset target | "Unknown stage. Valid: intake, apply, review, hydrate, ship, review-pr." |
| Template file missing | "Template not found — kit may be corrupted." |

> Recovery commands in these messages are shown argless: the change reference of the current invocation is implied (active, or the `[change-name]` override). When this invocation targeted an override change, re-run the suggested command with the same `<change-name>`.
