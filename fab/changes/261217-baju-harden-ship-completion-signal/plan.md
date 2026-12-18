# Plan: Harden Ship Completion Signal and Status Transitions

**Change**: 261217-baju-harden-ship-completion-signal
**Intake**: `intake.md`

## Requirements

### Pipeline: Status State Machine

#### R1: Single-Active-Stage Invariant in `status.Start`
`status.Start` in `src/go/fab/internal/status/status.go` MUST reject starting a stage when any other stage in `statusfile.StageOrder` is already `"active"`, returning an actionable error (`Cannot start stage '<stage>' — stage '<other>' is already active`) before executing any `pre` hook or mutating `.status.yaml`.

- **GIVEN** a change whose `.status.yaml` has `progress.hydrate: active` and `progress.ship: pending`
- **WHEN** `fab status start <change> ship` is invoked
- **THEN** the command exits non-zero with `Cannot start stage 'ship' — stage 'hydrate' is already active`
- **AND** `.status.yaml` and `.history.jsonl` are unchanged and `fab status validate-status-file <change>` still passes

- **GIVEN** a change whose `.status.yaml` has `progress.hydrate: done` and `progress.ship: pending` (zero active stages)
- **WHEN** `fab status start <change> ship` is invoked
- **THEN** `progress.ship` transitions to `active` and saves cleanly

- **GIVEN** a change whose `.status.yaml` has `progress.review: failed` (zero active stages)
- **WHEN** `fab status start <change> review` is invoked
- **THEN** `progress.review` transitions to `active` cleanly

### Pipeline: Ship Skill (`/git-pr`)

#### R2: State-Checked, Loud Ship Transitions in `src/kit/skills/git-pr.md`
`src/kit/skills/git-pr.md` MUST inspect `.status.yaml` progress via `fab status progress-map {name} --json` (or `fab status display-stage {name}`) when `{has_fab}` is true, MUST NOT use silent `2>/dev/null || true` suppression on `fab status start` or `fab status finish`, and MUST NOT gate Step 4b on `"progress.ship was started in Step 0a"`.

- **GIVEN** a change with `{has_fab} = true` and `progress.ship: active` (the normal state after `fab status finish <change> hydrate`)
- **WHEN** `/git-pr {name}` runs Step 0a and Step 4b
- **THEN** Step 0a treats `progress.ship == "active"` as a no-op without calling `fab status start`
- **AND** Step 4b runs `fab status finish {name} ship git-pr` loudly (fail fast on non-zero exit) and marks `progress.ship: done`

- **GIVEN** a change with `{has_fab} = true`, `progress.ship: pending`, and an earlier stage (e.g. `apply` or `hydrate`) still `active`, `ready`, or `failed`
- **WHEN** a user invokes `/git-pr` standalone mid-pipeline
- **THEN** Step 0a does not call `fab status start`, records the blocking stage/state, and prints a warning (`⚠ status — stage '{stage}' is still {state}; ship stage will not be started or finished`)
- **AND** Step 4b skips `fab status finish` and repeats the warning rather than silently swallowing a transition error or corrupting `.status.yaml`

- **GIVEN** a change with `{has_fab} = true`, `progress.ship: pending`, and no earlier stage `active`/`ready`/`failed`
- **WHEN** `/git-pr {name}` runs
- **THEN** Step 0a runs `fab status start {name} ship git-pr` loudly (fail fast on error) and Step 4b runs `fab status finish {name} ship git-pr` loudly

#### R3: Accurate Short-Circuit and Status Commit in `src/kit/skills/git-pr.md`
`src/kit/skills/git-pr.md` Step 3 MUST NOT take the `"If nothing to do"` / `already shipped` short-circuit when `{has_fab}` is true and `progress.ship` is still `active` (or pending and unblocked), and Step 4c MUST commit and push `.status.yaml` and `.history.jsonl` whenever `{has_fab}` is true and staged changes exist (even if `prs:` already contained the PR URL before this run).

- **GIVEN** a `/fab-fff` run where apply-exit already opened an OPEN draft PR, hydrate-exit already committed and pushed (clean tree, zero unpushed commits), and `progress.ship` is `active`
- **WHEN** `/git-pr {name}` executes Step 3
- **THEN** Step 3 enters the normal `/git-pr — shipping to PR` path (skipping unneeded commit/rebase/push, running Step 3b-bis evidence, Step 3d Meta/evidence sync, and Steps 4a–4c)
- **AND** Step 4b marks `progress.ship: done` and Step 4c commits and pushes `.status.yaml` and `.history.jsonl`

- **GIVEN** an OPEN PR with a clean tree, zero unpushed commits, and `progress.ship` already `done` (or `{has_fab}` is false)
- **WHEN** `/git-pr` executes Step 3
- **THEN** Step 3 takes the `/git-pr — already shipped` branch, runs Step 3b-bis, Step 3d, and Steps 4a–4c (recording PR URL, finishing `ship` if still `active`, and committing/pushing status updates if dirty)

### Pipeline: Sequencer Guards & PR Boundary Ownership

#### R4: Pre-Ship Hydrate Guard, Post-Ship Reconciliation, and Completion Assertion in Sequencers
`src/kit/skills/fab-fff.md` Step 4, `src/kit/skills/fab-adopt.md` Step 5, and `src/kit/skills/_dispatch.md` § Self-Managed Stage Dispatch MUST enforce:
1. Pre-ship: `progress.hydrate` is `done` or `skipped` before running `/git-pr {name}` (STOP naming the reached stage otherwise).
2. Post-ship: re-read progress after `/git-pr` returns success; if `progress.ship` is still `active`, run `fab status finish {name} ship <driver>` (fail fast on error) and commit + push dirty `.status.yaml` / `.history.jsonl` on a matching branch.
3. Completion gate: NEVER emit `Pipeline complete.` (or `fab-adopt`'s Step 6 landed summary) unless `progress.ship` is `done` or `skipped`; otherwise STOP and surface the actual `display_stage:display_state`.

- **GIVEN** a `/fab-fff` run (light or full lane) where a `/git-pr` worker returned `status: success` + `pr_url` but left `progress.ship: active`
- **WHEN** the sequencer completes Step 4
- **THEN** the sequencer detects `progress.ship == "active"`, runs `fab status finish {name} ship fab-fff`, commits and pushes `.status.yaml` and `.history.jsonl`, verifies `progress.ship == "done"`, and only then emits `Pipeline complete.`

- **GIVEN** a `/fab-fff` run where `progress.hydrate` is still `active` (not `done`/`skipped`)
- **WHEN** Step 4 is reached
- **THEN** the sequencer STOPs with an error naming `hydrate: active` without invoking `/git-pr` or printing `Pipeline complete.`

#### R5: PR Boundary Ownership & Hydrate Exit Clarity in `src/kit/skills/_pipeline.md`
`src/kit/skills/_pipeline.md` § PR Boundary Procedure ("Apply-exit open") MUST explicitly state that apply-exit open runs ONLY `git-pr.md` Step 3c (PR creation) and `fab pr-sync` — and MUST NOT run `git-pr.md` Step 0a, Step 4a (`fab status add-pr`), Step 4b (`fab status finish`), or Step 4c. `_pipeline.md` Step 3 MUST state that `fab status finish <change> hydrate {driver}` MUST succeed (leaving `progress.hydrate == done`) before advancing to `fab-fff.md` Steps 3.5–4.

- **GIVEN** a `/fab-ff` or `/fab-fff` run finishing `apply`
- **WHEN** the apply-exit open PR boundary executes
- **THEN** it creates the draft PR and syncs Meta without mutating `progress.ship`, `stage_metrics`, or `prs:`

### Non-Goals

- Changes to the `hexokit` repository (including the minor `review-pr: done` edge case in `hexokit/app/backend/internal/operator/check_pane.go` — tracked as a separate HexoKit follow-up).
- Changing `/fab-archive` or `fab batch archive`'s archivable predicate (`progress.hydrate: done|skipped`).
- Redefining completion around `prs:` or GitHub PR existence.

### Design Decisions

#### Single-Active-Stage Enforcement in `status.Start`
**Decision**: Reject `status.Start` when another stage in `StageOrder` is already `"active"`, before running `pre` hooks or writing `.status.yaml`.
**Why**: `status.Validate` already forbids `activeCount > 1`; enforcing the invariant at write time prevents `fab status start <change> ship` (while `hydrate` is `active`) from writing a schema-invalid `.status.yaml` that bricks `fab preflight` (matching `k4ge`'s `validateTarget` precedent).
**Rejected**: Relying solely on skill prose to avoid calling `start` while another stage is active (any manual or misbehaving agent invocation still corrupts `.status.yaml`); auto-finishing the prior active stage (violates explicit stage-ownership semantics).
*Introduced by*: 261217-baju-harden-ship-completion-signal

#### Loud Ship Transitions + Sequencer Reconciliation over Best-Effort `|| true`
**Decision**: Replace `2>/dev/null || true` in `git-pr.md` Steps 0a/4b with explicit progress-map state checks and fail-fast transitions, backed by sequencer-side `only-if-still-active` reconciliation in `fab-fff.md`, `fab-adopt.md`, and `_dispatch.md`.
**Why**: `2>/dev/null || true` hid real transition failures (e.g., `ship: pending` when `hydrate` was unfinished) while `"was started in Step 0a"` caused agents to skip Step 4b after `finish hydrate` auto-activated `ship`; together with the `"If nothing to do"` short-circuit, this left autopilot workers stuck at `ship: active` and wedged downstream waves.
**Rejected**: Treating `prs:` or an OPEN draft PR as completion in HexoKit (broken because apply-exit opens a draft PR before review/hydrate/ship); keeping `2>/dev/null || true` with only a prose hint (silent swallowing remains a trap for fast-role ship workers).
*Introduced by*: 261217-baju-harden-ship-completion-signal

## Tasks

### Phase 1: Core Implementation

- [x] T001 Enforce the single-active-stage invariant in `src/go/fab/internal/status/status.go` (`Start`), add unit tests in `src/go/fab/internal/status/status_test.go`, and document the refusal in `src/kit/skills/_cli-fab.md` § `fab status` <!-- R1 -->
- [x] T002 [P] Update `src/kit/skills/git-pr.md` Steps 0a, 3 (`If nothing to do`), 4b, and 4c to use state-checked loud ship transitions, avoid short-circuiting while `progress.ship` is active, warn-and-skip on standalone mid-pipeline runs, and commit/push dirty status files whenever `{has_fab}` is true <!-- R2, R3 -->
- [x] T003 [P] Add pre-ship `progress.hydrate` guard, post-ship `only-if-still-active` reconciliation (with `.status.yaml` + `.history.jsonl` commit/push), and completion verification to `src/kit/skills/fab-fff.md` Step 4, `src/kit/skills/fab-adopt.md` Step 5, and `src/kit/skills/_dispatch.md` § Self-Managed Stage Dispatch <!-- R4 -->
- [x] T004 [P] Update `src/kit/skills/_pipeline.md` § PR Boundary Procedure ("Apply-exit open") and Step 3 (`Sequencer completion`) to prohibit `git-pr.md` Step 0a/4a/4b/4c during apply-exit open and require `progress.hydrate == done` before advancing to `fab-fff.md` Steps 3.5–4 <!-- R5 -->

### Phase 2: Evidence & Sibling Sweep

- [x] T005 Add `docs/demos/status-start-single-active.demo` exercising `fab status start` while another stage is active, sweep `docs/specs/skills.md`, `docs/specs/glossary.md`, and `docs/specs/architecture.md` for any stale `git-pr` best-effort or completion wording, and run the Go test suite (`just test` / affected packages including deployed-content citation guard) <!-- R1, R2, R4 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `status.Start` in `src/go/fab/internal/status/status.go` rejects starting a stage when any other stage is `active`, returning `Cannot start stage '<stage>' — stage '<other>' is already active` without running `pre` hooks or modifying `.status.yaml`, and `src/kit/skills/_cli-fab.md` documents the refusal
- [x] A-002 R2: `src/kit/skills/git-pr.md` Steps 0a and 4b check `progress` explicitly, contain no `2>/dev/null || true` on `fab status start`/`finish`, contain no `"was started in Step 0a"` condition, and warn-and-skip ship transitions when an earlier stage is still `active`/`ready`/`failed`
- [x] A-003 R3: `src/kit/skills/git-pr.md` Step 3 enters the normal ship path (not `Nothing to do.`) when `{has_fab}` is true and `progress.ship` is `active` (or pending and unblocked), explicitly names finishing `ship` on the already-shipped path, and Step 4c stages/commits/pushes `.status.yaml` and `.history.jsonl` whenever `{has_fab}` is true and changes exist
- [x] A-004 R4: `src/kit/skills/fab-fff.md` Step 4, `src/kit/skills/fab-adopt.md` Step 5, and `src/kit/skills/_dispatch.md` § Self-Managed Stage Dispatch enforce the pre-ship `progress.hydrate` guard, post-ship `only-if-still-active` reconciliation with `.status.yaml` + `.history.jsonl` commit/push, and forbid emitting completion unless `progress.ship` is `done`/`skipped`
- [x] A-005 R5: `src/kit/skills/_pipeline.md` explicitly restricts apply-exit open to `git-pr.md` Step 3c + `fab pr-sync` (excluding Steps 0a/4a/4b/4c) and requires `progress.hydrate == done` before advancing to `fab-fff.md` Steps 3.5–4

### Behavioral Correctness

- [x] A-006 R1: Existing `TestLookupTransition_ExhaustiveMatrix` and all `src/go/fab/...` and `src/go/fab-kit/...` tests pass alongside new single-active-stage tests in `src/go/fab/internal/status/status_test.go`

### Scenario Coverage

- [x] A-007 R1: Unit tests exercise `Start("ship")` while `hydrate: active` (rejected, file untouched, pre-hook not run), `Start("ship")` when `hydrate: done` (succeeds), and `Start("review")` from `failed` with no other active stage (succeeds)
- [x] A-008 R1: `docs/demos/status-start-single-active.demo` exists and exercises `fab status start` against an already-active change

### Edge Cases & Error Handling

- [x] A-009 R2: Standalone manual `/git-pr` invoked while `apply` or `hydrate` is still `active` leaves `.status.yaml` valid (no second active stage) and prints an explicit warning rather than silently failing
- [x] A-010 R4: A `/fab-fff` run where `/git-pr` left `progress.ship: active` reconciles via `fab status finish`, commits and pushes `.status.yaml` and `.history.jsonl`, and STOPs (never emits `Pipeline complete.`) if `progress.ship` still is not `done`/`skipped`

### Code Quality

- [x] A-011 Pattern consistency: Go and Markdown edits follow surrounding conventions, owner-or-pointer rules (`fab/project/code-quality.md`), and CommonMark syntax
- [x] A-012 No unnecessary duplication: Reuses `sf.StageOrder` and existing `status` helpers in Go; skill files cross-reference rather than duplicate owned procedures
- [x] A-013 Canonical source & portability (Constitution V): Edits target `src/kit/skills/` (never `.agents/skills/` or `.claude/skills/` directly), and no deployed `src/kit/**` file cites fab-kit-only paths (`docs/specs/*`, `docs/memory/*`, `docs/site/*`, `src/go/*`)
- [x] A-014 CLI reference & tests (Constitution Additional Constraints): `src/go/fab/internal/status/status.go` change ships with test updates and `_cli-fab.md` update

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- Memory updates (`docs/memory/pipeline/schemas.md`, `docs/memory/pipeline/execution-skills.md`, `docs/memory/runtime/operator.md`) execute in the hydrate stage, not apply

## Deletion Candidates

None — this change hardens status transitions and skill orchestration without making existing code redundant.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Check single-active-stage inside `status.Start` (not inside `lookupTransition`) so the 216-cell single-stage `lookupTransition` matrix stays pure while `Start` guards cross-stage validity before running pre-hooks or saving | `lookupTransition` takes `(event, stage, currentState)` for one stage; cross-stage checks belong in `Start` right before `runStageHook` | S:85 R:90 A:95 D:90 |
| 2 | Confident | Have `_dispatch.md` § Self-Managed Stage Dispatch own the shared post-ship reconciliation + `.status.yaml`/`.history.jsonl` publish mechanics and have `fab-fff.md`, `fab-adopt.md`, and `fab-continue.md` point to it (owner-or-pointer) | Avoids duplicating identical reconciliation prose across three callers while keeping each caller's driver name and pre-ship guard explicit | S:75 R:90 A:85 D:75 |
| 3 | Tentative | Keep `fab status add-pr` owned solely by `git-pr.md` Step 4a (excluded from `_pipeline.md` apply-exit open) | Carried from intake assumption #8; keeps `prs:` scoped to `ship` while leaving apply-exit open strictly non-status-mutating | S:30 R:70 A:50 D:30 |

3 assumptions (1 certain, 1 confident, 1 tentative).
