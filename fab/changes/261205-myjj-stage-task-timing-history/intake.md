# Intake: Stage and Task Timing in Change History

**Change**: 261205-myjj-stage-task-timing-history
**Created**: 2026-12-05

## Origin

Conversational, from a `/fab-discuss` session. The user asked what `.history.jsonl` tracks and whether we know how long tasks take. Analysis of the 39 active changes showed:

- History has five event types (`command`, `confidence`, `review`, `stage-transition`, `dispatch`). Only `dispatch` end events carry a real duration (`duration_s`, pane/headless worker wall time; native runs are logged too since #740 on 2026-12-04, but no native run has happened since).
- **Per-task timing does not exist** — plan tasks are `[x]` checkboxes in `plan.md`; only `plan.task_count` is stored.
- **Stage timing is misleading**: `stage-transition` events are logged only on activation (`enter`/`re-entry`), never on exit; `stage_metrics.<stage>.started_at`/`completed_at` are overwritten on every re-entry, so after rework they describe only the last pass (jmr3: `apply: {started_at == completed_at, iterations: 12}`); `failed` is not handled by `applyMetricsSideEffect` at all, so a failed review never gets an end time; idle gaps (jmr3's review sat `failed` for ~7h overnight after rework exhaustion) are indistinguishable from work.

The agent proposed a three-tier plan. The user replied:

> Yes, proceed (tier 1 + item 4)

Tier 1 = record stage exits + cumulative active time (Go-only). Item 4 = `fab log task`. Tier 3 (halt events, worker-state sampling via `@rk_pane_agent_state`, rework-ordering fix) is explicitly out of scope.

Rejected alternatives (from the discussion):
- Agents writing timestamps into `plan.md` comments — agents are unreliable with clocks and it clutters the artifact.
- `fab status refresh` diffing ticked boxes — refresh runs only at preflight/finish, so many tasks would collapse onto one observation timestamp.
- Claude Code hooks for agent start/stop — fab registers and owns no hooks by design (`docs/specs/hooks.md`).

## Why

1. **Problem**: fab cannot answer "how long did this stage / task take?". The data that exists is either overwritten (stage_metrics on re-entry), one-sided (history logs stage entries but not exits), or missing (tasks, failed-stage end times). Any time analysis has to reconstruct intervals from entry timestamps, which silently counts human idle time (overnight `failed` states, intake sitting `ready` waiting for the user) as work.
2. **Consequence if unfixed**: rework-heavy changes (jmr3: 12 review cycles) look either instantaneous (`stage_metrics`) or enormous (wall-clock between entries). We can't tell which tasks or stages are slow, so we can't tune lanes, models, or the rework budget with evidence.
3. **Why this approach**: it is the smallest change that makes the numbers honest. Tier 1 is purely a state-machine side-effect change in one Go function plus two struct fields — no workflow or skill change, no migration. Item 4 reuses the established best-effort `fab log` telemetry posture (`fab log command`) and needs one clause of skill prose at the single owner of apply behavior.

## What Changes

### 1. Stage exit events in `.history.jsonl` (Go — `internal/status` + `internal/log`)

Today `applyMetricsSideEffect` (`src/go/fab/internal/status/status.go:655`) logs a `stage-transition` only in its `case "active"` branch. Define an **open interval** for a stage as: `stage_metrics[stage]` exists with `started_at` non-empty and the interval not yet closed. (Track closure explicitly — e.g. close when the stage leaves `active`; do not rely on `completed_at` alone, because `completed_at` keeps its existing "done" meaning.)

Whenever a stage **leaves `active`** with an open interval — to `ready`, `done`, `failed`, `pending` (reset cascade) or `skipped` (skip cascade) — append:

```json
{"ts":"2026-12-04T19:05:55Z","event":"stage-transition","stage":"review","action":"exit","state":"failed","duration_s":324,"driver":"fab-fff"}
```

- `action: "exit"` is a new value alongside `enter` / `re-entry`.
- `state` = the state the stage moved to (`ready`|`done`|`failed`|`pending`|`skipped`).
- `duration_s` = whole seconds from the interval's `started_at` to now, clamped at 0 (same convention as dispatch `duration_s`).
- `driver` included when non-empty (same rule as the existing transition log).
- `ready → done` (e.g. `finish intake` after `advance intake`) does NOT emit a second exit — the interval already closed at `ready`. The exit event fires only when an open interval closes.
- Best-effort like the existing `_ = log.Transition(...)` call: a history write failure never fails the transition.
- Extend `log.Transition` (or add a sibling such as `log.TransitionExit`) to carry `state` and `duration_s`; keep existing entry shapes byte-identical.

### 2. Cumulative stage timing in `.status.yaml` (`internal/statusfile` + `internal/status`)

Add two fields to `StageMetric` (`src/go/fab/internal/statusfile/statusfile.go:83`):

```go
type StageMetric struct {
	StartedAt      string `yaml:"started_at,omitempty"`
	Driver         string `yaml:"driver,omitempty"`
	Iterations     int    `yaml:"iterations,omitempty"`
	CompletedAt    string `yaml:"completed_at,omitempty"`
	FirstStartedAt string `yaml:"first_started_at,omitempty"` // new
	ActiveS        int    `yaml:"active_s,omitempty"`         // new
}
```

Semantics:
- `first_started_at` — set on the stage's first activation, never overwritten by re-entry, and **preserved** (with `iterations`) when the reset/skip cascade clears the timing fields.
- `active_s` — cumulative whole seconds across all closed active intervals. Every time an open interval closes (the same moments that emit the exit event in §1), add `now − started_at` to `active_s`. Preserved across reset/skip cascades exactly like `iterations` (k4ge rule: entries with `iterations > 0` keep their counters; only `started_at`/`driver`/`completed_at` are cleared).
- `started_at` / `completed_at` / `driver` keep their current "latest pass" semantics — no existing reader breaks (`prmeta` reads only `iterations`).
- `failed`: additionally handled now — closes the interval (exit event + `active_s`). Whether `failed` also stamps `completed_at` is left to plan time (see Assumptions #6); `start` from `failed` → `active` resets it either way.
- Idle time drops out naturally: time while a stage sits in `ready`, `failed`, `pending` or `done` is never accumulated. jmr3's overnight `failed` gap and an intake sitting `ready` until `/fab-fff` runs would both be excluded.

Example after a 3-cycle rework (illustrative):

```yaml
stage_metrics:
    apply: {started_at: "2026-12-04T19:37:02Z", driver: fab-fff, iterations: 4, completed_at: "2026-12-04T19:49:16Z", first_started_at: "2026-12-04T18:38:10Z", active_s: 4310}
    review: {started_at: "2026-12-04T19:49:16Z", driver: fab-fff, iterations: 4, completed_at: "2026-12-04T19:52:13Z", first_started_at: "2026-12-04T18:58:31Z", active_s: 1650}
```

Encoding: the flow-style stage-metrics map is written by `internal/statusfile` (`encodeStageDriver` and siblings). The new fields must round-trip through encode/decode and appear in a stable key order. Additive `omitempty` fields → existing `.status.yaml` files decode unchanged; **no migration** (no restructuring of user data — absent fields read as zero/empty). No backfill of historical changes.

### 3. `fab log task` — per-task completion timestamps (Go CLI + skill prose)

New subcommand in `src/go/fab/cmd/fab/log.go` (registered in `logCmd()` beside `command`/`confidence`/`review`/`transition`/`dispatch`):

```
fab log task <change> <task-id> done
```

Appends to the change's `.history.jsonl`:

```json
{"ts":"2026-12-05T03:10:42Z","event":"task","task":"T003","action":"done"}
```

Contract (mirrors `fab log command` / `fab log dispatch` best-effort posture):
- `cobra.ExactArgs(3)`; Cobra usage errors exit 2 before RunE.
- Always exits 0 otherwise; stdout empty. Any internal failure — no fab root, unresolvable change, task-id not matching `^T\d{3,}$`, action other than `done`, unwritable history — prints one `Warning: fab log task: …` line to stderr and appends nothing.
- `<change>` is required (resolved via `resolve.ToAbsDir`, accepting ID / substring / folder name like every other `<change>` arg).
- `action` is validated to `done` only for now; the positional slot leaves room for a future `start` without a signature break.
- Re-ticks (e.g. a task re-done in rework) simply append another event; readers take the latest. Task duration is derived by readers (gap since the previous task event, or since apply's interval start) — nothing is stored in `.status.yaml`.
- Implementation lives in `internal/log` (new `log.Task(...)` using the existing `appendJSON`), with an extracted `runLogTask` in cmd for unit testing, matching `runLogCommand`.

Skill prose — single owner: `src/kit/skills/fab-continue.md` Apply Behavior step 3 (currently line ~115: "…run them, fix failures, and mark the task `[x]` immediately.") gains: "…mark the task `[x]` immediately, then run `fab log task <id> <task-id> done`." The light lane in `fab-ff`/`fab-fff` runs apply inline via `_pipeline.md` § lane fork ("Run the same Behavior in the sequencer"), i.e. it points at fab-continue's Behavior, so it inherits the clause without restatement (owner-or-pointer rule, `fab/project/code-quality.md`). Apply must still sweep `fab-ff.md`, `fab-fff.md`, `_pipeline.md`, `_dispatch.md` and `_generation.md` for any restated "mark `[x]`" instruction and convert restatements into pointers rather than adding a second copy.

### 4. Documentation

- `src/kit/skills/_cli-fab.md` § fab log — add the `fab log task` signature and its best-effort contract; update the line listing which `fab log` subcommands are best-effort vs fail-loud; note the new `exit` stage-transition shape where transition logging is described (Constitution Additional Constraints: CLI changes MUST update the owning CLI partial — `fab log` belongs to `_cli-fab.md`).
- Memory (hydrate): see Affected Memory.
- `docs/specs/templates.md` documents `stage_metrics` — specs are human-curated (Constitution VI); do not rewrite spec content, only flag it in the hydrate/PR notes if it now under-describes the block.

### 5. Tests (Constitution Additional Constraints + code-review "Go changes ship tests")

- `internal/status/mutators_test.go` / `status_test.go`: exit event emitted on active→ready/done/failed and on cascade off an active stage; no exit on ready→done; `active_s` accumulates across a 3-cycle rework choreography (`Finish(apply) → [Fail(review) → Reset(apply) → Finish(apply)]×N`) and survives reset/skip cascades; `first_started_at` set once and preserved; idle time in `failed` not accumulated (use an injectable clock or controlled timestamps — follow existing test patterns). Update `TestHistoryShape_IdenticalRegardlessOfDriver` expectations to include exit events (shape must still be driver-blind apart from `driver`/`ts`).
- `internal/statusfile` tests: new fields round-trip; absent fields decode as zero; key order stable.
- `internal/log/log_test.go` + `cmd/fab/log_test.go`: `fab log task` happy path, invalid task-id, invalid action, unresolvable change, missing history file created on first append; exit-0-with-warning behavior; usage error exits 2.
- Run scoped: `go test ./internal/status/... ./internal/statusfile/... ./internal/log/... ./cmd/fab/...` from `src/go/fab`, widen if cross-cutting.

## Affected Memory

- `pipeline/change-lifecycle`: (modify) § Event History — add the `task` event type and the `exit` action/`state`/`duration_s` on `stage-transition`; § Status Tracking — document `first_started_at` and `active_s` semantics in `stage_metrics`
- `pipeline/schemas`: (modify) § Transitions "Cascade preserves `iterations`" note — cascade now also preserves `active_s`/`first_started_at`; `failed` handled by `applyMetricsSideEffect`; history-shape invariant now includes exit events
- `pipeline/execution-skills`: (modify) apply task execution records `fab log task` on each tick

## Impact

- **Go**: `src/go/fab/internal/status/status.go` (`applyMetricsSideEffect`, possibly `Fail`/`Reset`/`Skip` call paths at lines ~136–275), `src/go/fab/internal/statusfile/statusfile.go` (`StageMetric` + encoder), `src/go/fab/internal/log/log.go` (`Transition` extension, new `Task`), `src/go/fab/cmd/fab/log.go` (new `task` subcommand). Tests alongside each.
- **Skills**: `src/kit/skills/fab-continue.md` (one clause), `src/kit/skills/_cli-fab.md` (fab log reference). Sweep (read, likely no edit): `fab-ff.md`, `fab-fff.md`, `_pipeline.md`, `_dispatch.md`, `_generation.md`.
- **Consumers unaffected**: `internal/prmeta` reads only `stage_metrics.review.iterations`; `fab dispatch` history matching filters on `event == "dispatch"` so new event types/actions are ignored by `readDispatchHistory`.
- **No migration, no config change, no new dependency.** Existing `.status.yaml` and `.history.jsonl` files remain valid.

## Open Questions

- Should `fab pr-meta` surface per-stage `active_s` in the PR body now, or in a follow-up once data accumulates? (Defaulted to follow-up — see Assumptions #9.)
- Does a `failed` transition stamp `completed_at`, or leave it empty so `completed_at` keeps meaning strictly "done"? (Plan-time decision — Assumptions #6.)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is tier 1 (stage exit events + cumulative stage timing) plus item 4 (`fab log task`); halt events, worker-state sampling and the rework-ordering fix are out of scope | Discussed — user said "Yes, proceed (tier 1 + item 4)" | S:95 R:85 A:95 D:95 |
| 2 | Certain | Per-task timing via an explicit best-effort CLI call, not timestamps typed into plan.md and not refresh-time box diffing | Discussed — agent recommended, user approved; rejected alternatives recorded in Origin | S:90 R:75 A:85 D:85 |
| 3 | Certain | No migration: new `StageMetric` fields are additive `omitempty`; no backfill of historical changes | Adding optional fields is not restructuring user data (context.md § Migrations); discussed as "no migration" | S:85 R:80 A:90 D:90 |
| 4 | Certain | `started_at`/`completed_at`/`driver` keep "latest pass" semantics; cumulative data goes in new fields | Discussed — keeps existing readers working; prmeta reads only `iterations` | S:85 R:80 A:90 D:85 |
| 5 | Confident | An interval closes whenever a stage leaves `active` — including `ready` — so intake time excludes the wait between `advance intake` and the pipeline's `finish intake`; `ready → done` emits no second exit | Discussion goal is excluding human idle time; `ready` is the "artifact done, awaiting human" state for intake. Reversible in code | S:60 R:75 A:70 D:60 |
| 6 | Confident | `failed` closes the interval (exit event + `active_s`); whether it also stamps `completed_at` is decided at plan time | Closing the interval was discussed; the `completed_at` stamp is a minor semantic choice with two reasonable readings | S:55 R:80 A:55 D:45 |
| 7 | Confident | Exit event reuses `event: "stage-transition"` with `action: "exit"` plus `state` and `duration_s`, rather than a new event type | Matches the existing enter/re-entry action vocabulary and dispatch's `duration_s` convention | S:60 R:70 A:75 D:65 |
| 8 | Confident | `fab log task <change> <task-id> done` — required change arg, `done`-only action validated, task-id `^T\d{3,}$`, warn-and-append-nothing on invalid input, always exit 0 | Mirrors `fab log command`/`fab log dispatch` best-effort contracts; T-IDs are three-digit sequential per `_generation.md` | S:70 R:75 A:80 D:65 |
| 9 | Confident | `fab pr-meta` rendering of per-stage active time is deferred to a follow-up | The plan called pr-meta "a first use" but the user approved tier 1 + item 4 without it; PR-body format is governed by toolkit standards and has its own tests | S:45 R:85 A:45 D:50 |
| 10 | Confident | Skill prose changes only at the apply-behavior owner (`fab-continue.md`); the light lane inherits it via `_pipeline.md`'s pointer; sibling files are swept for restatements, not edited to add copies | Owner-or-pointer rule in code-quality.md; `_pipeline.md` says the light lane runs "the same Behavior" | S:70 R:80 A:80 D:70 |

10 assumptions (4 certain, 6 confident, 0 tentative, 0 unresolved).
