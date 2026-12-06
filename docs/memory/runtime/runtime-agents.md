---
type: memory
description: "HexoKit agent-state ownership, the tmux pane option and legacy fallback, and how pane map resolves and displays activity."
---
# Runtime Agents

**Domain**: runtime

## Overview

HexoKit's `hexokit agent setup` hooks write agent activity to the tmux pane option
`@rk_pane_agent_state`. Fab's `pane map` reads reconciled state from
`hexokit mux panes --json` when available. Direct tmux enumeration reads the same
option convention when hexokit enumeration is unavailable. See
[Pane Commands](/runtime/pane-commands.md) for map and
[Stage Dispatch](/runtime/dispatch.md) for the hexokit requirement on pane workers.

## Requirements

### Read Contract: `@rk_pane_agent_state`

fab reads the tmux **pane user option** `@rk_pane_agent_state`, whose value is `"<state>:<epoch_seconds>[:<pid>]"`:

```
@rk_pane_agent_state = "idle:1751800000"         # state ∈ active | waiting | idle
@rk_pane_agent_state = "waiting:1751790000:48213" # current hooks append the agent pid
```

The option name follows HexoKit's `@rk_<scope>_<name>` scheme — tmux format expansion resolves `#{@opt}` by walking pane → window → session → global, so the scope is encoded in the name. **Legacy fallback**: the retired unscoped name `@rk_agent_state` is read when the canonical option is unset on the pane. Hook generations installed before HexoKit's rename write only the retired name, and HexoKit dual-writes both names during its deprecation window; when both are set the canonical value wins. The canonical name is written by HexoKit from the first release after v3.18.7 (the one carrying HexoKit PR #755, its dual-read change) — older `hexokit agent setup` hooks write only `@rk_agent_state`. Removing the fallback is a follow-up sequenced after HexoKit drops its own legacy reads (see HexoKit `docs/specs/agent-state.md` § Naming / Deprecation window).

| State | Meaning | Trigger (HexoKit writer) |
|-------|---------|--------------------------|
| `active` | Turn in progress | UserPromptSubmit / PreToolUse fired, no terminal event since |
| `waiting` | Blocked on a human | Notification: permission_prompt / elicitation_dialog / agent_needs_input; PermissionRequest for agents that have it |
| `idle` | Turn complete | Stop; idle_prompt as a backstop |
| *(option absent)* | No instrumented agent in this pane | render `—`, treat as **unknown** |

- The **epoch segment is mandatory.** Consumers compute idle duration from it (`now - epoch`, formatted by `FormatIdleDuration`) and can apply staleness heuristics (an Esc-interrupted agent can leave a stale `active`). A value without a parseable `:epoch` segment is **unknown**, not a bare state.
- The **pid segment is optional and ignored.** Current HexoKit hooks append the agent process pid as a third segment; fab validates it (positive integer) and discards it — PID-liveness reconciliation is hexokit's. Two-segment values remain valid. A consequence: agent state cannot detect an agent *exit* — nothing rewrites the option when the agent process dies, so after an exited interactive agent's `; exec "$SHELL"` shell fallback takes the pane over (see [agent-primitives.md](/runtime/agent-primitives.md) § Spawn composition), the option still reads the agent's last value (typically `idle`). Exit detection therefore keys on the pane's foreground `command`, never on agent state.
- **Absent / unparseable / unknown-token → unknown.** An absent option, an unknown state token (outside `{active, waiting, idle}`), a wrong segment count, a missing/non-integer epoch, or a malformed pid all resolve to unknown — displayed as `—`, and treated by gating consumers (`hexokit mux send`) as a distinct warn-and-send "unknown" case.

**Schema ownership is HexoKit's.** The `"<state>:<epoch_seconds>[:<pid>]"` grammar and the option name are HexoKit's contract (`docs/specs/agent-state.md` in HexoKit; constitution Principle X "Hooks Carry Only the Underivable"). When HexoKit changes the format or the name, adapting fab's reader is a fab-kit change (xdmh is one such adaptation) — the divergence risk is accepted.

**Map reads** use the `#{@rk_pane_agent_state}` and `#{@rk_agent_state}`
fields of `tmux list-panes -F` on the direct path. The canonical field wins
when nonempty. The delegated path takes hexokit's reconciled state directly.
For a standalone capture with state, use `hexokit mux capture --json`.

#### Scenario: idle pane resolves to a duration

- **GIVEN** a pane whose `@rk_pane_agent_state` is `idle:1751800000`
- **WHEN** direct tmux enumeration in `fab pane map` resolves the pane
- **THEN** the state is `idle` and the idle duration is `now - 1751800000`, formatted via `FormatIdleDuration`
- **AND** a pane with no `@rk_pane_agent_state` option resolves to unknown (`—` / em-dash in displays)

#### Scenario: legacy-only pane still resolves; canonical wins when both are set

- **GIVEN** a pane written by a pre-rename hook generation carrying only `@rk_agent_state = active:1751800000`
- **WHEN** map parses the direct tmux enumeration
- **THEN** the state is `active` (legacy fallback)
- **AND** a pane carrying `@rk_pane_agent_state = waiting:1751790000:48213` beside a stale `@rk_agent_state = idle:1600000000` resolves to `waiting`

### The Parser (`parseAgentState`) and Display Helper

The `"<state>:<epoch>[:<pid>]"` parse lives in a **single pure function** `parseAgentState(raw string) (state string, epoch int64, ok bool)` in `src/go/fab/internal/pane/pane.go`, used by the display helpers so the grammar is unit-testable without a tmux server. It accepts exactly two or three colon-separated segments; `ok` is false for an empty value, any other segment count, a non-integer epoch, a non-positive or non-integer pid, or a state token outside `{active, waiting, idle}`. State tokens and both option names are named constants (`AgentStateActive`/`AgentStateWaiting`/`AgentStateIdle`, `AgentStateOption = "@rk_pane_agent_state"`, `LegacyAgentStateOption = "@rk_agent_state"`) — no magic strings.

`AgentDisplayFromOption(raw)` maps a raw option value to a display state
and, for idle panes, a duration rendered by `FormatIdleDuration`. Map
resolves the pair for every pane class before applying worktree and change
context. The retained `ReadAgentStateOption` helper reads one pane through
two targeted `show-options -pv` calls as needed and is covered by integration
tests. Map production enumeration uses the batched fields above.

#### Scenario: only a well-formed value parses

- **GIVEN** raw values `""`, `"active"`, `"idle:notanum"`, `"bogus:123"`, `"idle:1751800000:0"`, `"idle:1751800000:1:2"`, `"idle:1751800000"`, `"waiting:1751790000:48213"`
- **WHEN** `parseAgentState` runs on each
- **THEN** only `"idle:1751800000"` (`idle`, `1751800000`) and `"waiting:1751790000:48213"` (`waiting`, `1751790000`) return `ok=true`; all others return `ok=false`

### The Deleted Producer Pipeline

The entire `.fab-runtime.yaml` `_agents` producer subsystem was **deleted wholesale** (ioku). What is gone:

- **The hook write pipeline** (`cmd/fab/hook.go`): the whole `fab hook` command family — `fab hook stop|session-start|user-prompt`, plus `artifact-write` and `sync` — was **removed outright** (no shim period; see [hooks-may-enhance-never-own.md](/pipeline/hooks-may-enhance-never-own.md)), including `WriteAgent`/`ClearAgent`/`ClearAgentIdle`/`UpdateAgent`, the throttled GC sweep + `last_run_gc`, and the grandparent PID walker. `cmd/fab/hook.go` and `internal/hooklib/sync.go` are deleted, and the **hook-payload** parsers that lived in `internal/hooklib/artifact.go` — `ParsePayload` and `MatchArtifactPath`/`ArtifactMatch` — are deleted too (hk7p). `artifact.go` survives at `internal/artifact/artifact.go` (ffny), holding only the live **plan-parsing** helpers `InferChangeType`, `HasSectionHeading`, `CountSectionItemsBounded`, and `CountCompletedSectionItemsBounded`, which feed `fab status refresh` (`internal/refresh`) and acceptance counting (`internal/status`), not any hook.
- **`internal/runtime/`** — the whole `_agents` map and `.fab-runtime.yaml` read/write. Nothing else lived in the file (only `_agents` + top-level `last_run_gc`), so the file concept died wholesale.
- **`internal/proc/`** — the grandparent PID walker (`proc_linux.go`/`proc_darwin.go`). Its sole importer was `cmd/fab/hook.go`; the comment-only reference in `internal/dispatch/dispatch_posix.go` was swept.
- **The `_agents` resolvers in `internal/pane/pane.go`**: `ResolveAgentState`, `ResolveAgentStateWithCache`, `findAgentByPane`, `loadRuntimeForCache`, `LoadRuntimeFile`, and the per-worktree runtime cache in pane map, plus the `_agents`/`idle_since`/`tmux_pane`/`tmux_server` schema-key constants.
- **The three hook settings entries** (`SessionStart`/`Stop`/`UserPromptSubmit`) from `.claude/settings.local.json`, removed by the `2.13.6-to-2.14.0` migration (for the checkout it runs in) — later re-swept across **every** worktree, main checkout included, by the `2.15.7-to-2.15.8` migration (weoh), since the committed `fab/.kit-migration-version` gate meant the per-checkout gitignored settings copies in sibling worktrees never re-ran the original edit (see [distribution/migrations.md](/distribution/migrations.md) § `2.15.7-to-2.15.8`) — plus deletion of any lingering `.fab-runtime.yaml`/`.fab-runtime.yaml.lock` across worktrees.

**`internal/lockfile` STAYS.** It is consumed by `cmd/fab/status.go`, `cmd/fab/preflight.go`, and `internal/score/score.go` for `.status.yaml` serialization. Only the **runtime** lock usage (`.fab-runtime.yaml.lock` in the deleted `internal/runtime`) went away with the runtime package.

#### Scenario: hook commands are gone, readers agree everywhere

- **GIVEN** the `fab hook` command family was removed (no `stop`/`user-prompt`/`session-start`/`artifact-write`/`sync` subcommands)
- **WHEN** an un-migrated `.claude/settings.local.json` still fires `fab hook <x>` (before the settings-cleanup migrations run)
- **THEN** it errors with a cobra unknown-command message on stderr and a non-zero exit — no `.fab-runtime.yaml` is created (nothing writes it anymore); the `2.13.6-to-2.14.0` migration removes the entry in the checkout it runs in, and the `2.15.7-to-2.15.8` migration (weoh) re-sweeps it out of every worktree — including the main checkout, whose settings file every worktree session resolves through (see [distribution/migrations.md](/distribution/migrations.md) § `2.15.7-to-2.15.8`)
- **AND** `fab pane map` displays agent state for any instrumented pane

## Design Decisions

### HexoKit writes the shared agent state

**Decision**: Read agent activity from the HexoKit pane-option convention.
Map accepts hexokit's reconciled enumeration or reads the option through tmux.

**Why**: One writer covers the supported harnesses. Map can still show
available data through direct tmux enumeration, and absent instrumentation
maps to unknown.

**Rejected**: Independent Fab hooks or a Fab-owned runtime state file.

*Introduced by*: 260705-ioku-divest-agent-state-production

### Epoch suffix mandatory; unknown is a first-class outcome
**Decision**: The read contract is `"<state>:<epoch_seconds>[:<pid>]"` — the epoch is **required**, and an absent option / unknown token / missing-or-bad epoch all collapse to a single **unknown** outcome (rendered `—`).
**Why**: The epoch lets consumers compute idle duration and apply staleness heuristics (an Esc-interrupted agent can leave a stale `active`), so a value without it carries no usable duration and is treated as unparseable rather than a bare state. Collapsing absent/unknown/unparseable into one "unknown" keeps the reader a simple, correct pure function (`parseAgentState`) and gives the send-gate consumers one clean "no instrumented agent here" signal. No staleness heuristic ships — a stale `active` still refuses gated sends (`hexokit mux send`; `--force` is the escape hatch), and heuristics are a consumer follow-up.
**Rejected**: Optional epoch (loses duration and the staleness signal). Distinct outcomes for absent-vs-malformed (no reader acts on the distinction; one "unknown" is enough). A v1 staleness heuristic (simplest correct reader wins; `--force` already covers the stuck-active case).
*Introduced by*: 260705-ioku-divest-agent-state-production

### One parser for pane option values

**Decision**: `parseAgentState` validates the option grammar in one pure
function. The direct map path resolves the display pair during enumeration.

**Why**: Batched tmux format fields keep per-pane reads out of the map
path, and the display grammar can be tested independently of tmux.

**Rejected**: Re-parsing the displayed value or invoking `show-options` for
every pane in map.

*Introduced by*: 260705-ioku-divest-agent-state-production

### Dual-read via two targeted `show-options -pv` calls, not one format read
**Decision**: `ReadAgentStateOption` reads `@rk_pane_agent_state` with `show-options -pv`, and only when that read errors (unset) or is empty repeats the identical read for `@rk_agent_state`. `map`'s fallback format string carries both names as adjacent fields and `parsePaneLines` prefers the canonical one.
**Why**: `show-options -p` reads the pane scope strictly and keeps the existing error→unknown mapping; `#{@opt}` format expansion walks pane → window → session → global — the scope leak HexoKit's `@rk_<scope>_<name>` rename exists to remove. The second call fires only for legacy-hook and uninstrumented panes, so instrumented panes on current hooks pay nothing extra.
**Rejected**: One `tmux display-message -p -t <pane> -F '#{@rk_pane_agent_state}\t#{@rk_agent_state}'` call — fewer subprocesses, but it inherits outer-scope values and changes the missing-option failure mode. Reading only the canonical name — breaks every pane still written by a pre-rename hook generation until the user re-runs `hexokit agent setup`.
*Introduced by*: 260828-xdmh-rk-pane-agent-state-option

### Tolerate, don't consume, the pid segment
**Decision**: `parseAgentState` accepts two or three segments, validates a present pid as a positive integer, and discards it.
**Why**: Current HexoKit hooks write `state:epoch:pid` for hexokit's PID-liveness reconciler; a last-colon split would read `waiting:1751790000` as the state token and resolve every current value to unknown. Validating rather than ignoring the segment honours HexoKit's "malformed ⇒ wholly unknown" contract, and fab has no consumer for the pid itself. The discard has one load-bearing consequence: nothing rewrites the option when the agent process exits, so the value is **stale after exit** — dispatch reads `pane_current_command` for takeover and checks pane identity and liveness separately from the state option.
**Rejected**: Splitting on the first colon and ignoring the tail (accepts garbage the writer contract calls malformed). Surfacing the pid in `fab pane` output (no consumer; hexokit owns liveness). Reading the pid segment for fab-side liveness checks (would still leave the stale-state problem — the option is not rewritten on exit — and duplicates hexokit's reconciler).
*Introduced by*: 260828-xdmh-rk-pane-agent-state-option; *Updated by*: 260829-1xqx-agent-exit-shell-fallback (the stale-after-exit consequence named, as the `agent_exited` predicate's motivation)
