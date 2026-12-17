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

---

## Purpose

Run through ship.

---

## Arguments

See `_pipeline.md` § Driver Framing.

---

## Behavior

Follow `_pipeline.md` with `{driver} = fab-fff` and `{terminal} = ship`.

`{name}` is the full change folder name from preflight.

### Step 3.5: Link Linear Issue (optional)

*(Skip if `progress.ship` is `done` — the PR title has already shipped.)*

Run `fab-issue.md` for `{name}` inline in both lanes, using its promptless rules. Skip dispatch and model resolution. Report the outcome on one line and continue to ship on a gate skip or deferral. This optional action has no stage entry or transition. Run it before ship so the PR title includes any linked issue.

### Step 4: Ship

Check `fab status progress-map {name} --json`. Skip Step 4 if `progress.ship` is `done` or `skipped`. If `progress.hydrate` is not `done` or `skipped`, STOP and surface `fab status display-stage {name}` — never invoke `/git-pr` or emit `Pipeline complete.` while `hydrate` is unfinished.

In the light lane run `/git-pr {name}` inline per `_pipeline.md` § Light Lane. In the full lane use `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr). Read the returned PR URL or error.

On a ship error (including a CLI result with `status: failure`), stop and surface the reason. Ship stays active for retry via `/fab-fff <change>` or `/git-pr {name}`. For CLI dispatch failures, use `_dispatch.md` § CLI-Adapter Dispatch.

On success (both lanes), run **Reconcile ship status** in `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr) with `{driver} = fab-fff`. Only after `progress.ship` is verified `done` (or `skipped`) does the automatic pipeline end and emit `Pipeline complete.`. PR triage is manual via `/git-pr-review`.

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
output section.
