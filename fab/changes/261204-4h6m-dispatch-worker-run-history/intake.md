# Intake: Record Dispatched Worker Runs in History

**Change**: 261204-4h6m-dispatch-worker-run-history
**Created**: 2026-12-04

## Origin

One-shot `/fab-new`, run against backlog item `[4h6m]` in `fab/backlog.md` (added 2026-12-04). The user's raw input:

> Backlog item 4h6m (record which agent ran each dispatched stage worker and how long it ran, as events in .history.jsonl). Start FRESH against current main: several merged PRs (#731, #734, #736 dispatch helper extraction, #737 _generation.md split, #738 _cli-fab.md split) substantially restructured the skill prose, so derive every skill/CLI-reference edit from main as it is now. Use a change slug different from 'record-dispatch-worker-history' because branch 261204-4h6m-record-dispatch-worker-history already exists (checked out in the older worktree). REFERENCE ONLY: an already completed earlier version lives in worktree /home/sahil/code/sahil87/fab-kit.worktrees/bl-4h6m (change 261204-4h6m-record-dispatch-worker-history) and draft PR #733; consult it for design decisions, Go code and tests if useful, but do not copy its skill-prose edits blindly and re-verify everything against current main. Do not modify that worktree or PR #733.

The backlog entry, verbatim:

> fab dispatch: record which agent ran each dispatched stage worker and how long it ran, as events in `.history.jsonl`. PROBLEM: nothing durable records the CLI, model or effort a stage worker ran with, or the worker's own run time. The dispatch record `.fab-dispatch/{id}/{stage}.yaml` carries `spawn_cmd` (CLI, model and effort appear only inside that command string) and `started_at`, with no end time; it is last-attempt-only, so each rework cycle, restart or reopen overwrites it, and the directory is deleted at archive. `.status.yaml` `stage_metrics` holds `started_at`/`completed_at`/`driver`/`iterations` per stage: that is stage time (it includes the sequencer's own work and its waiting, and a reset clears the timings), `driver` is the skill name, and there is no agent, model or effort field. `.history.jsonl` logs only command, confidence, review and stage-transition events. A native Agent-tool dispatch writes no record at all. So after a run nobody can answer "which CLI, model and effort did apply, each review cycle and hydrate use, and how long did each worker take"; the timings in fab/plans/sahil/26-12-03-skill-optimization.md had to be approximated from stage timings. PROPOSAL: append a `dispatch` event to `.history.jsonl` for every worker run, carrying stage, rung (native, pane or headless), cli, model, effort, kind (fresh, continuation, restart or pane reuse), start and end timestamps (one event at each end, or one event at the end with both), and the terminal dispatch state. WHY HISTORY, NOT STATUS: one stage has several worker runs (rework cycles, restarts, reopened panes), and history is append-only, so it survives resets, restarts and archive; `stage_metrics` has one slot per stage and is cleared on reset. HOW: on the CLI arms `fab dispatch` already holds gig's answer at launch and observes `done` in `wait`/`status`, so Go can write both ends, including continuations (`deliver --prompt-file`) and pane reuse (`open --reuse-pane`); the native arm needs a skill-side call around the Agent call, for example a `fab log dispatch` subcommand fed from `fab dispatch resolve`. FOLLOW-UP (optional): summarize per-stage agent and worker time in `fab pr-meta` and `fab change list --show-stats`. Observed 2026-12-04 during change czgr (apply on codex gpt-6.2-sol xhigh, review on codex gpt-6.2-astra xhigh, three review rounds, one reopened pane; none of it recoverable once `.fab-dispatch/czgr/` is gone).

### Reference implementation (read-only)

A prior run of this backlog item completed apply → review (three rework cycles plus one manual rework) → hydrate → ship as change `261204-4h6m-record-dispatch-worker-history`, on branch `261204-4h6m-record-dispatch-worker-history` (also on `origin`), draft PR #733. **That worktree and PR MUST NOT be modified.** This change restarts from current `main` (`14025ce9`). What was verified against main while writing this intake:

- **Go is unchanged since the reference's base.** The reference branched from `6399542e`; `git diff 6399542e main -- src/go` is empty. The reference's Go code and tests therefore apply to main's Go tree as written. Apply MAY port them from the reference branch (Go/test files only: commits `6349779f` apply, `d60887da` rework, `f30abddb` test fix, plus the Go parts of later rework if present), then re-read each ported file against this intake and re-run the tests. Do not port anything under `src/kit/skills/`, `docs/`, or `fab/changes/261204-4h6m-record-dispatch-worker-history/`.
- **The skill prose moved.** #736 extracted the pipeline dispatch machinery from `_preamble.md` into a new helper `src/kit/skills/_dispatch.md`; `_preamble.md` keeps only § Subagent Dispatch (core) (Agent tool + context files + native model/effort seams, also used by `/fab-proceed`'s prefix steps). The reference added its native-history and publish-history rules to `_preamble.md` § CLI-Adapter Dispatch — that section no longer exists there. All skill-prose edits in this change MUST be written fresh against main's `_dispatch.md`, `_cli-fab.md` and `_cli-fab-pane.md` (see § 5).
- **#738 split `_cli-fab.md` by consumer.** `fab log` stays in `_cli-fab.md` § fab log (extended); `fab dispatch` stays in `_cli-fab-pane.md` § fab dispatch. The constitution's CLI-reference constraint names both owners.
- **Main has no per-stage record lock.** The reference plan's R11 says `deliver` "already holds" an exclusive lock on `{stage}.yaml`; on main no `src/go/fab/cmd/fab/dispatch_*.go` file uses `internal/lockfile` (its only callers are `status.go`, `preflight.go`, `internal/score`). The record lock is **new** in this change (§ 3).
- **The design below is the reference's FINAL design** (after its review cycles), not its first intake. The reference's first intake proposed stage-only end correlation; review cycle 1 showed a late observation of an old CLI attempt could close a newer native run, so ends are bound to a `run` token. Later cycles added observation binding, deliver's token-before-keystroke ordering, relaunch closing the prior attempt, kill-before-terminate, the record lock, and the ship/review-pr publish rule. Each is carried below with its reason.

No other prior discussion in this conversation.

## Why

1. **The pain point.** After a pipeline run nobody can answer *which CLI, model and effort ran apply, each review cycle and hydrate, and how long each worker took*. Every existing store fails for a specific reason:
   - `.fab-dispatch/{id}/{stage}.yaml` — CLI/model/effort exist only inside the `spawn_cmd` string; it has `started_at` but no end time; it is **last-attempt-only** (each rework cycle, restart or reopen overwrites it); the whole `.fab-dispatch/{id}/` directory is deleted at archive.
   - `.status.yaml` `stage_metrics` — one slot per stage; `started_at`/`completed_at` measure **stage** time (sequencer work and waiting included); a `reset` clears the timing fields; `driver` is the skill name, not the agent; no model or effort field.
   - `.history.jsonl` — only `command`, `confidence`, `review`, `stage-transition` events.
   - The **native** Agent-tool arm writes nothing at all.
2. **Consequence of not fixing.** Tuning gig presets (which model and effort per role) has no data. The 2026-12-03 skill-optimization plan had to approximate worker timings from stage timings. Change czgr's per-worker profile and timings are unrecoverable once `.fab-dispatch/czgr/` is gone.
3. **Why history, not status.** One stage has several worker runs. `.history.jsonl` is append-only, survives resets and restarts, and moves with the change folder into the archive. `stage_metrics` has one slot per stage and is cleared on reset; extending `{stage}.yaml` fails the same way (overwritten, deleted at archive).

## What Changes

### 1. New `.history.jsonl` event type: `dispatch`

A fifth event type, written as a **start/end pair** per worker run:

```json
{"ts":"2026-12-04T10:02:11Z","event":"dispatch","stage":"apply","action":"start","rung":"pane","kind":"fresh","run":"3fa9c01e","cli":"codex","model":"gpt-6.2-sol","effort":"xhigh"}
{"ts":"2026-12-04T10:31:40Z","event":"dispatch","stage":"apply","action":"end","rung":"pane","kind":"fresh","run":"3fa9c01e","cli":"codex","model":"gpt-6.2-sol","effort":"xhigh","state":"done","duration_s":1769}
```

| Field | On | Values |
|-------|----|--------|
| `ts` | both | RFC3339 UTC (existing `nowISO()` format); on an end, the actual end time where an artifact records it (§ 2 end timestamps) |
| `event` | both | `"dispatch"` |
| `stage` | both | pipeline stage (`apply`, `review`, `hydrate`, `ship`, `review-pr`) |
| `action` | both | `"start"` \| `"end"` (mirrors `stage-transition`'s `action`) |
| `rung` | both | `"native"` \| `"pane"` \| `"headless"` |
| `kind` | both | `"fresh"` \| `"continuation"` \| `"restart"` \| `"reuse"` |
| `run` | both | 8-char random lowercase-hex token generated by the start writer |
| `cli`, `model`, `effort` | both | gig's resolved values verbatim; a key is **omitted** when its value is empty (e.g. native with inherited model) |
| `state` | end only | `"done"` \| `"failed"` \| `"failed (no-result)"` \| `"orphaned"` \| `"killed"` |
| `duration_s` | end only | integer seconds from the matched start's `ts` to the end's `ts`, clamped at 0 |

- **The end copies `rung`, `kind`, `run`, `cli`, `model`, `effort` from the matched start**, never from the end caller's inputs (reference review cycle 2: native ends that took the profile from the end command's own flags relabelled or dropped the run's profile).
- **One writer owns the shape**: `src/go/fab/internal/log/log.go` (e.g. `DispatchRun` struct, `DispatchStart`, `DispatchEnd(changeDir, run, token, state, endTS) (appended bool, err error)`), used by both the CLI arms and `fab log dispatch`.
- **History writes are serialized** with `internal/lockfile` on a sibling lock in the change folder. Name the guarded path so its `.lock` sibling matches the existing `.fab-*` ignore (the reference used `fab/changes/{name}/.fab-dispatch-history` → `.fab-dispatch-history.lock`, which `git check-ignore` confirms is ignored by `.gitignore` line `.fab-*`, and by the scaffold fragment `src/kit/scaffold/fragment-.gitignore`'s `.fab-*`). No `.gitignore` change is needed if the name stays under `.fab-*`.
- A missing or unreadable `.history.jsonl` and malformed lines in it are tolerated (malformed lines skipped).

#### End correlation and idempotency

An `end` carries the `run` of the start it closes and is appended **only while that start is still open** (no end with the same `run` exists); otherwise the write is a no-op (`appended=false`, not an error). Starts with no `run` (none exist today) are never closed by token.

- **CLI arms bind by token.** Every CLI-arm start persists its token as `run` in `{stage}.yaml`. A CLI-arm end closes exactly the start whose `run` equals the record's `run`, and never a native start.
- **Observation binding.** The token an end closes is the token on disk *at observation time*: read `run` from `{stage}.yaml`, then read the terminal signals (result file, exit file, liveness), then re-read `run`. Append only when both reads are equal and non-empty. If they differ, the attempt was replaced mid-observation and nothing is appended. (Reference cycle 3: a delayed write re-read the token after a newer continuation had been delivered and closed it with the old run's outcome. Cycle 2: a `wait` armed between `open` and `deliver` cached an empty token and never closed the run — so the token is always read from disk, never from a record cached at loop start.)
- **Native arm binds by rung.** `fab log dispatch … end` targets the **most recent** start for the stage whose `rung` is `native`. It closes it only if open. If that latest native start is already closed, the end is a no-op and does NOT fall back to an older, abandoned native start (reference cycle 2). It never closes a pane/headless start. Native runs never overlap because the sequencer serializes them, so no token needs to be threaded through skill prose.

#### Best-effort contract

Every dispatch-event write is telemetry. A failure (no fab root, unresolvable change, unwritable history, lock timeout on the history lock) prints one `Warning: …` line to stderr and SHALL NOT change the host command's exit code or its stdout. This mirrors `fab log command`'s owned contract.

### 2. CLI arms: `fab dispatch` writes both ends in Go

#### Record carries the run identity

`dispatch.Dispatch` (`src/go/fab/internal/dispatch/dispatch.go`) gains `cli`, `model`, `effort`, `kind`, `run` (all `omitempty`). Use named constants for kinds and rungs, not magic strings. A record with all five empty serializes byte-identically to today's (extend the existing headless-record byte-identity test).

- `runDispatchLaunch` (`src/go/fab/cmd/fab/dispatch_start.go`, the prologue shared by `start`/`open`/`restart`) fills `cli`/`model`/`effort` from gig's `answer` and sets `kind` = `fresh` for `start`/`open`, `restart` for `restart` (thread the kind through `launchFlags`).
- `open --reuse-pane <from>` (`dispatch_open.go`) copies `cli`/`model`/`effort` from the source record and sets `kind` = `reuse`.

#### Start events

| Verb | When the `start` is appended | `kind` |
|------|------------------------------|--------|
| `fab dispatch start` (headless), `restart` landing headless | after the launch and `dispatch.Save` succeed | record's kind (`fresh` / `restart`) |
| `fab dispatch deliver` after a fresh `open`, or `restart` landing pane | at **verified delivery**, not at `open` | record's kind |
| `fab dispatch deliver --prompt-file` (continuation into a live pane worker) | at verified delivery | `continuation` |
| `fab dispatch deliver` after `open --reuse-pane apply` (hydrate in the apply pane) | at verified delivery | `reuse` (profile copied from apply's record) |

- Pane start is at verified delivery because boot, trust walls and readiness gating are not worker run time. This diverges from the record's `started_at`, which stays the `open` time.
- **Token before keystroke.** `deliver` generates the new `run` token and persists it in `{stage}.yaml` BEFORE typing the pointer (reference cycle 3: a fast worker could finish before the token was saved, losing its end). A failed delivery restores the prior token with the rest of the prior record.
- **Close the prior run first.** Before appending a pane start, `deliver` closes a still-open prior run for the stage: if the prior attempt's result file existed (captured with its mtime before `deliver` stashes it), append that run's end (`done`, ts = the captured mtime).
- **Post-start reconciliation.** After appending the verified start, if `{stage}-result.yaml` already exists for this delivery, append the end (`done`, ts = result mtime) through the same idempotent writer, so history has start AND end immediately after `deliver` returns, before any `status` call.
- **Relaunch closes the prior attempt** (reference cycle 1: restart cleared the prior exit/result before its end was logged). Every verb that replaces a prior attempt's files (`start`, fresh `open`, `restart`, and the target of `open --reuse-pane`) SHALL, after refuse-if-running passes and BEFORE clearing any exit/result/log file, derive the prior record's terminal state with its artifact timestamp and append its end bound to the prior record's `run` (no-op when already closed or the prior record has no `run`). `open --reuse-pane` also closes the SOURCE record's run if still open (`done`, ts = source result mtime).
- Refusal paths (`nativeDispatchError`, `paneDispatchError`, any error before launch) write nothing.

#### End events

- `fab dispatch wait`, `fab dispatch status` and `fab dispatch reap` append an end when they observe a terminal state (`done`, `failed`, `failed (no-result)`, `orphaned`), under the observation binding above.
- `fab dispatch kill`, when the record is `running`, appends its end with state `killed` and ts = now **BEFORE** terminating the worker (reference cycle 1: appending after termination let a concurrent observer record `orphaned` first). When the record is already terminal it appends the observed terminal state instead. A termination error after the `killed` end is still surfaced as kill's error; the event stays.
- **End timestamps**: `done` → mtime of `{stage}-result.yaml`; headless `failed` / `failed (no-result)` → mtime of `{stage}.exit`; `orphaned` → observation time; `killed` → kill time. If an mtime read fails, use observation time. (Observation can lag a finished worker by up to a 300s `wait` peek.)
- The end's `rung` comes from the record's mode; `kind`/`cli`/`model`/`effort` come from the matched start (§ 1).

### 3. One per-stage record lock (new on main)

Add an exclusive `internal/lockfile` lock on `.fab-dispatch/{id}/{stage}.yaml` as the single serialization point for a stage's dispatch record. (Reference manual rework: `kill`/`restart`/`ready` racing `deliver` lost or misattributed ends, and `ready` could type into a working pane.)

- **`deliver`** holds it from before its first keystroke through record save, the `start` event, and post-start reconciliation.
- **Relaunch** (`start`, fresh `open`, `restart`, target of `open --reuse-pane`): acquire before refuse-if-running; hold through closing the prior run and clearing its files.
- **`kill`**: acquire before reading the record; hold through appending `killed` and terminating.
- **`ready`** (`dispatch_ready.go`): acquire, reload the record under the lock, apply the existing mid-stage refusal to the reloaded record before sending any key.
- **Observers** (`status`, `wait`, `reap`): keep observation binding; they MAY take the lock only around the end write, never across `wait`'s blocking loop.
- A lock acquisition timeout surfaces as the verb's error (not a silent skip).
- **Bound.** `lockfile.Lock`'s default 10s bound is shorter than `deliver`'s worst-case hold (its probe/verify/retry timings). Add a bounded-acquire variant (the reference added `lockfile.LockWithTimeout(path, timeout)`, keeping `Lock` at `DefaultTimeout`) and a named constant derived from deliver's timings (the reference used `dispatchRecordLockTimeout = pane.DeliveryTimingBudget + 3*lockfile.DefaultTimeout + 10*time.Second`, with `DeliveryTimingBudget` exported from `src/go/fab/internal/pane/gate.go`). Do not change the 10s default other callers rely on.
- No verb holds one stage's lock while waiting on another stage's lock. `open --reuse-pane` reads the source record without taking its lock (or takes it only after releasing the target's).

### 4. Native arm: `fab log dispatch` subcommand

```
fab log dispatch <change> <stage> start [--rung native] --kind <fresh|continuation> [--cli <cli>] [--model <model>] [--effort <effort>]
fab log dispatch <change> <stage> end   [--rung native] --state <done|failed>
```

- Added beside `command`/`confidence`/`review`/`transition` in `src/go/fab/cmd/fab/log.go` (`cobra.ExactArgs(3)`), calling the shared `internal/log` writer.
- **Always exits 0** given valid cobra usage (arg-count errors stay usage errors), printing `Warning: fab log dispatch: …` and appending nothing on: an action other than `start`/`end`; a `--rung` other than `native` (the default; pane/headless runs are logged by `fab dispatch` itself and could never be closed from here — reference cycle 2); a `<stage>` that is not a pipeline stage name (reuse the existing stage list, e.g. `statusfile.StageOrder`; test with `reveiw`); `end` without `--state`; any internal failure (unresolvable change, unwritable history).
- On `end`, `--kind`/`--cli`/`--model`/`--effort` are optional and ignored; the end copies the matched start's profile. An end with no open native start is a no-op with a warning.
- Native `state`: `done` when the Agent tool returns a worker result (a review `verdict: fail` or `status: failure` result is still `done` — the status-vs-verdict split in `_dispatch.md` § Dispatch-Prompt Obligations), `failed` when the tool call itself errors.

### 5. Skill wiring (write fresh against main)

Canonical sources are `src/kit/skills/*.md`; never edit `.agents/skills/` or `.claude/skills/`. Section names below were checked on main at `14025ce9`.

1. **`src/kit/skills/_dispatch.md` owns the native rule.** Add one owning subsection under `## Subagent Dispatch (Driver Skills)` (e.g. `### Worker Run History`, listed in the file's `## Contents`) stating:
   - On the native branch (`dispatch:` absent), wrap every Agent-tool stage dispatch and every native SendMessage continuation: `fab log dispatch <change> <stage> start --rung native --kind fresh|continuation [--cli …] [--model …] [--effort …]` immediately before the tool call, and `fab log dispatch <change> <stage> end --rung native --state done|failed` after it.
   - `--cli`/`--model`/`--effort` come from the surfaced `fab dispatch resolve <stage> -o yaml` (`result.cli`, `result.model`, `result.effort`), empty values omitted. A continuation reuses the original worker's values (§ Worker Continuation's profile fixity). Use the **receiving** stage — e.g. a hydrate handed to `apply-{id}` logs stage `hydrate`, kind `continuation`.
   - A SendMessage acknowledgement leaves the continuation open; log `end` only when the receiving worker's stage result arrives, so `duration_s` covers its work.
   - On the CLI branch (`dispatch:` present), `fab dispatch` records both events; the sequencer makes no `fab log dispatch` call.
   - The `/fab-ff`/`/fab-fff` light lane's inline stages run no worker and log nothing.
2. **`_dispatch.md` pointers, no restatement:** § Worker Continuation's native **Continuation** bullet and § Stage Dispatch Procedure step 3's native branch point at the new subsection.
3. **`_dispatch.md` § CLI-Adapter Dispatch recovery policy** (line 149 on main): "tracked only in THIS sequencer's context: no disk counter or attempt history" is no longer literally true (history now records attempts). Reword so the budget is still tracked only in the sequencer's context and never read back from disk or history.
4. **`_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr) owns the publish rule** (reference cycle 1: the ship end was written after ship's own final history commit+push, so the PR branch kept an open ship start). After a dispatched ship or review-pr worker returns and its end is recorded (native: the sequencer's `fab log dispatch … end`; CLI: the end appended by `wait`/`status`), the sequencer publishes history **only when** (a) the outcome is successful — ship `status: success` with a nonempty `pr_url`; review-pr `outcome: success` or `outcome: no-reviews` — AND (b) `git branch --show-current` equals `{name}` or contains it as a literal substring (the `/git-pr` branch guard). Then: if `git status --porcelain -- "fab/changes/{name}/.history.jsonl"` shows a change, `git add -- …` that file only, `git commit --only -m "Record {stage} dispatch end" -- …`, and plain `git push` (no rebase, no force). A clean file makes no commit and no push. Any other outcome leaves the end local. A failed check/commit/push is a warning that preserves the worker's outcome. Inline (light-lane) ship writes no dispatch event and skips this.
5. **Pointer sites unchanged unless they restate.** `_pipeline.md`, `fab-continue.md`, `fab-fff.md` (Step 4), `fab-adopt.md` already route through `_dispatch.md` § Stage Dispatch Procedure / § Self-Managed Stage Dispatch on main; verify each and edit only where a site restates the native call or the ship/review-pr tail in a way the new rules would contradict. `_preamble.md` § Subagent Dispatch (core) is NOT changed: its non-stage users (`/fab-proceed` prefix steps) are not pipeline-stage workers and log no dispatch event.
6. **`src/kit/skills/_cli-fab.md` § fab log (extended)**: add the `dispatch` signature, its always-exit-0 contract and invalid-input cases, the event shape, the native-only rung and latest-native-start binding, ignored end profile flags, and that skills call it only on the native arm; extend the **Common callers** line.
7. **`src/kit/skills/_cli-fab-pane.md` § fab dispatch**: the new record keys (`cli`/`model`/`effort`/`kind`/`run`); which verbs append `start`/`end` events (start/deliver/restart, wait/status/reap/kill); end-timestamp sources; token binding and observation binding; relaunch closing the prior attempt; kill recording `killed` before terminating; deliver's token-before-keystroke and post-start reconciliation; the per-stage record lock and which verbs take it. Update existing "last-attempt-only" wording where it now needs the qualifier that history keeps every attempt.
8. Constitution V applies: no deployed file may cite `docs/specs/*`, `docs/memory/*`, `docs/site/*` or `src/go/*`.

### 6. Tests

Constitution: CLI changes MUST include test updates. Port/adapt from the reference where useful, then verify:

- `internal/log`: start/end shape; empty-field omission; `duration_s` and clamp; idempotent end (second end is a no-op); end with no open start is a no-op; interleaved stages; cross-arm case (closed headless run + open native start + repeated CLI observation → nothing appended); native A/B retry (B closed, retrying B's end appends nothing, A stays open); end copies the start's profile; malformed lines skipped.
- `cmd/fab` `log`: `fab log dispatch` start/end pair; exits 0 with warning on unresolvable change, stage `reveiw`, `--rung pane`, bad action, missing `--state`.
- `cmd/fab` dispatch: identity fields on start/open/reuse/restart; headless start event; deliver start kinds (fresh, continuation, reuse) and prior-run close; reconciliation asserted immediately after `deliver` returns, before any `status`, and a following `status` adds no second end; `wait` armed between `open` and `deliver` logs the run's end; observation-binding race (wait observes A done, deliver closes A and starts B, delayed write appends nothing for B); `wait` then `status` yields exactly one end; end ts = result mtime; restart after an unobserved headless exit (fresh start, fresh end at exit mtime, restart start; a later `wait` closes only the restart run); kill `killed` vs already-terminal, and no `orphaned` after kill; `restart`/`kill`/`ready` blocked behind an in-progress `deliver` see the post-delivery record; refusal paths write nothing; history write failure leaves exit code and stdout unchanged.
- `internal/lockfile`: `LockWithTimeout` bound.
- Run with `-race` on `internal/log`, `internal/lockfile`, and the `cmd/fab` dispatch tests; also run the `src/go/fab-kit` deployed-content citation guard and help-dump tests if they cover `_cli-*.md`. `gofmt`.

### Non-goals

- `fab pr-meta` / `fab change list --show-stats` summaries of agent and worker time (the backlog's optional follow-up) — separate change.
- Any `.status.yaml` / `stage_metrics` schema change, or a migration (additive event type; old histories lack it).
- Backfilling history for past changes.
- Recording intake (main session) or `/fab-proceed` prefix-step subagents.

## Affected Memory

- `pipeline/change-lifecycle`: (modify) § Event History — five event types; the `dispatch` start/end pair, field contract, run-token / native-rung correlation, idempotent end-write, who writes it
- `runtime/dispatch`: (modify) record gains `cli`/`model`/`effort`/`kind`/`run`; which verbs append start/end events; end-timestamp sources; observation binding; relaunch closes the prior attempt; kill-before-terminate; the per-stage record lock; last-attempt-only qualified by history
- `pipeline/schemas`: (modify) `fab log dispatch` and its always-exit-0 contract alongside `fab log command`
- `pipeline/execution-skills`: (modify) native stage dispatch and continuation are wrapped in `fab log dispatch` start/end; dispatched ship/review-pr publish the recorded end on success
- `_shared/context-loading`: (modify) only if its mirror of `_dispatch.md` § Per-Stage Model Resolution / Worker Continuation needs the history note (the reference touched one line)

## Impact

- **Go**: `src/go/fab/internal/log/log.go` (+test); `src/go/fab/cmd/fab/log.go` (+test); `src/go/fab/internal/dispatch/dispatch.go` (+test); `src/go/fab/internal/lockfile/lockfile.go` (+test); `src/go/fab/internal/pane/gate.go` (export the delivery timing budget); `src/go/fab/cmd/fab/dispatch.go` (record-lock helper), new `src/go/fab/cmd/fab/dispatch_history.go` (CLI-arm best-effort writers, end-ts derivation); `dispatch_start.go`, `dispatch_open.go`, `dispatch_deliver.go`, `dispatch_ready.go`, `dispatch_restart.go`, `dispatch_status.go`, `dispatch_wait.go`, `dispatch_reap.go`, `dispatch_kill.go` (+ their tests).
- **Skills** (`src/kit/skills/`): `_dispatch.md`, `_cli-fab.md`, `_cli-fab-pane.md`; verify-only for `_pipeline.md`, `fab-continue.md`, `fab-fff.md`, `fab-adopt.md`, `_preamble.md`.
- **Compatibility**: additive. Readers switch on `event` and ignore unknown types; history validation is permissive. No migration. The new history lock sibling is covered by the existing `.fab-*` ignore.
- **Toolkit standards**: adds a CLI subcommand (`fab log dispatch`) — check the CLI-surface and help-output standards via `shll standards` before shipping; check whether `docs/site/` or generated help output lists `fab log` subcommands.

## Open Questions

- None blocking. The two judgment calls the first reference intake left open (pane start at delivery vs `open`; end ts from artifact mtime vs observation time) were settled by the reference's review cycles and are recorded as Confident below.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Record worker runs as a new `dispatch` event in `.history.jsonl`, not in `.status.yaml` or `{stage}.yaml` | Backlog states it with explicit rationale (append-only, survives reset/restart/archive) | S:95 R:75 A:90 D:90 |
| 2 | Certain | CLI arms write events in Go from `fab dispatch`; native arm via a new `fab log dispatch` called by skills | Backlog HOW names both; native has no Go seam | S:90 R:70 A:85 D:85 |
| 3 | Certain | Start fresh from main; write all skill prose fresh in `_dispatch.md` / `_cli-fab.md` / `_cli-fab-pane.md`; do not touch the reference worktree or PR #733 | User instruction; verified the reference's `_preamble.md` sections moved to `_dispatch.md` in #736 | S:95 R:85 A:95 D:95 |
| 4 | Confident | Port the reference's Go code and tests (Go/test files only), then re-verify | User allowed it; verified `git diff 6399542e main -- src/go` is empty, so they apply as written | S:80 R:80 A:85 D:75 |
| 5 | Confident | Start/end pair (two events), not one end event carrying both timestamps | A start survives an unobserved or dead worker, so in-flight and abandoned runs stay visible; backlog allowed either | S:60 R:75 A:75 D:60 |
| 6 | Confident | End binding: run token persisted in `{stage}.yaml` for CLI arms, with observation binding; latest native start (no fallback) for the native arm | Settled by reference review cycles 1–3 after stage-only correlation crossed arms and attempts | S:70 R:75 A:80 D:70 |
| 7 | Confident | End copies the matched start's rung/kind/run/cli/model/effort; end profile flags are ignored | Reference cycle 2: end-side flags relabelled or dropped the run's profile | S:65 R:85 A:80 D:75 |
| 8 | Confident | All dispatch-event writes are best-effort; `fab log dispatch` always exits 0 and appends nothing on invalid stage/rung/action | Telemetry must not become a pipeline failure mode — same contract `fab log command` owns | S:65 R:85 A:85 D:75 |
| 9 | Certain | `kind` values are `fresh`, `continuation`, `restart`, `reuse` | Backlog enumerates fresh/continuation/restart/pane reuse | S:85 R:80 A:80 D:75 |
| 10 | Confident | Persist `cli`/`model`/`effort`/`kind`/`run` in `dispatch.Dispatch` (omitempty) | `deliver`/reuse/restart do not re-ask gig; parsing `spawn_cmd` is fragile; empty fields keep headless records byte-identical | S:60 R:80 A:85 D:75 |
| 11 | Confident | Pane start at verified delivery; `deliver` persists the token before the first keystroke and reconciles an already-present result | Gate time is not worker time; reference cycle 3 lost a fast worker's end otherwise | S:55 R:80 A:75 D:60 |
| 12 | Confident | End ts = result-file mtime (done) / exit-file mtime (headless failed); observation time for orphaned; kill time for killed | Observation can lag up to a 300s wait peek; mtime reflects the real end | S:55 R:85 A:75 D:60 |
| 13 | Confident | Relaunch verbs close the prior attempt before clearing its files; kill appends `killed` before terminating | Reference cycle 1: relaunch erased the evidence, and post-terminate writes lost to `orphaned` | S:65 R:80 A:80 D:70 |
| 14 | Confident | Add a new per-stage record lock (`lockfile.LockWithTimeout` + a named bound exceeding deliver's hold) taken by deliver, relaunch, kill and ready | Reference manual rework found races; verified main has no such lock today, so it is new work, not a reuse | S:60 R:70 A:75 D:65 |
| 15 | Confident | The native wrap rule is owned by a new subsection in `_dispatch.md` § Subagent Dispatch, with pointers from § Worker Continuation and § Stage Dispatch Procedure step 3; `_preamble.md` core is unchanged | `_dispatch.md` owns pipeline-stage dispatch on main; `_preamble.md` core also serves non-stage prefix steps | S:60 R:90 A:80 D:65 |
| 16 | Confident | After a dispatched ship/review-pr returns successfully on the change's branch, the sequencer commits and plain-pushes `.history.jsonl` only; rule owned by `_dispatch.md` § Self-Managed Stage Dispatch | Reference cycles 1–2: otherwise the PR branch keeps an open ship start; gating avoids pushing after a refused or failed worker | S:60 R:70 A:75 D:65 |
| 17 | Certain | History lock sibling named under `.fab-*` (e.g. `.fab-dispatch-history.lock`) so no `.gitignore` change is needed | Verified with `git check-ignore`: `.gitignore` and the scaffold fragment both ignore `.fab-*` | S:70 R:90 A:95 D:85 |
| 18 | Certain | pr-meta / change-list summaries, migrations and backfill are out of scope | Backlog marks summaries optional follow-up; event type is additive | S:85 R:90 A:85 D:85 |

18 assumptions (6 certain, 12 confident, 0 tentative, 0 unresolved).
