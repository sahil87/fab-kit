# Intake: Record Dispatched Worker Agent and Run Time in History

**Change**: 261204-4h6m-record-dispatch-worker-history
**Created**: 2026-12-04

## Origin

One-shot `/fab-new 4h6m`, sourced from the backlog entry `[4h6m]` in `fab/backlog.md` (added 2026-12-04). The backlog entry, verbatim:

> fab dispatch: record which agent ran each dispatched stage worker and how long it ran, as events in `.history.jsonl`. PROBLEM: nothing durable records the CLI, model or effort a stage worker ran with, or the worker's own run time. The dispatch record `.fab-dispatch/{id}/{stage}.yaml` carries `spawn_cmd` (CLI, model and effort appear only inside that command string) and `started_at`, with no end time; it is last-attempt-only, so each rework cycle, restart or reopen overwrites it, and the directory is deleted at archive. `.status.yaml` `stage_metrics` holds `started_at`/`completed_at`/`driver`/`iterations` per stage: that is stage time (it includes the sequencer's own work and its waiting, and a reset clears the timings), `driver` is the skill name, and there is no agent, model or effort field. `.history.jsonl` logs only command, confidence, review and stage-transition events. A native Agent-tool dispatch writes no record at all. So after a run nobody can answer "which CLI, model and effort did apply, each review cycle and hydrate use, and how long did each worker take"; the timings in fab/plans/sahil/26-12-03-skill-optimization.md had to be approximated from stage timings. PROPOSAL: append a `dispatch` event to `.history.jsonl` for every worker run, carrying stage, rung (native, pane or headless), cli, model, effort, kind (fresh, continuation, restart or pane reuse), start and end timestamps (one event at each end, or one event at the end with both), and the terminal dispatch state. WHY HISTORY, NOT STATUS: one stage has several worker runs (rework cycles, restarts, reopened panes), and history is append-only, so it survives resets, restarts and archive; `stage_metrics` has one slot per stage and is cleared on reset. HOW: on the CLI arms `fab dispatch` already holds gig's answer at launch and observes `done` in `wait`/`status`, so Go can write both ends, including continuations (`deliver --prompt-file`) and pane reuse (`open --reuse-pane`); the native arm needs a skill-side call around the Agent call, for example a `fab log dispatch` subcommand fed from `fab dispatch resolve`. FOLLOW-UP (optional): summarize per-stage agent and worker time in `fab pr-meta` and `fab change list --show-stats`. Observed 2026-12-04 during change czgr (apply on codex gpt-6.2-sol xhigh, review on codex gpt-6.2-astra xhigh, three review rounds, one reopened pane; none of it recoverable once `.fab-dispatch/czgr/` is gone).

No prior design discussion in the conversation; the open choices the backlog left ("one event at each end, or one event at the end with both") are decided below and graded in the Assumptions table.

## Why

1. **The pain point.** After a pipeline run nobody can answer *which CLI, model and effort ran apply, each review cycle and hydrate, and how long each worker took*. Every existing store fails for a specific reason:
   - `.fab-dispatch/{id}/{stage}.yaml` — CLI/model/effort exist only inside the `spawn_cmd` string; there is `started_at` but no end time; it is **last-attempt-only** (each rework cycle, restart or reopen overwrites it); the whole `.fab-dispatch/{id}/` directory is deleted at archive.
   - `.status.yaml` `stage_metrics` — one slot per stage; `started_at`/`completed_at` measure **stage** time (sequencer work + waiting included), a `reset` clears them; `driver` is the skill name, not the agent; no model or effort field.
   - `.history.jsonl` — only `command`, `confidence`, `review`, `stage-transition` events.
   - The **native** Agent-tool arm writes nothing at all.
2. **Consequence of not fixing.** Cost/quality tuning of gig presets (which model/effort per role) has no data. The 2026-12-03 skill-optimization plan had to approximate worker timings from stage timings. Change czgr (apply on codex gpt-6.2-sol xhigh, review on codex gpt-6.2-astra xhigh, three review rounds, one reopened pane) is unrecoverable once `.fab-dispatch/czgr/` is gone.
3. **Why history, not status.** One stage has several worker runs (rework cycles, restarts, reopened panes). `.history.jsonl` is append-only, survives resets/restarts, and moves with the change folder into the archive. `stage_metrics` has one slot per stage and is cleared on reset — the wrong shape. Extending `{stage}.yaml` fails the same way (overwritten, deleted at archive).

## What Changes

### 1. New `.history.jsonl` event type: `dispatch`

A fifth event type, written as a **start/end pair** per worker run. Both events carry the run's identity fields; the end event adds the terminal state and the duration.

```json
{"ts":"2026-12-04T10:02:11Z","event":"dispatch","stage":"apply","action":"start","rung":"pane","kind":"fresh","cli":"codex","model":"gpt-6.2-sol","effort":"xhigh"}
{"ts":"2026-12-04T10:31:40Z","event":"dispatch","stage":"apply","action":"end","rung":"pane","kind":"fresh","cli":"codex","model":"gpt-6.2-sol","effort":"xhigh","state":"done","duration_s":1769}
```

Field contract:

| Field | On | Values |
|-------|----|--------|
| `ts` | both | RFC3339 UTC (existing `nowISO()` format) |
| `event` | both | `"dispatch"` |
| `stage` | both | the pipeline stage (`apply`, `review`, `hydrate`, `ship`, `review-pr`) |
| `action` | both | `"start"` \| `"end"` (mirrors `stage-transition`'s `action` field) |
| `rung` | both | `"native"` \| `"pane"` \| `"headless"` |
| `kind` | both | `"fresh"` \| `"continuation"` \| `"restart"` \| `"reuse"` |
| `cli`, `model`, `effort` | both | gig's resolved values verbatim; a key is **omitted** when the resolved value is empty (e.g., native with inherited model) |
| `state` | end only | `"done"` \| `"failed"` \| `"failed (no-result)"` \| `"orphaned"` \| `"killed"` |
| `duration_s` | end only | integer seconds from the matching start's `ts` to this end's `ts` |

**Correlation rule (no run token):** an `end` pairs with the most recent **unmatched** `start` for the same `stage`. This is sound because refuse-if-running (CLI arms) and the sequencer contract (native) guarantee at most one live worker per (change, stage).

**Idempotent end-write rule (both arms):** append an `end` only when the latest `dispatch` event for that stage in `.history.jsonl` is a `start`. A second observer (e.g., `wait` then `status`, or `status` called repeatedly) finds the latest event is already an `end` and appends nothing. A `start` with no matching end (sequencer died, worker never observed) is left open; readers treat its end as unknown.

**Best-effort contract:** every dispatch-event write — from `fab dispatch` commands and from `fab log dispatch` — is telemetry. A write failure prints `Warning: …` on stderr and never changes the host command's exit code or output on stdout (mirrors `fab log command`'s owned best-effort contract).

### 2. CLI arms — `fab dispatch` writes both ends in Go

`runDispatchLaunch` (`src/go/fab/cmd/fab/dispatch_start.go`) already holds gig's `answer` (`answer.CLI`, `answer.Model`, `answer.Effort`) at launch. Changes:

- **Persist identity in the dispatch record.** Add `cli`, `model`, `effort` (all `omitempty`) and `kind` to `dispatch.Dispatch` (`src/go/fab/internal/dispatch/dispatch.go`) so later verbs (`deliver`, `open --reuse-pane`, `restart`) that do not re-ask gig can copy them into events. Headless records stay byte-identical when the fields are empty.
- **Start events:**
  | Verb | When the `start` is appended | `kind` |
  |------|------------------------------|--------|
  | `fab dispatch start` (headless) | after a successful launch + `dispatch.Save` | `fresh` |
  | `fab dispatch open` → `deliver` (pane, fresh) | at **verified delivery**, not at `open` (boot/trust-wall/gate time is not worker run time) | `fresh` |
  | `fab dispatch deliver --prompt-file` (pane continuation into a live worker) | at verified delivery | `continuation` |
  | `fab dispatch open --reuse-pane <from>` → `deliver` (hydrate in the apply pane) | at verified delivery | `reuse` (cli/model/effort copied from the source record) |
  | `fab dispatch restart` | after relaunch (headless) or at verified delivery (pane) | `restart` |
- **End events** — appended by whichever command first **observes** a terminal state for the stage: `fab dispatch wait`, `fab dispatch status`, `fab dispatch reap`, plus `fab dispatch kill` (state `killed`). Subject to the idempotent end-write rule above. A pane continuation delivered after a `done` run: the prior run's `end` must exist before the new `start`; if the observer never saw `done` (result read directly), `deliver` appends the missing `end` (state `done`) before the new `start`.
- **End timestamp** — the actual end, not observation time, where an artifact records it:
  - `done` → mtime of `{stage}-result.yaml`
  - `failed` / `failed (no-result)` (headless) → mtime of `{stage}.exit`
  - `orphaned` → observation time (true end unknowable)
  - `killed` → kill time
- **Native refusal paths** (`nativeDispatchError`) write nothing — no worker ran.

### 3. Native arm — new `fab log dispatch` subcommand, called by skills

```
fab log dispatch <change> <stage> start --rung native --kind <fresh|continuation> [--cli <cli>] [--model <model>] [--effort <effort>]
fab log dispatch <change> <stage> end   --rung native --kind <fresh|continuation> [--cli …] [--model …] [--effort …] --state <done|failed>
```

- Lives beside `log command`/`confidence`/`review`/`transition` in `src/go/fab/cmd/fab/log.go`; writer in `src/go/fab/internal/log/log.go` (`log.Dispatch(...)`) shared with the Go CLI-arm writers so the event shape has one owner.
- **Best-effort, always exit 0** given valid usage (cobra arg/flag errors remain usage errors), exactly like `fab log command`.
- `end` computes `duration_s` from the matching unmatched `start` and obeys the idempotent end-write rule; an `end` with no open `start` is a no-op with a warning.
- Values come from the already-surfaced `fab dispatch resolve <stage> -o yaml` result (`result.cli`, `result.model`, `result.effort`) — no second gig call, so per-invocation `--model`/`--effort` overrides are recorded as actually used.
- Native `state` is `done` when the Agent call returns a result, `failed` when the Agent call errors. A review that returns `verdict: fail` is still `done` (the status-vs-verdict split from the dispatch-prompt obligations).

**Skill wiring** (canonical source `src/kit/skills/`): the native dispatch seam in `_preamble.md` § Subagent Dispatch (CLI-Adapter Dispatch / Worker Continuation) gains the rule "wrap every native Agent call and every native SendMessage continuation in `fab log dispatch … start` / `… end`"; continuations reuse the original worker's resolved profile (profile fixity) with `--kind continuation`. Dispatch sites that restate the native call (`_pipeline.md`, `fab-continue.md`, `fab-adopt.md`, `fab-fff.md`) reference the rule rather than restating it (owner-or-pointer). The `/fab-ff`/`/fab-fff` light lane's inline stages run no worker and log no `dispatch` event.

### 4. Reference docs

- `src/kit/skills/_cli-fab.md` § fab log (extended): add the `dispatch` signature, its best-effort contract, and the event shape.
- `src/kit/skills/_cli-fab-pane.md` § fab dispatch: state which verbs write `start`/`end` events, the end-timestamp sources, and the new record fields (`cli`/`model`/`effort`/`kind`).

### 5. Tests

Go tests (constitution: CLI changes MUST include test updates):
- `internal/log`: `Dispatch` start/end shape, empty-field omission, `duration_s`, the idempotent end-write rule (second `end` is a no-op), end-with-no-start no-op, correlation across two stages interleaved.
- `cmd/fab`: `fab log dispatch` always exits 0 on internal failure; `dispatch start`/`deliver`/`open --reuse-pane`/`restart` append the right `start` kind; `wait`/`status`/`reap` append exactly one `end` across repeated calls; `kill` appends `state: killed`; end ts uses result/exit mtime; a write failure leaves the dispatch command's exit code and stdout unchanged.

### Non-goals

- Summarizing agent/worker time in `fab pr-meta` or `fab change list --show-stats` (the backlog's optional follow-up) — separate change.
- Any `.status.yaml` / `stage_metrics` schema change, or a migration (new event type is additive; old histories simply lack it).
- Backfilling history for past changes.

## Affected Memory

- `pipeline/change-lifecycle`: (modify) § Event History — five event types; the `dispatch` start/end pair, field contract, correlation and idempotent end-write rules, who writes it
- `runtime/dispatch`: (modify) record gains `cli`/`model`/`effort`/`kind`; which verbs append `start`/`end` history events; end-timestamp sources; best-effort telemetry
- `pipeline/schemas`: (modify) `fab log dispatch` subcommand and its always-exit-0 contract alongside `fab log command`
- `pipeline/execution-skills`: (modify) native dispatch and continuation are wrapped in `fab log dispatch` start/end

## Impact

- **Go**: `src/go/fab/internal/log/log.go` (+ test); `src/go/fab/cmd/fab/log.go` (+ test); `src/go/fab/internal/dispatch/dispatch.go` (record fields); `src/go/fab/cmd/fab/dispatch_start.go`, `dispatch_open.go`, `dispatch_deliver.go`, `dispatch_restart.go`, `dispatch_wait.go`, `dispatch_status.go`, `dispatch_reap.go`, `dispatch_kill.go` (+ their tests).
- **Skills** (`src/kit/skills/`): `_preamble.md`, `_cli-fab.md`, `_cli-fab-pane.md`, and pointer touches in `_pipeline.md`, `fab-continue.md`, `fab-adopt.md`, `fab-fff.md` as needed.
- **Compatibility**: additive. Readers that switch on `event` already ignore unknown types; `.history.jsonl` validation is permissive. No migration.
- **Toolkit standards**: adds a CLI subcommand (`fab log dispatch`) — check against `shll standards` for the CLI-surface/help-output standards before shipping.

## Open Questions

- Should pane `start` be at verified delivery (chosen) or at `open`? Delivery excludes boot/trust-wall time from worker run time; `open` would match the record's existing `started_at`.
- Should the end `ts` use the artifact mtime (chosen) or observation time? mtime is accurate to the worker; observation time can lag by a whole `wait` peek window.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Record in `.history.jsonl` as a new `dispatch` event type, not in `.status.yaml` or `{stage}.yaml` | Backlog states it with explicit rationale (append-only, survives reset/restart/archive; stage_metrics single-slot) | S:95 R:75 A:90 D:90 |
| 2 | Certain | CLI arms write events in Go from `fab dispatch`; native arm via a new `fab log dispatch` subcommand called by skills | Backlog HOW section names both mechanisms; native has no Go seam | S:90 R:70 A:85 D:85 |
| 3 | Confident | Start/end pair (two events) rather than one end event carrying both timestamps | A start survives an unobserved/dead worker, so in-flight and abandoned runs stay visible; backlog allowed either | S:60 R:75 A:70 D:55 |
| 4 | Confident | Correlate end to the latest unmatched start for the same stage — no run token | At most one live worker per (change, stage) by refuse-if-running and sequencer contract; avoids threading a token through skills | S:55 R:80 A:75 D:65 |
| 5 | Confident | Idempotent end-write: append end only when the stage's latest dispatch event is a start | Multiple observers (wait/status/reap) may see the same terminal state; scanning history needs no extra record field | S:50 R:85 A:75 D:65 |
| 6 | Confident | All dispatch-event writes are best-effort (warn, never change exit code); `fab log dispatch` always exits 0 | Telemetry must not become a pipeline failure mode — same contract `fab log command` owns | S:60 R:85 A:85 D:75 |
| 7 | Certain | `kind` values: `fresh`, `continuation`, `restart`, `reuse` | Backlog enumerates fresh/continuation/restart/pane reuse | S:85 R:80 A:80 D:75 |
| 8 | Confident | Persist `cli`/`model`/`effort`/`kind` in `dispatch.Dispatch` (omitempty) so deliver/reuse/restart can copy them | Those verbs do not re-ask gig; parsing `spawn_cmd` would be fragile | S:50 R:80 A:80 D:70 |
| 9 | Confident | Pane `start` is appended at verified delivery, not at `open` | Gate/boot/trust-wall time is not worker run time; but diverges from the record's `started_at` | S:35 R:80 A:55 D:45 |
| 10 | Confident | End `ts` = result-file mtime (done) / exit-file mtime (failed); observation time for orphaned; kill time for killed | Observation can lag up to a 300s wait peek; mtime reflects the worker's real end | S:35 R:85 A:60 D:45 |
| 11 | Confident | Native `state`: `done` when the Agent call returns, `failed` when it errors; review `verdict: fail` is still `done` | Mirrors the dispatch-prompt status-vs-verdict split | S:55 R:85 A:80 D:70 |
| 12 | Confident | Native values come from the surfaced `fab dispatch resolve` YAML passed as flags, not a second gig query | Records per-invocation overrides as actually used; backlog suggests feeding from resolve | S:65 R:85 A:75 D:70 |
| 13 | Certain | pr-meta / change-list summaries are out of scope | Backlog marks them optional follow-up | S:80 R:90 A:85 D:85 |
| 14 | Certain | Empty resolved values are omitted from the event rather than written as `""` | Matches existing history writers (`args`, `from`, `reason` omitted when empty) | S:60 R:90 A:90 D:85 |
| 15 | Certain | No migration; the change is additive | New event type only; history validation is permissive | S:80 R:90 A:90 D:90 |

15 assumptions (6 certain, 9 confident, 0 tentative, 0 unresolved).
