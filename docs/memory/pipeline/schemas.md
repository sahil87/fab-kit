---
type: memory
description: "Go workflow state machine, stage transitions and validation, status fields and JSON queries, runtime record schema, history record boundaries and best-effort logging, score and PR metadata, the archive ledger, and FKF log generation and index checks."
---
# Schemas

**Domain**: pipeline

## Overview

The single source of truth for the Fab workflow — stages, states, transitions, and validation rules — is the **Go state machine**: `src/go/fab/internal/status` (event-keyed transitions and their side-effects) and `src/go/fab/internal/statusfile` (stage order, progress schema, `.status.yaml` encode/decode). All scripts and skills query it via the `fab status` / `fab preflight` CLI surface rather than hardcoding workflow knowledge.

There is no declarative schema artifact (no `src/kit/schemas/workflow.yaml`) (c5tr): a declarative artifact nothing consumes re-creates an unenforced drift surface, so the schema lives only in code + tests (see the *Tested over declared* Design Principle below). `docs/specs/user-flow.md` points at the Go state machine.

## What the State Machine Defines

1. **States** — All valid progress values (`pending`, `active`, `ready`, `done`, `failed`, `skipped`)
   - Each state has an ID, a display symbol, and terminal semantics
   - `ready` means "stage work product exists, eligible for advancement or clarification" (non-terminal)
   - `skipped` means "stage intentionally bypassed" (terminal, symbol `⏭`). Allowed for all stages except intake
   - Terminal states (`done`, `skipped`) cannot transition without explicit reset

2. **Stages** — The workflow pipeline in execution order — 6 stages: `intake`, `apply`, `review`, `hydrate`, `ship`, `review-pr`. There is no `tasks` (qszh) or `spec` (j6cs) stage; plan generation is an apply-internal sub-step that produces a unified `plan.md` (`## Requirements` + `## Tasks` + `## Acceptance`). `allowedStates` contains neither a `tasks` nor a `spec` key, and `isValidStage("tasks")`/`isValidStage("spec")` both return false. `validateStage` returns a deprecation error for either removed stage (`spec` → `"spec" stage was removed — spec.md is now generated at apply entry. Use "apply".`).
   - Each stage has: ID, name, artifact, description, requirements, initial state, allowed states, commands
   - Stages execute in sequence with dependency validation
   - Per-stage allowed states (`AllowedStates` in status.go — both the `.status.yaml` validation source and the transition target-validation source; enumerated here (tb6f) so the documented spec pins the table the exhaustive matrix test asserts):

     | Stage | Allowed states |
     |-------|----------------|
     | `intake` | `active`, `ready`, `done` |
     | `apply` | `pending`, `active`, `ready`, `done`, `skipped` |
     | `review` | `pending`, `active`, `ready`, `done`, `failed`, `skipped` |
     | `hydrate` | `pending`, `active`, `ready`, `done`, `skipped` |
     | `ship` | `pending`, `active`, `done`, `skipped` |
     | `review-pr` | `pending`, `active`, `done`, `failed`, `skipped` |

3. **Transitions** — Valid state changes for each stage, event-keyed (event, from, to)
   - Default rules apply to all stages
   - Stage-specific overrides (e.g., `review` allows `fail` event)
   - Each transition is triggered by an event command (`start`, `advance`, `finish`, `reset`, `fail`, `skip`)
   - The complete event table (default rules + the review/review-pr overrides). Any (event, stage, from-state) cell outside it is rejected with a `no valid transition` error; a from-valid cell whose *target* the stage forbids is rejected by the target-state validation below:

     | Event | From | Target | Stages |
     |-------|------|--------|--------|
     | `start` | `pending` — review/review-pr also `failed` | `active` | all |
     | `advance` | `active` | `ready` | all except `ship`/`review-pr` (target `ready` forbidden) |
     | `finish` | `active`, `ready` | `done` | all |
     | `reset` | `done`, `ready`, `skipped` | `active` | all |
     | `skip` | `pending`, `active` | `skipped` | all except `intake` (target `skipped` forbidden) |
     | `fail` | `active` | `failed` | `review`/`review-pr` only |

   - `skip` event: `{pending,active} → skipped` with forward cascade (all downstream pending → skipped). No auto-activate
   - `finish` auto-activates the next pending stage — **except at the auto-advance terminal**: the auto-activation block in `status.Finish` is guarded by the exported `statusfile.AutoAdvanceTerminal = "ship"` (a named constant beside `StageOrder`), so finishing `ship` marks it `done` and leaves `review-pr` `pending`. `review-pr` stays a fully valid stage — the `start` row's `pending → active` covers it, and `/git-pr-review`'s Step 0 runs exactly that on every manual invocation — but no automatic path reaches it. `NextStage` is untouched (a pure stage-order lookup; `NextStage("ship")` still returns `"review-pr"`) — the guard lives at the `Finish` call site (see [change-lifecycle.md](/pipeline/change-lifecycle.md) § Design Decisions)
   - `reset` accepts `skipped` as a source state (`skipped → active` with downstream cascade to `pending`)
   - **Single-active-stage guard on `start` (baju)**: `status.Start` checks all stages in `StageOrder` before running any `pre` hook or mutating `.status.yaml`. If another stage is already `active`, it rejects the transition with `Cannot start stage '{stage}' — stage '{other}' is already active` and writes nothing, preserving `Validate`'s single-active-stage invariant (`activeCount <= 1`) at write time.
   - **Target-state validation (k4ge)**: `lookupTransition` validates the resolved target state against the stage's allowed states (a `validateTarget` helper applied to both the stage-override and the default resolution path). A schema-forbidden combination — `advance ship`/`advance review-pr` (target `ready`) or `skip intake` (target `skipped`) — exits non-zero with `Cannot {event} stage '{stage}' — target state '{state}' is not allowed for this stage` and writes nothing, instead of writing a state that permanently bricks `fab preflight` ("State 'ready' not allowed for stage ship"). The schema is the single constraint source, so any future forbidden combo is closed automatically. The now-unreachable `stageTransitions["review-pr"]["advance"]` override row in `status.go` is a recorded deletion candidate per the change plan (k4ge) — removing it is byte-identical behavior since the default `advance` row produces the same rejection. review widened the candidate (tb6f): the `advance`/`finish`/`reset` rows in *both* the review and review-pr overrides duplicate `defaultTransitions` byte-for-byte (only `start`/`fail` genuinely differ; `lookupTransition` falls through to the default table for events absent from a stage override), and the exhaustive matrix test now proves any such removal behavior-neutral
   - **Stage timing**. `applyMetricsSideEffect` opens the interval on entry to `active` and closes it on exit from that state, including `advance` and `fail`. It adds the exit duration to `active_s` when the start is usable. `fail` leaves `completed_at` empty. [Stage metrics](/pipeline/change-lifecycle.md#status-tracking-statusyaml)
   - **Cascade preserves stage totals**. Resetting or skipping a stage to `pending` or `skipped` preserves `iterations`, `first_started_at`, and `active_s` when `iterations > 0`, and clears the latest pass's `started_at`, `driver`, and `completed_at`. Entries with zero iterations are deleted. The same rules apply to every stage (k4ge, tb6f).
   - **Review cycle count**. The driver controls the count reported by `fab pr-meta` by activating review exactly once per rework cycle. An initial review plus N re-entries yields N+1 iterations. The `fail review` + `reset apply` pair preserves the count and `finish apply` activates review for the next attempt. [Per-cycle choreography](/pipeline/execution-skills.md#shared-pipeline-bracket-_pipelinemd)
   - **Exhaustively tested (tb6f)**: `internal/status/transitions_test.go` walks all 216 cells (6 stages × 6 events × 6 from-states) of the two tables above and asserts every cell's outcome — target state, forbidden-target rejection, or no-valid-transition rejection — against hand-written copies of the tables, deliberately NOT the implementation's own vars, so a table regression cannot silently rewrite the test's expectations. The enumerations in this doc and that test pin the same spec
   - **Stage-transition history is independent of the driver** (fgxx). The `driver` value only annotates metrics and history. For the same transition sequence and elapsed intervals, manual and sequencer runs produce the same ordered entries, including exit `state` and `duration_s`. The timestamps and optional driver annotation can differ. `TestHistoryShape_IdenticalRegardlessOfDriver` compares the driver-independent fields across runs.
   - **Adoption's `apply=skipped, review=active` is a transition COMPOSITION, not a new transition (t54n)**: `/fab-adopt` (see [execution-skills.md](/pipeline/execution-skills.md) § `/fab-adopt`) needs the honest end-state `apply: skipped`, `review: active`, `hydrate/ship/review-pr: pending` — apply cannot re-run for already-written code, but every later stage genuinely runs (late). **No new Go transition was added.** The state is composed from the two existing rows above, run in sequence: `fab status skip {name} apply` (`skip`: `{pending,active}→skipped` with forward cascade, so review/hydrate/ship/review-pr all cascade to `skipped`) then `fab status reset {name} review {driver}` (`reset`: accepts `skipped→active` per the row above, re-activating review and cascading *its* downstream — hydrate/ship/review-pr — back to `pending`). The net is exactly the target state, reached entirely through `lookupTransition`-validated cells (both `skip apply` and `reset review` are in-table). The `skip`-then-`reset` ordering matters: `skip apply` must run first so the forward cascade marks review `skipped`, giving `reset review` a valid `skipped` source. `iterations` is untouched (this is a fresh change with no prior review entry; the cascade-preserves-`iterations` rule above applies if a re-run ever re-enters). This reuse-over-invention is the schema half of the "adopt is the real pipeline entered late, with apply skipped" framing (t54n)

4. **Progression** — How to navigate the workflow
   - Current stage detection: first `active` or `ready` stage, or first `pending` after last `done`/`skipped`, or `review-pr` if all done/skipped (`CurrentStage`'s all-done fallback) (k4ge)
   - Next stage calculation: first `pending` stage with satisfied dependencies (prerequisites `done` or `skipped`)
   - Automatic pipeline completion: `ship` is `done` or `skipped`, yielding `display_stage: "ship"` and `display_state: "done"` or `"skipped"` (matching `AutoAdvanceTerminal = "ship"`, `fab status progress-line`, `fab pane map`, and HexoKit autopilot) (baju)
   - Archive eligibility: `hydrate` is `done` or `skipped` (`isArchivable` in `fab batch archive` and `/fab-archive` — distinct from pipeline completion; archiving does not require `ship: done`) (baju)

5. **Validation** — Rules for `.status.yaml` correctness
   - Exactly 0-1 active stages
   - States must be in `allowed_states` for that stage
   - Prerequisites must be satisfied before activation
   - Terminal states require explicit reset

6. **Stage numbers** — Display numbering for status output (1-indexed positions)

## Querying the State Machine

Neither scripts nor skills parse a schema file — all workflow queries go through the CLI surface:

- `fab status <event> <change> <stage>` — the event commands (`start`, `advance`, `finish`, `reset`, `fail`, `skip`) validate transitions inside `internal/status` and reject invalid ones with actionable errors
- `fab preflight [<change>]` — emits validated `stage` / `display_stage` / `display_state` / `progress` fields derived by the state machine

The full CLI reference in `$(fab kit-path)/skills/` spans `_cli-fab.md`, `_cli-fab-lifecycle.md`, `_cli-fab-pr.md`, `_cli-fab-docs.md`, and `_cli-fab-pane.md`. `_preamble.md` § Common fab Commands summarizes the core pipeline commands.

## `fab status` Read-Only Query `--json` (jx4w)

The **ten** read-only `fab status` query subcommands accept a `--json` boolean flag emitting a stable machine-readable document, satisfying toolkit principle №2 (commands whose output is consumed programmatically MUST offer a machine-readable format) — the constitution's Toolkit Standards article binds this repo to that standard. The flag is registered per-subcommand as `cmd.Flags().BoolVar(&jsonFlag, "json", false, "Output as JSON")`; `--json` is purely additive — the default (no-flag) text output is the stable surface existing line-parsing consumers (e.g. `git-pr.md`'s `get-issues` read) rely on.

The ten subcommands and their shapes:

| Subcommand | `--json` shape |
|------------|----------------|
| `confidence <change>` | `{"certain":N,"confident":N,"tentative":N,"unresolved":N,"score":F}` (object; `score` is a float — the retired `indicative` key is not emitted) |
| `plan <change>` | `{"generated":bool,"task_count":N,"acceptance_count":N,"acceptance_completed":N}` — the acceptance values use the **same live-acceptance read path as the text output** (see the Plan Block section) |
| `progress-map <change>` | `[{"stage":"intake","state":"done"},…]` — an **ordered array**, not a map (a Go map marshals keys alphabetically and would destroy pipeline stage order) |
| `display-stage <change>` | `{"stage":"apply","state":"active"}` |
| `current-stage <change>` | `{"stage":"apply"}` |
| `all-stages` | `["intake","apply","review","hydrate","ship","review-pr"]` (bare string array, no `<change>` arg) |
| `get-issues <change>` | `["DEV-988"]` — empty slice → `[]`, never `null` |
| `get-prs <change>` | `["https://…/pull/42"]` — empty slice → `[]`, never `null` |
| `get-summary <change>` | `{"summary":"…"}` — object-wrapped (not a bare string) so fields can be added additively; empty/absent summary → `{"summary":""}` |
| `get-base-branch <change>` | `{"base_branch":"main"}` — object-wrapped like `get-summary`; absent → `{"base_branch":""}` |

**Excluded — the two non-data query subcommands carry no `--json`**: `progress-line` (visual decoration for human status lines, not programmatic data — principle №2 scopes the MUST to programmatically-consumed output) and `validate-status-file` (its contract is the exit code; it emits no data).

**Emit mechanics** follow the `fab dispatch status --json` precedent (`dispatchStatusJSON`): a shared `encodeJSON(cmd, v)` helper in `cmd/fab/status.go` renders via `json.NewEncoder(cmd.OutOrStdout())` with `enc.SetIndent("", "  ")` (two-space indent, trailing newline from `Encode`). Object shapes are named `xxxJSON` struct types with `json:` tags (`confidenceJSON`/`planJSON`/`stageStateJSON`/`currentStageJSON`/`summaryJSON`; `progress-map` reuses `stageStateJSON` in a slice); ordered/list shapes emit bare Go slices (the `get-issues`/`get-prs` branches copy into a non-nil `make([]string, 0, …)` so an empty list marshals as `[]`, not `null`). JSON keys are snake_case matching the `.status.yaml` field names.

**No `schema_version` field** — stability is guaranteed by the additive-only evolution rule (new fields optional), matching both existing fab `--json` surfaces (`dispatch status`, `config explain`), neither of which carries a version field. A version field can be added later without breaking consumers.

The `plan --json` path computes the live-acceptance values **once** (before the `if jsonFlag` render branch) so the text and JSON paths render one shared source of truth and cannot drift — the `LiveAcceptance(changeDir)`-preferred-over-cache read described in the Plan Block section is used by both. The read-only query path stays lock-free (`loadStatus`; readers rely on `Save`'s temp+rename atomicity — no flock).

The YAML emitters (`fab preflight`, `fab impact`, `fab score`) already produce a stable machine-parseable schema and are out of scope for this addition — they were never flagged by principle №2. Per-row CLI detail is in `_cli-fab.md` § fab status.

## Design Principles

1. **Single Source of Truth** — one canonical definition in code, queried by all consumers via the CLI
2. **Validated** — transitions are enforced at runtime by the event commands; invalid transitions are rejected, never silently coerced
3. **Tested over declared** (c5tr) — the schema lives where it cannot drift: `internal/status`/`internal/statusfile` plus their Go test suite. The declarative-artifact approach was retired after `workflow.yaml` proved unenforceable — nothing consumed it, so nothing noticed it describing a retired pipeline

## `.status.yaml` Stage Driver Encoding

`stage_metrics.<stage>.driver` is an optional string in the flow-style stage metrics map. `internal/statusfile.encodeStageDriver` writes identifiers such as `fab-new` and `git-pr` as plain scalars. A name is eligible for plain style if it matches `^[A-Za-z][A-Za-z0-9_-]*$` and is outside the case-insensitive reserved set `y`, `n`, `yes`, `no`, `on`, `off`, `true`, `false`, `null`. Other values are double-quoted, so names such as `on`, `123` and `0x10000000000000000` decode as strings in both YAML 1.1 and 1.2. An empty driver is omitted. See [change-lifecycle.md](/pipeline/change-lifecycle.md) § Status Tracking for the stage metrics lifecycle.

## `.status.yaml` Plan Block (qszh)

Every `.status.yaml` SHALL contain a `plan:` block describing the apply-stage artifact (`plan.md`):

```yaml
plan:
  generated: false      # bool — true after first plan.md write
  task_count: 0         # int — count of - [ ] + - [x] items in ## Tasks section
  acceptance_count: 0   # int — count of - [ ] + - [x] items in ## Acceptance section
  acceptance_completed: 0  # int — count of - [x] items in ## Acceptance section
```

The `progress` block contains exactly 6 keys (no `tasks` or `spec` key):

```yaml
progress:
  intake: pending
  apply: pending
  review: pending
  hydrate: pending
  ship: pending
  review-pr: pending
```

`StageOrder` is `["intake", "apply", "review", "hydrate", "ship", "review-pr"]` (length 6). `StageNumber("apply") == 2`; `NextStage("intake")` returns `"apply"`. `NextStage("ship")` still returns `"review-pr"` — `NextStage` is a pure stage-order lookup; the auto-advance terminal is the separate exported constant `AutoAdvanceTerminal = "ship"` beside `StageOrder`, consulted only by `status.Finish`'s auto-activation guard, so `review-pr` remains in the order without being auto-reached. An orphan `progress.spec` key on an un-migrated `.status.yaml` is tolerated on load (`Validate()` skips it; `GetProgressMap()` omits it; a subsequent `Save` may preserve it via raw-node passthrough) — only the `1.9.7-to-1.10.0` migration removes it. The `set-acceptance` CLI command (`fab status set-acceptance <change> <field> <value>`) updates `plan:` block fields; the legacy `set-checklist` errors immediately with a pointer to `set-acceptance`.

The `Load()` function is tolerant of legacy `.status.yaml` files: it upgrades a `checklist:` block to a `plan:` raw mapping with field migration (`completed → acceptance_completed`, `total → acceptance_count`) and drops `checklist:` when both blocks coexist. The `1.8.0-to-1.9.0.md` migration rewrites in-flight `.status.yaml` files to the new schema (drops `progress.tasks`, replaces `checklist:` with `plan:`); the `1.9.7-to-1.10.0.md` migration drops `progress.spec`; see [migrations.md](/distribution/migrations.md).

The apply-stage `plan.md` uses stable top-level headings for `## Requirements`, `## Tasks`, and `## Acceptance` (j6cs). The optional review-owned `## Deferred Findings` has its own stable heading and uses plain bullets without checkboxes. Status counters scan only the bounded task and acceptance sections, so deferred findings leave them unchanged (jtvt). See [Templates](/memory-docs/templates.md#planmd).

**`acceptance_completed`/`acceptance_count` are read-time-derived; the `plan:` counter is a cache (jznd) (y022).** Acceptance progress is the truth on disk (jznd): `status.LiveAcceptance(changeDir) (done, total int, ok bool)` (`internal/status/acceptance.go`) counts the `## Acceptance` checkboxes in `{changeDir}/plan.md` at READ time via the existing `artifact.HasSectionHeading` + `CountSectionItemsBounded`/`CountCompletedSectionItemsBounded`, and the read sites — `internal/preflight`, `internal/prmeta` (`Gather`, both the plan.md and legacy tasks.md branches), and `cmd/fab status plan` — prefer the live count over the persisted `plan.acceptance_*` counter. The `plan:` counter remains a write-time **cache/fallback**, used only when `LiveAcceptance` returns `ok=false` (no `plan.md`, or no `## Acceptance` heading — e.g. an intake-only or pre-plan change). The counter's writer is the pull-based `fab status refresh` (`internal/refresh.Refresh`), self-healed at the transition seams (`fab status advance`/`finish`, `fab preflight`) (y022) — a refresh-bypassing mutation (`sed`, a direct `.status.yaml` edit, or a checkbox toggled by a tool/agent that never runs `fab status refresh`) cannot make the readers report a stale number. `fab status plan`'s `--json` form shares this exact read path: it computes the live-acceptance-preferred values once, before branching on the flag, so the text and JSON renderings never diverge (see the `fab status` Read-Only Query `--json` section above). `fab score` is out of scope (it reads `intake.md` only — see [_shared/configuration.md](/_shared/configuration.md) and the `score-binary-source-version-skew` note).

## `.status.yaml` Change-Type Fields (jznd)

`.status.yaml` carries a top-level `change_type` (the inferred/explicit taxonomy slot — `feat`/`fix`/`refactor`/`docs`/`test`/`ci`/`chore`) and a companion `change_type_source` enum (jznd) recording **how** that type was set:

```yaml
change_type: feat
change_type_source: explicit   # inferred | explicit ; absent/empty == inferred (back-compat)
```

- **`change_type_source`** is `inferred` (default) or `explicit`. The field is serialized only when non-empty (`yaml:"change_type_source,omitempty"`, inserted on a sparse document like `change_type` via `insertKey`/`syncToRaw`); an absent/empty value decodes as the `inferred`-equivalent, so every pre-jznd change behaves exactly as before. Exported constants `statusfile.SourceInferred`/`SourceExplicit`.
- **`fab status set-change-type` always marks the source `explicit`** (writes both `change_type` and `change_type_source: explicit`).
- **`fab status refresh` (`internal/refresh.Refresh`) applies inference and overwrites `change_type` ONLY when `change_type_source` is absent or `inferred`.** When it is `explicit` refresh skips both `InferChangeType` and the type overwrite — a human-corrected type survives all subsequent intake re-writes (the pre-jznd silent-revert race is gone). Acceptance counting and the rest of refresh's bookkeeping still run regardless. This recompute is pull-based — self-healed at the transition seams (`fab status advance`/`finish`, `fab preflight`), never a harness hook (y022). See [planning-skills.md](/pipeline/planning-skills.md) § Change-Type Inference Is Pull-Based, Explicit Set Is Sticky for the skill-side contract.

The `fix` classifier is a candidate regex plus a post-match guard — `fixCandidateRegex` + `fixSignal` (RE2 treats `-` as a word boundary, so the bare regex alone would match inside hyphenated compounds) (jznd): a passing `must-fix`/`must fix` in an otherwise-feature intake does not classify `fix`, while `bug-fix`/`hot-fix`/`bug-free` and standalone `fix`/`bug`/`broken`/`regression` do.

## `.status.yaml` `summary` Field (5943)

`.status.yaml` MAY carry a top-level optional `summary` string (5943) — the per-change one-line log summary, the FKF C-lite source line `fab docs-index docs/memory` joins with git history to generate `log.md` (see [fkf.md](../../specs/fkf.md) §6.3 and the **`log.md` C-lite Schema (bmzo)** section below).

```yaml
summary: "added the .status.yaml summary field + migration"   # optional; absent/empty == no summary
```

- **`summary`** is modeled **exactly** on `change_type_source`: `yaml:"summary,omitempty"`, serialized only when non-empty, dropped on write when empty (`syncToRaw` `case "summary"` → `dropKeyAt`), and inserted before `last_updated` on a sparse document that lacks the key (`insertKey`, same as `change_type_source`/`true_impact`). An absent/empty `summary` decodes to `""` and round-trips to absent, so every pre-5943 change behaves exactly as before. The `StatusFile.Summary` field (`internal/statusfile`) is decoded by `Load()`'s explicit `switch key` (not pure struct-tag decode — `Load` walks the raw mapping).
- **`fab status set-summary <change> <text>`** sets the field and `Save`s via `status.SetSummary` (the conflict-free write path — each change touches only its own `.status.yaml`). Unlike `set-change-type` it has **no** `change_type_source: explicit`-style sticky side effect — `summary` has no inferring hook to guard against. An empty text clears the field.
- **`fab status get-summary <change>`** prints `st.Summary` via the lock-free `loadStatus` reader. An absent/empty summary prints an empty line (graceful absence — the generator falls back to the change slug). Its `--json` form emits `{"summary":"…"}` (empty → `{"summary":""}`) — see the `fab status` Read-Only Query `--json` section above.
- **Authoring**: the summary is written once during the change — hydrate records it via `fab status set-summary` (8fr5), or it is carried from the intake (§6.3). `fab docs-index docs/memory` only **reads** the field (joining it into `log.md`) — it never writes it (bmzo).
- The template (`src/kit/templates/status.yaml`) seeds `summary: ""` between `prs: []` and `# true_impact`/`last_updated`. Migration `2.4.2-to-2.5.0` adds `summary: ""` to in-flight `fab/changes/*/.status.yaml` (before `last_updated`, idempotent, leaving files that already have the key intact).

## `.status.yaml` `base_branch` Field

`.status.yaml` can carry a top-level `base_branch` string with a plain branch name such as `main` or a stacked change’s parent. It records the preferred branch for the change’s review, Impact, and PR target (vy27). Resolution can fall back when the field is empty or its exact remote-tracking ref has vanished.

```yaml
base_branch: main            # optional; consumers apply their fallback rules when absent
```

- The field is modeled exactly on `summary`: `yaml:"base_branch,omitempty"`, decoded by `Load()`'s explicit key switch, dropped on write when empty (`syncToRaw` → `dropKeyAt`), and inserted before `last_updated` on a sparse document that lacks the key (`insertKey` — the mz4q F07 sparse-key insertion; without it the field would be silently dropped on save). An absent/empty value decodes to `""` and round-trips to absent, so every pre-vy27 change behaves exactly as before. The status template carries **no placeholder** — only a comment line in the style of the `# true_impact:` comment — because `fab change new` runs before any branch exists, so seeding a value would be a guess.
- **`fab status set-base-branch <change> <branch>`** writes the field under the status flock (`withStatusLock` → `status.SetBaseBranch`). A non-empty branch is required (an empty value exits non-zero and writes nothing — unlike `SetSummary`, clearing is not a use case); remote existence is NOT validated (HexoKit's operator may record a dependency branch that has not been pushed yet).
- **`fab status get-base-branch <change> [--json]`** reads the raw value and prints an empty line when the field is absent. With `--json` it emits `{"base_branch":"…"}`, with an empty string for an absent field. The branch-creation skills use this query for their write-if-absent check.
- **Writers**: the branch-creation twins `/git-branch` Step 4 and `/fab-new` Step 11 record it when the change's branch is created (create/rename/`--track` always; the already-active/checked-out no-op cases write-if-absent), and HexoKit's operator in `stacked-prs` mode records the dependency branch (see [change-lifecycle.md](/pipeline/change-lifecycle.md) § Git Integration and [runtime/operator.md](/runtime/operator.md)). No stage auto-populates it, and `fab status refresh` never writes or clears it — it is not artifact-derived (hooks-may-enhance-never-own). An unactivated `/fab-draft` has no `base_branch`. `/fab-adopt` records the branch it selected from the open PR or repository default during diff preparation.
- Review and `/git-pr` call `fab resolve --base-branch [<change>]` for the effective branch name. Review verifies the selected ref before diffing. `/git-pr` uses the fully qualified remote ref for its rebase and passes the plain name to `gh pr create --base`. `/fab-adopt` selects its initial diff base before creating a status file. See [execution-skills.md](/pipeline/execution-skills.md).
- `fab pr-meta` and `WriteTrueImpact` use `impact.ResolveBaseRef` followed by `impact.MergeBase` for their local diff base.

### Local Impact Base Resolution

`impact.ResolveBaseRef(repoDir, baseBranch)` checks the recorded branch, the full symbolic target of `refs/remotes/origin/HEAD` under `refs/remotes/origin/`, then `main` and `master`, in that order. Checks use `git show-ref --verify --quiet` on the exact `refs/remotes/origin/<name>` ref. It returns `origin/<name>` for the first match or `""` when the local chain is exhausted.

`impact.MergeBase(repoDir, baseRef)` resolves `origin/<name>` to the OID of `refs/remotes/origin/<name>` with `git show-ref --verify --hash`, then computes the merge-base against `HEAD` using that OID. It passes other non-empty inputs through to `git merge-base`. An empty ref, a missing remote-tracking ref, or failure to compute a merge-base returns an error. Both helpers run Git in `repoDir`, with an empty directory argument using the process working directory. `fab impact <base> <head>` takes its diff endpoints from the caller.

The CLI’s `impact.ResolveBaseBranch` and `impact.ResolveDefaultBranch` share the applicable local checks for the recorded branch and the remote HEAD target. They return plain branch names and strip only the trailing line ending from names read from Git or `gh`. With neither preferred ref available, the CLI can select a GitHub default that has yet to be fetched, and its final fallback is literal `master`. Impact uses only local refs, so the two paths can select different bases when the remote HEAD is missing or dangling.

## Archive Ledger

`fab/changes/archive.jsonl` is the tracked registry of archived changes. It is created on first append. The scaffold creates the active `fab/changes/` directory without precreating a ledger or legacy archive tree.

Each record is one compact newline-terminated JSON object. The writer emits the following keys in order.

| Key | Value |
|-----|-------|
| `id` | Four-character change ID |
| `name` | Full change folder name |
| `title` | Display title |
| `summary` | One-line summary string or `""` |
| `prs` | JSON array of PR URLs or `[]` |
| `path` | Repo-relative, forward-slash Git path of the folder at deletion |

The reader treats an absent file as an empty ledger, ignores blank lines, and includes the line number in malformed-record errors. Lookup prefers exact four-character IDs, then exact full names, then case-insensitive name substrings. Append adds new names at the end and deduplicates by full name. Removal rewrites the ledger atomically and preserves every other line byte-for-byte. [Archive and restore operations](/pipeline/change-lifecycle.md#archiving-a-change)

## `log.md` C-lite Schema (bmzo)

`fab docs-index docs/memory` emits a generated **per-folder `log.md`** (FKF §6 — see [fkf.md](../../specs/fkf.md)) for every domain and sub-domain folder with attributable git history, alongside the `index.md` tiers (bmzo). It is the C-lite change log; the generator code lives in `src/go/fab/internal/memoryindex/` (`log.go` `RenderLog` + `memoryindex.go` `GatherLogs`/`gatherChangeRegistry`/`attributeCommit`), and the CLI surface is documented in `_cli-fab-docs.md` § fab docs-index. The memory-side doc lives in [memory-docs/templates.md](/memory-docs/templates.md) § Generated `log.md`; this section records the **schema/data-linkage** half.

**The two-source C-lite join (the schema-relevant part):**

1. **Git history** — the *when* / *which-file* / *per-commit name-status*, taken from a **single batched pass**: `git log -c core.quotepath=off --date=short --format=<NUL %ad US %s> --name-status -- docs/memory`. The one pass yields an ordered per-path commit list (`commitsByPath` — `(date, subject, status)` tuples) (bmzo), whose sole consumer is `log.md` — the index is dateless / content-only (ugde). No per-file `git log` spawn exists (F34 invariant) (pw3k).
2. **Change summary.** `gatherChangeRegistry` reads active summaries from `.status.yaml` and archived names and summaries from `fab/changes/archive.jsonl`. The last ledger record for an ID takes precedence. The legacy tree supplies IDs absent from both sources, in folder-name order so repeated legacy IDs resolve consistently with migration. A malformed ledger fails the registry read. The log uses the registered summary or the change slug when the summary is empty.

**`LogData`/`LogEntry` render contract** (pure `RenderLog(LogData) string`, mirroring `RenderRoot`/`RenderDomain`): `LogData{Title, Entries []LogEntry}`; `LogEntry{Date, Verb, FileBase, BundleRelPath, Summary, ChangeID}`. Output is `# Log — {Title}` + the `Do not hand-edit` generated comment, then entries **date-grouped, newest date first** (`## YYYY-MM-DD`), each `- {**Verb** }[base](/{domain}[/{sub}]/base.md) — {summary-or-slug} ({change-id})`. Intra-date order is a stable sort (date desc, then file base, then change-id) so output is byte-stable / idempotent. Verb derivation maps git name-status `A`→`**Creation**`, `D`→`**Deprecation**`, `M`/`R`/`C`/`T`→`**Update**`, else omit (optional per §6.2). Links are **bundle-relative** (FKF §7 — `/`-rooted, resolved from `docs/memory/`). A folder with zero attributable commits is **skipped** (no empty file — Design Decision: target set = "folders with history").

**change-id join is registry-gated, with graceful degradation.** `attributeCommit` recovers a `{YYMMDD}-{XXXX}-{slug}` folder token (or a bare registered `{XXXX}`) from the commit **subject** and gates it against the registry — a token only counts when it maps to a known change, so the join is authoritative and false-positive-free. The merge-commit branch token (`Merge pull request #N from owner/<folder>`) is the only recoverable shape and works **only on legacy true-merge history**; against this repo's squash-merged history (subjects `feat: … (#NNN)` carry no branch token, transient branch refs gone) it recovers **≈0 ids in practice**, so most entries take the degraded path — the `(change-id)` token is **omitted** and the descriptive line falls back to the commit subject (still a conflict-free git projection), never erroring. The format physically exists now and self-heals as FKF-era changes land curated summaries on attributable commits. (This is the realizable form of intake assumption #12's "branch/merge graph" framing — a live `git branch --contains` walk is not realizable from `git log` alone in a fresh clone/CI, so the join uses registry-gated message-token recovery instead.)

**FKF frontmatter (generator-owned).** `RenderRoot` prepends `---\nfkf_version: "0.1"\n---` to the **root** `docs/memory/index.md` only (FKF §8); no other index tier carries it. The generator also **preserves** `type: memory` when round-tripping a file it owns (the §3.1 constant) but does NOT author or bulk-stamp it into topic files (authoring is the memory writers' job — the generator never bulk-stamps).

**Extended `--check` loss tiers (the classifier linkage).** `log.md` and the FKF frontmatter join the `Classify`/`CheckTarget` drift surface in `loss.go`, but only ever as **benign drift (TierBenignDrift, exit 1)** — a new `IsLog` flag on `CheckTarget` short-circuits the index-row destructive-loss detectors (description/tombstone/grouping are row-table-shaped and meaningless on a git-projected log). There is **no new tier-2 `LossCategory`** (bmzo) (OQ4/assumption #9 decision): the `LossCategory` enum (`description`/`tombstone`/`grouping`) is unchanged, so the `--json` `losses[].category` enum is **unchanged** (the `{"tier", "drift", "losses":[{"category","path","detail"}]}` shape is additive-stable). A stale `log.md` or absent or changed `fkf_version` frontmatter contributes benign drift. Navigation loss still takes precedence on any run. The exit-code/`--json` contract otherwise matches the existing `fab docs-index docs/memory --check` surface (see [memory-docs/templates.md](/memory-docs/templates.md) § Memory Tree Shape for the `/docs-reorg-memory` consumer of the `--json` losses). The `--check` *comparison basis* under freeze-on-write (tayp) is described in the section below.

## Freeze-on-Write `log.md` Generation (tayp)

`fab docs-index docs/memory` does not regenerate a `log.md` as a *pure function of live git state* — git history is not fixed (squash-merge rewrites commit subjects/counts, branch-deletion makes the original commits unreachable), so a from-scratch projection would differ per contributor and across time, churning unrelated `log.md` files on any `docs/memory/` touch and keeping `--check` permanently red (a Constitution III violation in practice). Freeze-on-write is the premise instead: *the existing `log.md` is authoritative; never re-derive what's already written* (tayp) — the `log.seed.md` frozen-store discipline (the seed-merge section below) generalized to the whole log after first write. The generator code lives in `src/go/fab/internal/memoryindex/` (`log.go` `parseLog`; `memoryindex.go` `buildLogTarget`/`appendNewEntries`/`gatherLogEntries`/`GatherLogs`); the CLI surface is in `_cli-fab-docs.md` § fab docs-index, the normative spec in [fkf.md](../../specs/fkf.md) §6.4, and the memory-doc consumer view in [memory-docs/templates.md](/memory-docs/templates.md) § Generated `log.md`. This section records the **schema/data-linkage** half.

- **Write-once / append-only (the core architecture).** `buildLogTarget` reads each folder's existing `log.md`, parses it back into `[]LogEntry` via the new **`parseLog`** (the inverse of `RenderLog`, sharing `parseSeedLog`'s entry-line grammar — `log.go` extracts a shared `parseLogBody` so the grammar is single-sourced, not copy-pasted from `seed.go`), and treats those entries as **immutable** — never reworded, re-dated, or dropped. The live-git projection (`gatherLogEntries`) is used **only to discover NEW entries to append**; the merged `existing ∪ appended ∪ seed` set re-renders through the unchanged pure `RenderLog`. A re-run on the same git state is a byte-for-byte no-op (idempotence — Constitution III).
- **Append/dedup key = `(FileBase, ChangeID)`, NOT commit-id.** `appendNewEntries` keys on the `(FileBase, ChangeID)` pair (`appendKey` joins the two with a US byte). Only an **attributable** projected entry (`ChangeID != ""` — its commit resolved via `attributeCommit` to a registry change-id) participates: it is appended only when no existing entry already records that pair. The git commit hash (`%H`) is deliberately **not** the key — squash + branch-delete makes the hash unreachable (the exact operation being defended), whereas the change-id survives in the change folder name and the registry, independent of git (intake Origin #4). Re-running, or re-projecting after a squash that *preserved* the change token, is a no-op (TC1/TC3).
- **Unattributable commits are frozen, not re-projected.** A commit `attributeCommit` cannot resolve (migration, docs-reorg, direct-`main` edit, or a squash that dropped the branch token) has no change-id to key an append on. `gatherLogEntries` takes a `projectUnattributable bool` parameter that gates the unattributable branch (the `else` that sets `summary = touch.Subject`): a new unattributable commit is projected **only when the gate is open**, otherwise dropped. Frozen unattributable lines already in `log.md` stay verbatim (preserved by `appendNewEntries`, which carries every existing entry through unconditionally). *Accepted tradeoff*: future migration/reorg commits leave no log trace — tooling commits, not memory-domain history (the rule that produced 0 churn on the loom prototype across 42 folders, TC4).
- **Bootstrap is not a special mode.** `bootstrap := len(existing) == 0` in `buildLogTarget`; the unattributable-projection gate opens when `bootstrap || rebuild`. The first run on a folder with no `log.md` is simply the first append into an empty log (plus the `log.seed.md` seed-merge), projecting-and-freezing unattributable commits through the **same** code path as every later run. There is deliberately **no `--first-generation` flag** (it would invite a re-run that re-introduces churn, intake §4).
- **`--rebuild` flag (destructive escape hatch).** `fab docs-index docs/memory --rebuild` threads `rebuild=true` through `GatherLogs`/`buildLogTarget`: the existing log is **discarded** (not read back) and every entry re-projected from current git — the pre-freeze pure-projection behavior, made explicit and opt-in (it re-projects unattributable commits too). It can rewrite or drop frozen lines, so it is **destructive** — for a corrupted frozen log or a deliberate re-baseline, never the default path. The 2.5.5→2.6.0 re-baseline migration is its sole production use (see [migrations.md](/distribution/migrations.md)). `cmd/fab/memory_index.go` passes `rebuild && !check` to `GatherLogs`, so `--rebuild` is **ignored with `--check`** (which never writes).
- **`--check` redesign — superset-PASS, missing/hand-edit FAIL (the classifier linkage).** Under freeze-on-write, byte-equality is the *wrong* check — a valid frozen log legitimately contains lines not derivable from current git (squashed-away commits). The realization (Design Decision 3, the proven-minimal one): `--check` makes each log `CheckTarget.Rendered` the **freeze-on-write merge result** (`rebuild=false`), so the existing byte-compare in `Classify` already expresses the right verdict without new tier machinery — **PASS** when the committed log is a valid superset of the merge (the merge reproduces the committed bytes — it appends nothing new, so the committed log carries every entry the merge would plus extra frozen lines, R7/TC7), **benign FAIL** when the merge appends a **missing** attributable `(file-base, change-id)` entry the committed log lacks (R8/TC8 — someone forgot to regenerate-and-commit) or cannot reproduce a **hand-edited** frozen line (R9/TC9 — single-writer discipline violated; a clean reword that round-trips through the §6.2 grammar is, by design, accepted as the new frozen truth). All `log.md` `--check` drift stays **benign (tier 1)** — `IsLog` still short-circuits the index-only destructive-loss detectors and there is **no new tier-2 `LossCategory`** (tayp) (R10/TC10 — the `loss.go` tier enum and the `--json` `losses[].category` shape are unchanged; the subset/superset semantics live entirely in the cmd's choice of `Rendered`, not a bespoke `loss.go` comparator).

## `log.seed.md` Seed-Merge (FKF cutover crux)

The FKF cutover (change 4/4) (oovf) had to preserve **651 pre-FKF `## Changelog` rows** verbatim (DECISION b — faithful preservation over a slug-only git projection) while keeping `log.md` a generated single-writer output. Those rows carry their **own authored dates** and have **no live `.status.yaml` `summary:`** to project from (the changes are shipped/archived), so the two-source join (bmzo) (git history ⋈ live `summary:`) cannot regenerate them. The resolution: teach `fab docs-index docs/memory` a **seed-merge** — it reads a per-folder curated sidecar and merges those entries beneath the git-projected ones. This section records the schema/data-linkage half; the CLI surface is in `_cli-fab-docs.md` § fab docs-index and the memory-doc consumer view in [memory-docs/templates.md](/memory-docs/templates.md) § Generated `log.md`.

- **`log.seed.md` is an INPUT, not output (the single-writer invariant holds).** The sidecar `log.seed.md` (`seedFileName` const in `seed.go`) sits alongside the generated `log.md` in each domain/sub-domain folder. It is curated — like `description:` frontmatter — and `fab docs-index docs/memory` only ever **reads** it, never writes it. So the FKF §5/§6 single-writer / byte-stable discipline is preserved: the generator stays the sole writer of `log.md`; the seed is just another gathered input. It is excluded from `gatherFiles` / `gatherLogEntries` exactly as `index.md` / `log.md` are — so it is **never a topic-index row** and never re-read as history.
- **Parse contract — `parseSeedLog` is `RenderLog`'s inverse.** `parseSeedLog(content string) []LogEntry` (pure, in `seed.go`) parses the FKF §6.2 rendered shape — `## YYYY-MM-DD` date headings and `- {**Verb** }[base](/bundle/rel.md) — summary{ (id)}` bullets — into the **same** `LogEntry{Date, Verb, FileBase, BundleRelPath, Summary, ChangeID}` shape the render contract (bmzo) uses (no parallel struct). A parse∘render round trip is the identity on well-formed entries. The seed's own date heading is preserved verbatim as `LogEntry.Date` (the pre-FKF changelog `Date` column — independent of git). The leading bold verb and trailing `(id)` token are both optional; `splitTrailingID` peels the id **only** when the last parenthesized group is space-free (so an in-prose `(#42)` or `(some aside)` is not mistaken for a change-id), and a missing-cell `—` summary round-trips to `""`. Malformed lines (no link cell, no ` — ` separator) are skipped, not errored.
- **Merge — concatenate-then-dedupe, ordering delegated to `RenderLog`.** `mergeSeedEntries(projected, seed []LogEntry) []LogEntry` unions the two slices, de-duplicating any seed entry **byte-equal** to a projected entry (full `LogEntry` struct equality — Date/Verb/FileBase/BundleRelPath/Summary/ChangeID) via a `map[LogEntry]bool`. Projected entries are appended first so that, within a date, git-projected lines render ahead of seed lines. The function does **no sorting** — it relies on `RenderLog`'s existing stable date-group sort (date desc, then file base, then change-id) for deterministic byte-stable output. The read-from-disk wiring (load `{folder}/log.seed.md` when present, `parseSeedLog`, `mergeSeedEntries` before `RenderLog`) lives in `memoryindex.go`'s `GatherLogs`/`buildLogTarget` alongside the other I/O, keeping `seed.go` pure.
- **Seed-only folders still emit a `log.md`.** A folder whose only history is a `log.seed.md` (no attributable git commits) still produces a `log.md` — the `GatherLogs` "skip folders with no history" short-circuit is relaxed so the target set is "folders with git history **or** a seed."
- **Idempotent (Constitution III).** A re-run on an unchanged tree is byte-stable: a seed entry that already matches a projected entry is dropped, so no duplication accumulates and `--check` exits 0.
- **Loss tier unchanged — seed-merge stays benign.** A `log.md` whose drift is driven by merged seed entries classifies as **benign drift (tier 1)**, never destructive loss. The existing `IsLog` guard (bmzo) already routes all `log.md` drift to benign and short-circuits the row-table detectors; the seed-merge adds **no new tier-2 `LossCategory`** (the enum and the `--json` `losses[].category` shape are unchanged — additive-stable) (bmzo). The preserved seed is never reported as loss (`loss_test.go` pins this with a regression test).
- **Seed entries are also the recovery path for the squash-token-drop class.** When a real registered change's squash-merge subject dropped the change token, no future regen can project its memory edits (the FKF §6.4 unattributable class). The recovery: author rows in the FKF §6.2 shape under the correct original date, using the change's `.status.yaml` `summary:` and its bare change-id; the seed-merge byte-equal dedup keeps every regen idempotent. (260811-lgat)

## Blocking Content Class + Advisory Debt-Meter Warnings `--check`

`fab docs-index docs/memory` validates each memory file's leading frontmatter and `description:` value, with a **deliberate asymmetry** on `--check`: a **blocking content class BLOCKS** (fails `--check` independent of index drift) while a family of **advisory warnings NAG** (advisory stderr only, never affect the exit code). The frontmatter-corruption primitive lives in `src/go/fab/internal/frontmatter/` (`Validate`); the description/body scans and warnings are surfaced by `internal/memoryindex` (`Gather` → `frontmatterWarnings` + the per-topic-file body scans); the blocking wiring is in `cmd/fab/memory_index.go`. The CLI surface is documented in `_cli-fab-docs.md` § fab docs-index, the normative spec in [fkf.md](../../specs/fkf.md) §3.2, and the memory-doc consumer views in [memory-docs/templates.md](/memory-docs/templates.md) § Blocking Content Class and [memory-docs/hydrate.md](/memory-docs/hydrate.md). This section records the **schema/exit-code-linkage** half.

**Why validation must run independent of drift.** The index render reads each file's `description:` **verbatim** (`frontmatter.Field`); an *offending* description therefore propagates into the generated row silently — and the drift comparison alone provably exits 0 on it, because the committed row is byte-identical to what regeneration produces from the same source (the index is a pure function of content — garbage in == garbage out, bloat in == bloat out). So the blocking checks run as a **separate read**, not a drift comparison.

**Four blocking signatures.** The blocking content class has four kinds, validated on topic files AND domain/sub-domain `index.md` stubs (the same scope as the malformed checks):

- **`KindMalformedFence`** / **`KindMalformedDescription`** — the two frontmatter-corruption signatures from `internal/frontmatter.Validate(filePath) []Finding`, sharing `Field`'s line-based grammar (line-1 `---`, scan for the standalone closing `---`, `stripQuotes` on the extracted value) so parser and validator cannot diverge: **(a)** an **unclosed fence** — the file opens with `---` on line 1 but has no subsequent standalone `---`; **(b)** a **quote-strip failure** — a `description:` value that begins with a quote (`"`/`'`) but fails `stripQuotes`, e.g. the loom glued-fence corruption `description: "…text…"---` (the glued closing fence also removes the fence, so that one file reports **both** signatures).
- **`KindDescriptionChangeID`** — a **registry-gated** change-id in the `description:` value (mxgu). A token counts only when it resolves against the same active-folder, archive-ledger, and legacy-fallback registry — a full `YYMMDD-XXXX-slug` folder-name token whose folder is registered, or a bare registered 4-char id in a banned shape (a `(d9rs)`-style parenthesized citation, a `— xu0k`-style suffix — the separator set includes `—`/`*` so a glued `—xu0k` or bolded `**xu0k**` cannot escape — or a bare registered-id token). The same false-positive-free gating `attributeCommit` uses for `log.md`, so `code`/`yaml`/any unregistered 4-char word never trips it. The registry is gathered **once** via `gatherChangeRegistry(fabRoot)` in `Gather` and threaded into `frontmatterWarnings` (the same single-registry-pass `log.md` already uses).
- **`KindDescriptionOverCap`** — a `description:` value **strictly longer than `DescriptionBlockingLenThreshold = 1000` runes** (2× the 500 soft cap, measured in runes on the quote-stripped value). The 501–1000 range keeps emitting today's advisory length warning.

**Advisory warning kinds (`internal/memoryindex`).** `Gather` also appends, none blocking: `KindDescriptionLength` (the 501–1000 trim nag — `DescriptionLenWarnThreshold = 500`, `>`-strict so 501 warns, 500 does not, measured in runes) and four per-topic-file body debt meters (topic files only — index.md/log.md/log.seed.md excluded) (mxgu): `KindNarrationDensity` (body narration markers reach `NarrationMarkerWarnThreshold = 5` — the transition stems `no longer`/`previously`/`renamed`/`supersed` plus registry-gated change-id tokens in the body that fall **outside** the two §3.3-sanctioned citation positions, so it never blocks — advisory only; a trailing `(change-id)` citation and a change-id on an `*Introduced by*:` field line do NOT count — they are the provenance distillation KEEPS, so a fully-distilled file clears the flag — while a change-id woven into prose still counts, computed by `countNarrationStems(body) + countNonSanctionedChangeIDs(body, reg)`), `KindFileSize` (a topic file over `FileSizeLineWarnThreshold = 400` lines OR `FileSizeByteWarnThreshold = 15360` bytes — line count uses `wc -l` semantics), `KindUnsorted` (per-folder — `docs/memory/_unsorted/` holds ≥ 1 topic file), and `KindBrokenLink` (a `](/...)` bundle-relative link target absent on disk under `docs/memory/`, scanning skips both fenced code blocks and inline code spans). All thresholds are hardcoded consts beside `WidthWarnThreshold`, **not** config-overridable (the shape-bound-const pattern; config promotion would drag in the `internal/config` field registry un-asked). All kinds are sorted into the existing deterministic warning order (by path, then kind), and rendered index output stays byte-identical with and without any of them.

**Exit-code integration: blocking is a DISTINCT signal, NOT a new tier-2 loss category.** The blocking content class is a source-file problem (corruption or a bad routing signal), orthogonal to the index-drift tier scheme (`0 clean / 1 benign drift / 2 destructive loss`). The internal predicate `Warning.IsBlocking()` (over the `blockingKinds` set — the two malformed kinds plus `KindDescriptionChangeID` + `KindDescriptionOverCap`) selects the blocking findings. The `LossReport` (`loss.go`) carries an **additive `Malformed []MalformedFinding` field** (`MalformedFinding{Path, Kind, Detail}`, json tag `malformed`, initialized non-nil so `--json` is always `[]`) — its JSON key stays `malformed` for consumer compatibility even though it now carries all four blocking kinds. The `LossCategory` enum (`description`/`tombstone`/`grouping`) is **NOT** extended, so the `--json` `losses[].category` shape is unchanged for existing consumers. `emitCheckReport` **floors the exit at 1** whenever `report.Malformed` is non-empty regardless of `Tier` (so a tier-0 drift-clean tree with a blocking finding exits 1), enumerating the offending files to stderr with a **fix-the-file remediation distinct from the `→ /docs-reorg-memory` pointer**; **tier 2 still exits 2** (the destructive-loss code wins over the blocking floor — highest blocking code wins, both enumerated either way). This keeps every existing consumer contract intact: **CI/staleness** callers fail on exit ≥ 1; the shared **refuse-before-regen guard fires only on exit 2**, so standalone source-file problems use the fix-the-file guidance. Reorg uses the diagnostic to prepare its proposal for approval. **`--json` consumers** branch on the unchanged `tier`/`losses` keys and read the additive `malformed` (blocking) + `warnings` (advisory) arrays. *Rejected*: folding blocking into a `LossCategory` or a new tier-2 value (would pollute the enum `/docs-reorg-memory` consumes and break the guard invariant); a separate `blocking` JSON array (breaks the additive contract, forces consumers to learn a second array).

**Additive `warnings` array.** `LossReport` also carries an **additive `Warnings []WarningFinding` field** (json tag `warnings`, initialized non-nil so `--json` is always `[]`) — the machine surface downstream survey/reorg extensions consume instead of parsing stderr. `WarningFinding{Kind, Path, Count, Bytes, Detail}` (`bytes` and `detail` `omitempty` — `bytes` populated for file-size findings, `detail` for the broken-link target) carries **five** advisory kinds: the four debt meters (`narration-density`, `file-size`, `unsorted-nonempty`, `broken-link`) and the 501–1000 `description-length` trim nag (`count` = the description's rune length). `description-length` rides the array so the `/docs-distill-memory` survey consumes it as its canonical signal source rather than an agent-side frontmatter re-check; the `warnings[]` switch in `cmd/fab/memory_index.go` appends it beside the four meters. Width and depth remain stderr-only shape bounds that predate the machine surface (NOT emitted). `tier`/`drift`/`losses`/`malformed` are unchanged.

**Advisory asymmetry.** The advisory warnings print to stderr on **both** the write and `--check` paths like the shape warnings, but **never** floor the exit — a drift-clean, blocking-free tree with any of them exits 0. Warnings never block the **write** path in any case (`fab docs-index docs/memory` without `--check` always regenerates; warnings are informational). This is the offending-content-blocks / debt-nags asymmetry.

## `internal/resolve` Typed Errors (jznd)

`internal/resolve` exposes two sentinels — `ErrNotFound` (`"no matching change"`) and `ErrAmbiguous` (`"ambiguous change reference"`) — so callers can `errors.Is` instead of string-matching. The package's "no change matches" / "no active change(s)" messages are built via `notFoundf(...)` and its "multiple changes match" / "multiple changes exist" messages via `ambiguousf(...)`; both return a `classifiedError` wrapper that **preserves the original user-facing message string** while carrying the sentinel kind (so `errors.Is` works and the surfaced text is unchanged). Precedent: `internal/archive` already declared `ErrAlreadyArchived`. The archive soft-skip now branches on these — see [execution-skills.md](/pipeline/execution-skills.md) § Idempotent Re-Archive.

## `.status.yaml` Confidence Block (no `indicative` key)

The `confidence` block holds SRAD scoring: `certain`, `confident`, `tentative`, `unresolved` counts and a derived `score` (0.0–5.0). No code path writes the `confidence.indicative` flag (j6cs) — `encodeConfidence` never emits it, and `SetConfidence`/`SetConfidenceFuzzy` take no `indicative` parameter. The struct keeps a decode-tolerant `Indicative *bool` field so a legacy `indicative: true` key on an un-migrated/archived file round-trips harmlessly (load succeeds, the rest of the block decodes normally, and no write re-emits the key). The `--indicative` CLI flag on `set-confidence`/`set-confidence-fuzzy` is retained for one release as an accepted-but-ignored no-op. `fab score` reads `intake.md` only (the sole scoring source); the migration leaves any `confidence.indicative` key on disk untouched.

**`--check-gate` exit contract (k4ge)**: `fab score --check-gate` exits non-zero when the gate result is `fail` — the gate YAML (`gate: fail`, score, threshold, counts) stays on stdout for parsing, and the error (`intake gate failed: score {x} below threshold {y}`) reaches stderr via main's handler as `ERROR: ...`. Exit 0 on `gate: pass` — the exit code is the contract `/fab-ff`/`/fab-fff` gate on.

**Normal-mode failure surfacing (hv7t)**: `fab score <change>` (normal mode) hard-errors rather than printing a score when persistence fails. `score.Compute` returns — and `cmd/fab/score.go`'s `RunE` surfaces via main's handler, the same stderr `ERROR: ...` + non-zero routing as the gate-fail exit (k4ge) — failures of: the `.status.yaml` load, the confidence write-back (`SetConfidence`/`SetConfidenceFuzzy`), the `.history.jsonl` confidence-log append, and the `intake.md` read. The YAML report appears on stdout only when scoring *and* persistence succeed. The intake read is honest end-to-end: `CheckGate` and `Compute` read `intake.md` themselves via `os.ReadFile` (whole-file, IsNotExist-classified — F02/F06) (mz4q) and `countGrades(content)` parses the already-read content via `lines.Split` instead of a `bufio.Scanner` — no 64KB truncation is possible at any point, so a truncated Assumptions table cannot flip the gate from fail to pass by dropping graded rows (hv7t), and a read failure is distinguishable from an intake with no Assumptions table (zero counts, nil error). Within `Compute`, the load-mutate-save cycle runs under the cross-process status lock (mz4q) with `ComputeWithStatus` as the shared single-load entry point; that path is truthful (load failure, `persist confidence:`, `log confidence:` are all hard errors) (hv7t). `internal/refresh.Refresh` recomputes confidence via `score.ApplyToStatus` (y022) (the non-logging sibling of `ComputeWithStatus` — same in-memory confidence mutation, but no `.history.jsonl` append, since refresh runs on every self-healing transition/preflight and a no-delta re-log would spam history; the logging `ComputeWithStatus` stays reserved for the explicit `fab score` path). Refresh's three self-healing callers in `cmd/fab/status.go` (`statusAdvanceCmd`/`statusFinishCmd` via `selfHealRefresh`) and `cmd/fab/preflight.go` (`refreshPreflightState`) all swallow a `Refresh` error and proceed — a best-effort, swallow-on-error posture, under the status flock.

## `.status.yaml` `true_impact` Block (ogf2)

`.status.yaml` MAY contain a top-level optional `true_impact` block that records the merge-base-to-HEAD line-count impact of the change, recomputed at apply-finish, hydrate-finish, and ship-finish. The block is created lazily on first computation — there is no template placeholder, and existing `.status.yaml` files without the block remain valid.

**Ship-finish is the authoritative write in the standard pipeline (h65d).** At apply-finish the change has no commits yet (the PR Boundary Procedure's apply-exit commit runs *after* `finish apply`), so the three-dot diff (`base...HEAD`) is empty and the block is written as all-zeros (0/0/0 raw, and — when configured — the `excluding`/`tests` sub-blocks, which are omitted entirely when `true_impact_exclude`/`test_paths` are empty). From hydrate-finish on, commits exist — the boundary procedure committed at apply exit and review pass (see [execution-skills.md](/pipeline/execution-skills.md) § Shared Pipeline Bracket) — so hydrate-finish measures a real but still-incomplete diff (the hydrate memory writes land at the hydrate boundary, after `finish hydrate`). The ship-finish recompute, which fires through the same `status.Finish` → `WriteTrueImpact` path after `/git-pr` Step 3a commit + 3b push (Step 4b `fab status finish ship`), is the point where the full branch diff exists, so it measures the true PR diff and replaces the earlier values in place via `computed_at_stage` (single overwrite-on-write value, not a history); `/git-pr` Step 4c then commits the corrected `.status.yaml` onto the PR branch. The apply write also carries real values in non-standard flows where commits already exist before ship (adopted off-pipeline changes, manual mid-apply commits). Pre-h65d all-zero blocks are NOT backfilled — merged branches are gone, so the historical diff is unrecoverable; the block self-corrects on every future ship.

```yaml
true_impact:
    added: 142
    deleted: 38
    net: 104
    excluding:               # only present when true_impact_exclude is non-empty
        added: 87
        deleted: 38
        net: 49
    tests:                   # only present when test_paths is non-empty (7t5a)
        added: 60
        deleted: 0
        net: 60
    computed_at: 2026-05-07T14:32:00Z
    computed_at_stage: apply
```

Field semantics:
- `added`, `deleted`, `net` — raw `git diff --shortstat <merge-base>...HEAD` results. `net = added - deleted` (signed).
- `excluding` — same fields with `:(exclude)<pattern>` pathspec applied for each entry in `fab/project/config.yaml` `true_impact_exclude` (asvz) (default scaffold `[fab/, docs/]`). Sub-block omitted entirely when `true_impact_exclude` is absent/null/empty (consumer treats "no excludes" identically to "excluding == raw"; emitting a duplicate sub-block adds no signal).
- `tests` — same fields, attributing the test portion of the change (7t5a). Computed by a third `git diff --shortstat` pass whose pathspec combines the `test_paths` includes with the SAME `:(exclude)<pattern>` args as the `excluding` pass — so test lines are counted *within the scaffolding-excluded universe* (a test fixture under an excluded path is not double-counted). Each `test_paths` include is applied as a `:(glob)<pattern>` magic pathspec so `**` matches across directory boundaries. When `true_impact_exclude` is empty the test pass runs with the includes alone (tests attributed within the raw universe). Sub-block omitted entirely (lazily) when `test_paths` is absent/null/empty — behavior then collapses to today's single-number display. See [configuration.md](/_shared/configuration.md) for the `test_paths` config field.
- `computed_at` — RFC 3339 UTC timestamp.
- `computed_at_stage` — pipeline stage at which the snapshot was taken: `apply`, `hydrate`, or `ship`. In the standard pipeline the durable value is `ship` (the apply write is zeros — the apply-exit commit lands after `finish apply` — and the hydrate write measures only the apply/review-pass commits — see the ship-finish note above).

**No `impl` field is stored.** The implementation residual is `impl = max(0, total − tests)` *per component* (`added`/`deleted`/`net` each clamped independently, since each render site shows separate `+X / −Y` components and each must be non-negative on its own), where `total` is the scaffolding-excluded number (`excluding`, else raw when `true_impact_exclude` is empty) — i.e. the `true` figure in the `fab pr-meta` taxonomy (pnao). It is derived at RENDER TIME ONLY — the impact engine (`internal/impact/`), `.status.yaml`, and the `fab impact` YAML store only the *measured* passes (raw, `excluding`, `tests`), never a derived `impl`. This keeps the engine pure-measurement so no derived field can drift or go stale between the two diff passes; the cost is that the residual + clamp logic is implemented at both render sites (the `fab pr-meta` Impact table in `internal/prmeta/` — which renders the PR `## Meta` block for `/git-pr` (rj31) — and `impactColumn()` in `internal/change/`). When the clamp triggers (a `test_paths` glob overlaps a `true_impact_exclude` path over-counting `tests`, OR a genuinely test-heavy diff where `total.Net − tests.Net` is negative), the displayed impl stays non-negative.

**The `prmeta` site annotates the clamp; `impactColumn` does not (jznd).** The `fab pr-meta` Impact block, when the clamp actually changes a value (the pre-clamp `added`/`deleted`/`net` was negative), keeps the clamped `+0` display value on the `└ impl` row AND appends a trailing `(clamped from net -N[, added -M, deleted -K])` note naming only the fields that were clamped (a `clampAnnotation` helper; minus-signed, listed `net`→`added`→`deleted`) — PR-meta never silently hides a net-deletion-in-production PR. The clamp itself is **kept** (downstream consumers may assume non-negative); the truth is surfaced alongside it. The other render site, `impactColumn()` (the `fab change list` column), clamps without annotation.

**Engine surface** (7t5a): `impact.Result` gains a `Tests *Pair` field (alongside `Excluding *Pair`), nil when `test_paths` is empty. `Compute(repoDir, base, head, excludes, testPaths)` takes a trailing `testPaths`; `ComputeForRepo` reads both `cfg.TrueImpactExclude` and `cfg.TestPaths`. `statusfile.TrueImpact` gains `Tests *TrueImpactPair` (`yaml:"tests,omitempty"`); `encodeTrueImpact` emits the `tests` mapping after `excluding`, before `computed_at`; `WriteTrueImpact` copies `res.Tests` when non-nil. The `fab impact <base> <head>` CLI's `renderYAML` emits the `tests` sub-block only when present.

**Write path**: `WriteTrueImpact(statusFile, statusPath, fabRoot, stage)` in `internal/status/true_impact.go` uses `impact.ResolveBaseRef(repoDir, statusFile.BaseBranch)` and `impact.MergeBase(repoDir, baseRef)` to compute its diff base with the local resolution rules above. It uses `HEAD` as the head ref. It calls `impact.ComputeForRepo(fabRoot, base, "HEAD")` (canonical math in `internal/impact/`) and writes the block via the existing `Save` flow. `status.Finish` invokes the helper for stages `apply`, `hydrate`, and `ship` ((h65d) — ship was added so the block is recomputed once commits exist; see the ship-finish note above) — invoked AFTER `applyMetricsSideEffect` and the file save, BEFORE post-hooks. **Best-effort**: on computation failure (e.g., no merge-base resolvable), the helper logs a one-line warning to stderr and returns nil — the stage transition never fails because of a `true_impact` write error. This matches the `fab log command` posture (telemetry never becomes a new failure mode) (ye8r): the CLI always exits 0 given valid usage (cobra arg-count errors are usage errors that exit 2 before RunE), printing `Warning: fab log command: …` to stderr on any internal failure (no fab root, unresolvable explicit change arg, unwritable `.history.jsonl`), so no per-call-site `2>/dev/null || true` guard is needed. `log review`/`log confidence`/`log transition` keep fail-loud non-zero exits (auto-logged by `fab status`/`fab score`, never called by skills directly).

**Helper subcommand**: `fab impact <base> <head>` is the canonical CLI for computing the block (consumed by `WriteTrueImpact`). It emits the same YAML schema (minus `computed_at_stage` — that is the caller's responsibility) on stdout, exits non-zero with an actionable stderr message on merge-base or `git diff` failure, and reads `true_impact_exclude` from `fab/project/config.yaml` to apply the same `excluding` rule. See `_cli-fab-pr.md` § fab impact for the command reference.

**`fab pr-meta` subcommand** (rj31): `fab pr-meta <change> --type <type> [--issues "<space-joined IDs>"]` renders the complete `## Meta` block of a fab-generated PR as final markdown (the 5-column top table, the Impact table + caption, optional `**Issues**:`, and the `**Pipeline:**` line — five fixed stages, intake through ship: `pipelineStages` carries no `review-pr` entry, so a shipped PR renders no trailing unticked segment), wrapped in the `<!-- fab pr-meta:start -->` / `<!-- fab pr-meta:end -->` marker lines — the markers are part of the rendered output, so the byte-stable render goldens cover them, and they are the seam `fab pr-sync` splices between on refresh (see the `fab pr-sync` section below) — `/git-pr` Step 3c pastes its stdout verbatim (rj31). The block orders as (pnao): heading → top table (header `Change ID`, id backtick-wrapped, bare `—` fallback) → Impact table + caption → optional Issues → `**Pipeline:**` (LAST; colon inside the bold). The Impact block is a single normalized, self-labeling `Impact | +/− | Net` table (compact `+/−` column header, spaced `+A / −B` data figures, no separate `**Impact**:` lead-in) carrying the `raw / true / impl / tests / excluded` taxonomy (`raw = true + excluded`, `true = impl + tests`; `true` always the post-exclude diff, bold and always present) plus a `<sub>` (small-text, not italic) provenance caption stamping the **binary** version (`<sub>excludes … · generated by fab-kit vX.Y.Z</sub>`); the `raw` row is shown whenever `true_impact_exclude` is configured (`Excluding != nil`, even when raw equals true), and is omitted only when no excludes are configured (`Excluding == nil`) since `true` is then definitionally identical to `raw` (a deliberate user decision: always show `raw` when excludes are configured) (pnao); the nested `└ impl`/`└ tests` rows appear only with a tests pair. The binary version is threaded via a pure `prmeta.Data.Version` field populated in `cmd/fab/pr_meta.go` `RunE` (not read in `Gather`, never config `fab_version`), keeping `Render` a pure function of `Data` for byte-stable golden tests. It calls `impact.ResolveBaseRef`, `impact.MergeBase`, and `impact.ComputeForRepo` for the Impact figures, then derives the `impl` residual at render time. See Local Impact Base Resolution above for ref verification. It is self-contained otherwise — reading `.status.yaml`, `plan.md` task checkboxes, and config (`true_impact_exclude`, `test_paths`, `project.linear_workspace`) directly. Non-zero exit (no fab context) or empty stdout signals `/git-pr` to omit the Meta block; `gh` failure degrades to plain-text Pipeline labels and a missing merge-base drops only the Impact block. Render logic lives in `internal/prmeta/`; see `_cli-fab-pr.md` § fab pr-meta for the command reference.

## `fab pr-sync` Subcommand and the Meta Splice Contract

`fab pr-sync <change> --type <type> [--issues "<space-joined IDs>"]` refreshes Meta on the checked-out branch's open PR. It uses the same `prmeta.Gather`, `prmeta.Render`, and binary version inputs as `fab pr-meta`. It reads the body with `gh pr view --json body` and calls `gh pr edit --body-file -` only for an accepted splice that changes bytes. The read and write calls use the `prBodyReader` and `prBodyWriter` test seams in `cmd/fab/pr_sync.go`.

`prmeta.Splice(body, rendered string) (out, refused string)` is pure. It validates the fresh render as one complete marked block before inspecting the existing body. Invalid renders, including a render with a bare carriage return or an extra marker substring, return `rendered Meta block is not a valid pr-meta block`.

- **Marked body.** Each marker substring, `<!-- fab pr-meta:start -->` and `<!-- fab pr-meta:end -->`, must occur exactly once on its own line and in that order. The start line must be followed immediately by exact `## Meta`. Lines between the heading and end marker must be blank, whitespace-only, or start at column zero with `|`, `<sub>`, `**Pipeline`, `**Impact`, or `**Issues`. The prefix may contain only blank or whitespace-only lines, and the suffix may contain no Meta heading variant. A valid splice replaces from the start line through the end-marker text and preserves every byte outside that span.
- **Unmarked Meta.** A body with a Meta heading variant and no marker substrings returns `unmarked ## Meta section`. Variants include exact `## Meta`, the whitespace-separated fields `##` and `Meta` with optional closing hash fields, and a Setext `Meta` heading. The Setext match requires a line that trims to `Meta` followed by a nonempty line of all hyphens or all equals signs after trimming spaces and tabs.
- **Meta-free body.** With neither marker substrings nor Meta heading variants, the splice prepends the rendered block and two line endings. An empty body receives just the block.

A carriage return without a following line feed returns `body contains a bare carriage return` before body layout checks. Line matching strips the carriage return from CRLF. The first terminator sets the line ending for the fresh block and inserted separators, with LF as the default. Repeating an accepted splice with the same render produces identical bytes. Repeating a refusal preserves the same body and reason.

The command exits 0 and reports `PR meta refreshed` after an edit, `PR meta already current — no edit` for a byte-identical result, or `PR meta not refreshed — <reason>; body left unchanged` on refusal. A refusal returns the original body byte-for-byte and skips the write. Missing Fab context, detached HEAD, branch/change mismatch, a failed PR lookup, and a failed edit return non-zero.

The sequencer calls `fab pr-sync` at the apply-exit open, review-pass, and hydrate PR boundaries. `/git-pr` calls it in Step 3d for an existing open PR. See [Execution Skills](/pipeline/execution-skills.md).

## `.status.yaml` Identity Fields

### `id` Field

The `id` field is a top-level field in `.status.yaml` containing the 4-character change ID (the `XXXX` component of the folder name). It is derived from the `name` at creation time and is immutable.

```yaml
id: zq9x
name: 260307-zq9x-status-symlink-pointer
created: 2026-03-07T16:54:29+05:30
```

The `id` field makes the change ID directly available from reading `.status.yaml` without needing to parse the folder name. This is especially useful when reading status via the `.fab-status.yaml` symlink — the consumer gets the ID from the file content rather than having to parse the symlink target path.

### `.fab-status.yaml` Symlink

`.fab-status.yaml` is a symlink at the repository root pointing to the active change's `.status.yaml`. It is the active change pointer — the replacement for the former `fab/current` text file. The symlink target is always a relative path: `fab/changes/{name}/.status.yaml`. See [change-lifecycle.md](/pipeline/change-lifecycle.md) for full lifecycle documentation.

`.fab-status.yaml` is the sole *file*-based ephemeral per-worktree pointer at the repo root (its `.status.yaml.lock` sibling aside); agent runtime state is not a repo-root file (see below) (ioku), and the only other repo-root ephemeral-state surface is the transient `.fab-dispatch/{id}/` comms dir.

## Cross-Repo Consumer Contract — HexoKit reads `.status.yaml` from disk

HexoKit's `internal/sessions/fabstate.go` parses `.status.yaml`'s **`progress` map** — the per-stage states it derives change/stage/display-state from — **directly from disk**, a deliberate derive-at-request-time choice (no subprocess on HexoKit's hot paths). That makes the `progress` map and the stage-state vocabulary above it a **public cross-repo API**, not an internal detail: schema changes to these fields are **breaking for HexoKit** and MUST be coordinated with the HexoKit repo before changing. The pointer half of the same contract — the `.fab-status.yaml` worktree-root symlink HexoKit follows to find the file — is documented in [change-lifecycle.md](/pipeline/change-lifecycle.md) § Active Change Tracking. This follows the same cross-repo-convention posture as the `@rk_pane_agent_state` pane option (see [runtime-agents.md](/runtime/runtime-agents.md)): disk (or tmux) is the interface, and each side owns its half.

## Best-Effort Event Logging

`fab log command <cmd> [change] [args]` logs the skill invocation. Without an explicit change, it uses the active pointer and quietly skips a missing or dangling pointer.

```
fab log dispatch <change> <stage> start [--rung native] [--kind <fresh|continuation>] [--cli <cli>] [--model <model>] [--effort <effort>]
fab log dispatch <change> <stage> end [--rung native] --state <done|failed>
```

`dispatch` takes exactly three positional arguments, validates the stage against the pipeline stage list, and defaults to the native rung and fresh kind. An end ignores the profile and kind flags and uses the matched start's values. Pane and headless events are written by `fab dispatch`. [Event shape and matching](/pipeline/change-lifecycle.md#dispatch-events)

`fab log task <change> <task-id> done` resolves an explicit change and accepts task IDs matching `^T\d{3,}$`. A failed resolution, invalid task ID or action, or failed history read or append emits a warning and leaves the history untouched by that call. [Task event shape](/pipeline/change-lifecycle.md#event-history-historyjsonl)

`command`, `dispatch`, and `task` exit 0 for valid Cobra usage and keep stdout empty. Internal failures emit one `Warning: fab log <command>: …` line on stderr. For `dispatch`, an unknown stage or action, a non-native rung, an invalid start kind, a missing or invalid end state, or an end with no open matching start also warns and appends nothing. Usage errors exit 2 before the handler. `fab log confidence`, `review`, and `transition` propagate errors.

### History Record Boundaries

On readable history, `internal/log` prepends a newline when a non-empty file lacks a trailing newline. The separator, JSON record, and trailing newline are written in one `O_APPEND` write. A race at an unterminated tail can yield a blank line, which readers skip. The boundary check takes no additional lock.

- Dispatch starts and ends, task completions, and automatic stage exits require read-write access. If read permission is denied, the append returns an error and leaves the file intact. `fab log task` warns and exits 0. Status transitions treat an exit-log failure as best-effort.
- Command, confidence, review, and stage entry writers, including `fab log transition`, fall back to write-only append if read permission is denied. The fallback depends on the existing file's final newline because the writer cannot check it. A status operation can issue several events, each with its own policy. For example, `finish` can emit the next stage's entry as well as the finished stage's exit.

## Ephemeral Runtime State

### Agent State — a tmux pane option, not a file (ioku)

Agent active/idle lifecycle state is **not** part of the workflow schema (distinct from the workflow state machine this doc describes) and is **not a file** (ioku): there is no `.fab-runtime.yaml` and no producer subsystem in fab (no hooks, GC, PID walker, flock, `internal/runtime`/`internal/proc`). The `2.13.6-to-2.14.0` migration deletes any legacy on-disk file across worktrees (§2) and removes the three hook settings entries in the checkout it runs in (§1); the `2.15.7-to-2.15.8` migration (weoh) re-sweeps those settings entries across **every** worktree — including the main checkout (see [migrations.md](/distribution/migrations.md) § `2.15.7-to-2.15.8`).

fab **reads** agent state from the `@rk_pane_agent_state` tmux pane user option (falling back to the legacy `@rk_agent_state` when unset; value grammar and states are owned by [runtime-agents.md](/runtime/runtime-agents.md)), written by HexoKit's `hexokit agent setup` — a data convention in tmux, not a HexoKit software dependency, and not a fab-owned file. See [runtime-agents.md](/runtime/runtime-agents.md) for the authoritative read contract and [hooks-may-enhance-never-own.md](/pipeline/hooks-may-enhance-never-own.md) for the divestment principle. Nothing in the workflow state machine reads or writes it either way.

### Dispatch State — `.fab-dispatch/{id}/` (6sgj)

`fab dispatch` (the CLI-dispatch process manager, in both its headless and pane modes) tracks each dispatched stage's state under `.fab-dispatch/{4-char-change-id}/` at the repository root (gitignored via the scaffold `.fab-*` pattern; keyed by the stable change ID, one dir per worktree; both modes share the dir). This is ephemeral runtime state — **NOT** part of the workflow state machine this doc describes, NOT initialized by templates, and NOT read by any pipeline transition (the only repo-root ephemeral-state surface besides the `.fab-status.yaml` pointer). Per stage it holds `{stage}-prompt.md`, `{stage}.yaml`, `{stage}-result.yaml`, plus `{stage}.log` and `{stage}.exit` for a headless dispatch only, and — by wiring convention rather than by any fab write — a `{stage}-continuation.md` for the pane arm's rework-cycle resume.

The `{stage}.yaml` schema is `internal/dispatch.Dispatch`, written atomically. It stores `spawn_cmd`, `started_at`, and the active mode's identity fields. The optional `cli`, `model`, `effort`, `kind`, and `run` fields identify the worker and correlate the latest attempt with its history. All optional keys use `omitempty`, so older records remain readable without migration. A nonempty `pane` field identifies pane mode. The `delivered` field guards against another send when submission is confirmed or may have occurred. History is stored in the change folder. [Dispatch state layout](/runtime/dispatch.md#requirement-fab-dispatchid-state-layout)

## Design Decisions

### Verify the Record Boundary for Task, Exit, and Dispatch Events

**Decision**: Require read access for task, exit, and dispatch appends. Keep the write-only fallback for command, confidence, review, and stage entry writers.

**Why**: Checking the tail protects the previous record, including open dispatch starts that later ends need to match. The fallback preserves write-only compatibility for established commands.

**Rejected**: Requiring read access for every writer would break existing write-only log destinations. Allowing every writer to fall back would let a task, exit, or dispatch event merge into an unterminated record.

*Introduced by*: 261205-myjj-stage-task-timing-history

### Archived Change Metadata Lives in JSONL

**Decision**: The archive uses one structured JSONL record per deleted change, including the historical Git path.

**Why**: The record retains identity, title, summary, and PR data for listing and log attribution. Its path lets restore query Git for either folder layout. JSONL matches the per-change history format.

**Rejected**: A Markdown list, which requires parsing prose for metadata, and a separate archive branch, which introduces cross-worktree conflicts.

*Introduced by*: 261204-jmr3-archive-deletes-into-jsonl-ledger

### `base_branch` Stores a Plain Branch Name
**Decision**: `base_branch` holds a plain branch name. Local Git operations use the corresponding `refs/remotes/origin/<name>` ref.
**Why**: `gh pr create --base` / `gh pr edit --base` take plain names, every skill's `default_branch` variable already holds one, and a plain name survives a remote rename.
**Rejected**: Storing the remote-tracking ref — saves one string concatenation in Go but leaks the remote name into the schema and mismatches every `gh` call site.
*Introduced by*: 260915-vy27-per-change-base-branch

### The Status Field Is the Only Input; No Per-Command `--base` Override
**Decision**: `fab pr-meta` and `fab status finish` read `base_branch` from `.status.yaml` and take no `--base` flag.
**Why**: A flag re-creates the per-caller-must-remember drift the field exists to remove; `fab status set-base-branch` then re-run is the override path and leaves a record.
**Rejected**: `--base` on both commands — two more flags, two more doc rows, and a second source of truth that can disagree with the file.
*Introduced by*: 260915-vy27-per-change-base-branch

### Shared Base Resolution in `internal/impact`
**Decision**: `internal/impact` provides `ResolveBaseRef` and `MergeBase` for the local Impact path, and `ResolveBaseBranch` and `ResolveDefaultBranch` for `fab resolve`. The queries share exact checks for their common rungs. `MergeBase` pins an `origin/<name>` input to the verified remote ref’s OID.
**Why**: Both Impact consumers already import `internal/impact` for the diff calculation. Sharing the local checks keeps branch selection consistent across the queries. Pinning the exact remote ref prevents a colliding tag from supplying the diff base. Keeping the `gh` fallback in the branch-name queries keeps base resolution local in stage-finish hooks and `fab pr-meta`.
**Rejected**: Per-caller ref probes duplicate selection logic. Calling `gh` from `ResolveBaseRef` adds a network dependency to local Impact base resolution.
*Introduced by*: 260915-vy27-per-change-base-branch

### Fail-Open on a Vanished Base
**Decision**: When the exact remote ref for a recorded `base_branch` is absent, its resolver continues through the applicable fallback chain. Diff preparation still requires a verified base and a computable merge-base.
**Why**: The typical cause is the dependency PR merging and its branch being deleted — at that point the default branch *is* the correct base; erroring would break `fab status finish` and `pr-meta` on every completed stack.
**Rejected**: Hard error — surfaces the stale field but blocks the pipeline for a condition that has a correct answer.
*Introduced by*: 260915-vy27-per-change-base-branch

### PR-Sync Lands as a Go Subcommand That Owns the `gh` Call
**Decision**: `fab pr-sync <change> --type <t> [--issues]` renders, reads the body, splices, compares, and applies via `gh pr edit` — all inside the binary. The splice itself is a pure exported function in `internal/prmeta` (`Splice`), unit-tested without network.
**Why**: Five call sites (the `_pipeline.md` boundaries ×3, `git-pr.md` 3d, the `fab-continue.md` sequencer) each become one line. A skill-layer dance of `gh pr view` → render → splice → compare → `gh pr edit` would be several lines restated at every site — exactly the drift mechanism `code-quality.md` § Anti-Patterns names. `internal/prmeta` already shells to `gh` for owner/repo and degrades gracefully when it is absent, so the dependency class is not new.
**Rejected**: A `/git-pr --sync-meta` mode (a full ship pipeline whose contract a metadata-only mode strains); a new standalone skill (a third skill for a mechanical splice, more prose to keep in sync); Go-splices-only with `gh` left in the skill layer (keeps `gh` where it was, but duplicates the dance at five sites).
*Introduced by*: 261007-gyp9-early-draft-pr-live-meta

### The Meta Splice Is Written Fresh, Not Reused from `memoryindex`
**Decision**: The marker constants and splice live in `internal/prmeta`. The HTML-comment marker pair follows the convention used by the memory index's manual block.
**Why**: `adoptNavigation` merges table rows with per-row seeding, loss detection, and tombstone handling — it is row-semantic, not span-semantic. The Meta splice is a flat span replacement. Reusing it would mean bending a row merger into a span replacer; the shared asset is the convention, not the code.
**Rejected**: Exporting a generic splice from `memoryindex` for both callers (the two operations genuinely differ; a shared abstraction would have to carry row semantics the Meta block does not have).
*Introduced by*: 261007-gyp9-early-draft-pr-live-meta

### Meta splice refuses rather than parses fences

**Decision**

`prmeta.Splice` refreshes the exact marked layout at the top of a PR body, with only whitespace above it and Meta-shaped lines inside it. It prepends when the body has neither markers nor a Meta heading variant. Unsupported layouts receive a refusal and retain every input byte.

**Why**

The top-of-body check and exact marker rules restrict replacement to the generated span. A skipped refresh preserves the author's body when the layout is ambiguous.

**Rejected**

Heuristic fence parsing, detection of enclosing HTML or Markdown contexts, and recognition of legacy sections by heading or table shape. These checks can confuse examples or author-owned sections with generated Meta.

*Introduced by*: 261206-i0gq-harden-pr-meta-splice

### Single-Active-Stage Enforcement in `status.Start`

**Decision**: `status.Start` rejects starting a stage when any other stage in `StageOrder` is already `active`, before running any `pre` hook or persisting `.status.yaml`.
**Why**: `status.Validate` forbids more than one active stage; enforcing the invariant at write time prevents calls such as `fab status start <change> ship` while `hydrate` is `active` from writing a schema-invalid `.status.yaml` that fails `fab preflight`.
**Rejected**: Relying solely on skill prose to guard `start` calls (manual or errant invocations still corrupt `.status.yaml`); auto-finishing the prior active stage (violates explicit stage-ownership boundaries).
*Introduced by*: 261217-baju-harden-ship-completion-signal

## Future Enhancements

1. **Custom workflows** — Allow `fab/project/config.yaml` to override or extend the stage graph
2. **Skill-level conditional stages** — automatic skip based on change attributes (the `skipped` state and `skip` event already enable explicit bypassing via `fab status skip`)
3. **Parallel stages** — Multiple stages active simultaneously for different artifacts
5. **State metadata** — Attach timestamps, user info, or exit codes to state transitions
