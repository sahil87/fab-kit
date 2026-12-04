# Plan: Hydrate Runs in the Apply Worker

**Change**: 261204-czgr-hydrate-in-apply-worker
**Intake**: `intake.md`

## Requirements

Line refs in `intake.md` were verified against `main` at `0b9452fb`. Re-verify before editing. Edit `src/kit/skills/*.md` only; `.agents/skills/` and `.claude/skills/` are deployed copies from the pinned kit and predate the current source.

### Dispatch CLI: `fab dispatch open --reuse-pane`

#### R1: `--reuse-pane <from-stage>` writes a stage record for an existing pane and spawns nothing
`fab dispatch open <change> <stage> --reuse-pane <from-stage>` SHALL write `.fab-dispatch/{id}/{stage}.yaml` carrying the same `pane`, `window`, `server` and `pane_pid` as `{from-stage}.yaml`, with `delivered` unset, the source record's `spawn_cmd`, and a fresh `started_at`. It SHALL persist the stdin prompt as `{stage}-prompt.md` and clear a completed prior attempt's `{stage}.exit`, `{stage}-result.yaml` and `{stage}.log`. It MUST NOT query gig, run the mode ladder, or create a tmux pane or window. On success it SHALL print `opened <id>/<stage> (pane %N, reusing <id>/<from-stage>)`. If a write fails part-way (prompt, stale-file clearing, or the record), the command SHALL exit non-zero and leave a completed prior `<stage>` attempt as it found it: its record, result, exit and prompt files restored, so it still reads `done` (the stash-and-restore approach `fab dispatch deliver` already uses for a failed delivery). <!-- rework cycle 1 --> The prior attempt's files SHALL stay on disk until the new attempt is fully published: they are moved aside by rename inside the dispatch directory and restored by rename on failure, never unlinked and recreated from memory, so a write failure that persists through rollback (file-size limit, full disk) cannot truncate them. <!-- rework cycle 2 --> An interrupted publication (the process is killed between moving the prior files aside and finishing the new attempt) SHALL be recoverable: the backups use deterministic names inside the dispatch directory, and the next `--reuse-pane` invocation for that stage first restores any backups it finds (discarding the partial new attempt) before running its checks, so no prior attempt is left stranded and `status` never stays at "no dispatch" after a retry. <!-- rework cycle 3 -->

- **GIVEN** an `apply` pane record whose `apply-result.yaml` exists and whose pane is alive
- **WHEN** `fab dispatch open <change> hydrate --reuse-pane apply` runs with a prompt on stdin
- **THEN** `hydrate.yaml` names the same pane, window, server and pane pid with no `delivered` key
- **AND** `hydrate-prompt.md` holds the stdin bytes and no new tmux pane exists

#### R2: `--reuse-pane` refuses every case where the source pane cannot take over, and names the fallback
The command SHALL exit non-zero, write nothing (no record, no prompt file, no stale-file clearing), and name plain `fab dispatch open <change> <stage>` as the fallback when: the source record is missing; the source record is headless; the source's derived state is not `done`; the source pane is dead or restart-aliased (`pane_pid` mismatch); the target `<stage>` record is still running; `<from-stage>` equals `<stage>`; or either stage name is unknown. `--reuse-pane` combined with `--server` SHALL be a usage error (the socket comes from the source record). The command SHALL also refuse when **another record of the same change, other than `<from-stage>`, already names the source pane (same `pane` and `server`) and is `running`**: the pane is occupied by that stage, and a second hand-off would put two live records on one worker. The stdin prompt SHALL be read before the source and target checks run, so no blocking read sits between the checks and the writes. <!-- rework cycle 1 --> Source-pane liveness for a hand-off SHALL be **strict**: the pane exists, tmux reports it not dead (`#{pane_dead}` is `0`, so a `remain-on-exit` husk is refused), the source record carries a `pane_pid`, and the pane's current pid can be read and equals it. A record with no `pane_pid` or an unreadable current pid is refused with the plain-`open` fallback. The shared existence-only degradation used by `status`/`wait`/`reap`/`kill` (`PaneWorkerAlive`) is unchanged. <!-- rework cycle 2 -->

- **GIVEN** an `apply` record with `pid`/`pgid` and no `pane`
- **WHEN** `fab dispatch open <change> hydrate --reuse-pane apply` runs
- **THEN** it exits non-zero with a message naming the headless source and `fab dispatch open <change> hydrate`
- **AND** no `hydrate.yaml` or `hydrate-prompt.md` is created

- **GIVEN** an `apply` pane record with a result file whose recorded `pane_pid` no longer matches the pane's shell pid
- **WHEN** the same command runs
- **THEN** it refuses as a dead pane and writes nothing

- **GIVEN** `hydrate.yaml` written by `--reuse-pane apply`, still `running` in the shared pane
- **WHEN** `fab dispatch open <change> review --reuse-pane apply` runs
- **THEN** it refuses, naming the stage that occupies the pane, and writes nothing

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

#### R13: `deliver` and `ready` refuse a record whose pane another running stage occupies
<!-- rework cycle 2 -->
The guard shared by `fab dispatch deliver` and `fab dispatch ready` SHALL refuse, before any keystroke, when another record of the same change names the same pane and server and is `running`, naming the occupying stage. Without this, the completed source record (`apply`, which keeps its result while `hydrate` runs in its pane) would pass the mid-stage guard and let either verb type into the occupied worker. `src/kit/skills/_cli-fab-pane.md` § deliver and § ready SHALL list the refusal. The occupancy lookup MUST NOT make an unrelated stage's verbs fail: a sibling record is examined only if it can be a running occupant (it has no result file), and a sibling record that cannot be parsed is skipped with a stderr warning, never a non-zero exit. After a refused reuse, the fresh fallback (`open` → `ready` → `deliver` on the target) SHALL work end to end even when the source record is malformed. <!-- rework cycle 3 -->

- **GIVEN** `hydrate.yaml` written by `--reuse-pane apply` and delivered, with no hydrate result yet
- **WHEN** `fab dispatch deliver <change> apply --prompt-file <file>` or `fab dispatch ready <change> apply` runs
- **THEN** it exits non-zero naming `hydrate` as the pane's occupant, types nothing, and leaves `apply-result.yaml` in place

#### R5: The CLI reference and `--help` document the flag
`src/kit/skills/_cli-fab-pane.md` § open SHALL carry the new signature, the flag's behaviour, its refusals, and its output form, and SHALL state that two records can name one pane after a reuse (so `reap`/`kill` on either reaches the same pane). Every place that promises `reap` cannot terminate a running dispatch (`_cli-fab-pane.md` § reap, the `fab dispatch reap` help text, `docs/specs/harness-adapters.md`) SHALL qualify that guarantee as holding for the **addressed record** and point at the shared-pane rule: reaping a completed source record ends the stage that reused its pane. Statements that a missing gig `start` command is a hard error for `open` (help text, `docs/specs/harness-adapters.md`) SHALL be limited to fresh launches, since `--reuse-pane` does not consult gig. <!-- rework cycle 3 --> The command's `--help` (`Use`, `Long`, `Example`, flag description) SHALL describe the flag, and its `Long` text SHALL state, briefly: the success output form, the refusal cases (source missing, headless, not done, pane dead, pane occupied by another running stage, target still running) with the plain-`open` fallback, and that `kill` or an eligible `reap` on either record reaches the same pane. <!-- rework cycle 1 -->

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
The pane readiness gate's judgment-round carve-out SHALL say it does not apply to a reused pane, which holds stage context. The same exclusion SHALL hold where the gate's text re-enters judgment rounds after a false-verified delivery and in the stall guard: for a reused pane, a delivery that never landed or a delivered-but-silent stall routes to the fresh-worker fallback (kill the `hydrate` dispatch, then dispatch fresh), never to raw input. <!-- rework cycle 1 --> Before the pane hand-off, the sequencer SHALL run the Existing-record check and the stage-progress check for `hydrate`, exactly as before a fresh launch, with one difference: a prior `hydrate` record that names the **same** pane as the apply record is not reaped or killed (that pane is the continuation target; the hand-off overwrites the record), while a prior `hydrate` record naming a **different** pane follows the check's rows (reap a terminal record, hold on a live one) so no worker pane is left without a record. <!-- rework cycle 2 --> Ship and review-pr still always dispatch fresh; manual `/fab-continue` names and continues no worker; headless stays non-resumable.

- **GIVEN** a full-lane native-arm run with a live `apply-{id}` handle after review passed
- **WHEN** the sequencer reaches hydrate
- **THEN** it sends the hydrate continuation to `apply-{id}` without running `fab dispatch resolve hydrate`

- **GIVEN** a resumed sequencer session with no `apply-{id}` handle and no pane record
- **WHEN** it reaches hydrate
- **THEN** it dispatches a fresh hydrate worker with the full obligations

#### R8: `_pipeline.md` wires resume-first hydrate and the new release moment
`_pipeline.md` Step 3 SHALL, in the FULL lane, try the apply worker first by the arm apply landed on (native handle, or pane record) and fall back to the Stage Dispatch Procedure for `hydrate`; the LIGHT lane stays inline. **Worker release** SHALL release the review worker at review pass, exhaustion or a final stop, and the apply worker after hydrate finishes or at a final stop. Boundary replay with `progress.review: done` and hydrate not done SHALL release only the review worker. No sentence in `_pipeline.md` (including its frontmatter `description`, the Stage Dispatch Procedure and § Light Lane) may still say hydrate always dispatches a fresh worker. Step 3 SHALL scope `/fab-adopt`'s inheritance to the full-lane worker hand-off, its fallback, and the apply-worker release: adoption does **not** inherit Step 3's `finish` or the hydrate PR boundary (it may have no PR yet; `fab-adopt.md` runs its own `finish hydrate` and leaves every git and PR action to ship). Step 3 SHALL name the fallback destination and point at `_preamble.md` § Worker Continuation for the unreachable cases without listing them again. <!-- rework cycle 1 -->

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
- Cross-process serialization (a lock) of dispatch launches — `--reuse-pane` keeps the check-then-write semantics `open`, `start` and `restart` already have; one sequencer drives a change's stage at a time. The stdin read is moved ahead of the checks so the window holds no blocking read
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

### Phase 4: Rework cycle 1 (review findings)

- [x] T015 In `src/go/fab/cmd/fab/dispatch_open.go`, read the stdin prompt before the source and target checks, and make the publish step failure-safe: stash the prior target attempt's result/exit/log and prompt, and restore them if any write (prompt, record) fails, reusing the stash/restore helpers in `src/go/fab/cmd/fab/dispatch_deliver.go` where they fit; add a test that forces a record-write failure and asserts the old completed attempt still reads `done` with its result and prompt intact <!-- R1 R2 -->
- [x] T016 Refuse `--reuse-pane` when another record of the same change (not `<from-stage>`) names the same pane and server and is `running`; extend the pure decision in `src/go/fab/internal/dispatch/reuse.go` and its table test, and add a cmd test for apply → hydrate then apply → review <!-- R2 R3 -->
- [x] T017 Extend the `Long` help text in `src/go/fab/cmd/fab/dispatch_open.go` with the success output form, the refusal cases and fallback, and the shared-pane `kill`/`reap` consequence; keep `src/kit/skills/_cli-fab-pane.md` § open in step (add the pane-occupied refusal and the failure-restore behaviour) <!-- R5 -->
- [x] T018 In `src/kit/skills/_preamble.md` § The pane readiness gate, exclude a reused pane wherever judgment rounds are re-entered (the false-verified-delivery qualification and the stall guard), routing it to the fresh-worker fallback <!-- R7 -->
- [x] T019 In `src/kit/skills/_pipeline.md` Step 3, scope `/fab-adopt`'s inheritance to the worker hand-off, fallback and release (not `finish`, not the hydrate PR boundary), and remove the restated list of unreachable cases, leaving the fallback destination and the pointer; check `src/kit/skills/fab-adopt.md` Step 4 and `docs/specs/harness-adapters.md` agree <!-- R8 R10 -->
- [x] T020 Re-run `gofmt`/`go vet` and `go test` for `src/go/fab/internal/dispatch`, `src/go/fab/cmd/fab` and `src/go/fab-kit/cmd/fab` <!-- R12 -->

### Phase 5: Rework cycle 2 (re-review findings)

- [x] T021 In `src/go/fab/cmd/fab/dispatch_open.go` (and the stash helpers in `src/go/fab/cmd/fab/dispatch_deliver.go` only if they stay correct for `deliver`), make reuse's rollback rename-based: move the prior attempt's record, prompt, result, exit and log aside inside the dispatch dir, restore by rename on any failure, delete the backups only after the new attempt is published; extend the rollback test with a write failure that persists through rollback (for example a read-only or size-limited target) and assert the prior prompt and result are byte-identical <!-- R1 -->
- [x] T022 Make the reuse path's source-liveness check strict (pane exists, `#{pane_dead}` is 0, recorded `pane_pid` present, current pid readable and equal); add the tmux read to `src/go/fab/internal/pane` if no helper exists; keep `PaneWorkerAlive` and `paneWorkerAlive` unchanged for other callers; add tests for a `remain-on-exit` dead pane, a record with no `pane_pid`, and (table-level) an unreadable pid <!-- R2 R3 -->
- [x] T023 Extend the sender guard shared by `deliver` and `ready` (`refuseMidStageDelivery` in `src/go/fab/cmd/fab/dispatch_deliver.go`) to refuse when another running record of the same change occupies the pane, reusing the occupancy lookup from T016; add tests for both verbs against the completed source record <!-- R13 -->
- [x] T024 Update `src/kit/skills/_cli-fab-pane.md` § open (strict liveness, rename-based rollback), § deliver and § ready (occupied-pane refusal); keep the `--help` text of the touched commands in step <!-- R5 R13 -->
- [x] T025 In `src/kit/skills/_preamble.md` § Worker Continuation (pane-arm hydrate hand-off) and `src/kit/skills/_pipeline.md` Step 3, state that the Existing-record check and stage-progress check for `hydrate` run before the hand-off, with the same-pane carve-out; keep one owner (`_preamble.md`) and a pointer in `_pipeline.md` <!-- R7 R8 -->
- [x] T026 Re-run `gofmt`/`go vet` and `go test` for `src/go/fab/internal/dispatch`, `src/go/fab/internal/pane`, `src/go/fab/cmd/fab` and `src/go/fab-kit/cmd/fab` <!-- R12 -->

### Phase 6: Rework cycle 3 (second re-review findings)

- [x] T027 In `src/go/fab/cmd/fab/dispatch_open.go`, make `findPaneOccupant` (or its equivalent) check a sibling stage's result file before loading its record and skip an unparsable sibling record with a stderr warning; add a cmd test: malformed `apply.yaml` with an intact `apply-result.yaml` → reuse refused, then fresh `open` → `ready` → `deliver` on hydrate succeed <!-- R13 R2 -->
- [x] T028 Make reuse publication recoverable after interruption: deterministic backup names in the dispatch dir, and a recovery step at the start of the `--reuse-pane` path that restores found backups before any check; add a test that simulates an interrupted publication (backups present, canonical record missing or partial) and asserts the retry restores the prior attempt, leaves no stranded backup, and then proceeds normally <!-- R1 -->
- [x] T029 Qualify the reap guarantee as per-addressed-record with a pointer to the shared-pane rule in `src/kit/skills/_cli-fab-pane.md` § reap, the help text in `src/go/fab/cmd/fab/dispatch_reap.go` (text only; no guard change), and `docs/specs/harness-adapters.md`; limit the "missing gig `start` command is a hard error" statements in `src/go/fab/cmd/fab/dispatch_open.go` help and `docs/specs/harness-adapters.md` to fresh launches; document the interrupted-publication recovery in `_cli-fab-pane.md` § open <!-- R5 -->
- [x] T030 Re-run `gofmt`/`go vet` and `go test` for `src/go/fab/internal/dispatch`, `src/go/fab/internal/pane`, `src/go/fab/cmd/fab` and `src/go/fab-kit/cmd/fab` <!-- R12 -->

## Execution Order

- T001 blocks T002; T002 blocks T003–T005
- T006 depends on T002's final output wording and refusal messages
- T007 and T008 edit the same file; do T007 first
- T009 depends on T007–T008 (it points at them)
- T013 runs after T006–T012; T014 runs last

## Acceptance

### Functional Completeness

- [x] A-001 R1: `fab dispatch open <change> <stage> --reuse-pane <from-stage>` writes a target record with the source's `pane`, `window`, `server`, `pane_pid`, no `delivered`, persists the stdin prompt, and creates no tmux pane or window
- [x] A-002 R2: Each listed refusal exits non-zero, writes nothing, and names `fab dispatch open <change> <stage>`; `--reuse-pane` with `--server` is a usage error
- [x] A-003 R3: The reuse decision is a pure function in `internal/dispatch` with a table test; `DecideReap` and `dispatch_reap.go` behaviour are unchanged
- [x] A-004 R4: A test shows `status` running after reuse, `reap` on the target killing the pane, and `reap` on the source reporting already gone with exit 0
- [x] A-005 R5: `_cli-fab-pane.md` § open and `fab dispatch open --help` document the flag, its refusals, its output form, and the shared-pane consequence
- [x] A-006 R6: `_preamble.md` step 3 defers the apply reap to hydrate done, states that reaping the hydrate record satisfies it, forbids reaping apply while hydrate occupies the pane, and keeps the arm gate
- [x] A-007 R7: `_preamble.md` § Worker Continuation covers hydrate: scope guard, prompt rule with the re-read instruction, pane mechanism, complete pane prompt, profile fixity, unreachable signal, failed-delivery fallback sequence; the readiness-gate carve-out excludes a reused pane
- [x] A-008 R8: `_pipeline.md` Step 3 is resume-first in the full lane with a fresh fallback; Worker release and boundary replay keep the apply worker until hydrate is done
- [x] A-009 R9: `fab-continue.md` Hydrate Behavior names the continued apply worker as a locus and manual hydrate still dispatches fresh
- [x] A-010 R10: `fab-adopt.md` Step 4 agrees with `_pipeline.md` Step 3
- [x] A-011 R11: `harness-adapters.md` carries the dated amendment and updated scope and reap timing; the glossary row includes hydrate

### Behavioral Correctness

- [x] A-012 R6: No skill or spec still says the apply pane is reaped when review passes
- [x] A-013 R8: Light-lane hydrate text is unchanged in meaning (inline, no dispatch, no resolution)
- [x] A-014 R7: Ship and review-pr are still described as always dispatched fresh, manual `/fab-continue` as continuing no worker, and headless as non-resumable

### Scenario Coverage

- [x] A-015 R2: Tests exist for headless source, missing source, source not done, dead pane, aliased pane, and target already running
- [x] A-016 R7: The prose covers both arms and the no-apply-worker case (session restart, adoption without rework) with a fresh dispatch

### Edge Cases & Error Handling

- [x] A-017 R2: A refused reuse leaves an existing completed target attempt's files untouched
- [x] A-018 R7: The prose says what to do when reuse wrote the `hydrate` record but delivery failed, so a fresh `open` is not blocked by refuse-if-running

- [x] A-027 R1: A forced write failure during reuse exits non-zero and leaves the prior completed target attempt reading `done` with its result and prompt intact
- [x] A-028 R2: A second hand-off from the same source while another running record occupies the pane is refused and writes nothing
- [x] A-029 R7: No path in `_preamble.md` sends raw input to a reused pane; a reused pane's failed or silent delivery goes to the fresh-worker fallback
- [x] A-030 R8: `/fab-adopt` does not inherit Step 3's `finish` or the hydrate PR boundary

- [x] A-031 R1: With a write failure that persists through rollback, the prior target attempt's prompt and result are byte-identical afterwards
- [x] A-032 R2: Reuse refuses a `remain-on-exit` dead pane, a source record with no `pane_pid`, and an unreadable current pid; other verbs' liveness is unchanged
- [x] A-033 R13: `deliver` and `ready` on a record whose pane another running record occupies refuse before any keystroke and leave the addressed record's result in place
- [x] A-034 R7: The prose runs the Existing-record and stage-progress checks for `hydrate` before the hand-off, without reaping the shared apply pane

- [x] A-035 R13: A malformed sibling record does not break `ready`/`deliver` on another stage; the fresh fallback after a refused reuse works end to end **Verified by the sequencer at override** (tests run and diff read; not seen by a review worker).
- [x] A-036 R1: A reuse interrupted mid-publication is restored by the next `--reuse-pane` invocation with no stranded backup **Verified by the sequencer at override** (tests run and diff read; not seen by a review worker).
- [x] A-037 R5: The reap guarantee is stated per addressed record wherever it appears, and the gig `start` prerequisite is limited to fresh launches **Verified by the sequencer at override** (tests run and diff read; not seen by a review worker).

### Code Quality

- [x] A-019 Pattern consistency: New Go code follows the surrounding dispatch code (pure decision in `internal/dispatch`, thin cmd wiring, shared liveness helper)
- [x] A-020 No unnecessary duplication: Prompt persistence, stale-file clearing and refuse-if-running reuse existing helpers or a shared extraction
- [x] A-021 Readability: No function over 50 lines without clear reason; no unexplained magic strings
- [x] A-022 Canonical source only: No edit under `.agents/skills/` or `.claude/skills/`
- [x] A-023 CLI change ships docs and tests: `_cli-fab-pane.md` and Go tests are updated in this change
- [x] A-024 Owner-or-pointer: No rule is both restated and pointed at; `_preamble.md` and `_cli-fab-pane.md` are the owners
- [x] A-025 No fab-kit-only paths cited from `src/kit/**`; the kit-content guard test passes
- [x] A-026 Sibling sweep: twins `fab-ff.md`/`fab-fff.md` and the aggregate specs were grepped and agree **Review finding.** The harness-adapters spec says reap can never reach a worker awaiting input (docs/specs/harness-adapters.md:569). In a private tmux run, reaping completed apply moved its shared hydrate dispatch from running to orphaned. The CLI reference makes the same unqualified claim at src/kit/skills/_cli-fab-pane.md:351. **Verified by the sequencer at override** (tests run and diff read; not seen by a review worker).

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- **Review passed by manual override (2026-12-04, user decision).** Three review rounds ran: an initial review and two re-reviews, each by a fresh reviewer, with a rework cycle after each (three cycles, the configured maximum). Round 1 raised 7 must-fix findings, round 2 raised 4, round 3 raised 3 must-fix and 1 should-fix with 33 of 34 acceptance items verified. Each round's findings were fixed; every later round found new, narrower edge cases of two dispatch records sharing one pane. The cycle-3 fixes (T027–T030) were not seen by a review worker: the user chose to accept them without a fourth review. The sequencer ran `gofmt`, `go vet` and `go test` for `src/go/fab/internal/dispatch`, `src/go/fab/internal/pane`, `src/go/fab/cmd/fab` and `src/go/fab-kit/cmd/fab` (all pass) and read the cycle-3 diff for A-026 and A-035–A-037.

## Deletion Candidates

None — this change adds new functionality without making existing code redundant.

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
