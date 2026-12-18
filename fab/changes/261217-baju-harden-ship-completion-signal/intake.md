# Intake: Harden Ship Completion Signal and Status Transitions

**Change**: 261217-baju-harden-ship-completion-signal
**Created**: 2026-12-17

## Origin

> Investigate the definition of 'completed' in fab-kit and how HexoKit understands fab-kit's 'completed'. Context: in loom, 3 autopilot workers ran /fab-new -> /fab-fff, opened draft PRs, and went idle, but their .status.yaml files stayed at progress.ship: active (two) and progress.hydrate: active / ship: pending (one) with prs: populated. Because ship was not marked done, HexoKit autopilot kept them in 'spawned' and held downstream Wave 2. Check fab-kit's ship/git-pr/fab-fff skills, status transitions, and what signal fab-kit emits vs what HexoKit expects for completion.

One-shot `/fab-new` invocation backed by direct codebase inspection across both `fab-kit` (`src/kit/skills/`, `src/go/fab/internal/status*`, `src/go/fab/cmd/fab/`, `docs/memory/`) and `hexokit` (`internal/fabstatus/fabstatus.go`, `internal/operator/check_pane.go`, `internal/autopilot/{observe,status,rules,spawn,gate}.go`).

## Why

### 1. The Completion Contract Between fab-kit and HexoKit

Across fab-kit and HexoKit, **automatic pipeline completion** is defined by one signal — `display_stage == "ship"` with `display_state == "done"` (or `"skipped"`), derived from `.status.yaml`'s `progress:` map via the 5-tier `DisplayStage` rule (first `active` > first `failed` > first `ready` > last `done`/`skipped` > first `pending`):

| Consumer | Completion Predicate | Source |
|---|---|---|
| **fab-kit state machine** (`AutoAdvanceTerminal`) | `status.Finish` stops auto-activating at `"ship"`, leaving `review-pr: pending`. `DisplayStage` yields `("ship", "done")`. | `src/go/fab/internal/statusfile/statusfile.go:23`, `src/go/fab/internal/status/status.go:185` |
| **fab-kit `fab pane map` / `_cli-fab-pane.md`** | Explicitly states: ``stage: "ship"` with `display_state: "done"` identifies a completed change.` | `src/kit/skills/_cli-fab-pane.md:59` |
| **fab-kit `fab status progress-line` & `fab change switch`** | `allStagesResolved`: every stage `done`/`skipped`, with `review-pr` allowed to be `pending`. | `src/go/fab/internal/status/status.go:519`, `src/go/fab/internal/change/change.go:254-266` |
| **fab-kit archive eligibility** (`fab batch archive`, `/fab-archive`) | `progress.hydrate` is `done` or `skipped` (`isArchivable`). Distinct from pipeline completion — archiving does not require `ship: done`. *(Note: `docs/memory/pipeline/schemas.md` currently mislabels this as "Completion check".)* | `src/go/fab/cmd/fab/batch_archive.go:306-318`, `src/kit/skills/fab-archive.md:13` |
| **HexoKit `fabstatus` + `operator.BuiltInCompleted` + `autopilot.observeCompletion`** | Reads `.fab-status.yaml` → `.status.yaml` directly from disk, applies the identical 5-tier `fabDisplayStage`, and checks `stage == "ship" && (displayState == "done" || displayState == "skipped")` when `stop_stage` is unset (the default for `/fab-fff` autopilot items). | `hexokit/app/backend/internal/fabstatus/fabstatus.go:185-218`, `internal/operator/check_pane.go:18,306-320`, `internal/autopilot/observe.go:55` |

Critically, **neither fab-kit nor HexoKit treats `prs:` in `.status.yaml` or an OPEN draft PR on GitHub as completion for a fab change**. That is deliberate: `_pipeline.md` § PR Boundary Procedure opens a draft PR at **`apply` exit** (before `review`, `hydrate`, and `ship`), and HexoKit's `fabstatus.go` parses `prs:` only for UI PR-badge enrichment (`sessions.go`), never for autopilot completion. HexoKit's completion expectation matches fab-kit's documented contract (`ship:done`).

### 2. Root Causes of the 3 Stuck Loom Autopilot Workers

The loom failures are caused by **compounding defects inside fab-kit's ship/pipeline skills and `status.Start`**, not a protocol mismatch in HexoKit:

1. **`git-pr.md` Step 3's `"If nothing to do"` branch is now the *normal* `/fab-fff` Step 4 entry path — and omits finishing `ship`.**
   In every `/fab-fff` run using `_pipeline.md` § PR Boundary Procedure, apply-exit already opened the OPEN draft PR and hydrate-exit already committed and pushed. When `/git-pr` runs at Step 4, `has_uncommitted` is false, `has_unpushed` is false, and `pr_state` is `OPEN`. Step 3 hits `**If nothing to do**`, which prints `Nothing to do.` and reads:
   > *"Before stopping, run **Step 3b-bis** and then **Step 3d**, then attempt to record the existing PR URL per Steps 4a–4c (silently, no errors). Then STOP."*
   Because it frames Steps 4a–4c solely as recording the PR URL (without naming ship completion), a `fast`-role ship worker runs `fab status add-pr` (Step 4a), skips or fails Step 4b, commits `.status.yaml` with `prs:` populated and `progress.ship: active`, and stops.

2. **`git-pr.md` Step 4b has a broken precondition (`"was started in Step 0a"`) AND silent error suppression (`2>/dev/null || true`).**
   When `/fab-fff` finishes `hydrate` (`fab status finish <change> hydrate fab-fff`), `status.Finish` **auto-activates `ship`** (`progress.ship: active`). Then `/git-pr` Step 0a runs `fab status start {name} ship git-pr 2>/dev/null || true` — which **errors silently** because `ship` is already `active` (`Cannot start stage 'ship' — current state is 'active', no valid transition`). Step 4b then checks:
   > *"If `{has_fab}` (Step 0) and `progress.ship` was started in Step 0a (not already `done`): `fab status finish {name} ship git-pr 2>/dev/null || true`"*
   An agent following that wording sees `ship` was NOT started in Step 0a and skips Step 4b. Worse, `2>/dev/null || true` hides any real transition error (such as `ship` still being `pending` because `hydrate` never finished, a typo in `{name}`, or a lock error). `/git-pr` still runs Step 4c, prints `Shipped.`, and returns `status: success`.

3. **`fab-fff.md` Step 4 (and `fab-adopt.md` Step 5) lacks the sequencer-side reconciliation guard that `fab-continue.md` has.**
   `fab-continue.md` Step 1 (`ship` active row) explicitly requires:
   > *"Only if the stage is still `active` after it returns, run `finish <change> ship fab-continue` (ship is terminal)."*
   `_dispatch.md` § Self-Managed Stage Dispatch delegates reconciliation to *"its caller's only-if-still-active guard where specified"*. Neither `fab-fff.md` Step 4 nor `fab-adopt.md` Step 5 specifies that guard; `fab-fff.md` simply assumes *"On success, ship is done and the automatic pipeline ends"*. It never verifies `progress.hydrate == done` before Step 4, never verifies `progress.ship == done` after Step 4, never reconciles a left-`active` ship stage (or commits/pushes the reconciled `.status.yaml`), prints `Pipeline complete.`, and goes idle. This directly explains **Workers 1 & 2** (`progress.ship: active`, `prs:` populated).

4. **Missing pre-ship `hydrate` guard + `status.Start` lacking the single-active-stage invariant explain Worker 3 (`progress.hydrate: active`, `progress.ship: pending`, `prs:` populated).**
   - If Step 3 (`hydrate`) did not run `fab status finish <change> hydrate fab-fff` before Step 4 (`/git-pr`), or if apply-exit open ran `fab status add-pr` and hydrate stopped before `finish`, `.status.yaml` stays at `hydrate: active` / `ship: pending` with `prs:` populated. When `/git-pr` runs in that state, Step 4a (`add-pr`) succeeds (no stage guard), Step 4b (`finish ship 2>/dev/null || true`) silently fails because `ship` is `pending`, and `/fab-fff` declares completion anyway.
   - Separately, in `src/go/fab/internal/status/status.go`, `status.Validate` enforces `activeCount <= 1` (`"Multiple stages are active (expected 0 or 1)"`), yet `status.Start` does **not** check whether another stage is already `active`. Calling `fab status start <change> ship` while `hydrate` is `active` writes a schema-invalid `.status.yaml` with *two* active stages, which immediately fails `fab preflight` and still renders `hydrate:active` under `DisplayStage` Tier 1.

If left unfixed, autonomous `/fab-fff` runs under HexoKit autopilot will continue silently exiting with `ship: active` (or `hydrate: active`), wedging waves indefinitely and requiring manual intervention to run `fab status finish` and unblock downstream work.

## What Changes

### 1. Fix `src/kit/skills/git-pr.md` — Reliable, Loud Ship Stage Transitions

1. **Step 0a (`Start Ship Stage`)**:
   - Read current progress once via `fab status progress-map {name} --json` (or `fab status display-stage {name}`) when `{has_fab}` is true.
   - Branch explicitly on `progress.ship` and whether an earlier stage is still active/ready/failed:
     - `progress.ship == "done"` or `"skipped"`: already finished — skip `start` (idempotent re-ship).
     - `progress.ship == "active"`: already active (the normal state when `/fab-fff` / `/fab-continue` / `/fab-adopt` finished `hydrate`) — no-op, proceed.
     - `progress.ship == "pending"` AND no earlier stage is `active`/`ready`/`failed`: run `fab status start {name} ship git-pr` **without `2>/dev/null || true`** (fail fast on error).
     - `progress.ship == "pending"` AND an earlier stage (`intake`, `apply`, `review`, `hydrate`) is still `active`/`ready`/`failed` (e.g., standalone manual WIP `/git-pr` mid-pipeline): do **not** call `fab status start {name} ship` (which would violate single-active-stage); record `{ship_blocked_by} = "{stage}:{state}"` and print a warning (`⚠ status — stage '{stage}' is still {state}; ship stage will not be started or finished`).
2. **Step 3 (`If nothing to do` / already-shipped branch)**:
   - Distinguish a truly already-shipped change (`progress.ship` is `done`/`skipped`, or `{has_fab}` is false) from a pipeline ship finalization where `progress.ship` is `active` (the standard `/fab-fff` entry after hydrate boundary already pushed an OPEN draft PR):
     - Only short-circuit with `/git-pr — already shipped` + `Nothing to do.` when there are no uncommitted changes, no unpushed commits, an OPEN PR exists, **AND** (either `{has_fab}` is false OR `progress.ship` is already `done`/`skipped`).
     - Even on that short-circuit path, explicitly state: *"Before stopping, run **Step 3b-bis** and **Step 3d**, then run **Steps 4a–4c** (record PR URL, finish `ship` if still `active`, and commit/push status updates)."* — never phrase Steps 4a–4c as merely *"attempt to record the existing PR URL (silently, no errors)"*.
     - When `progress.ship` is `active` (or pending and unblocked), stay on the normal `/git-pr — shipping to PR` path (skipping 3a/3a-bis/3a-ter/3b since tree is clean and pushed, running 3b-bis evidence + 3d Meta/evidence sync + Steps 4a–4c).
3. **Step 4b (`Finish Ship Stage`)**:
   - Remove the broken `"and progress.ship was started in Step 0a"` condition.
   - Remove `2>/dev/null || true` and the `"best-effort — failures silently ignored"` posture for `{has_fab}`.
   - Exact condition when `{has_fab}` is true:
     - Re-read `progress.ship` (or use the known state from Step 0a):
     - If `progress.ship` is `done` or `skipped`: no-op.
     - If `{ship_blocked_by}` was set in Step 0a (an earlier stage is still active/ready/failed): skip `finish` and repeat the warning `⚠ status — ship not finished because '{stage}' is still {state}`.
     - Otherwise (`progress.ship` is `active`): run `fab status finish {name} ship git-pr` **loudly (no `2>/dev/null || true`)**. If it exits non-zero, report stderr and STOP (fail fast — mirrors Rules).
4. **Step 4c (`Commit and Push Status Update`)**:
   - Gate on `{has_fab}` (not only "if Step 4a successfully recorded a PR URL" — if `prs:` already held the URL on a retry while Step 4b just flipped `ship: active → done`, Step 4c MUST still stage, commit, and push `.status.yaml` and `.history.jsonl`!).
   - Stage `fab/changes/{name}/.status.yaml fab/changes/{name}/.history.jsonl`, check `git diff --cached --quiet`, and if changed, commit and push (fail fast on error).

### 2. Sequencer Pre-Ship Guard, Ship Reconciliation & Completion Verification (`fab-fff.md`, `fab-adopt.md`, `_dispatch.md`)

1. **`src/kit/skills/fab-fff.md` Step 4 (`Ship`)**:
   - **Pre-ship guard**: Before invoking `/git-pr {name}` (in either lane), verify via `fab status progress-map {name} --json` that `progress.hydrate` is `done` (or `skipped`). If `progress.hydrate` is still `active`/`ready`/`pending`, STOP with an error naming the reached stage — never invoke `/git-pr` or declare completion with an unfinished `hydrate` stage.
   - **Post-ship reconciliation (both lanes)**: After `/git-pr {name}` returns success (inline in light lane, or after reading `status: success` + non-empty `pr_url` from the worker in full lane), verify `fab status display-stage {name}` (or `progress-map`):
     - If `progress.ship` is still `active`: run `fab status finish {name} ship fab-fff` (loudly — fail fast on non-zero exit). Then stage and commit any dirty `fab/changes/{name}/.status.yaml` and `fab/changes/{name}/.history.jsonl` (`git commit --only -m "Update ship status" -- "fab/changes/{name}/.status.yaml" "fab/changes/{name}/.history.jsonl"`) and run plain `git push`.
     - If `progress.ship` is NOT `done` (and not `skipped`) after reconciliation: STOP and surface the actual `display_stage:display_state` — **NEVER** emit `Pipeline complete.` unless `progress.ship` is `done` (or `skipped`).
2. **`src/kit/skills/fab-adopt.md` Step 5 (`Ship`)**:
   - Add the same pre-ship `progress.hydrate` check and post-ship `only-if-still-active` reconciliation guard (`fab status finish {name} ship fab-adopt`, plus committing/pushing `.status.yaml` + `.history.jsonl` if reconciled) before Step 6 (`Land at ship done`).
3. **`src/kit/skills/_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr)**:
   - Tighten the reconciliation prose so **every** ship caller (`fab-fff`, `fab-adopt`, `fab-continue`) is explicitly required to check `progress.ship` after worker return and reconcile if still `active` (rather than "where specified").
   - Extend **Publish the dispatch end** so that when a sequencer reconciles `.status.yaml` alongside `.history.jsonl` on a valid matching branch, both files are committed and pushed cleanly (not just `.history.jsonl`).

### 3. Clarify PR Boundary Ownership in `src/kit/skills/_pipeline.md`

- In `_pipeline.md` § PR Boundary Procedure ("Apply-exit open"):
  - Explicitly state that apply-exit open runs ONLY `git-pr.md` Step 3c (`gh pr create --draft` + body assembly) and `fab pr-sync` — it MUST NOT run `git-pr.md` Step 0a, Step 4a (`fab status add-pr`), Step 4b (`fab status finish`), or Step 4c. <!-- assumed: keep fab status add-pr owned solely by git-pr Step 4a during ship rather than also calling it at apply-exit open; avoids populating prs: before review/hydrate while keeping HexoKit's branch-based PR detection unaffected -->
- In `_pipeline.md` Step 3 (`Sequencer completion for /fab-ff and /fab-fff`):
  - State explicitly that `fab status finish <change> hydrate {driver}` MUST succeed (and verify `progress.hydrate == done`) before advancing to `fab-fff.md` Steps 3.5–4.

### 4. Enforce Single-Active-Stage Invariant in Go (`src/go/fab/internal/status/status.go`)

- In `status.Start` (`src/go/fab/internal/status/status.go`), before running the pre-hook or mutating `progress`, verify that no *other* stage in `sf.StageOrder` is currently `"active"`:

```go
for _, s := range sf.StageOrder {
    if s != stage && statusFile.GetProgress(s) == "active" {
        return fmt.Errorf("Cannot start stage '%s' — stage '%s' is already active", stage, s)
    }
}
```

- This closes the hole where `fab status start <change> ship` while `hydrate: active` currently writes a schema-invalid `.status.yaml` with two active stages that immediately fails `status.Validate` / `fab preflight`.
- Update tests in `src/go/fab/internal/status/status_test.go` and `src/go/fab/internal/status/transitions_test.go` to cover the single-active-stage guard (e.g., `Start("ship")` while `hydrate: active` returns an error and writes nothing; `Start("review")` from `failed` when no other stage is active still succeeds; `Start("review-pr")` when `ship: done` still succeeds).
- Update `src/kit/skills/_cli-fab.md` § `fab status` if the `start` transition row documents its error conditions.

### 5. Align Memory & Spec Documentation on "Completed" vs "Archivable"

- **`docs/memory/pipeline/schemas.md`**:
  - Fix line 65 (`"Completion check: hydrate is done or skipped"`) to distinguish **Archivable check** (`hydrate` is `done` or `skipped` — used by `/fab-archive` and `fab batch archive`) from **Automatic pipeline completion** (`ship` is `done` or `skipped`, yielding `display_stage: "ship"` + `display_state: "done"|"skipped"`, matching `AutoAdvanceTerminal = "ship"`, `fab pane map`, `fab status progress-line`, and HexoKit autopilot).
  - Document `status.Start`'s single-active-stage guard alongside `Validate`'s `activeCount <= 1` rule.
- **`docs/memory/pipeline/execution-skills.md`**:
  - Update the `/git-pr`, `/fab-fff`, `/fab-adopt`, and `_dispatch.md` sections to record the fixed Step 0a/3/4b/4c contract (no `2>/dev/null || true`, no "started in Step 0a" condition, `"If nothing to do"` only when `ship` is already finished, sequencer pre-ship `hydrate` guard and post-ship `ship` reconciliation + verification).
- **`docs/memory/runtime/operator.md`**:
  - Explicitly document the completion contract row in Kept Contract Surfaces: HexoKit's `fabstatus` / `operator.BuiltInCompleted` reads `.fab-status.yaml` → `.status.yaml` directly and treats `display_stage == "ship"` + `display_state ∈ {"done", "skipped"}` as completion for default (`stop_stage: null`) items (never `prs:` or OPEN draft PR presence).
- **Sibling sweep**: Check `docs/specs/skills.md`, `docs/specs/glossary.md`, and `docs/specs/architecture.md` for any restated `git-pr` best-effort/Step 4b prose or stale completion wording.

### 6. Follow-Up Observations in HexoKit (Out of Scope for This Repo)

Documented here for traceability — not modified by this fab-kit change:
- **Edge case in `hexokit/app/backend/internal/operator/check_pane.go:306-309`**: When `stopStage == ""`, `builtInCompleted` checks `stage == "ship" && stageFinished(displayState)`. If an item ever reaches `review-pr: done` before HexoKit observes `ship: done`, `fabDisplayStage` returns `("review-pr", "done")` and `stage == "ship"` evaluates to `false`. Checking `stageIndex(stage) >= stageIndex(terminusStage) && stageFinished(displayState)` in HexoKit would make `stopStage == ""` resilient to already-triaged changes.
- **No HexoKit change is required to unblock the loom Wave 2 incident**: HexoKit's predicate (`ship:done`) is already aligned with fab-kit's canonical terminal signal once fab-kit reliably emits `progress.ship: done`.

## Affected Memory

- `pipeline/schemas`: (modify) Distinguish archivable (`hydrate: done|skipped`) from automatic pipeline completion (`ship: done|skipped`); document `status.Start`'s single-active-stage guard.
- `pipeline/execution-skills`: (modify) Update `/git-pr` Steps 0a/3/4b/4c (remove silent `2>/dev/null || true` and broken Step 0a precondition; fix `"If nothing to do"` path), `/fab-fff` Step 4 and `/fab-adopt` Step 5 pre-ship `hydrate` guard + post-ship reconciliation + completion assertion, `_dispatch.md` § Self-Managed Stage Dispatch, and `_pipeline.md` PR Boundary Procedure.
- `runtime/operator`: (modify) Document the exact `.status.yaml` `display_stage == "ship"` + `display_state ∈ {"done", "skipped"}` completion contract consumed by HexoKit autopilot (and clarify that `prs:` / OPEN draft PRs are not completion signals).

## Impact

- **Skills (`src/kit/skills/`)**: `git-pr.md`, `fab-fff.md`, `fab-adopt.md`, `_dispatch.md`, `_pipeline.md`, `_cli-fab.md` (and `fab sync` redeployment).
- **Go binary (`src/go/fab/`)**: `internal/status/status.go`, `internal/status/status_test.go`, `internal/status/transitions_test.go`.
- **Docs**: `docs/memory/pipeline/schemas.md`, `docs/memory/pipeline/execution-skills.md`, `docs/memory/runtime/operator.md`, plus sibling sweep of `docs/specs/{skills,glossary,architecture}.md`.
- **PR Evidence**: Go CLI behavior changes (`fab status start` rejecting a second active stage), so `just demo <name> --before` with a `docs/demos/` demo exercising `fab status start` while another stage is active applies per `fab/project/context.md`.

## Open Questions

- Should `_pipeline.md` § PR Boundary Procedure ("Apply-exit open") explicitly leave `fab status add-pr` to `/git-pr` Step 4a (so `prs:` stays empty until `ship`), OR should apply-exit open intentionally call `fab status add-pr` so `fab pane map` / HexoKit tabs display the draft PR badge immediately after `apply`?
- When `/git-pr` is invoked standalone by a human mid-pipeline (e.g., while `apply` or `hydrate` is still `active`), is warning-and-skipping the `ship` stage transition preferable to hard-stopping?

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Keep `display_stage == "ship"` + `display_state ∈ {"done", "skipped"}` as the sole automatic-pipeline completion signal between fab-kit and HexoKit; do not treat `prs:` or an OPEN draft PR as completion | Matches `statusfile.AutoAdvanceTerminal = "ship"`, `_cli-fab-pane.md`, `fab status progress-line`, and HexoKit's `operator.BuiltInCompleted`; draft PRs open at apply exit before review/hydrate/ship | S:90 R:70 A:95 D:95 |
| 2 | Certain | Fix `git-pr.md` Step 3 (`"If nothing to do"`) and Step 4b (remove `"was started in Step 0a"` condition) so `/fab-fff`'s normal OPEN-draft-PR clean-tree ship path always finishes `ship` | Directly reproduces and resolves Workers 1 & 2 (`progress.ship: active` with `prs:` populated) | S:90 R:90 A:95 D:90 |
| 3 | Certain | Add pre-ship `progress.hydrate` guard, post-ship `only-if-still-active` reconciliation (with `.status.yaml` + `.history.jsonl` commit/push), and completion verification to `fab-fff.md` Step 4, `fab-adopt.md` Step 5, and `_dispatch.md` | Brings `fab-fff` and `fab-adopt` to parity with `fab-continue.md` Step 1 (`ship` active row) and prevents declaring `Pipeline complete.` when `ship != done` | S:85 R:85 A:90 D:85 |
| 4 | Certain | Enforce the single-active-stage invariant (`activeCount <= 1`) in `status.Start` (`src/go/fab/internal/status/status.go`) and cover it with Go tests | Matches `status.Validate`'s existing rule and follows the `k4ge` `validateTarget` precedent of rejecting writes that brick `fab preflight` | S:80 R:85 A:95 D:90 |
| 5 | Certain | Update `docs/memory/pipeline/schemas.md` to distinguish archivable (`hydrate` done or skipped) from automatic pipeline completion (`ship` done or skipped) | Resolves internal terminology contradiction without changing `/fab-archive` or `fab batch archive` behavior | S:75 R:95 A:90 D:85 |
| 6 | Confident | Replace silent stderr/exit suppression in `git-pr.md` Steps 0a/4b with state-checked loud transitions; on standalone mid-pipeline `/git-pr` (earlier stage active), warn and skip `ship` transition rather than hard-stopping | Preserves manual WIP `/git-pr` usability while eliminating silent swallowing of broken transitions during pipeline runs | S:70 R:85 A:80 D:70 |
| 7 | Confident | Scope implementation to `fab-kit` only and note the HexoKit `review-pr: done` edge case (`check_pane.go`) as a separate follow-up | All 3 loom failures originate in fab-kit skills/transitions; HexoKit's `ship:done` predicate already matches fab-kit's documented contract | S:70 R:85 A:75 D:65 |
| 8 | Tentative | Keep `fab status add-pr` owned solely by `git-pr.md` Step 4a (not called by `_pipeline.md` apply-exit open) | Avoids populating `prs:` before review/hydrate; however calling `add-pr` at apply-exit would surface early PR badges in `fab pane map` / HexoKit UI, so either choice is reversible via `/fab-clarify` | S:30 R:70 A:50 D:30 |

8 assumptions (5 certain, 2 confident, 1 tentative, 0 unresolved).
