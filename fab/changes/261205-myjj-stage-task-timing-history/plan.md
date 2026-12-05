# Plan: Stage and Task Timing in Change History

**Change**: 261205-myjj-stage-task-timing-history
**Intake**: `intake.md`

## Requirements

### Pipeline: Stage Active Intervals

A stage's **active interval** opens whenever the stage transitions *into* `active` (`Start`, `Reset`, or `Finish`'s auto-activation of the next stage) and closes whenever the stage transitions *out of* `active` — to `ready` (`Advance`), `done` (`Finish`), `failed` (`Fail`), `pending` (`Reset` cascade) or `skipped` (`Skip` or its cascade). A transition whose prior state was not `active` (e.g. `ready → done`, `failed → pending`, `pending → skipped`) closes nothing.

#### R1: Stage exit event in history
When a stage's active interval closes, `internal/status` SHALL append one `stage-transition` event to the change's `.history.jsonl` with `action: "exit"`, `state` set to the new state, `duration_s` set to whole seconds from the interval's `started_at` to the transition time (clamped at 0), and `driver` when the closing call carries a non-empty driver. The write SHALL be best-effort: a history failure never fails the transition. Existing `enter`/`re-entry` entry shapes SHALL remain byte-identical. When `started_at` is empty or unparseable (legacy file), the exit event SHALL still be appended with `duration_s` omitted.

- **GIVEN** review is `active` with `started_at` 324 seconds ago
- **WHEN** `fab status fail <change> review` runs
- **THEN** `.history.jsonl` gains `{"event":"stage-transition","stage":"review","action":"exit","state":"failed","duration_s":324,...}`
- **AND** the existing `review` `failed` event is still appended

- **GIVEN** intake was advanced to `ready` (its interval closed with an `exit` / `state: ready` event)
- **WHEN** `fab status finish <change> intake` runs
- **THEN** no second `exit` event is appended for intake
- **AND** apply's `enter` event is appended as today

#### R2: Cumulative active time and first start in stage_metrics
`StageMetric` SHALL gain `first_started_at` (RFC 3339 string) and `active_s` (integer seconds). On every activation, `first_started_at` SHALL be set if empty and otherwise left unchanged. On every interval close, `active_s` SHALL increase by the same seconds reported in the exit event's `duration_s` (no change when that duration is unavailable). The reset/skip cascade SHALL preserve `first_started_at` and `active_s` alongside `iterations` (clearing only `started_at`/`driver`/`completed_at`), and the zero-iteration delete rule SHALL be unchanged. `started_at`, `completed_at` and `driver` SHALL keep their current latest-pass semantics; in particular `failed` SHALL NOT stamp `completed_at`.

- **GIVEN** a change that runs initial apply (100 s) then review (50 s, fail), then rework apply (30 s) and review (40 s, pass)
- **WHEN** the rework choreography `Fail(review) → Reset(apply) → Finish(apply) → Finish(review)` completes
- **THEN** `stage_metrics.apply.active_s == 130` and `stage_metrics.review.active_s == 90`
- **AND** `first_started_at` for each stage equals its first activation time
- **AND** `stage_metrics.review.iterations == 2` (unchanged counting rule)

- **GIVEN** review sat in `failed` for 7 hours before `fab status start <change> review`
- **WHEN** review later finishes
- **THEN** the 7 hours are not included in `stage_metrics.review.active_s`

#### R3: Stage metrics encoding round-trips the new fields
`internal/statusfile` SHALL decode and encode `first_started_at` and `active_s` in the flow-style stage-metrics map, emitting them after the existing keys in the order `started_at, driver, iterations, completed_at, first_started_at, active_s`, omitting each when empty/zero. `first_started_at` SHALL be double-quoted like `started_at`. Files without the fields SHALL decode unchanged (no migration).

- **GIVEN** a `.status.yaml` whose stage_metrics entries lack the new keys
- **WHEN** it is loaded and saved without metric changes
- **THEN** the stage_metrics lines are byte-identical

- **GIVEN** a `StageMetric` with `FirstStartedAt` and `ActiveS: 4310`
- **WHEN** saved and reloaded
- **THEN** both values round-trip and appear as `first_started_at: "…", active_s: 4310` at the end of the flow map

### CLI: Task Completion Logging

#### R4: `fab log task` best-effort subcommand
The `fab log` family SHALL gain `fab log task <change> <task-id> <action>` (`cobra.ExactArgs(3)`). On success it appends `{"ts":…,"event":"task","task":"<task-id>","action":"done"}` to the resolved change's `.history.jsonl` (created on first append). It SHALL exit 0 for any valid Cobra usage with empty stdout; when the fab root or change cannot be resolved, the task-id does not match `^T\d{3,}$`, the action is not `done`, or the append fails, it SHALL print exactly one `Warning: fab log task: …` line to stderr and append nothing. Cobra usage errors (wrong arg count) exit 2.

- **GIVEN** an existing change `myjj`
- **WHEN** `fab log task myjj T003 done` runs
- **THEN** it exits 0 with empty stdout and the history gains `{"event":"task","task":"T003","action":"done",...}`

- **GIVEN** any change
- **WHEN** `fab log task myjj 3 done` or `fab log task myjj T003 start` runs
- **THEN** it exits 0, prints one `Warning: fab log task: …` line to stderr, and appends nothing

### Skills: Apply Records Task Completion

#### R5: Apply behavior logs each task tick
`src/kit/skills/fab-continue.md` § Apply Behavior → Task Execution step 3 SHALL instruct the worker, right after marking a task `[x]`, to run `fab log task <id> <task-id> done` (where `<id>` is the change ID). This SHALL be the single owner of the instruction: light-lane inline apply in `/fab-ff`/`/fab-fff` reaches it through `_pipeline.md`'s pointer to fab-continue's Behavior, and no sibling skill SHALL restate it.

- **GIVEN** a worker executing apply task T004
- **WHEN** it marks T004 `[x]`
- **THEN** the prose it follows tells it to run `fab log task <id> T004 done`

#### R6: CLI reference documents the new surface
`src/kit/skills/_cli-fab.md` § fab log (extended) SHALL list the `fab log task` signature and its best-effort contract, and SHALL note that status transitions now also log `exit` stage-transition events (with `state` and `duration_s`). The `fab log transition` CLI subcommand itself is unchanged.

- **GIVEN** an agent reading `_cli-fab.md` § fab log (extended)
- **WHEN** it looks up how to record a task completion
- **THEN** it finds `fab log task <change> <task-id> done` and its exit-0/warn contract

### Pipeline: History Record Boundaries

#### R7: Appended history events never merge into a prior record
Every event `internal/log` appends to `.history.jsonl` SHALL begin on its own line: when the existing file is non-empty and its last byte is not `\n`, the writer SHALL prepend `\n`. Writers are split by whether they may append without verifying the tail:
- **Boundary-required writers** — `dispatch` start/end, `task`, and stage-transition `exit` events — SHALL open the history read-write; when the file exists but cannot be read (read permission denied), they SHALL return an error and write nothing (callers keep their best-effort posture: `fab log task` warns and exits 0, status transitions ignore it).
- **Legacy writers** — `command`, `confidence`, `review`, and stage-transition `enter`/`re-entry` (including the `fab log transition` CLI) — SHALL keep their pre-change ability to append to a write-only history: when read access is denied they append write-only without the boundary check, exactly as before this change; when readable they apply the boundary check.
No extra lock is taken for the boundary check; each record (separator + JSON + `\n`) is one `O_APPEND` write, and a race of two writers on an unterminated tail yields at most one blank line, which readers skip.
<!-- clarified: rework cycle 3 (revise requirements) — writer split resolves the conflict between R6 CLI compatibility and record-boundary safety -->

- **GIVEN** a write-only (mode 0200) history whose last record lacks a trailing newline
- **WHEN** `fab log task <change> T003 done` runs, or a status transition emits an `exit` event
- **THEN** nothing is appended (the task CLI prints one `Warning: fab log task: …` line and exits 0; the transition succeeds)
- **AND** the existing record is byte-identical afterwards

- **GIVEN** a write-only history (empty, or ending in a newline-terminated record)
- **WHEN** `fab log transition <change> apply enter` runs
- **THEN** exactly one event is appended, as before this change

- **GIVEN** a readable history whose last record lacks a trailing newline
- **WHEN** any writer appends an event
- **THEN** the old and new records are on separate lines and both decode

### Non-Goals

- Halt events, pane worker-state sampling (`@rk_pane_agent_state`), and the rework-ordering fix — deferred tier 3
- Rendering per-stage `active_s` in `fab pr-meta` — follow-up once data accumulates
- Backfilling `active_s`/`first_started_at` for existing changes — no migration
- Extending the `fab log transition` CLI to emit exit events — exits are emitted internally by `internal/status`
- Storing per-task durations in `.status.yaml` — readers derive them from task event gaps

### Design Decisions

#### Interval closure keys off the prior state, not timestamps
**Decision**: The mutators pass the stage's pre-transition state into the metrics side-effect; an interval closes iff that prior state was `active`.
**Why**: `completed_at` keeps its "done" meaning and `started_at` is cleared by cascades, so neither can reliably signal an open interval. The prior state is already computed by every mutator (`currentState`) and is exact.
**Rejected**: Inferring openness from `started_at != "" && completed_at == ""` — wrong after `failed` (no completed_at) and after `ready`.
*Introduced by*: 261205-myjj-stage-task-timing-history

#### Leaving `active` for `ready` closes the interval
**Decision**: `Advance` (active → ready) closes the interval; the later `ready → done` emits nothing.
**Why**: `ready` means the agent's work on the stage is complete and it awaits a human (intake waiting for `/fab-fff`), so counting that wait would reintroduce the idle-time distortion this change removes.
**Rejected**: Closing only at `done` — intake's active time would include arbitrary human wait.
*Introduced by*: 261205-myjj-stage-task-timing-history

#### `failed` does not stamp `completed_at`
**Decision**: `Fail` closes the interval (exit event + `active_s`) but leaves `completed_at` empty.
**Why**: Keeps `completed_at`'s existing meaning (the stage finished successfully) for current readers; the failure's end time lives in the exit event.
**Rejected**: Stamping `completed_at` on failure — overloads the field.
*Introduced by*: 261205-myjj-stage-task-timing-history

## Tasks

### Phase 1: Setup

- [x] T001 Add `FirstStartedAt` (`first_started_at`) and `ActiveS` (`active_s`) to `StageMetric` in `src/go/fab/internal/statusfile/statusfile.go`, extend `encodeStageMetrics` to emit them last (double-quoted string / `!!int`, omitted when empty/zero), and add round-trip + legacy byte-identical tests in the statusfile test file <!-- R3 -->

### Phase 2: Core Implementation

- [x] T002 [P] Add an exit-event writer in `src/go/fab/internal/log/log.go` (e.g. `TransitionExit(fabRoot, changeArg, stage, state, driver string, durationS *int)` reusing `appendJSON`; `duration_s` omitted when nil), leaving `Transition`'s entry shape untouched; cover it in `src/go/fab/internal/log/log_test.go` <!-- R1 --> <!-- rework: appendJSON only guards the record boundary for dispatch events — exit events written after a history line lacking a trailing newline merge into one invalid JSONL line; apply the separator to every appended event and test old+new events decode independently --> <!-- rework: cycle 2 — O_RDWR open broke append on a write-only history file (R6 CLI compatibility) and the added history-file lock doubles lock waits inside the dispatch-history lock; fall back to write-only append without the boundary check when read access is denied, and drop the new lock (a concurrent double separator only yields a blank line that readers skip) -->
- [x] T003 In `src/go/fab/internal/status/status.go`, add a package-level injectable clock (e.g. `var nowFunc = time.Now`), pass each stage's prior state into `applyMetricsSideEffect`, and on activation set `first_started_at` when empty; when the prior state was `active`, compute duration from `started_at`, add it to `active_s`, and emit the exit event via T002 (best-effort). Wire `Advance` and `Fail` (neither calls the side-effect today) and the `Reset`/`Skip` cascades; keep `iterations`, `completed_at` (done-only) and the cascade's clear/preserve/delete rules otherwise unchanged <!-- R1 R2 --> <!-- rework: enter/re-entry history ts is sampled after the status save while started_at is captured before it; pass the captured activation time into the enter/re-entry event as the exit writer already does -->
- [x] T004 Add tests in `src/go/fab/internal/status/mutators_test.go` (and `status_test.go` where cascade tests live): exit on active→ready/done/failed/pending/skipped; no exit on ready→done or failed→pending; `active_s` across a rework choreography with controlled clock (R2 scenario numbers); idle `failed` time excluded; `first_started_at` set once and preserved through cascades; legacy empty `started_at` → exit without `duration_s`, `active_s` unchanged; update `TestHistoryShape_IdenticalRegardlessOfDriver` so exit events are part of the driver-blind shape <!-- R1 R2 -->
- [x] T005 [P] Add `log.Task(fabRoot, changeArg, taskID, action string) error` in `src/go/fab/internal/log/log.go` validating `^T\d{3,}$` and `action == "done"` before appending; tests in `src/go/fab/internal/log/log_test.go` <!-- R4 --> <!-- rework: same record-boundary corruption for task events (fixed by the shared appendJSON change in T002); add a log.Task test with a newline-less history -->
- [x] T006 Add the `task` subcommand to `logCmd()` in `src/go/fab/cmd/fab/log.go` (`cobra.ExactArgs(3)`, always-exit-0 wrapper printing `Warning: fab log task: %v`, extracted `runLogTask`), with tests in `src/go/fab/cmd/fab/log_test.go` for success, invalid id, invalid action, unresolvable change, and arg-count usage error <!-- R4 -->

### Phase 3: Integration & Edge Cases

- [x] T007 Update `src/kit/skills/fab-continue.md` § Task Execution step 3 to run `fab log task <id> <task-id> done` right after marking a task `[x]`; grep `src/kit/skills/` (`fab-ff.md`, `fab-fff.md`, `_pipeline.md`, `_dispatch.md`, `_generation.md`) for restated "mark … `[x]`" apply instructions and convert any restatement into a pointer instead of adding a copy <!-- R5 -->
- [x] T008 Update `src/kit/skills/_cli-fab.md` § fab log (extended): add the `fab log task <change> <task-id> done` signature and best-effort paragraph, add `task` to the best-effort set in the closing paragraph, and note that status transitions also log `exit` stage-transition events with `state` and `duration_s` <!-- R6 -->
- [x] T009 Run `go test ./internal/status/... ./internal/statusfile/... ./internal/log/... ./cmd/fab/...` from `src/go/fab`, then the full `go test ./...` since `applyMetricsSideEffect` is shared by every transition; fix failures per Constitution VII <!-- R1 R2 R3 R4 -->
- [x] T010 In `src/go/fab/internal/log/log.go`, give `appendJSON` an explicit boundary policy per writer (e.g. a `requireBoundary bool` parameter or two named helpers): `dispatch`, `Task`, and `TransitionExit` require a verified tail and return an error on read-permission denial without writing; `Command`, `ConfidenceLog`, `Review`, and `Transition` keep the write-only fallback. Add tests in `src/go/fab/internal/log/log_test.go` (and `cmd/fab/log_test.go` for the CLIs) covering mode-0200 history × {empty, newline-terminated, unterminated} for both writer classes, skipping permission tests when running as root; keep the readable unterminated-tail and concurrency tests <!-- R7 --> <!-- rework: cycle 3 — write-only fallback dropped the boundary for new task/exit events, merging them into an unterminated prior record -->

## Execution Order

- T001 blocks T003 (new fields)
- T002 blocks T003 (exit writer)
- T003 blocks T004
- T005 blocks T006
- T009 runs last
- T010 (added in rework cycle 3) runs after T009; rerun T009's test commands once T010 is done

## Acceptance

### Functional Completeness

- [x] A-001 R1: Closing an active interval appends exactly one `stage-transition` `action: "exit"` event carrying `state`, `duration_s` and (when non-empty) `driver`; enter/re-entry shapes are unchanged
  - The exit writer produced a separate event on a readable unterminated history. With mode 0200 it returned a permission error before writing. An intake advance still reached ready and preserved the prior bytes.
- [x] A-002 R2: `StageMetric` carries `first_started_at` (set once on first activation) and `active_s` (sum of closed-interval durations)
- [x] A-003 R3: The stage-metrics encoder emits the new fields last in the specified order and omits them when empty/zero
- [x] A-004 R4: `fab log task <change> T003 done` appends `{"event":"task","task":"T003","action":"done","ts":…}` and exits 0 with empty stdout
  - The built CLI appended T003 on readable history. With mode 0200 it exited 0 with empty stdout, gave one warning, and preserved the prior dispatch start.
- [x] A-005 R5: `fab-continue.md` Task Execution step 3 instructs running `fab log task <id> <task-id> done` after each tick, and no sibling skill restates it
- [x] A-006 R6: `_cli-fab.md` § fab log (extended) documents `fab log task` and the exit event

### Behavioral Correctness

- [x] A-007 R2: `failed` closes the interval but does not stamp `completed_at`; `started_at`/`completed_at`/`driver` keep latest-pass semantics
- [x] A-008 R2: Reset/skip cascades preserve `first_started_at` and `active_s` together with `iterations`; zero-iteration entries are still deleted

### Scenario Coverage

- [x] A-009 R2: A test drives the R2 rework scenario with a controlled clock and asserts `apply.active_s == 130`, `review.active_s == 90`, `review.iterations == 2`
- [x] A-010 R2: A test shows time spent in `failed` before `start review` is excluded from `active_s`
- [x] A-011 R1: A test shows `advance intake` emits an exit with `state: ready` and the subsequent `finish intake` emits no second exit
- [x] A-012 R1: `TestHistoryShape_IdenticalRegardlessOfDriver` includes exit events and still passes driver-blind
- [x] A-013 R3: A test shows a legacy stage_metrics block round-trips byte-identically and the new fields round-trip

### Edge Cases & Error Handling

- [x] A-014 R1: A stage with empty/unparseable `started_at` still gets an exit event without `duration_s`, and `active_s` is unchanged
- [x] A-015 R1: A history write failure during a transition does not fail the transition
- [x] A-016 R4: Invalid task-id, non-`done` action, or unresolvable change each print one `Warning: fab log task: …` line, append nothing, and exit 0; a wrong arg count exits 2
- [x] A-026 R7: On a write-only history with an unterminated last record, `task`, `exit` and `dispatch` writers append nothing and the existing record is unchanged
  - The mode-0200 writer tests returned a permission error and preserved the original bytes for task, stage exit, and all three dispatch write paths.
- [x] A-027 R7: On a write-only history (empty or newline-terminated), `command`, `confidence`, `review` and `enter`/`re-entry` (incl. `fab log transition`) append exactly one event, as before the change
  - The non-root writer matrix covered command, confidence, review, and re-entry. The CLI matrix covered enter. Each appended one event to empty and newline-terminated write-only histories.
- [x] A-028 R7: On a readable history with an unterminated last record, every writer starts a new line and both records decode
  - All nine readable unterminated-history writer cases preserved the first record and produced a separately decodable second record.

### Code Quality

- [x] A-017 Pattern consistency: New Go code follows the surrounding `internal/log`, `internal/status`, `internal/statusfile` and `cmd/fab/log.go` patterns (appendJSON, best-effort wrapper with extracted run function, flow-map encoding)
- [x] A-018 No unnecessary duplication: Duration computation and interval closing live in one helper; the exit writer reuses `appendJSON`
- [x] A-019 Readability over cleverness: `applyMetricsSideEffect` stays focused (helpers extracted rather than a >50-line god function)
- [x] A-020 No magic strings: the `exit` action, `task` event name and task-id pattern are named constants
- [x] A-021 Canonical source only: skill edits are under `src/kit/skills/`, none under `.agents/skills/` or `.claude/skills/`
- [x] A-022 CLI ⇒ docs + tests: the new `fab log task` subcommand ships with `_cli-fab.md` updates and tests
- [x] A-023 Go changes ship tests: every changed Go package has accompanying test updates
- [x] A-024 No migration needed: no restructuring of existing `.status.yaml`/history data; legacy files remain valid
  - After a refused task append on write-only history, the original unterminated dispatch start was byte-identical. With read access restored, the dispatch end matched its original run token. The legacy statusfile round-trip tests passed.
- [x] A-025 Deployed content cites no fab-kit-only paths: edited `src/kit/**` files reference no `docs/specs/*`, `docs/memory/*`, `docs/site/*`, or `src/go/*`

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant.

## Deferred Findings

- should-fix — `fab/changes/261205-myjj-stage-task-timing-history/plan.md:88` — Scope the first R7 scenario to the attempted exit append, or use intake advance as its example. A finish can also append the next stage's legacy enter event. On write-only history with an unterminated last record, that legacy append can join the prior record even though the exit writer correctly leaves it untouched.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Interval openness is determined by the prior state passed into the side-effect, not by timestamp fields | `completed_at` is done-only and cascades clear `started_at`; every mutator already holds `currentState` | S:70 R:80 A:80 D:70 |
| 2 | Confident | `failed` does not stamp `completed_at` (resolves intake Assumption #6) | Minimal semantic change; the exit event records failure end time | S:60 R:85 A:70 D:60 |
| 3 | Confident | Legacy/empty `started_at` → exit event without `duration_s`, `active_s` unchanged; `first_started_at` set on the next activation when empty | Existing changes predate the fields; no backfill per intake | S:60 R:85 A:75 D:65 |
| 4 | Confident | New fields encode last in the flow map (`…, completed_at, first_started_at, active_s`) | Keeps existing lines' prefix stable and diffs minimal | S:60 R:90 A:80 D:70 |
| 5 | Certain | `fab log transition` CLI is not extended; exits are written only by `internal/status` | Intake scopes exit events to the state machine | S:80 R:90 A:85 D:85 |
| 6 | Confident | A package-level injectable clock in `internal/status` is used for deterministic duration tests | Standard Go testing seam; `applyMetricsSideEffect` currently calls `time.Now()` directly | S:60 R:90 A:80 D:70 |

6 assumptions (1 certain, 5 confident, 0 tentative).
