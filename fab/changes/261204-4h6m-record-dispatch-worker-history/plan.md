# Plan: Record Dispatched Worker Agent and Run Time in History

**Change**: 261204-4h6m-record-dispatch-worker-history
**Intake**: `intake.md`

## Requirements

### History: `dispatch` event

#### R1: `dispatch` event shape
`.history.jsonl` SHALL gain a fifth event type, `"event":"dispatch"`, written as a `start`/`end` pair per worker run. Both events SHALL carry `ts` (RFC3339 UTC, existing `nowISO()`), `event`, `stage`, `action` (`"start"`|`"end"`), `rung` (`"native"`|`"pane"`|`"headless"`), `kind` (`"fresh"`|`"continuation"`|`"restart"`|`"reuse"`), and `cli`/`model`/`effort` — each of `cli`/`model`/`effort` omitted when empty. The `end` event SHALL additionally carry `state` (`"done"`|`"failed"`|`"failed (no-result)"`|`"orphaned"`|`"killed"`) and `duration_s` (integer seconds from the matching start's `ts` to the end's `ts`, never negative — clamp at 0). There SHALL be a single writer for the shape, `log.Dispatch…` in `src/go/fab/internal/log/log.go`, used by both the CLI arms and `fab log dispatch`.

- **GIVEN** a change with an empty `.history.jsonl`
- **WHEN** a start then an end for `apply` (rung pane, kind fresh, cli codex, model gpt-6.2-sol, effort xhigh, state done) are written 1769s apart
- **THEN** two JSON lines are appended matching the intake's example, the end carrying `"state":"done","duration_s":1769`
- **AND** a start written with an empty model has no `model` key

#### R2: End correlation and idempotency
An `end` SHALL pair with the most recent `start` for the same `stage` that has no later `end`. An `end` SHALL be appended only when the latest `dispatch` event for that stage is a `start`; otherwise the write is a no-op (returns a sentinel/false, not an error). The end-writer SHALL accept an explicit end timestamp (for mtime-derived ends) and SHALL compute `duration_s` from the matched start's `ts`. A missing or unreadable `.history.jsonl`, and malformed lines in it, SHALL be tolerated (malformed lines skipped).

- **GIVEN** a start for `review` and no end
- **WHEN** two observers each try to write the end
- **THEN** exactly one `end` line exists
- **AND GIVEN** starts for `apply` and `review` interleaved, **WHEN** an end for `apply` is written, **THEN** it pairs with the `apply` start only
- **AND GIVEN** no open start for `hydrate`, **WHEN** an end is written, **THEN** nothing is appended

#### R3: Best-effort contract
Every dispatch-event write SHALL be telemetry: a failure (no fab root, unresolvable change, unwritable history) SHALL print one `Warning: …` line to stderr and SHALL NOT change the host command's exit code or its stdout.

- **GIVEN** `.history.jsonl` is unwritable
- **WHEN** `fab dispatch status` observes a `done` worker
- **THEN** it prints its normal state on stdout, exits 0, and emits a warning on stderr

### Dispatch: CLI arms write both ends

#### R4: Record carries the run identity
`dispatch.Dispatch` (`src/go/fab/internal/dispatch/dispatch.go`) SHALL gain `cli`, `model`, `effort`, `kind` fields (all `omitempty`). `runDispatchLaunch` SHALL fill `cli`/`model`/`effort` from gig's `answer` and `kind` = `fresh` for `start`/`open`, `restart` for `restart`. `open --reuse-pane` SHALL copy `cli`/`model`/`effort` from the source record and set `kind` = `reuse`. A record written with all four empty SHALL serialize byte-identically to today's.

- **GIVEN** a gig answer `{cli: codex, model: gpt-6.2-sol, effort: xhigh}`
- **WHEN** `fab dispatch start` launches apply
- **THEN** `apply.yaml` carries `cli: codex`, `model: gpt-6.2-sol`, `effort: xhigh`, `kind: fresh`

#### R5: Start events on the CLI arms
- Headless (`start`, and `restart` landing headless): append `start` (rung `headless`, the record's kind) after the launch succeeds and `dispatch.Save` succeeds.
- Pane (`open` fresh, `open --reuse-pane`, `restart` landing pane): append `start` (rung `pane`) at **verified delivery** in `fab dispatch deliver`, not at `open`. `kind` = `continuation` when `deliver` is given `--prompt-file`; otherwise the record's `kind`.
- Before appending a pane `start`, `deliver` SHALL close a still-open prior run for that stage: if the latest dispatch event for the stage is a `start` and the prior attempt had a result file (stashed by `deliver`), append its `end` with state `done` and ts = that result file's mtime (captured before the stash).
- Native refusal paths (`nativeDispatchError`, `paneDispatchError`, any error before launch) SHALL write nothing.

- **GIVEN** a pane apply worker whose `done` was never observed by `wait`/`status`
- **WHEN** the sequencer runs `fab dispatch deliver <change> apply --prompt-file …continuation.md` and delivery verifies
- **THEN** history gains an `end` (state done) for the first run, then a `start` with `kind: continuation`
- **AND GIVEN** `open --reuse-pane apply` for hydrate, **WHEN** `deliver <change> hydrate` verifies, **THEN** the hydrate `start` carries `kind: reuse` and apply's cli/model/effort

#### R6: End events on the CLI arms
`fab dispatch wait`, `fab dispatch status` and `fab dispatch reap` SHALL append an `end` when they observe a terminal state (`done`, `failed`, `failed (no-result)`, `orphaned`) for the stage, subject to R2. `fab dispatch kill` SHALL append an `end` with state `killed` and ts = kill time when the addressed record was `running` before the kill; when it was already terminal it SHALL append the observed terminal state instead (subject to R2). End ts SHALL be: `done` → mtime of `{stage}-result.yaml`; headless `failed`/`failed (no-result)` → mtime of `{stage}.exit`; `orphaned` → observation time; `killed` → kill time. If the mtime read fails, observation time is used. The end event's `rung` is derived from the record's mode; `kind`/`cli`/`model`/`effort` come from the record.

- **GIVEN** a headless review that exited 0 with a result 40s before `wait` returned
- **WHEN** `wait` returns `done`
- **THEN** the end `ts` equals the result file's mtime, not the wait return time
- **AND WHEN** `status` is run afterwards **THEN** no second end is appended

### Native arm: `fab log dispatch`

#### R7: `fab log dispatch` subcommand
`fab log dispatch <change> <stage> <start|end> --rung <rung> --kind <kind> [--cli <cli>] [--model <model>] [--effort <effort>] [--state <state>]` SHALL be added to `src/go/fab/cmd/fab/log.go`. It SHALL always exit 0 given valid cobra usage (arg count), printing `Warning: fab log dispatch: …` on any internal failure — including an action other than `start`/`end`, or `end` without `--state`. `end` SHALL obey R2 (no open start → no-op with a warning).

- **GIVEN** an active change
- **WHEN** `fab log dispatch 4h6m review start --rung native --kind fresh --model claude-opus-5-5 --effort high` then `… end … --state done`
- **THEN** a start/end pair is appended and the command exits 0 both times
- **AND WHEN** run with an unresolvable change **THEN** it warns and exits 0

#### R8: Skill wiring for the native arm
`src/kit/skills/_preamble.md` § Subagent Dispatch SHALL own the rule: on the native branch, wrap every Agent-tool dispatch and every native SendMessage continuation in `fab log dispatch <change> <stage> start …` before and `… end … --state <done|failed>` after, with `--rung native`, `--kind fresh` (dispatch) or `--kind continuation` (SendMessage), and `--cli`/`--model`/`--effort` taken from the surfaced `fab dispatch resolve <stage> -o yaml` (`result.cli`, `result.model`, `result.effort`; empty values omitted); continuations reuse the original worker's values (profile fixity). `--state done` when the Agent call returns a result (a review `verdict: fail` or `status: failure` result is still `done`), `failed` when the Agent call itself errors. The CLI branch SHALL be stated as needing no skill-side call (Go writes both ends). Other dispatch sites (`_pipeline.md`, `fab-continue.md`, `fab-fff.md`, `fab-adopt.md`) SHALL NOT restate the rule; they already point at `_preamble.md` § CLI-Adapter Dispatch / § Worker Continuation.

- **GIVEN** `/fab-fff` on the native rung
- **WHEN** it dispatches review then continues it by SendMessage
- **THEN** history holds a `fresh` pair and a `continuation` pair for `review`

### Reference docs

#### R9: CLI reference partials
`src/kit/skills/_cli-fab.md` § fab log (extended) SHALL list the `dispatch` signature, its always-exit-0 contract, the event shape, and that it is called by skills only for the native arm. `src/kit/skills/_cli-fab-pane.md` § fab dispatch SHALL state which verbs append `start`/`end` events, the end-timestamp sources, and the new record keys `cli`/`model`/`effort`/`kind`. Neither may cite fab-kit-only paths (Constitution V).

- **GIVEN** a reader of `_cli-fab-pane.md`
- **WHEN** they look up `deliver`
- **THEN** they learn it appends the pane `start` event at verified delivery

### Non-Goals

- `fab pr-meta` / `fab change list --show-stats` summaries — separate follow-up change
- Any `.status.yaml`/`stage_metrics` schema change or migration — the change is additive
- Backfilling history for past changes

### Design Decisions

#### Dispatch worker runs are history events, not status fields
**Decision**: Record each worker run as a `dispatch` start/end pair in `.history.jsonl`.
**Why**: One stage has many worker runs (rework, restart, reopened pane); history is append-only and survives reset, restart and archive.
**Rejected**: `stage_metrics` (one slot per stage, cleared on reset); extending `{stage}.yaml` (last-attempt-only, deleted at archive).
*Introduced by*: 261204-4h6m-record-dispatch-worker-history

#### Ends correlate by stage and are written once, by history scan
**Decision**: An `end` pairs with the latest unmatched `start` of its stage and is appended only when the stage's latest dispatch event is a `start`.
**Why**: At most one live worker per (change, stage); several observers (`wait`, `status`, `reap`, `kill`, `deliver`) can see the same end, and scanning history needs no extra state or run token threaded through skills.
**Rejected**: A run token (would have to pass from `fab log dispatch start` to `end` through skill prose); an `end_logged` flag in `{stage}.yaml` (absent on the native arm).
*Introduced by*: 261204-4h6m-record-dispatch-worker-history

#### Pane run time starts at verified delivery and ends at the result file's mtime
**Decision**: Pane `start` is logged by `deliver`; ends use the result/exit file mtime where it exists.
**Why**: Boot, trust walls and readiness gating are not worker run time; observers can lag a finished worker by up to a 300s `wait` peek.
**Rejected**: `open` time (matches `started_at` but includes gate time); observation time (inflates durations).
*Introduced by*: 261204-4h6m-record-dispatch-worker-history

## Tasks

### Phase 1: Setup

- [x] T001 Add `Cli`, `Model`, `Effort`, `Kind` (`yaml:"cli,omitempty"` etc.) to `dispatch.Dispatch` in `src/go/fab/internal/dispatch/dispatch.go`, plus named kind/rung constants (`KindFresh`/`KindContinuation`/`KindRestart`/`KindReuse`, rung strings) — no magic strings; extend the byte-identical headless-record test in `src/go/fab/internal/dispatch/dispatch_test.go` <!-- R4 -->

### Phase 2: Core Implementation

- [x] T002 In `src/go/fab/internal/log/log.go` add the dispatch writer: a `DispatchRun` struct (stage, rung, kind, cli, model, effort), `DispatchStart(changeDir string, run DispatchRun) error` and `DispatchEnd(changeDir string, run DispatchRun, state string, endTS time.Time) (appended bool, err error)` implementing R1's shape and R2's correlation/idempotency (scan `.history.jsonl`, skip malformed lines, clamp `duration_s` ≥ 0), plus a helper reporting whether the stage's latest dispatch event is an open `start`; tests in `src/go/fab/internal/log/log_test.go` <!-- R1 R2 -->
- [x] T003 Add `fab log dispatch` to `src/go/fab/cmd/fab/log.go` (`cobra.ExactArgs(3)`, flags `--rung --kind --cli --model --effort --state`), best-effort always-exit-0 wrapper mirroring `logCommandCmd`; tests in `src/go/fab/cmd/fab/log_test.go` <!-- R7 R3 -->
- [x] T004 Add a best-effort CLI-arm helper in `src/go/fab/cmd/fab/` (e.g. `dispatch_history.go`) that resolves the change dir from the dispatch command's change arg, derives rung from `rec.Mode()`, computes the end ts per R6 (result/exit mtime, else now), and calls `log.DispatchStart`/`DispatchEnd`, printing `Warning: …` to the command's stderr on failure <!-- R3 R6 -->
- [x] T005 In `src/go/fab/cmd/fab/dispatch_start.go` `runDispatchLaunch`: set `rec.Cli/Model/Effort` from `answer` and `rec.Kind` (fresh, or restart when invoked by `restart` — thread the kind via `launchFlags`); after a successful headless launch + Save append the headless `start` <!-- R4 R5 -->
- [x] T006 In `src/go/fab/cmd/fab/dispatch_open.go` `runDispatchReusePane`: copy `Cli/Model/Effort` from the source record and set `Kind: reuse` <!-- R4 R5 -->
- [x] T007 In `src/go/fab/cmd/fab/dispatch_deliver.go`: before stashing, capture whether a prior result exists and its mtime; after verified delivery, close an open prior run (end `done` at that mtime) then append the pane `start` with kind `continuation` when `--prompt-file` was given, else the record's kind; nothing on failed delivery <!-- R5 -->
- [x] T008 Append observed terminal ends in `src/go/fab/cmd/fab/dispatch_wait.go`, `dispatch_status.go`, `dispatch_reap.go`; in `dispatch_kill.go` append `killed` (kill time) when the record was running, else the observed terminal state <!-- R6 -->

### Phase 3: Integration & Edge Cases

- [x] T009 Go tests in `src/go/fab/cmd/fab/` for the CLI arms: start/open-reuse/restart record identity fields; headless `start` event; deliver start kinds (fresh, continuation, reuse) and the prior-run close; wait→status emits exactly one end; end ts = result mtime; kill `killed` vs already-terminal; refusal paths write nothing; history write failure leaves exit code and stdout unchanged (extend the existing `dispatch_*_test.go` files and their fakes) <!-- R3 R4 R5 R6 -->
- [x] T010 Wire the native arm in `src/kit/skills/_preamble.md` § Subagent Dispatch (CLI-Adapter Dispatch native branch + Worker Continuation native SendMessage): own the `fab log dispatch` wrap rule per R8; confirm `_pipeline.md`, `fab-continue.md`, `fab-fff.md`, `fab-adopt.md` only point (no restatement) <!-- R8 -->

### Phase 4: Polish

- [x] T011 [P] Update `src/kit/skills/_cli-fab.md` § fab log (extended) for `fab log dispatch` and the event shape <!-- R9 -->
- [x] T012 [P] Update `src/kit/skills/_cli-fab-pane.md` § fab dispatch (record keys, which verbs write start/end, end-ts sources) <!-- R9 -->
- [x] T013 Run `go test ./...` scoped to `src/go/fab/internal/log`, `src/go/fab/internal/dispatch`, `src/go/fab/cmd/fab` (including the deployed-content citation guard and help-dump tests in `src/go/fab-kit` if they cover `_cli-*.md`), fix failures, and `gofmt` <!-- R1 R9 -->

## Execution Order

- T001 and T002 block T004–T008
- T004 blocks T005–T008
- T009 follows T005–T008; T010–T012 are independent of the Go tasks

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `log.DispatchStart`/`DispatchEnd` write the `dispatch` event with all fields, omitting empty cli/model/effort, end carrying `state` and `duration_s`
- [ ] A-002 R2: An end pairs with the latest open start of its stage; a second end and an end with no open start append nothing
- [ ] A-003 R3: Every dispatch-event write failure produces only a stderr warning; exit codes and stdout of `fab dispatch` verbs and `fab log dispatch` are unchanged
- [ ] A-004 R4: Dispatch records carry `cli`/`model`/`effort`/`kind`; reuse copies the source's identity with kind `reuse`; an all-empty record is byte-identical to before
- [ ] A-005 R5: Headless launches log `start` at launch; pane runs log `start` only at verified delivery with the right kind; deliver closes an unobserved prior run first
- [ ] A-006 R6: wait/status/reap log the observed terminal end once; kill logs `killed` for a running worker; end ts follows the mtime rules
- [ ] A-007 R7: `fab log dispatch` exists with the specified signature and always exits 0 given valid arg count
- [ ] A-008 R8: `_preamble.md` owns the native `fab log dispatch` wrap rule for Agent dispatch and SendMessage continuation; no other skill restates it
- [ ] A-009 R9: `_cli-fab.md` and `_cli-fab-pane.md` document the new subcommand, events, and record keys

### Scenario Coverage

- [ ] A-010 R2: A test covers two observers producing exactly one end and interleaved stages pairing correctly
- [ ] A-011 R5: A test covers deliver `--prompt-file` producing end(done)+start(continuation) for an unobserved prior run
- [ ] A-012 R6: A test covers end ts = result-file mtime after `wait` returns `done`

### Edge Cases & Error Handling

- [ ] A-013 R2: Malformed `.history.jsonl` lines are skipped, not fatal; negative durations clamp to 0
- [ ] A-014 R5: Native/pane refusal paths and failed deliveries append no dispatch event
- [ ] A-015 R6: An mtime read failure falls back to observation time

### Code Quality

- [ ] A-016 Pattern consistency: New Go code follows `internal/log` and `cmd/fab/dispatch_*` patterns (map-based entries, `appendJSON`, best-effort wrapper shape of `logCommandCmd`)
- [ ] A-017 No unnecessary duplication: one shared writer in `internal/log` and one CLI-arm helper; no per-verb copies of the end-ts logic
- [ ] A-018 Readability over cleverness: helpers stay small; no god functions (>50 lines) added to dispatch verbs
- [ ] A-019 No magic strings: kinds, rungs, and event names are named constants
- [ ] A-020 CLI ⇒ docs + tests: the new subcommand and changed record are documented in `_cli-fab.md`/`_cli-fab-pane.md` and covered by Go tests
- [ ] A-021 Canonical source only: skill edits are under `src/kit/skills/`, none under `.agents/` or `.claude/`
- [ ] A-022 Deployed content cites no fab-kit-only paths (`docs/memory`, `docs/specs`, `src/go`)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Pane continuation kind is keyed on `deliver --prompt-file` presence; plain deliver uses the record's kind | `--prompt-file` is documented as the same-stage rework continuation path; reuse/fresh deliveries use the stage's own prompt | S:60 R:85 A:75 D:65 |
| 2 | Confident | `kill` logs `killed` only for a running record, otherwise the observed terminal state | A done worker that is later killed was not killed mid-run | S:55 R:85 A:75 D:65 |
| 3 | Confident | `deliver` closes an unobserved prior run with state `done` at the stashed result's mtime | Continuation requires a prior `done`; otherwise the new start would leave the previous one open forever | S:55 R:80 A:75 D:65 |
| 4 | Confident | Restart kind threads through `launchFlags`; restart re-asks gig so its cli/model/effort are fresh | `restart` already shares `runDispatchLaunch` | S:60 R:85 A:80 D:70 |
| 5 | Certain | `duration_s` clamps at 0 and malformed history lines are skipped | Clock skew/hand edits must not break telemetry | S:60 R:90 A:90 D:85 |

5 assumptions (1 certain, 4 confident, 0 tentative).
