# Plan: Hydrate Runs in the Apply Worker

**Change**: 261204-czgr-hydrate-in-apply-worker
**Intake**: `intake.md`

## Requirements

Line refs in `intake.md` were verified against `main` at `0b9452fb`. Re-verify before editing. Edit `src/kit/skills/*.md` only; `.agents/skills/` and `.claude/skills/` are deployed copies from the pinned kit and predate the current source.

### Dispatch CLI: `fab dispatch open --reuse-pane`

#### R1: `--reuse-pane <from-stage>` writes a stage record for an existing pane and spawns nothing
`fab dispatch open <change> <stage> --reuse-pane <from-stage>` SHALL write `.fab-dispatch/{id}/{stage}.yaml` carrying the same `pane`, `window`, `server` and `pane_pid` as `{from-stage}.yaml`, with `delivered` unset, the source record's `spawn_cmd`, and a fresh `started_at`. It SHALL persist the stdin prompt as `{stage}-prompt.md` and clear a completed prior attempt's `{stage}.exit`, `{stage}-result.yaml` and `{stage}.log`. It MUST NOT query gig, run the mode ladder, or create a tmux pane or window. On success it SHALL print `opened <id>/<stage> (pane %N, reusing <id>/<from-stage>)`.

- **GIVEN** an `apply` pane record whose `apply-result.yaml` exists and whose pane is alive
- **WHEN** `fab dispatch open <change> hydrate --reuse-pane apply` runs with a prompt on stdin
- **THEN** `hydrate.yaml` names the same pane, window, server and pane pid with no `delivered` key
- **AND** `hydrate-prompt.md` holds the stdin bytes and no new tmux pane exists

#### R2: `--reuse-pane` refuses every case where the source pane cannot take over, and names the fallback
The command SHALL exit non-zero, write nothing (no record, no prompt file, no stale-file clearing), and name plain `fab dispatch open <change> <stage>` as the fallback when: the source record is missing; the source record is headless; the source's derived state is not `done`; the source pane is dead or restart-aliased (`pane_pid` mismatch); the target `<stage>` record is still running; `<from-stage>` equals `<stage>`; or either stage name is unknown. `--reuse-pane` combined with `--server` SHALL be a usage error (the socket comes from the source record).

- **GIVEN** an `apply` record with `pid`/`pgid` and no `pane`
- **WHEN** `fab dispatch open <change> hydrate --reuse-pane apply` runs
- **THEN** it exits non-zero with a message naming the headless source and `fab dispatch open <change> hydrate`
- **AND** no `hydrate.yaml` or `hydrate-prompt.md` is created

- **GIVEN** an `apply` pane record with a result file whose recorded `pane_pid` no longer matches the pane's shell pid
- **WHEN** the same command runs
- **THEN** it refuses as a dead pane and writes nothing

#### R3: The reuse decision is a pure function; the reap guard is unchanged
The accept/refuse decision SHALL live in `src/go/fab/internal/dispatch` as a pure, table-tested function following the `DecideReap` precedent. `DecideReap` and `fab dispatch reap`'s behaviour MUST NOT change.

- **GIVEN** the reuse decision function
- **WHEN** it is called with each combination of source-found, source-mode, source-state, pane-alive and target-running inputs
- **THEN** it returns exactly one verdict per combination and only the all-good combination accepts

#### R4: Existing verbs work on the reused record with no further change
After a successful reuse, `fab dispatch status <change> <stage>` SHALL read `running`; once `{stage}-result.yaml` exists it SHALL read `done`; `fab dispatch reap <change> <stage>` SHALL kill the shared pane; and a later `fab dispatch reap <change> <from-stage>` SHALL report the pane already gone and exit 0.

- **GIVEN** `hydrate.yaml` written by `--reuse-pane apply` and a `hydrate-result.yaml` on disk
- **WHEN** `fab dispatch reap <change> hydrate` runs, then `fab dispatch reap <change> apply`
- **THEN** the first kills the pane and the second prints the already-gone report with exit 0

#### R5: The CLI reference and `--help` document the flag
`src/kit/skills/_cli-fab-pane.md` § open SHALL carry the new signature, the flag's behaviour, its refusals, and its output form, and SHALL state that two records can name one pane after a reuse (so `reap`/`kill` on either reaches the same pane). The command's `--help` (`Use`, `Long`, `Example`, flag description) SHALL describe the flag.

- **GIVEN** the built binary
- **WHEN** `fab dispatch open --help` runs
- **THEN** the output lists `--reuse-pane` with a description and an example

### Pipeline skills: hydrate hand-off

#### R6: Apply's deferred reap moves to "hydrate done" and one pane is reaped once
`_preamble.md` § CLI-Adapter Dispatch step 3 SHALL defer the apply pane's reap until hydrate is done or the run stops or escalates for good. When hydrate reused the apply pane, reaping the `hydrate` record at its done-read SHALL satisfy apply's deferred reap, and the sequencer MUST NOT reap the `apply` record while hydrate occupies the pane. The arm gate stays. The "next sequencer takes any deferred reap still due" rule SHALL distinguish the two moments: review's on advancing past review; apply's when hydrate finishes, or before a sequencer that will not continue the apply worker (manual `/fab-continue`) launches hydrate fresh.

- **GIVEN** a full-lane pane-arm run whose review just passed
- **WHEN** the sequencer follows Worker release
- **THEN** it reaps the review pane only and the apply pane stays open for hydrate

#### R7: Worker Continuation covers hydrate in the apply worker, with a fresh-dispatch fallback
`_preamble.md` § Worker Continuation SHALL state that apply's continuation covers its rework cycles and hydrate (full lane of an auto-rework-capable driver), and SHALL add:
- a hydrate continuation prompt rule: run `/fab-continue` Hydrate Behavior for the change; re-read `plan.md` and every memory file it will edit from disk; carry Dispatch-Prompt Obligations 1 and 3 and the block contract;
- the pane mechanism: `fab dispatch open <change> hydrate --reuse-pane apply` with the hand-off prompt on stdin, then `fab dispatch deliver <change> hydrate`, with no `ready` loop and no judgment rounds;
- that the pane hand-off prompt is persisted as `hydrate-prompt.md` and therefore carries the full Dispatch-Prompt Obligations plus the continuation instructions, so `fab dispatch restart` of an orphaned hydrate hands a cold worker a complete prompt;
- profile fixity: hydrate inherits the apply worker's profile, `fab dispatch resolve hydrate -o yaml` runs only on a fresh dispatch, and apply and hydrate share the gig role `worker`;
- that a `--reuse-pane` refusal or a failed send or delivery is the unreachable signal, not a pipeline failure, and falls back to a fresh hydrate dispatch;
- the fallback sequence when reuse created the `hydrate` record but delivery failed: `fab dispatch kill <change> hydrate`, then the ordinary fresh dispatch.
The pane readiness gate's judgment-round carve-out SHALL say it does not apply to a reused pane, which holds stage context. Ship and review-pr still always dispatch fresh; manual `/fab-continue` names and continues no worker; headless stays non-resumable.

- **GIVEN** a full-lane native-arm run with a live `apply-{id}` handle after review passed
- **WHEN** the sequencer reaches hydrate
- **THEN** it sends the hydrate continuation to `apply-{id}` without running `fab dispatch resolve hydrate`

- **GIVEN** a resumed sequencer session with no `apply-{id}` handle and no pane record
- **WHEN** it reaches hydrate
- **THEN** it dispatches a fresh hydrate worker with the full obligations

#### R8: `_pipeline.md` wires resume-first hydrate and the new release moment
`_pipeline.md` Step 3 SHALL, in the FULL lane, try the apply worker first by the arm apply landed on (native handle, or pane record) and fall back to the Stage Dispatch Procedure for `hydrate`; the LIGHT lane stays inline. **Worker release** SHALL release the review worker at review pass, exhaustion or a final stop, and the apply worker after hydrate finishes or at a final stop. Boundary replay with `progress.review: done` and hydrate not done SHALL release only the review worker. No sentence in `_pipeline.md` (including its frontmatter `description`, the Stage Dispatch Procedure and § Light Lane) may still say hydrate always dispatches a fresh worker. Step 3 SHALL say `/fab-adopt` runs the FULL branch.

- **GIVEN** a run that stopped after `finish review` and is resumed on the pane arm
- **WHEN** the bracket replays Worker release and reaches Step 3
- **THEN** the apply pane is still alive and Step 3 reuses it through `--reuse-pane`

#### R9: `fab-continue.md` Hydrate Behavior admits the continued apply worker
The Hydrate Behavior blockquote SHALL say that in the `/fab-ff`/`/fab-fff` full lane the block may run in the continued apply worker, with the same block contract, pointing at `_preamble.md` § Worker Continuation. Manual `/fab-continue` hydrate SHALL still dispatch fresh and take a still-due apply reap before launching.

- **GIVEN** a reader of `fab-continue.md` § Hydrate Behavior
- **WHEN** they look for where the block runs
- **THEN** they find three loci: a dispatched sub-agent, the light-lane sequencer inline, and the continued apply worker in the full lane

#### R10: `fab-adopt.md` does not contradict the new Step 3
`fab-adopt.md` Step 4 SHALL be consistent with resume-first hydrate: adoption has an apply worker only after a rework cycle, otherwise Step 3 dispatches fresh.

- **GIVEN** `fab-adopt.md` Step 4
- **WHEN** read next to `_pipeline.md` Step 3
- **THEN** neither says hydrate is always a fresh dispatch

### Specs and deployed-content rules

#### R11: Aggregate specs state the new behaviour
`docs/specs/harness-adapters.md` SHALL gain a dated "Amended by `261204-czgr-hydrate-in-apply-worker`" note and updated continuation scope and apply reap timing. `docs/specs/glossary.md` **Worker continuation** SHALL include hydrate in the apply worker. `docs/specs/stage-models.md`, `skills.md` and `architecture.md` SHALL be corrected wherever they say hydrate always dispatches fresh or the apply pane is reaped when review passes.

- **GIVEN** a repo-wide grep for the old claims ("until review passes" as the apply reap moment; hydrate "always" fresh) across `src/kit/skills` and `docs/specs`
- **WHEN** the change is complete
- **THEN** no stale occurrence remains

#### R12: Deployed content keeps one owner per rule and cites no fab-kit-only path
Every rule added or moved SHALL have one owner (`_preamble.md` for continuation and reap timing; `_cli-fab-pane.md` for command mechanics) with pointers elsewhere. No `src/kit/**` edit may cite `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*`. Go tests for the touched packages and the kit-content guards SHALL pass.

- **GIVEN** the finished change
- **WHEN** `go test` runs for `src/go/fab/cmd/fab`, `src/go/fab/internal/dispatch` and `src/go/fab-kit/cmd/fab`
- **THEN** all pass

### Non-Goals

- Light-lane changes — hydrate is already inline there
- `fab-adopt` changes beyond a consistency fix
- Any change to `DecideReap` or the reap guard
- A config knob, a `.status.yaml` or dispatch-record schema change, or a migration
- Naming or continuing a worker in manual `/fab-continue`
- Moving dispatch machinery out of `_preamble.md` (plan step L1)
- Memory file edits during apply — `docs/memory/pipeline/execution-skills.md` and `docs/memory/runtime/dispatch.md` are written at hydrate

### Design Decisions

#### Hydrate Runs in the Apply Worker, With a Fresh Fallback
**Decision**: In the full lane the sequencer hands hydrate to the still-live apply worker: SendMessage to `apply-{id}` on the native arm, `fab dispatch open --reuse-pane apply` plus `deliver` on the pane arm. Any unreachable case dispatches a fresh hydrate worker with the full obligations.
**Why**: A fresh hydrate worker re-reads the project context, artifacts and diff (5.6 min median). Hydrate in the author's context already runs in the light lane, where the median fell from 3.1 to 1.2 min. The author holds the rationale that memory Design Decisions record. apply and hydrate map to the same gig role, so no profile is lost. User decision, 2026-12-03.
**Rejected**: Always dispatching hydrate fresh repeats the cold start. Treating an unreachable apply worker as a pipeline failure turns a recoverable miss into a stop.
*Introduced by*: 261204-czgr-hydrate-in-apply-worker

#### A Reused Pane Gets a Second Record; the Sequencer Reaps It Once
**Decision**: `fab dispatch open --reuse-pane <from-stage>` writes a `<stage>` record for the source record's pane and spawns nothing. The sequencer reaps the `hydrate` record at hydrate's done-read and never reaps `apply` while hydrate occupies the pane. `DecideReap` is unchanged.
**Why**: Dispatch records are keyed per stage, so without a `hydrate` record `status`, `wait` and `reap` find nothing. With one, every existing verb works unchanged. The apply record stays `done`, so reaping it early would kill the pane mid-hydrate; reaping it afterwards already reports the pane gone and exits 0. Timing is a sequencer decision, as it already is for the deferred apply and review reaps.
**Rejected**: A reap-guard change that detects a shared pane puts a caller-owned timing decision in Go. A separate verb for the hand-off duplicates `open`'s prompt persistence and refuse-if-running rules. Delivering the hydrate prompt into the `apply` record would overwrite apply's result and leave no `hydrate` result for the sequencer to read.
*Introduced by*: 261204-czgr-hydrate-in-apply-worker

#### The Pane Hand-off Prompt Is a Complete Dispatch Prompt
**Decision**: The prompt piped to `--reuse-pane` carries the full Dispatch-Prompt Obligations plus the continuation instructions (re-read `plan.md` and the memory files to edit). The native SendMessage carries obligations 1 and 3 only.
**Why**: `--reuse-pane` persists its stdin as `hydrate-prompt.md`, and `fab dispatch restart` re-delivers that file to a brand-new worker after an orphaned hydrate. A continuation-only prompt would leave that worker without the standard context files. The native arm has no persisted prompt and no restart.
**Rejected**: A continuation-only pane prompt with a rule to never `restart` a reused hydrate adds a special case to the recovery policy.
*Introduced by*: 261204-czgr-hydrate-in-apply-worker

## Tasks

### Phase 1: Go

- [x] T001 Add the pure reuse decision in `src/go/fab/internal/dispatch/reuse.go` (verdict type plus a `DecideReuse`-style function over source-found, source-is-pane, source-state, source-pane-alive, target-running) with a table test in `src/go/fab/internal/dispatch/reuse_test.go` <!-- R3 -->
- [x] T002 Implement `--reuse-pane <from-stage>` in `src/go/fab/cmd/fab/dispatch_open.go` as a separate short path (no gig query, no launch): validate both stage names and `from != stage`, reject `--server` with it, load the source record, apply the decision with identity-checked liveness (`paneWorkerAlive`), check refuse-if-running on the target (`priorRunning`), then persist the stdin prompt, clear stale target files, save the record and print the `opened … reusing …` line. Reuse or extract shared helpers from `src/go/fab/cmd/fab/dispatch_start.go` rather than duplicating prompt persistence and stale-file clearing <!-- R1 R2 -->
- [x] T003 Add tests in `src/go/fab/cmd/fab/dispatch_open_test.go` following the package's isolated-tmux pattern: happy path, headless source, missing source, source not done, dead pane, aliased pane (`pane_pid` mismatch), target already running, `from == stage`, `--server` conflict, and nothing-written assertions on every refusal <!-- R1 R2 -->
- [x] T004 Add a test that after a reuse `status` reads `running`, then with a target result file `reap <stage>` kills the pane and `reap <from-stage>` reports already gone with exit 0 (`src/go/fab/cmd/fab/dispatch_open_test.go` or `dispatch_reap_test.go`) <!-- R4 -->
- [x] T005 Update `Use`, `Long`, `Example` and the flag description for `--reuse-pane` in `src/go/fab/cmd/fab/dispatch_open.go`; run the help tests (`help_dump_test.go`, `fab_help_test.go`) and check the surface against `shll standards` for CLI and help output <!-- R5 -->

### Phase 2: Skills

- [x] T006 Update `src/kit/skills/_cli-fab-pane.md` § open (heading signature, `--reuse-pane` bullet, refusals, output form, the one-pane-two-records note) and any signature list or § reap pointer that restates it <!-- R5 -->
- [x] T007 Update `src/kit/skills/_preamble.md` § CLI-Adapter Dispatch step 3: the apply reap row, the deferred-reap paragraph's two release moments, and the shared-pane rule; check the Existing-record check text against the reused-record case <!-- R6 -->
- [x] T008 Update `src/kit/skills/_preamble.md` § Worker Continuation (intro, scope guard, hydrate prompt rule, profile fixity, pane-arm hydrate mechanism, unreachable signal, fallback-after-failed-delivery sequence) and add the reused-pane sentence to § The pane readiness gate's judgment-round carve-out <!-- R7 -->
- [x] T009 Update `src/kit/skills/_pipeline.md`: Step 3 resume-first FULL lane (incl. `/fab-adopt` note), **Worker release**, Resumability boundary replay, and any always-fresh hydrate wording in the frontmatter `description`, Stage Dispatch Procedure and § Light Lane <!-- R8 -->
- [x] T010 [P] Update `src/kit/skills/fab-continue.md` Hydrate Behavior blockquote and make the manual-takeover reap wording agree with T007 <!-- R9 -->
- [x] T011 [P] Make `src/kit/skills/fab-adopt.md` Step 4 consistent with resume-first hydrate <!-- R10 -->

### Phase 3: Specs and sweep

- [x] T012 Update `docs/specs/harness-adapters.md` (dated amendment note, continuation scope, apply reap timing), `docs/specs/glossary.md` (**Worker continuation** row) and, where they restate the old behaviour, `docs/specs/stage-models.md`, `docs/specs/skills.md`, `docs/specs/architecture.md` <!-- R11 -->
- [x] T013 Grep `src/kit/skills` and `docs/specs` for the old claims (apply reap "review passes"; hydrate "always"/"fresh worker"; `open <change> <stage> [--server <name>]`; twins `fab-ff.md`/`fab-fff.md`; `fab-incognito.md`) and fix every leftover; confirm no `src/kit/**` edit cites `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*` <!-- R11 R12 -->
- [x] T014 Run `gofmt`/`go vet` and `go test` for `src/go/fab/internal/dispatch`, `src/go/fab/cmd/fab` and `src/go/fab-kit/cmd/fab`; fix failures <!-- R12 -->

## Execution Order

- T001 blocks T002; T002 blocks T003–T005
- T006 depends on T002's final output wording and refusal messages
- T007 and T008 edit the same file; do T007 first
- T009 depends on T007–T008 (it points at them)
- T013 runs after T006–T012; T014 runs last

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `fab dispatch open <change> <stage> --reuse-pane <from-stage>` writes a target record with the source's `pane`, `window`, `server`, `pane_pid`, no `delivered`, persists the stdin prompt, and creates no tmux pane or window
- [ ] A-002 R2: Each listed refusal exits non-zero, writes nothing, and names `fab dispatch open <change> <stage>`; `--reuse-pane` with `--server` is a usage error
- [ ] A-003 R3: The reuse decision is a pure function in `internal/dispatch` with a table test; `DecideReap` and `dispatch_reap.go` behaviour are unchanged
- [ ] A-004 R4: A test shows `status` running after reuse, `reap` on the target killing the pane, and `reap` on the source reporting already gone with exit 0
- [ ] A-005 R5: `_cli-fab-pane.md` § open and `fab dispatch open --help` document the flag, its refusals, its output form, and the shared-pane consequence
- [ ] A-006 R6: `_preamble.md` step 3 defers the apply reap to hydrate done, states that reaping the hydrate record satisfies it, forbids reaping apply while hydrate occupies the pane, and keeps the arm gate
- [ ] A-007 R7: `_preamble.md` § Worker Continuation covers hydrate: scope guard, prompt rule with the re-read instruction, pane mechanism, complete pane prompt, profile fixity, unreachable signal, failed-delivery fallback sequence; the readiness-gate carve-out excludes a reused pane
- [ ] A-008 R8: `_pipeline.md` Step 3 is resume-first in the full lane with a fresh fallback; Worker release and boundary replay keep the apply worker until hydrate is done
- [ ] A-009 R9: `fab-continue.md` Hydrate Behavior names the continued apply worker as a locus and manual hydrate still dispatches fresh
- [ ] A-010 R10: `fab-adopt.md` Step 4 agrees with `_pipeline.md` Step 3
- [ ] A-011 R11: `harness-adapters.md` carries the dated amendment and updated scope and reap timing; the glossary row includes hydrate

### Behavioral Correctness

- [ ] A-012 R6: No skill or spec still says the apply pane is reaped when review passes
- [ ] A-013 R8: Light-lane hydrate text is unchanged in meaning (inline, no dispatch, no resolution)
- [ ] A-014 R7: Ship and review-pr are still described as always dispatched fresh, manual `/fab-continue` as continuing no worker, and headless as non-resumable

### Scenario Coverage

- [ ] A-015 R2: Tests exist for headless source, missing source, source not done, dead pane, aliased pane, and target already running
- [ ] A-016 R7: The prose covers both arms and the no-apply-worker case (session restart, adoption without rework) with a fresh dispatch

### Edge Cases & Error Handling

- [ ] A-017 R2: A refused reuse leaves an existing completed target attempt's files untouched
- [ ] A-018 R7: The prose says what to do when reuse wrote the `hydrate` record but delivery failed, so a fresh `open` is not blocked by refuse-if-running

### Code Quality

- [ ] A-019 Pattern consistency: New Go code follows the surrounding dispatch code (pure decision in `internal/dispatch`, thin cmd wiring, shared liveness helper)
- [ ] A-020 No unnecessary duplication: Prompt persistence, stale-file clearing and refuse-if-running reuse existing helpers or a shared extraction
- [ ] A-021 Readability: No function over 50 lines without clear reason; no unexplained magic strings
- [ ] A-022 Canonical source only: No edit under `.agents/skills/` or `.claude/skills/`
- [ ] A-023 CLI change ships docs and tests: `_cli-fab-pane.md` and Go tests are updated in this change
- [ ] A-024 Owner-or-pointer: No rule is both restated and pointed at; `_preamble.md` and `_cli-fab-pane.md` are the owners
- [ ] A-025 No fab-kit-only paths cited from `src/kit/**`; the kit-content guard test passes
- [ ] A-026 Sibling sweep: twins `fab-ff.md`/`fab-fff.md` and the aggregate specs were grepped and agree

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The reuse path is separate from `runDispatchLaunch`, sharing extracted helpers | The launch function always asks gig and launches; the reuse path must do neither | S:65 R:80 A:80 D:70 |
| 2 | Confident | Unknown stage names and `from == stage` are refusals; `--server` with `--reuse-pane` is a usage error | Intake assumption 11; cheap to change | S:55 R:85 A:75 D:65 |
| 3 | Confident | Refusals leave nothing on disk, including the prompt file | `open`'s existing prerequisites fail before any state write; same contract | S:70 R:80 A:85 D:80 |
| 4 | Confident | Output wording is `opened <id>/<stage> (pane %N, reusing <id>/<from-stage>)` | Keeps the `opened` verb `open` already prints; intake assumption 12 | S:50 R:90 A:75 D:65 |
| 5 | Confident | Memory files are left to the hydrate stage; apply sweeps skills and specs only | Hydrate owns `docs/memory/`; the intake's Affected Memory list feeds it | S:70 R:85 A:85 D:80 |
| 6 | Certain | 14 tasks puts the run in the full lane | Lane fork threshold is 5 tasks | S:95 R:90 A:95 D:95 |

6 assumptions (1 certain, 5 confident, 0 tentative).
