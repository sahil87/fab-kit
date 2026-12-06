# Plan: Pane Mechanics Through rk mux

**Change**: 261206-lx0f-pane-mechanics-via-rk-mux
**Intake**: `intake.md`

## Requirements

All Go paths are under `src/go/fab/`. The rk JSON documents each requirement refers to are reproduced in `intake.md` § What Changes § 1; use them as test fixtures.

### Runtime: rk seam

#### R1: One rk seam with a cached capability probe
`internal/pane` MUST expose one seam for every rk call fab makes for pane mechanics (`mux await --ready`, `mux send`, `mux capture`, `mux kill`). Each call MUST pass `-L <server>` when the server is non-empty. The seam MUST report rk's capability as one of three named values — available, not found, too old — where "available" means `rk` is on PATH and `rk mux send --help` contains the token `draft_present`. The answer MUST be computed at most once per process and MUST be stubbable in tests without a live rk or tmux.

- **GIVEN** `rk` is on PATH and its `mux send --help` lacks `draft_present`
- **WHEN** the capability is read twice in one process
- **THEN** the answer is "too old" both times and the help command ran once.

### Runtime: readiness

#### R2: `fab dispatch ready` classifies through `rk mux await --ready`
While the pane's foreground command is a shell, the probe MUST report `booting` with a snippet and MUST NOT call rk. Otherwise it MUST call `rk mux await --ready <pane> [-L s] --timeout 20 --json` once and map the result: `ready` → `ready`; `parked` → `parked`; `settled` → `parked`; `running` → `booting`; a failure with `reason: gone` → the existing dead-pane error; a failure with `reason: draft_present` → `parked`; `narrow` → an error naming the observed geometry, rk's 80x20 floor and the remedy; any other failure or unparsable output → an error carrying rk's message. Every non-`ready` classification MUST carry a snippet rendered by `pane.Snippet` from an `rk mux capture --raw` read. The report words, their exit code 0, and the `pane:` / `server:` / `--- last 20 lines ---` report form MUST stay as they are. fab MUST NOT type a sentinel, press a key, or fall back to another classifier.

- **GIVEN** a pane whose foreground command is `claude` and rk reports `settled`
- **WHEN** `fab dispatch ready` runs
- **THEN** it prints `parked`, the pane, and the snippet, and exits 0.

- **GIVEN** rk reports `narrow` with detail `62x40`
- **WHEN** `fab dispatch ready` runs
- **THEN** it exits non-zero and the message names `62x40`, the 80x20 floor, and `dispatch.min_cols` / `dispatch.min_rows`.

### Runtime: delivery

#### R3: `fab dispatch deliver` submits through one `rk mux send`
After the existing guards, delivery MUST refuse with `pane is booting, not ready` while the foreground command is a shell. It MUST then save the record with `Delivered=true` and the new run token BEFORE calling `rk mux send <pane> [-L s] --force --json "<pointer>"` exactly once. fab MUST NOT retry.

- **GIVEN** a ready pane and an rk that reports `delivered`
- **WHEN** `fab dispatch deliver` runs
- **THEN** the record is delivered, history records the start, and stdout is `delivered <id>/<stage> (pane %N, prompt <path>)`.

#### R4: The record is settled from rk's receipt
On `submit_unverified` the record MUST stay delivered, the stashed result and exit files MUST NOT be restored, and the command MUST exit non-zero with rk's message, the snippet, and a line saying the prompt may have been submitted and the pane must be inspected before any resend. On every other failure (`draft_present`, `composer_unrecognized`, `composer_changed`, `probe_failure`, `staged_send_failure`, an rk exec error, unparsable output) the prior record and the stashed files MUST be restored and the command MUST exit non-zero with rk's message, the `reason` when present, and the snippet when capturable. For `composer_changed` and `staged_send_failure` the message MUST add that the pointer may still be staged in the input. A send that fab's own deadline kills (added in review cycle 1) MUST be settled like `submit_unverified`: Enter may have been sent, so the record stays delivered.

- **GIVEN** rk reports `submit_unverified`
- **WHEN** `fab dispatch deliver` returns
- **THEN** `fab dispatch status` reads `running`, a second `deliver` is refused by the mid-stage guard, and the previous result file is absent.

- **GIVEN** rk reports `draft_present`
- **WHEN** `fab dispatch deliver` returns
- **THEN** the record and the previous result file are exactly as before the call.

### Runtime: capture and kill

#### R5: Capture and kill go through rk
`pane.Capture` MUST read through `rk mux capture <pane> [-L s] --raw -l <n>`. `pane.KillPane` MUST kill through `rk mux kill <pane> [-L s] --force --json`, and a pane that is already gone MUST remain a successful no-op. `fab dispatch logs` for a pane dispatch MUST name `rk mux capture [-L <server>] <pane>` as the way to read the worker.

- **GIVEN** a done pane dispatch whose pane was closed by hand
- **WHEN** `fab dispatch reap` runs
- **THEN** it reports the pane already gone and exits 0.

### Runtime: mode selection

#### R6: The pane rung requires a capable rk
`dispatch.SelectMode` MUST stay a pure function and take rk's capability as a caller-supplied value. In automatic selection with a pane preference, when tmux is available and a start command exists but rk is not available, the pane rung MUST be skipped with the descent reason `pane unavailable: rk not found` or `pane unavailable: rk too old (rk mux send lacks draft_present)`, and selection MUST continue to native, then headless. An explicit pane request (`fab dispatch open`, `restart --pane`, `--server`) MUST fail before any state write with a message naming the cause and the remedy. `fab dispatch ready`, `deliver`, `kill` and `reap` against an existing pane record MUST fail with the same cause-and-remedy message when rk is not available.

- **GIVEN** `dispatch.mode: pane`, tmux available, a native-capable CLI, and no `rk` on PATH
- **WHEN** `fab dispatch resolve apply -o yaml` runs
- **THEN** no `dispatch` key is printed (native resolves).

- **GIVEN** the same environment and a CLI without native capability
- **WHEN** `fab dispatch resolve apply -o yaml` runs
- **THEN** `dispatch.rung` is `headless` and `dispatch.reason` contains `pane unavailable: rk not found`.

### CLI: removed verbs

#### R7: The five pane verbs are removed and leave pointers
`fab pane ready`, `fab pane deliver`, `fab pane capture`, `fab pane kill` and `fab pane process` MUST be removed. Each name MUST stay registered as a hidden stub that accepts any argv, exits 2, and names its `rk mux` replacement. The stubs MUST be absent from `fab pane --help` and the help dump. `fab pane` MUST keep `map` and `open`.

- **GIVEN** a script that runs `fab pane capture %5 --raw -l 20`
- **WHEN** it runs
- **THEN** it exits 2 and stderr names `rk mux capture <pane>`.

#### R8: No typed-input or process-tree code remains in fab
The raw readiness arm, typed delivery, the tmux `send-keys` senders, the copy-mode guard that served them, the fail-open fallback machinery and the process-tree code MUST be deleted, along with every symbol they leave without a caller. Pane spawn, `ServerReachable`, `PaneAlive`, the pane-PID identity reads, `ProbeGeometry`, `pane map` and the agent-state option reads MUST stay.

- **GIVEN** the finished tree
- **WHEN** `grep -rn "send-keys" src/go/fab --include='*.go'` runs over non-test files
- **THEN** it finds no call that types into a pane.

### Kit and docs

#### R9: Kit skills, spec, migration and evidence describe the single arm
The CLI reference `src/kit/skills/_cli-fab-pane.md` and the skills `_dispatch.md`, `_cli-agents.md`, `_cli-external.md` (and `_cli-fab.md` where it lists pane verbs) MUST describe the surface as built: the removed verbs, the rk-only readiness and delivery, the new failure reports, the descent reasons, and `rk mux send --key` / `rk mux send` in place of raw `tmux send-keys` for the pre-delivery judgment rounds. `docs/specs/harness-adapters.md` MUST state the single-arm rule and the native fallback. A migration note under `src/kit/migrations/` MUST tell an upgrading project what was removed and what pane dispatch now needs. A `docs/demos/*.demo` MUST exercise the removed-verb stubs and `fab dispatch resolve` without a capable rk. Deployed kit content MUST NOT cite fab-kit-only paths (Constitution V).

- **GIVEN** the finished tree
- **WHEN** the kit skills are searched for `fab pane ready`, `fab pane deliver`, `fab pane capture`, `fab pane kill`, `fab pane process` and `send-keys`
- **THEN** the only matches are the removed-verb notes and historical migration files.

### Non-Goals

- Any change in the hexokit repo.
- `fab pane map` and pane spawn.
- Renaming `rk` to `xk` in fab or the kit.
- A new dispatch state or record field.
- Changing the `dispatch.min_cols` / `dispatch.min_rows` defaults.
- Hydrate-owned memory files under `docs/memory/` (the hydrate stage writes them).

### Design Decisions

#### Delivered-before-send replaces the BeforeSubmit hook
**Decision**: Save `Delivered=true` before the single `rk mux send` call and settle from the receipt; keep it on `submit_unverified`, roll back otherwise.
**Why**: One rk call has no hook point between echo and Enter. The flag already means "maybe delivered" in today's window between `BeforeSubmit` and Enter, so status words and the mid-stage guard need no change, and a crash can never lead to a blind second send.
**Rejected**: A new `delivering` state (changes the byte-stable status contract for no extra safety).
*Introduced by*: 261206-lx0f-pane-mechanics-via-rk-mux

#### The takeover precondition stays a fab-side tmux read
**Decision**: Keep reading `#{pane_current_command}` in fab ahead of the rk call.
**Why**: rk reports a shell and a walled agent alike as `settled`; fab needs the difference to answer `booting` or `parked`. `rk mux process --json` has no foreground-command field.
**Rejected**: Deriving it from the rk process tree's `has_agent` (misses any CLI outside rk's agent registry).
*Introduced by*: 261206-lx0f-pane-mechanics-via-rk-mux

#### No fab-side delivery retry
**Decision**: One `rk mux send` per `fab dispatch deliver`.
**Why**: rk's engine has its own bounded recovery, and its contract forbids resending after an unverified submit without inspection.
**Rejected**: Keeping the one retry for the non-submitted reasons (a second blind paste on top of a possibly staged pointer).
*Introduced by*: 261206-lx0f-pane-mechanics-via-rk-mux

### Deprecated Requirements

#### Two-arm readiness gate with a raw-tmux fallback
**Reason**: All typing into panes lives in rk; the raw arm repeated defects that rk fixed.
**Migration**: `rk mux await --ready`; pane dispatch descends to native when rk is not capable.

#### `fab pane ready | deliver | capture | kill | process`
**Reason**: Duplicates of `rk mux` verbs.
**Migration**: `rk mux await --ready | send | capture | kill | process`.

## Tasks

### Phase 1: Setup

- [x] T001 Add the rk seam in `internal/pane` (rewrite `gate_rk.go`; a new file is fine): a stubbable runner, argv builders with `-L`, typed parsing of the await and send JSON envelopes, the three-valued capability with the `draft_present` help-token probe cached once per process, and one cause-and-remedy error for a missing or too-old rk. Table tests in `internal/pane/gate_rk_test.go` using the intake's JSON documents. <!-- R1 --> <!-- rework: review cycle 1 — bound every rk call with a named deadline (RunCmdContext) and derive dispatchRecordLockTimeout from it; RKAvailability.Err must not suggest --headless to verbs that lack it; fold the duplicated stderr-fallback block in runRKMuxJSON -->

### Phase 2: Core Implementation

- [x] T002 Rewrite `Gate.Probe` in `internal/pane/gate.go` to the single arm (shell precondition, one await call, the R2 mapping, the `narrow` error, snippets through `Capture` + `Snippet`). Rewrite `internal/pane/gate_test.go` for the mapping table. <!-- R2 -->
- [x] T003 Replace `Gate.Deliver` in `internal/pane/gate.go` with a single-send delivery that returns a typed outcome (delivered, unverified, not submitted with reason, error) plus a snippet; remove `BeforeSubmit`, the retry loop and the echo/busy checks. Tests for every receipt reason. <!-- R3 -->
- [x] T004 Rewire `cmd/fab/dispatch_deliver.go` (`verifyPaneDelivery`, `restorePaneDelivery`, `runDispatchDeliver`) to save the delivered record before the send and settle it per R4, including the `submit_unverified` branch that keeps the record and drops the stash. Update `cmd/fab/dispatch_deliver_test.go`. <!-- R4 --> <!-- rework: review cycle 1 — on submit_unverified, record the prior run's end from the stashed result and the new run's start before dropping the stash, so .history.jsonl stays paired; rename verifyPaneDelivery to say what it does -->
- [x] T005 Reimplement `pane.Capture` and `pane.KillPane` over rk (`internal/pane/pane.go`, `internal/pane/create.go`), keep the missing-pane no-op, and change `paneCaptureHint` in `cmd/fab/dispatch_logs.go`. Update `dispatch_kill_test.go`, `dispatch_reap_test.go`, `dispatch_logs_test.go` and the affected `internal/pane` tests. <!-- R5 -->
- [x] T006 Add the rk capability input to `dispatch.SelectMode` (`internal/dispatch/pane_mode.go`) with the two descent reasons; supply it from `launchFlags.resolveMode` (`cmd/fab/dispatch_start.go`) and `dispatchResolutionFor` (`cmd/fab/resolution.go`); hard-error in `validatePane` for explicit pane; guard `ready`, `deliver`, `kill`, `reap` on an existing pane record. Update `internal/dispatch/dispatch_test.go` and the `cmd/fab` dispatch tests (`dispatch_open_test.go`, `dispatch_restart_test.go`, `dispatch_resolve_test.go`, `dispatch_start_test.go`, `dispatch_ready_test.go`). <!-- R6 --> <!-- rework: review cycle 1 — one shared helper for the lazy pane-rung rk probe (cmd/fab/resolution.go automaticPaneRK and internal/setupcheck/probes.go duplicate it) -->

### Phase 3: Integration & Edge Cases

- [x] T007 Remove the five verbs: delete `cmd/fab/pane_ready.go`, `pane_deliver.go`, `pane_capture.go`, `pane_kill.go`, `pane_process.go`, `pane_process_linux.go`, `pane_process_darwin.go` and their tests; register five hidden stubs with `removedStub` (a new `cmd/fab/removed_pane.go` + test, wired in `cmd/fab/pane.go`); trim `pane_exitcode_test.go`; fix the `fab pane` Long text, `pane open` help, `dispatch ready` / `deliver` Long text, and any help-dump golden. <!-- R7 -->
- [x] T008 Delete dead code in `internal/pane` (`gate.go`, `gate_rk.go`, `pane.go`) and anywhere else the removal leaves a symbol without a caller; refresh the package and file comments that describe two arms or `fab pane` primitives (`internal/dispatch/pane_mode.go`, `cmd/fab/dispatch_ready.go`, `cmd/fab/dispatch_open.go`, `internal/log/log.go`). Run `go vet ./...` and `just test`. <!-- R8 -->

### Phase 4: Polish

- [x] T009 Rewrite `src/kit/skills/_cli-fab-pane.md` for the built surface (contents list, `fab pane` intro, § open, removed sections, `fab dispatch` § ready / deliver / kill / reap / logs / open / start / resolve). <!-- R9 -->
- [x] T010 Update `src/kit/skills/_dispatch.md` (readiness gate, judgment rounds via `rk mux send`, stall guard, peek command, the unverified-delivery branch), `_cli-agents.md`, `_cli-external.md`, `_cli-fab.md`; sweep `src/go/fab/cmd/fab/skill.md` and `docs/site/skill.md`. Run the deployed-content citation guard test. <!-- R9 -->
- [x] T011 Amend `docs/specs/harness-adapters.md` to the single-arm rule and native fallback; add the migration note `src/kit/migrations/2.33.5-to-2.34.0.md` (no data change; removed verbs, the rk requirement, how to check). <!-- R9 --> <!-- rework: review cycle 1 — the migration note needs a ## Pre-check section like every other migration -->
- [x] T012 Add `docs/demos/pane-rk-delegation.demo` (removed-verb stubs; `fab dispatch resolve apply` with no capable rk on PATH) and check the CLI-surface change against `shll standards`. <!-- R9 --> <!-- rework: review cycle 1 — the demo must show the descent reason: resolve with a CLI that has no native capability so the headless rung prints 'pane unavailable: rk …' -->

## Execution Order

- T001 blocks T002, T003, T005 and T006.
- T003 blocks T004.
- T007 and T008 follow T002–T006 (the verbs' code is the last caller of several helpers).
- T009–T012 follow the Go work so the docs describe what was built.

## Acceptance

### Functional Completeness

- [x] A-001 R1: Every rk call for pane mechanics goes through one seam in `internal/pane`, passes `-L` for a named server, and the capability is cached and stubbable.
- [x] A-002 R2: `fab dispatch ready` returns the mapped word for each rk report and types nothing.
- [x] A-003 R3: `fab dispatch deliver` makes one `rk mux send --force --json` call after saving the delivered record, with no retry.
- [x] A-004 R4: The record and stash are settled per receipt: kept on `submit_unverified`, restored on every other failure. <!-- re-verified after review cycle 1: a send that hits fab's deadline (`context.DeadlineExceeded` or `exec.ErrWaitDelay`) has no trustworthy receipt and is now kept like `submit_unverified`, as the sequencer's rework directed. Every receipt failure and every exec error without a timeout still restores (`TestDeliver`, `TestDispatchDeliver_FailedContinuationStaysRecoverable`) -->
- [x] A-005 R5: Capture and kill run through rk; an already-gone pane is a successful no-op for kill and reap; `dispatch logs` names `rk mux capture`.
- [x] A-006 R6: The pane rung is skipped with the named reason when rk is missing or too old, and explicit pane requests fail before any state write.
- [x] A-007 R7: The five verbs are gone and each stub exits 2 with its `rk mux` pointer; `fab pane --help` lists only `map` and `open`.
- [x] A-008 R9: The CLI reference, the dispatch skill, the spec, the migration note and the demo exist and match the built surface.

### Behavioral Correctness

- [x] A-009 R2: A shell-foreground pane reports `booting` and rk is not invoked. <!-- verified: `rk mux await` is never called on a shell foreground (`TestProbe` "shell" case); the only rk call is the read-only `rk mux capture --raw` that R2's snippet clause requires -->
- [x] A-010 R2: `settled` on a non-shell pane and a `draft_present` readiness failure both report `parked` with a snippet.
- [x] A-011 R4: After `submit_unverified`, status reads `running` and a second deliver is refused by the mid-stage guard.

### Removal Verification

- [x] A-012 R8: No non-test Go file under `src/go/fab` types into a pane with `send-keys`, and the sentinel, echo-count, retry and fail-open code is gone.
- [x] A-013 R8: The process-tree code (Linux and macOS) is deleted and nothing references it.
- [x] A-014 R8: No exported symbol in `internal/pane` is left without a caller by this change. <!-- verified with one exception: `ReadAgentStateOption` lost its last production caller (`ResolvePaneContext`). It is kept under R8's "the agent-state option reads MUST stay" clause and listed under Deletion Candidates -->

### Scenario Coverage

- [x] A-015 R6: `fab dispatch resolve` descends to native (no `dispatch` key) or to headless with the rk reason, covered by tests.
- [x] A-016 R7: A removed verb invoked with arbitrary flags reaches the pointer message, covered by a test.

### Edge Cases & Error Handling

- [x] A-017 R2: `narrow` is an error naming the geometry, the floor and the config keys; unparsable rk output is an error and never a classification.
- [x] A-018 R4: `composer_changed` and `staged_send_failure` say the pointer may still be staged; an rk exec error restores the prior record.
- [x] A-019 R6: `ready`, `deliver`, `kill` and `reap` on an existing pane record fail with the cause-and-remedy message when rk is not available.

### Code Quality

- [x] A-020 Pattern consistency: New code follows the package's seams (stubbable runner vars, pure decision functions, named constants for report words and reasons).
- [x] A-021 No unnecessary duplication: One argv builder and one envelope parser serve every rk call; `removedStub` is reused.
- [x] A-022 No god functions: no new function over 50 lines without a clear reason.
- [x] A-023 No magic strings: rk report words, reasons, the probe token and the timeout are named constants.
- [x] A-024 CLI reference and tests updated with the command changes (`_cli-fab-pane.md`), per the constitution.
- [x] A-025 Deployed kit content cites no fab-kit-only path; the citation guard test passes.
- [x] A-026 Sibling sweep: the old phrases (`fab pane ready`, `fab pane deliver`, `fab pane capture`, `fab pane kill`, `fab pane process`, `raw-tmux`, `FAB-READY-PROBE`) are swept across `src/` and `docs/specs/`.

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- Develop and test against stubs. A binary of the hexokit PR head is not required for `just test`; the installed `rk` (v3.28.1) reads as "too old" by design.

## Deletion Candidates

- `src/go/fab/internal/pane/pane.go:460` `ReadAgentStateOption` — its only production caller, `ResolvePaneContext`, was deleted with `fab pane capture`. Only `TestReadAgentStateOption_Integration` and `TestMapAgentState_Integration` still call it, because `pane map` reads the option through list-panes format fields.
- `src/go/fab/internal/pane/pane.go:270` `ListPanePIDs` (with `panePIDsRunner`, `parsePanePIDLines`, `listPanePIDsTimeout`) — no production caller. Its doc comment, edited in this diff, still describes the removed operator tick.
- `src/go/fab/cmd/fab/pane_map.go:84` `paneEntry.hasAgent` comment — "the tick walks the process tree" refers to process-tree code this change deleted. The field is copied between structs but never used in a decision.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The migration file is named `2.33.5-to-2.34.0.md` | `src/kit/VERSION` is 2.33.5 and the latest migration targets a minor; removing CLI verbs warrants a minor | S:55 R:90 A:75 D:70 |
| 2 | Confident | The `narrow` error text names both remedies (widen the pane; set the config floor to 80 / 20) | Intake Assumption 11 keeps the defaults; the message gives the user the knob | S:60 R:90 A:75 D:70 |
| 3 | Confident | Hydrate-owned memory is left to the hydrate stage | The pipeline's hydrate stage writes `docs/memory/` | S:80 R:90 A:90 D:85 |
| 4 | Confident | A missing-pane kill is detected from rk's `can't find pane` message, behind the callers' existing identity-checked liveness read | rk gives no `reason` for it at the PR head; the liveness read already makes the kill path a no-op in the common case | S:60 R:80 A:75 D:65 |

4 assumptions (0 certain, 4 confident, 0 tentative).
