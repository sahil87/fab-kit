---
name: _pipeline
description: "Shared ff/fff pipeline bracket covering the intake gate, inline plan co-generation, the light/full lane fork on task count, bounded auto-rework, and PR boundaries. The light lane runs apply and hydrate inline. The full lane continues the apply worker for hydrate when reachable. Review runs in a separate worker in both lanes. Parameterized by driver name and terminal stage. /fab-adopt shares the auto-rework and hydrate worker procedures."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Shared Pipeline Bracket

> Shared by `/fab-ff` and `/fab-fff`. `/fab-adopt` reuses the review snapshot, result, and rework procedures and the hydrate handoff, with its own stage boundaries.

## Contents

- Driver Framing
- Pre-flight
- Context Loading
- Behavior
  - PR Boundary Procedure
  - Light Lane

---

## Driver Framing

Both drivers accept:

- **`<change-name>`** *(optional)* — target a change instead of the active one;
  resolve it per `_preamble.md` § 2. Change Context.
- **`--force`** *(optional)* — bypass only the intake confidence gate and add
  `(force mode -- gate bypassed)` to the output header.
- **`--light` / `--full`** *(optional, mutually exclusive)* — force the lane and
  skip the task-count check at the fork (Step 1). Passing both is a usage error.

The driver binds `{driver}` to its command name for status events and re-run
guidance, `{terminal}` to `hydrate` (`fab-ff`) or `ship` (`fab-fff`), and
`{confidence header}` to the exact header line its own § Output defines (the
`--force` suffix above appends to that line).
Every output includes the driver header, Implementation, Review, and Hydrate
sections, then `Pipeline complete.` and the state-table `Next:` guidance.
Resumes add `(resuming)` and report each completed stage as skipped; failures
stop at the reached state and derive `Next:` from `_preamble.md`.

```
/{driver} — {confidence header}

--- Implementation ---
{apply output}

--- Review ---
{review output}

--- Hydrate ---
{hydrate output}

Pipeline complete.

Next: {per state table}
```

---

## Pre-flight

1. Run preflight per `_preamble.md` Section 2. Pass `<change-name>` if provided.
2. **Intake prerequisite**: Verify `intake.md` exists. If not, STOP: `Intake not found. Run /fab-new to create the intake first.`
3. **Intake gate** *(skip if `--force`)*: Run `fab score --check-gate --stage intake <change>`. If the gate fails → STOP: `Intake confidence is {score} of 5.0 (need >= 3.0). Run /fab-clarify <change> to resolve, then re-run /{driver} <change>.` (Both commands name the change — the run may be driving a non-active override.)

See `_cli-fab.md` § fab score (extended) for gate semantics.

---

## Context Loading

Follow `_preamble.md` § Context Loading, layers 1–3.

---

## Behavior

All `.status.yaml` mutations in this bracket use the `fab status` event commands shown below rather than direct file edits. The bracket passes `{driver}` wherever a command shows it; the Resumability recovery intentionally passes none.

On a final stop after apply or review has been dispatched, leave the workers alive per **Worker release** and name them in the stop report.

### Stage Dispatch Procedure

Follow `_dispatch.md` § Stage Dispatch Procedure for each fresh apply, review, or hydrate dispatch, including continuation fallbacks.

### PR Boundary Procedure

**Boundary preflight** (once before either boundary kind): Apply the branch-matches-change guard (`git-pr.md` Step 0 item 4) and the detached-HEAD and default-branch guards (Step 2). Stop on guard failure before committing, pushing, creating a PR, or syncing Meta. Set `$base_branch` and `{issues}` per Step 1. Bind `{name}` to the resolved change and `{type}` per Step 0b.

**Apply-exit open** (runs once, immediately after Step 1's `finish apply`):

0. If `gh pr view` shows an OPEN PR for the branch, skip creation (step 3) and run steps 1, 2, and 4.
1. Commit the apply output per `git-pr.md` Step 3a (expected-area guard included). Clean tree → no commit.
2. Rebase + push per `git-pr.md` Steps 3a-ter/3b. Apply those steps' lease and remote-divergence guards. Only the apply-exit open and ship rebase.
3. Create the draft PR per `git-pr.md` Step 3c (`gh pr create --draft --base "$base_branch"` with the `fab pr-meta` body assembly; `$base_branch` resolved per `git-pr.md` Step 1). Skip `git-pr.md` Step 3b-bis and omit `{EVIDENCE}`.
4. Sync the Meta block: `fab pr-sync {name} --type {type} [--issues …]` (`_cli-fab-pr.md` § fab pr-sync) — immediately after create this is normally a no-op.

**Review-pass / hydrate boundaries** (after the stage's `finish` transition):

1. Commit new work per `git-pr.md` Step 3a. Clean tree → no commit AND no push.
2. At the **hydrate** boundary only, use the index regeneration, separate commit, empty-commit guard, and conflict rules in `git-pr.md` Step 3a-bis. Ship also runs that step as specified in `git-pr.md`.
3. Plain `git push` — NO rebase, NO `--force-with-lease` of any form.
4. Sync the Meta block: `fab pr-sync {name} --type {type} [--issues …]`.

**Rules:**

- Pushes fire at stage boundaries only. An auto-rework cycle inside review NEVER pushes; the push happens once, when review finally passes.
- The apply-exit open is a non-stage sequencer step: it runs ONLY `git-pr.md` Step 3c (PR creation) and `fab pr-sync` — it MUST NOT run `git-pr.md` Step 0a, Step 4a (`fab status add-pr`), Step 4b (`fab status finish`), or Step 4c, and MUST NOT touch `progress.ship`, `stage_metrics`, or `prs:`. The ship stage runs `/git-pr` to finalize the PR.
- Sequencer-owned in both lanes. Full lane: the sequencer commits, pushes, and syncs AFTER reading the dispatched worker's result, before the next dispatch. Light lane: the same steps run inline. Stage workers gain no git/`gh`/`fab pr-sync` obligation — dispatch prompts never name them.
- Fail fast: a failed commit, rebase-guard STOP, push, or PR create aborts the run with the git/gh error (mirroring `git-pr.md` § Rules).
- Intermediate CI runs triggered by these pushes are deliberate signal — never suppress them.
- PR evidence is ship-time only: no boundary runs `git-pr.md` Step 3b-bis, because review rework can still change behavior after apply exit. `/git-pr` adds the evidence when it finalizes the PR.

### Resumability

Check `progress` from preflight. Skip stages already `done`. If `progress.review` is `failed` (see § Stop), run `fab status start <change> review` first — the review-specific failed→active transition — then resume from Step 2, following the existing-record check in `_dispatch.md` § CLI-Adapter Dispatch.

**Boundary replay.** On resume with `progress.review: done`, replay the review worker's release before any PR boundary replay or a `{terminal}: done` return. Replay the apply worker's release only if `progress.hydrate: done`. See **Worker release** below. This covers a stop after a `finish` persisted `done`, including a failing post-hook. If `{terminal}: done`, report completion. Each boundary runs AFTER its stage's `finish` transition and fails fast (§ PR Boundary Procedure Rules), so a commit/push/create/sync failure can leave a stage `done` with its boundary unlanded. Replay the boundary for each skipped `done` stage before advancing: apply `done` → the apply-exit open, review `done` → the review-pass boundary, hydrate `done` → the hydrate boundary. Every boundary action is idempotent (clean tree → no commit, nothing to push → no push, OPEN PR → creation skipped, current Meta → no edit).

**Lane re-derivation.** The lane is held in context. On resume with an existing plan, even when apply is already done, re-derive the lane for rework and hydrate using Step 1's fork and this invocation's flags.

### Step 1: Implementation (apply — inline plan generation, then the lane fork)

*(Skip if `progress.apply` is `done`.)* Since the intake gate already passed in pre-flight, if `progress.intake` is not `done`, finish intake: `fab status finish <change> intake {driver}` (auto-activates apply).

**Plan generation (both lanes).** Use `_generation.md` § Plan Generation Procedure inline when `plan.md` is absent. When the intake's scope is obviously large, the sequencer MAY defer generation to the full-lane apply dispatch below.

**Lane fork (one-time).** Immediately after co-gen, count the task entries in `plan.md` `## Tasks` (all phases): **≤ 5 → LIGHT lane**, **> 5 → FULL lane** (threshold hardcoded at 5). `--light` / `--full` (§ Driver Framing) skip the count check and force the lane. The lane is decided once and never revisited mid-run — there is no promotion valve; scope growth discovered during rework rides the rework backstop (§ Auto-Rework Loop); on a resumed run the same rule re-derives the lane from the existing plan (§ Resumability). Light-lane execution rules live in § Light Lane.

**LIGHT lane.** Run Task Execution from `fab-continue.md` § Apply Behavior per § Light Lane.

**FULL lane.** Dispatch `fab-continue.md` § Apply Behavior per § Stage Dispatch Procedure. Use `_dispatch.md` § Worker Continuation for the native name or pane handle, and § CLI-Adapter Dispatch step 3 for deferred reaps. With an existing plan, prompt for Task Execution only and optionally include the task list. If generation was deferred, prompt for both sub-steps.

Use `_generation.md` § Plan Generation Procedure for under-specified requirements. Keep `/fab-clarify` outside the bracket.

**If task fails**: STOP with `Task {ID} failed: {reason}. Investigate and re-run /{driver} <change>.`

On success (either lane): run `fab status finish <change> apply {driver}`, then run the **apply-exit open** of § PR Boundary Procedure (draft PR created here; `progress.ship` untouched).

### Light Lane

- **Inline:** Apply task execution and hydrate, plus ship when `{terminal} = ship`. Run the same Behavior in the sequencer, skipping dispatch and model resolution. See `_dispatch.md` § Per-Stage Model Resolution for the session profile. Inline `/git-pr` manages its own transitions. See `fab-fff.md` Steps 3.5–4 for Linear linking and ship.
- **Review:** Review runs in a worker separate from the apply author in both lanes. Follow Step 2 for initial review and § Auto-Rework Loop item 4 for re-review.
- **Rework:** Follow § Auto-Rework Loop, with inline apply at item 3. A stopped light run can resume with `--full`.

### Step 2: Review

*(Skip if `progress.review` is `done`.)*

Capture the baseline with § Review Snapshots. Run the Stage Dispatch Procedure for `review`, targeting `/fab-continue` Review Behavior for `{id}` with `mode: full` and `pass: initial`. Use `_dispatch.md` § Worker Continuation for the native name or pane handle in both lanes. Follow § Review Result Handling before branching on the verdict.

**Pass**: Follow § Scope Decisions for suggestions. Run `fab status finish <change> review {driver}`, follow **Worker release** below, then run the **review-pass boundary** of § PR Boundary Procedure. Report any scope additions from earlier cycles in Review output and proceed to Step 3 (Hydrate).

**Fail**: enter the Auto-Rework Loop below.

#### Review Snapshots

At initial dispatch and immediately before every re-review dispatch or continuation, capture the current worktree tree from the repository root. Use a temporary index to include tracked and non-ignored untracked files while preserving the real index and stash stack:

```sh
snap=$(
  snapshot_dir=$(mktemp -d) || exit 1
  trap 'rm -rf -- "$snapshot_dir"' EXIT
  export GIT_INDEX_FILE="$snapshot_dir/index"
  git read-tree HEAD && git add -A && git write-tree
)
```

If capture fails, surface the error and stop before dispatching. Keep the OIDs in sequencer context and pass them where item 4 requires. The existing dispatch prompt carries the inputs needed by its worker. Store no separate snapshot state. If sequencer context is lost, use the initial pass on the next Step 2 entry to establish a new baseline.

#### Review Result Handling

1. Check `status` first. Handle `status: failure` per `_dispatch.md` § Dispatch-Prompt Obligations (obligation 1).
2. For a successful result, check that each `must_fix` string starts with `basis: {basis} — ` using an exact label allowed by `_review.md` § Findings & Verdict for the current mode. Move any entry that fails this check to `should_fix`. Append unrecorded downgrades to `plan.md` when present, following `_review.md` § Deferred Findings. Deduplicate by finding content and preserve any earlier entry for the same finding.
3. Apply the verdict rule in `_review.md` § Findings & Verdict to the adjusted findings. Use those findings and the resulting verdict for triage and output.

#### Auto-Rework Loop (up to `{max_cycles}` cycles)

Read `{max_cycles}` from `Max cycles: {N}` under `## Rework Budget` in `fab/project/code-review.md`. Default to **3** if the file, section, or line is absent.

Run the escalation check below before starting a cycle. If it leads to § Stop, stop before the status pair and leave the current apply state intact. This check makes no plan edits.

**Cycle-count invariant.** Review's `stage_metrics.review.iterations` advances on entry to `active`. The initial review counts once and item 3 adds one per cycle. An initial failure followed by two rework cycles renders "✓ 3 cycles" in `fab pr-meta`.

Run these steps for each failed verdict that starts a new cycle:

1. **Status pair**: Run `fab status fail <change> review`, then `fab status reset <change> apply {driver}`. The reset cascades review to `pending`, clears timing fields, and preserves the counter.
2. **Triage + rework action**: triage the adjusted findings, decide scope suggestions per § Scope Decisions, and select exactly one path per the decision heuristics below. Address the must-fix findings with that path. Should-fix findings may be addressed when clear and low-effort within the selected rework. Report the action and any added items in this cycle's summary line.
3. **Apply rework.** In the full lane (also for `/fab-adopt`), continue apply per `_dispatch.md` § Worker Continuation. For an unreachable worker, dispatch fresh using Step 1's apply target. In the light lane, run rework inline per § Light Lane. On success, run `fab status finish <change> apply {driver}`. This is the cycle's sole review re-entry, including after trivial fixes. Never use `reset review` in the loop.
4. **Re-review (resume-first)** — **both lanes**: keep the OID captured for the previous review as `<prev-snap>` and capture `<cur-snap>` per § Review Snapshots. Supply both OIDs and the previous findings adjusted by § Review Result Handling. Target `_review.md`'s `pass: re-review` with the original mode (`full` for `/fab-ff` and `/fab-fff`, `diff-only` for `/fab-adopt`). Continue the review worker whenever reachable, for every rework action, per `_dispatch.md` § Worker Continuation. Use the same inputs on both continuation arms and in every fresh fallback. A fallback for this attempt reuses its snapshot pair. Keep `<cur-snap>` as the baseline for the next cycle after the review completes.
5. Follow § Review Result Handling before taking the verdict. On a **pass**, follow Step 2 Pass for `/fab-ff` and `/fab-fff` or `fab-adopt.md` Step 3 Pass for `/fab-adopt`. On a **fail**, check escalation before starting the next cycle if fewer than `{max_cycles}` cycles have run. After the `{max_cycles}`-th failed cycle, follow § Stop.

**Worker release.** After `finish review`, release the review worker in both lanes before the review-pass PR boundary. Release the apply worker after `finish hydrate` if one was dispatched. Release at no other point. On exhaustion, a scope escalation, or any other final stop, leave both workers alive: reap no pane and keep native handles, so a same-session continuation the user authorizes, or a human, can reuse them. Their reaps stay due for a later review pass, `finish hydrate`, or the existing-record check before a fresh launch. Retire native handles by ceasing to message them. For panes, follow `_dispatch.md` § CLI-Adapter Dispatch step 3 for deferred reaps, the shared-pane rule, and the arm gate. On replay, use the record check for any release still due even if the lane changed.

**Decision heuristics** (applied at item 2 of each cycle):

- **Fix code** for a defect in the implementation of the existing plan. Uncheck affected `## Tasks` and annotate with `<!-- rework: reason -->`.
- **Revise plan** when the task breakdown or acceptance coverage needs correction. Restructure or correct the existing tasks and acceptance items in `plan.md`.
- **Revise requirements** when a requirement or approach needs correction. Correct `## Requirements` and the downstream tasks and acceptance items it affects.

Both revise paths may add items only under § Scope Decisions. Correcting or restructuring existing items must stay within the intake's scope too.

**Escalation check**: After **2 consecutive "Fix code" attempts**, the next cycle must take an available revise path. A revise action resets the consecutive counter. If the only remaining route requires scope beyond the intake, follow § Stop and report the scope question that requires the user's decision. An out-of-scope suggestion alone is deferred under § Scope Decisions.

#### Scope Decisions

At item 2 of a rework cycle, the sequencer considers each scope suggestion from the adjusted findings. Scope is decided only inside a rework cycle, where apply implements the additions and the re-review checks them; suggestions in a passing result stay deferred, so the run reaches hydrate unattended.

- **Accept** only when the intake's `## What Changes` already covers the behavior. Add the missing requirement, tasks, and acceptance items to `plan.md` using its stable ID and traceability conventions, integrate them into the selected revise action, and remove the accepted `scope — ` entry from `## Deferred Findings`.
- **Defer** suggestions that would extend the intake's scope or that the sequencer declines. Leave the entries in `## Deferred Findings`.

Track every added `R#`, `T###`, and `A-###` ID and the covering intake section. Each cycle that adds items reports them, for example `Cycle 2: Revise plan — added R9, T014, A-031 (intake § 3)`. Include the per-cycle lines and the total count in the Review output and in the Stop summary.

#### Stop

On exhaustion or an escalation that needs scope beyond the intake, run `fab status fail <change> review` without a reset. The review rests at `failed`. Leave both workers alive per **Worker release** and stop with the count of cycles actually completed and the per-cycle summary:

```
Review failed after {cycles_run} rework attempts.
  Cycle 1: {action} — {what was done}
  ...
  Cycle {cycles_run}: {action} — {what was done and any added IDs with intake section}
  Scope additions: {total items added}
  Workers kept: {apply {pane %N | handle apply-{id}}, review {pane %N | handle review-{id}} — each worker still alive}
  {on scope escalation only: Scope decision needed — {specific question for the user}}
Run /fab-continue <change> for manual rework options.
```

Use the manual rework menu in `fab-continue.md` § Verdict, including its intake-regeneration route for an intake that needs revision. Pass the explicit change to every recovery command, including any subsequent driver invocation.

### Step 3: Hydrate

*(Skip if `progress.hydrate` is `done`.)*

In the **light lane**, run `/fab-continue` Hydrate Behavior for `{id}` inline per § Light Lane.

In the **full lane**, attempt to hand `/fab-continue` Hydrate Behavior for `{id}` to the apply worker. Follow `_dispatch.md` § Worker Continuation for the prompt, profile, and result handling.

- On the **native arm**, follow the native continuation procedure in `_dispatch.md` § Worker Continuation.
- On the **pane arm**, follow the hydrate handoff in `_dispatch.md` § Pane-arm continuation, including its Existing-record and stage-progress checks. On resume, an existing `.fab-dispatch/{id}/apply.yaml` with `pane:` identifies that arm when the landing is no longer in context.
- If continuation is unavailable per `_dispatch.md` § Worker Continuation, fall back to the Stage Dispatch Procedure for `hydrate` with the same Behavior target.

`/fab-adopt` uses the full-lane worker handoff, its fallback, and the apply-worker release. Its own Step 4 finishes hydrate and Step 5 handles git and PR writes.

#### Sequencer completion for `/fab-ff` and `/fab-fff`

On success, run `fab status finish <change> hydrate {driver}` (fail fast on non-zero exit — `progress.hydrate` MUST be `done` before advancing), follow **Worker release**, then run the **hydrate boundary** of § PR Boundary Procedure.

When `{terminal}` is `hydrate`, the pipeline is complete here. When `{terminal}` is `ship`, verify `progress.hydrate` is `done` (or `skipped`) and continue with the driver's own Steps 3.5–4 (`fab-fff.md`).
