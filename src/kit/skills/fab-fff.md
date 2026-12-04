---
name: fab-fff
description: "Full pipeline — implementation, sub-agent review, hydrate, and ship — gated on the single intake confidence gate, with the one-time light/full lane fork on plan task count (--light/--full override; light lane runs everything but review inline) and autonomous rework with bounded retry. Not for micro changes: a single-spot edit with no memory/spec impact and no behavior-contract change — make it directly and commit, no fab (when unsure, use fab); a follow-up tweak to a change still in flight is not new work — amend that change."
helpers: [_generation, _review, _srad, _pipeline, _dispatch]
---

# /fab-fff [<change-name>] [--force] [--light|--full]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

---

## Contents

- Purpose
- Arguments
- Behavior
- Output
- Error Handling

---

## Purpose

Run `_pipeline.md` § Driver Framing, then continue through ship.

---

## Arguments

See `_pipeline.md` § Driver Framing.

---

## Behavior

Execute the **shared pipeline bracket** (`_pipeline.md`, loaded via `helpers:`) with these parameters:

| Parameter | Value |
|-----------|-------|
| `{driver}` | `fab-fff` |
| `{terminal}` | `ship` — after the bracket's Step 3 (hydrate), continue with Steps 3.5–4 below |

Follow `_pipeline.md` for pre-flight, context loading, resumability, Steps 1–3 (apply → review → hydrate), the PR Boundary Procedure, and the Auto-Rework Loop through its Stop procedure. Steps 3.5 and 4 are specific to `/fab-fff`.

Steps 1–3 use `_pipeline.md` § Stage Dispatch Procedure for dispatched stages. Step 4 uses `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr) in the full lane.

**Light lane** (`_pipeline.md` § Light Lane owns the mechanics): Step 4 runs inline in the sequencer's context.

> **`{name}`** — the change's folder name from the preflight YAML (`name` field).

### Step 3.5: Link Linear Issue (optional)

*(Skip if `progress.ship` is `done` — the PR title has already shipped.)*

Read `fab-issue.md` and run the `/fab-issue` behavior for `{name}` **inline in this sequencer's context, in both lanes** — no dispatch, no `fab dispatch resolve <stage> -o yaml` resolution. It is an optional linking action, not a pipeline stage: it carries no `.status.yaml` progress entry and fires no transition, so a gate skip or deferral never blocks Step 4 (Ship). The gate chain, three-branch outcome, and promptless deferral are owned by `fab-issue.md` — all gates skip gracefully with a one-line report (an unconfigured project sees zero behavior change), and the autonomous carve-out applies in this promptless context. This step runs before ship so `/git-pr` picks up the linked ID in the PR title.

### Step 4: Ship

*(Skip if `progress.ship` is `done`.)* *(**Light lane**: run `/git-pr {name}` inline per the Behavior note above.)*

For the full-lane dispatch, follow `_dispatch.md` § Stage Dispatch Procedure via § Self-Managed Stage Dispatch (ship/review-pr) for `/git-pr {name}`. The worker commits, rebases onto the recorded base, pushes, syncs Meta, and finalizes the draft PR opened at apply exit (`_pipeline.md` § PR Boundary Procedure). If the branch has no PR, the worker creates one. Read its returned PR URL or error.

**If git-pr fails**: STOP with the error from git-pr. The ship stage remains `active` for user retry.

On success: `progress.ship` becomes `done` — the pipeline is complete. (`review-pr` stays `pending`; PR triage is a manual `/git-pr-review` invocation, not a pipeline step.)

---

## Output

Use `_pipeline.md` § Driver Framing with header
`/fab-fff — intake confidence {score} of 5.0, gate passed.` After Implementation,
render:

```
## Assumptions (cumulative)
{table with Artifact column — apply-recorded assumptions from plan.md}
```

After Hydrate, append the Step 3.5 Linear-link report (one line), then the Ship
output section. Ship success ends the pipeline — report `Pipeline complete.`

---

## Error Handling

Shared rows: see `_pipeline.md` § Shared Error Handling (with `{driver}` = `fab-fff`). fff-only rows:

| Condition | Action |
|-----------|--------|
| Ship fails | Stop with git-pr error. User retries /fab-fff <change> or /git-pr {name}. |

CLI-arm rows for Step 4 (`_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr)):

| Observed | Action |
|----------|--------|
| `done` + ship result `status: failure` | The Ship fails row above — STOP with the result's reported `reason`; the stage stays `active` for user retry |
| `failed` / `failed (no-result)` / `orphaned` | Canon recovery table (`_dispatch.md` § CLI-Adapter Dispatch) |
