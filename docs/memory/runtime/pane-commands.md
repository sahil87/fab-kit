---
type: memory
description: "Pane listing with Fab worktree and stage context, record-free agent spawn, named tmux sockets, and hexokit mux replacements for retired verbs."
---
# Pane Commands

**Domain**: runtime

## Overview

`fab pane map` lists tmux panes with Fab worktree, change, stage, and agent
state. `fab pane open` spawns a gig-resolved interactive agent. Both commands
work from outside a Fab project.

HexoKit's `hexokit mux` owns readiness, delivery, capture, pane removal, and process
inspection. [Agent interaction](/runtime/agent-primitives.md) covers ad-hoc
use. [Stage dispatch](/runtime/dispatch.md) adds prompt files, worker records,
and lifecycle policy.

## Requirements

### Parent Command: `fab pane`

The command group lists `map` and `open` in its help and machine-readable help
dump. Both inherit `--server` (`-L`). Fab's standard usage-error exit code is 2.
Operational failures from `map` exit 1. Tmux connectivity and spawn failures
from `open` exit 3.

### Subcommand: `fab pane map`

`fab pane map [--json] [--session <name>] [--all-sessions]` combines pane enumeration with worktree/change/runtime state into a unified view. Source: `src/go/fab/cmd/fab/pane_map.go`.

**Enumeration is delegated to HexoKit when present (cli-layering Part 8)**: `map` sources its pane list from `hexokit mux panes --json` (appending `-L <server>` when the flag is set) and keeps only the choreography-enrichment role — hexokit owns the substrate enumeration. The delegation is capability-probed and fail-open: ANY failure — `hexokit` absent from PATH (`exec.LookPath`), a pre-3.17.18 hexokit without the subcommand, a non-zero exit, unparseable JSON, or a failed current-session lookup in default mode — falls back **silently** to fab's own `tmux list-panes` enumeration (the attempt IS the probe; no version check, never an error, no warning). Row mapping: `pane`←`pane`, `tab`←`window_name`, `cwd`←`cwd`, `session`←`session`, `index`←`window_index`, `windowID`←`window_id`; hexokit-only fields (`session_id`, `window_active`, `pane_index`, `pane_active`) are ignored, while the hexokit row's `command` and `has_agent` are carried snapshot-internally on the fab row (never rendered as columns or JSON keys). Agent state on the delegated path is hexokit's **reconciled** `agent_state`/`agent_state_duration` taken structurally — the `@rk_pane_agent_state` option is never re-read there; a state token outside `{active, waiting, idle}` maps to unknown, and a `waiting` row's duration is **dropped** (fab's `agent_idle_duration` keeps its published idle-only semantics). Session scoping is fab's own row filter in both cases — hexokit enumerates the whole server: default mode filters to the current session (resolved via `tmux display-message -p '#{session_name}'`, honoring `--server`; the `$TMUX` guard stays), `--session <name>` filters on equality, `--all-sessions` applies no filter. Two deliberate deltas on the delegated path: the row set is hexokit's filtered view (`_rk-pin-*` pin-sessions and the `_rk-ctl` anchor excluded; a pinned window listed once via its home session — the fallback keeps the raw view, fab never reimplements hexokit's filtering conventions), and an unknown `--session` name filters to zero rows (`No tmux panes found.`, exit 0) instead of tmux's unknown-target error. Everything else — table columns, the JSON field set and nullability, the per-cwd enrichment pipeline — is identical on both paths. The delegation seams (`rkPanesRunner`, `currentSessionName`) are injectable package-level vars for deterministic fallback-trigger tests.

**Flags**:

| Flag | Type | Purpose |
|------|------|---------|
| `--json` | bool | Output as JSON array instead of aligned table |
| `--session <name>` | string | Target a specific tmux session by name (skips `$TMUX` check) |
| `--all-sessions` | bool | Query all tmux sessions (skips `$TMUX` check) |
| `--server <name>` | string | Persistent flag — see §`--server` flag below |

`--session` and `--all-sessions` are mutually exclusive. When neither is set, discovery runs against the current tmux session only (`tmux list-panes -s`) and requires `$TMUX` to be set.

**Table columns**: `Session` (only with `--all-sessions`), `Pane`, `WinIdx`, `Tab`, `Worktree`, `Change`, `Stage`, `Agent`. The `Worktree` column displays `(main)` for the main worktree, a relative path from the main repo's parent for other git worktrees, or `basename/` for non-git panes. Non-fab panes render em-dash fallbacks for `Change` and `Stage`. The `Agent` column is **not** a non-fab em-dash case: it resolves from the pane's `@rk_pane_agent_state` option for **every** pane class (including non-git / non-fab panes), so it renders em-dash only when that option is absent or unparseable — not because the pane lacks fab context (see **Agent state resolution** below). The relative `Worktree` path is computed **per repo** — each pane's display path is relative to *its own* repo's main-worktree root, so panes from different repos render correct paths (no human-table `Repo` column is added).

**JSON fields** (snake_case): `session`, `window_index`, `window_id`, `pane`, `tab`, `worktree`, `repo`, `change`, `stage`, `display_state`, `agent_state`, `agent_idle_duration`, `pr_url`, `pr_number`. `repo` is the absolute main-worktree root for the pane's repo, `null` when unresolved (non-git pane); it is exposed in `--json` ONLY (no human-table column) so programmatic callers can group rows by repo without re-deriving. `change` and `stage` are `null` when no active change exists on the pane's worktree. `agent_state` and `agent_idle_duration` populate from the enumeration source — hexokit's reconciled values on the delegated path (a `waiting` duration is dropped), the pane's `@rk_pane_agent_state` option on the fallback — independent of `change` / `stage`. `agent_state` ∈ `{active, waiting, idle, null}` (`waiting` (ioku); `null` when unknown); `agent_idle_duration` is populated **only** for `idle` (null for `active`/`waiting`/unknown). The JSON is emitted from the **structured** (state, duration) pair carried on the row from discovery time, not by re-parsing the human display string, so a display-format tweak cannot silently break the JSON contract.

`display_state` (`*string`, placed immediately after `Stage` in `paneJSON`) is the state half of `status.DisplayStage` (the `stage` field is the name half). Values: `active`, `ready`, `done`, `failed`, `pending`, `skipped`, or `null`. It is `null` exactly when `stage` is `null` (no resolvable change, no `fab/` dir, or an unloadable `.status.yaml`) — the same em-dash-sentinel → `toNullable()` nullability contract as `repo`/`change`/`stage`. Exposed in `--json` ONLY — no human-table column; the table output is byte-identical to the pre-field rendering. **Why**: the stage name alone cannot distinguish an actively-worked stage from a parked finished change — a completed change renders `"stage": "ship"` indefinitely until archived, byte-identical in the stage column to a change whose ship is actively running; the pair (`ship`, `done`) vs (`ship`, `active`) disambiguates. **Additive shape**: existing JSON consumers ignore unknown keys, matching the `repo` (h3jk) and `pr_url`/`pr_number` (r7ju) precedent. **Consumer**: the HexoKit sidebar (`app/backend/internal/sessions/sessions.go` `paneMapEntry`) opts in separately in its own repo — it gains honest per-row attention states (`failed`/`ready` = needs human, `done` + parked = quiet row) instead of heuristics over `agent_state` / `.fab-runtime.yaml` `idle_since`. See [change-lifecycle.md](/pipeline/change-lifecycle.md) "Deriving display stage" for the tier walk that produces the value (including the `failed` tier added alongside this field).

`window_id` (`*string`, placed immediately after `window_index` in `paneJSON`) is the tmux `#{window_id}` (`@N`) — the server-assigned window identifier that is stable for a window's lifetime and travels with the window across `swap-window`/`move-window`. It is `null` only for a legacy/absent input line (a pre-change tmux format string, or a shorter line that omits the field) — a live window always has one, independent of git/fab context (like `agent_state`, it is resolved for every pane class, including non-git rows). It is emitted via the same em-dash/empty-sentinel → `toNullable()` nullability contract as `repo`/`display_state`/`pr_url`, and exposed in `--json` ONLY — no human-table column (the table keeps only `WinIdx`), so table output is byte-identical to the pre-field rendering. **Why**: the positional `(session, window_index)` pair is *not* a stable window identity — a `tmux swap-window` reorder reassigns indexes, so a consumer that joins pane-map rows to its own tmux snapshot by index misattributes one window's fab status to whichever window now occupies that index. `window_id` gives consumers a stable join key that survives reorders, removing the positional coupling. **Consumer**: HexoKit's sidebar join saw exactly this bug — it caches the pane map for 5s, so after a swap-window the stale index join lagged the reorder for up to the cache TTL (a sidebar status dot attached to the wrong window); joining on `window_id` fixes it for that and every other index-joining consumer. **Additive shape**: existing JSON consumers ignore unknown keys, matching the `repo` (h3jk), `display_state`, and `pr_url`/`pr_number` (r7ju) `--json`-only precedent; `window_index` is retained unchanged (backward compat). *Introduced by 260713-ueuy.*

**Identity-key contract** (declared in `fab pane map --help`'s `Long` text and `_cli-fab-pane.md` § fab pane map): the row schema **inherits HexoKit's contract** — `hexokit mux panes --json` is the primary declaration (a HexoKit companion item); this command consumes and re-emits it. The **identity keys** are `pane` (the tmux `%pane_id`, meaningful only with its `server` socket context) and `window_id`. `session` and `window_index` are **DISPLAY-ONLY** — positional values reassigned by `swap-window`/`move-window`/session rename — and MUST NOT be used as join keys by any consumer; the HexoKit StatusDot swap-lag above is the motivating misattribution. Consumers MUST tolerate `window_id: ""`/`null` — a legacy enumeration line carries none.

`pr_url` (`*string`) is the LAST entry of the pane's active change `.status.yaml` `prs:` list (most recent PR), sourced from the SAME `sf.Load(statusPath)` already performed for `stage` derivation — no second read. It is `null` when the `prs:` list is absent or empty, or when the pane has no fab change / no `fab/` dir / unresolved git. `pr_number` (`*int`) is parsed from the URL's trailing `/pull/<n>` segment (via the `parsePRNumber` helper); it is `null` when there is no URL or the URL is unparseable — a malformed URL keeps `pr_url` set but yields `pr_number: null`. Like `repo`, both fields are exposed in `--json` ONLY — no human-table column is added. **Deliberate non-goal**: fab surfaces only the on-disk URL/number written by `/git-pr`; PR *status* (open/merged/closed, CI state) is NOT fab's job and there is no network / `gh` / `git` call — HexoKit fetches live status separately. The `toNullable` helper now also nil-maps `""` (alongside the em-dash and `"(no change)"` sentinels), so an empty `prURL` cleanly maps to JSON `null`; the pre-existing `repo` / `change` / `stage` callers are normalized to the em-dash sentinel and never pass `""`, so the new `""` branch only fires for `pr_url`.

**Per-repo `mainRoot` resolution**: `runPaneMap` computes the main-worktree root **per distinct repo**, cached by the pane's `GitWorktreeRoot` via the `mainRootForPane(cwd, wtRoot, cache)` helper (one `git worktree list` lookup per repo, reused across that repo's panes). Each pane is resolved against its own repo's `mainRoot`, fixing the prior bug where one `mainRoot` derived from the first parsable pane was applied to every row — producing garbage relative paths for panes in other repos. `paneRow` carries a `repo` field set to that absolute root (em dash when unresolved); `paneJSON.Repo` is a nullable `*string` emitted via `toNullable`, matching the existing `change`/`stage` nullable-field pattern. Source: `src/go/fab/cmd/fab/pane_map.go`.

**Subprocess economy (hot path)**: each pane's git worktree root is resolved at most **once per distinct pane cwd** via the cwd-keyed `worktreeRootForPane(cwd, cache)` cache, with `""` as the cached non-git sentinel that `resolvePane`'s non-git branch keys off; the resolved root is threaded into both `mainRootForPane` and `resolvePane` (one `git rev-parse --show-toplevel` per pane cwd, not two). On the delegated path, enumeration is a **single `hexokit mux panes --json`** subprocess (plus one `tmux display-message` for the current-session name in default mode). On the fallback path, `--all-sessions` discovery is a **single `tmux list-panes -a -F <tmuxPaneFormat>`** call (the format carries `#{session_name}`) instead of `list-sessions` plus one `list-panes -s -t <session>` per session — `-a` enumeration also side-steps the prefix/glob target resolution of `-t <session>`.

**Independent axes**: Map resolves change and stage from the worktree and agent state from the pane enumeration. A pane with no Fab context can still report agent state. Use `hexokit mux process` for the process tree.

**Agent state resolution**: On the delegated path the Agent column uses hexokit's reconciled state (see the enumeration-delegation paragraph above). On the fallback path it reads the agent-state pane option — carried on the **existing** `list-panes -F` format string as two adjacent tab-delimited fields, `#{@rk_pane_agent_state}` (6th, canonical) and `#{@rk_agent_state}` (7th, the legacy name read only when the 6th is empty), both possibly-empty MIDDLE fields ahead of `#{window_id}` as the never-empty 8th field (see `window_id` above); `#{pane_current_command}` follows as the never-empty-in-practice 9th/trailing field, carried snapshot-internally on the row as `command` (never rendered as a column or JSON key — the `rkPaneRow` snapshot-internality design decision below); the fallback path has no `has_agent` source, so the row's tri-state reads `null` there; `parsePaneLines` tolerates legacy 5–8-field lines, which parse with `command == ""`. Agent state therefore costs **zero extra subprocesses** there, and the tmux-server disambiguation problem does not arise because a pane option lives on exactly one server's pane. The raw option value is resolved at parse time (`parsePaneLines`) by the shared `internal/pane` helper (see [runtime-agents.md](/runtime/runtime-agents.md)): `active` → `active`; `waiting` → `waiting`; a well-formed `idle:<epoch>` → `idle (<duration>)` (duration from the epoch via `FormatIdleDuration`); absent/unparseable/unknown-token → `—`. Both paths land in the same structured (state, duration) pair on the row — one downstream render/JSON seam. This resolution is **independent of whether the pane has an active change**, and it is computed for **every** pane class (including non-git rows), so agent state appears on non-Fab panes. See [runtime-agents.md](/runtime/runtime-agents.md) for the read contract, the three states + unknown, and epoch-derived duration.

**Display scenarios**:

| Scenario | Change | Stage | Agent |
|----------|--------|-------|-------|
| Change active, agent idle | `260417-...` | `apply` | `idle (2m)` |
| Change active, agent active | `260417-...` | `apply` | `active` |
| Change active, agent waiting on a human | `260417-...` | `apply` | `waiting` |
| Discussion mode (fab worktree), agent idle | `(no change)` | `—` | `idle (2m)` |
| Change active, no instrumented agent | `260417-...` | `apply` | `—` |
| Fab worktree, no change, no agent | `(no change)` | `—` | `—` |
| Non-fab pane (no `fab/` dir) | `—` | `—` | `—` |

**Error behavior**: Unset `$TMUX` with neither session flag → `ERROR: not inside a tmux session` (exit 1, returned through RunE to main's single formatter). An empty result prints `No tmux panes found.` and exits `0`, including with `--json`.

### Subcommand: `fab pane open`

`fab pane open --cli <name> [--role <role>] [-c <dir>] [--json]` asks gig for the agent that plays `--role` with the CLI pinned. `--cli` is required and appears as `--cli string` in `--help`. `--role` accepts a pipeline stage or one of gig's four roles and defaults to `session`. The command runs `gig who <role> --cli <name> --json` in the pane's working directory, set by `-c` or inherited from the caller.

`pane.OpenPlainPane` spawns gig's shell-quoted `start` argv and env prefixes. `spawn.WithInteractiveShell` wraps the command as `${SHELL:-/bin/sh} -i -c '<cmd>'`, so the agent inherits env exported by shell startup files. The pane exits with the agent. This is a record-free spawn. See [agent-primitives.md](/runtime/agent-primitives.md) § Fab launches CLI commands under the user's interactive shell. The implementation lives in `src/go/fab/cmd/fab/pane_open.go`.

**Spawn shape.** When `$TMUX_PANE` is set and `--server` is omitted, `split-window -t $TMUX_PANE` creates a **plain split** in the invoking pane's window with tmux's default size and direction. An empty `$TMUX_PANE` or an explicit `--server` opens an **unnamed new window**. Dispatch owns worker-column placement and `fab-{id}-{stage}` titles. See [dispatch.md](/runtime/dispatch.md).

**Output** is `opened pane %N (CLI <name>)`, with a `server: <name>` line for a named socket. With `--json`, the command emits a single object with exactly the keys `pane`, `cli`, and `server`. For the default socket, `server` is `null`.

**Exit codes**

- **0** for a successful spawn.
- **1** for an operational failure, including an invalid `--role`, a gig error, or a CLI definition missing `start` argv. Gig's error message passes through to fab. A missing `start` points to `gig clis show <name>`. When gig is absent from `PATH`, the Claude fallback emits one notice on stderr.
- **2** for usage errors. Omitting `--cli` reports `required flag(s) "cli" not set` before the command handler runs.
- **3** for an unreachable tmux server or a failed spawn. `pane.ServerReachable` probes the server before spawn.

### Compatibility stubs

The retired subcommands are hidden. They accept arbitrary arguments and exit 2
with a replacement command on stderr.

| Stub | Replacement |
|------|-------------|
| `fab pane ready` | `hexokit mux await --ready <pane>` |
| `fab pane deliver` | `hexokit mux send <pane> "<message>"` |
| `fab pane capture` | `hexokit mux capture <pane>` |
| `fab pane kill` | `hexokit mux kill <pane>` |
| `fab pane process` | `hexokit mux process <pane>` |

Pass `-L <server>` to hexokit when the pane lives on a named socket.

### `--server` / `-L` Flag

**Registration**: `paneCmd` registers a persistent string flag `--server` (short `-L`) with default `""`. Because it is a persistent flag on the parent, it is automatically visible on both subcommands' `--help`. Source: `src/go/fab/cmd/fab/pane.go`.

**Help text**: `Target tmux socket label (passed as 'tmux -L <name>'). Defaults to $TMUX / tmux default socket.`

**Behavior**:

- When the flag is **absent or empty**, every `exec.Command("tmux", ...)` invocation in the pane call tree runs with no `-L` argument. Tmux inherits socket selection from `$TMUX` (when set) or falls back to its default socket. This is byte-for-byte identical to pre-flag behavior.
- When the flag is **non-empty**, every `exec.Command("tmux", ...)` invocation in the pane call tree is prepended with `-L <value>`. The flag is passed to tmux verbatim — fab does not inspect, validate, or normalize the server name. Tmux owns the semantics; any error (e.g., `no server running on /tmp/tmux-1001/nonexistent`) is propagated to stderr.

**Short form**: `fab pane map -L runKit` is identical to `fab pane map --server runKit`.

**Motivating use case**: The HexoKit daemon runs inside a tmux session named `rk-daemon` (so its `$TMUX` points to one socket) while the user's sessions it is inspecting live on a different socket (`runKit`). Without `--server`, `fab pane map --json --all-sessions` invoked by `hexokit serve` enumerates panes from the wrong socket — the one in its own `$TMUX` — and every key lookup misses. With `fab pane map --json --all-sessions --server runKit`, every internal tmux invocation runs with `-L runKit` and the correct pane set is returned. More generally, the flag enables any programmatic caller that needs to inspect a tmux server different from the one it inherits.

**Workarounds that don't work** (and why the flag is the right fix): Setting `$TMUX` as a socket selector is incorrect — `$TMUX` means `socket,pid,pane_id`, not a socket path, and some tmux code paths behave differently when `$TMUX` is set (e.g., refusing nested `attach`). `$TMUX_TMPDIR` only helps for default-named sockets in a dedicated tmpdir. Unsetting `$TMUX` and relying on the default socket only works when the target is in fact the default.

### Pane identity and socket scope

Pane IDs such as `%3` identify panes within one tmux server. Pair each ID with
its socket. `--server` selects a socket explicitly and takes precedence over
`$TMUX`. Fab exits on socket errors from tmux and uses the pane's working
directory for file and Git lookups.

### Shared Pane Package (`internal/pane`)

- `RunCmd` and `RunCmdContext` capture stdout and stderr separately. `WithServer`
  threads a named socket through tmux and hexokit argv. `StderrError` preserves the
  original error along with the child's diagnostic.
- `ValidatePane`, `PaneAlive`, `GetPanePID`, and `LivePanePID` support exact
  targeting and identity checks. `CurrentCommand` reads
  `#{pane_current_command}` for the dispatch takeover check. `IsShellCommand`
  matches the case-sensitive basename against `sh`, `bash`, `zsh`, `fish`,
  `dash`, `ksh`, `tcsh`, `csh`, and `nu`.
- Pane creation and direct tmux geometry reads live in `create.go` and
  `geometry.go`. `OpenPlainPane` serves the record-free spawn. Dispatch
  selects placement from records and configuration in `internal/dispatch`.
- `gate_rk.go` owns the cached dispatch capability probe, bounded subprocess
  seam, socket-aware argv builder, and JSON receipt parser. `Gate.Probe`,
  `Gate.Deliver`, `Capture`, and `KillPane` use that seam. `Capture` passes
  through raw bytes and `Snippet` removes trailing padding and takes the
  final 20 lines. See [stage dispatch](/runtime/dispatch.md) for the operation
  deadlines, receipt handling, and record lock.

## Design Decisions

### Map Enumeration Delegated to `hexokit mux panes`, Fail-Open In-Binary
**Decision**: `fab pane map` sources its enumeration from `hexokit mux panes --json` when hexokit is present — an in-binary exec (capability-probed via `exec.LookPath`, silent fallback to the internal `tmux list-panes` path on any failure) — keeping fab as the change/stage enrichment layer per cli-layering's two-layer model. Session scoping is applied as a fab-side row filter over hexokit's whole-server view.
**Why**: hexokit owns the tmux substrate; its enumeration is strictly richer (reconciled agent state, internal-session exclusion, pinned-window dedup) and duplicate enumeration is the drift liability the layering plan removes. In-binary delegation keeps the hot path a single command, matching how consumers already invoke `map`.
**Rejected**: A new stdin-filter verb / skill-level piping (the change/stage join is Go logic inside fab; two commands on the hot path); requiring hexokit for enumeration (map supports direct tmux discovery); reimplementing hexokit's session filtering on the fallback path (rule 1 cuts both ways — the fallback keeps the raw view).
*Introduced by*: 260820-89vn-pane-map-rk-enumeration

### Structured Agent-State Pair Replaces the Raw-Option Thread in Map Rows
**Decision**: `paneEntry`/`paneRow` carry a resolved `(agentState, agentIdleDur)` pair instead of the raw `@rk_pane_agent_state` string; the internal path resolves the pair at parse time via `pane.AgentDisplayFromOption`, the delegated path fills it from hexokit's JSON (dropping a `waiting` duration to keep `agent_idle_duration` idle-only).
**Why**: hexokit rows carry no raw option — reconciled state + formatted duration only — so the raw string cannot remain the shared row representation; resolving once at discovery gives both paths one downstream render/JSON seam.
**Rejected**: Synthesizing a fake `state:epoch` value from hexokit rows (cannot reconstruct an epoch from a formatted duration); dual-field rows with a source discriminator (two render paths to keep in sync); surfacing hexokit's waiting duration (changes the published JSON contract).
*Introduced by*: 260820-89vn-pane-map-rk-enumeration

### Internal pane snapshot fields

**Decision**: The pane enumeration carries `command` and `has_agent` on
internal rows. The direct tmux path supplies `#{pane_current_command}` as the
ninth field and leaves `has_agent` unknown. The hexokit path supplies both.

**Why**: The enumeration accepts the fields provided by hexokit and keeps Fab's
rendered map schema stable.

**Rejected**: Publishing extra columns or JSON keys solely for internal
snapshot fields.

*Introduced by*: 260829-1xqx-agent-exit-shell-fallback

### Unknown `--session` Name Yields an Empty Result on the Delegated Path
**Decision**: `--session bogus` with hexokit present filters to zero rows and prints `No tmux panes found.` (exit 0); the fallback path keeps tmux's own error for an unknown `-t` target.
**Why**: the filter model has no "session exists but is empty vs. doesn't exist" probe without an extra subprocess on the hot path; the empty-result answer is honest under the whole-server view.
**Rejected**: a `tmux has-session` pre-check per invocation (extra subprocess to preserve an error message).
*Introduced by*: 260820-89vn-pane-map-rk-enumeration

### Exact pane validation

**Decision**: `ValidatePane` reads `#{pane_id}` with one targeted
`display-message` call and compares the result with the requested ID. It
recognizes a missing pane from empty or mismatched output or a missing-pane
diagnostic, depending on the tmux version.

**Why**: A tmux target can otherwise resolve as a window or session selector.
The ID comparison preserves exact targeting with one subprocess.

**Rejected**: A full server enumeration on each check or bare `-t` targeting
without verification.

*Introduced by*: 260612-pw3k-operator-pane-perf-error-surfacing

### Persistent Flag on the Parent, Not Per-Subcommand
**Decision**: `--server` is registered as a persistent flag on `paneCmd` via `cmd.PersistentFlags().StringP("server", "L", "", "...")`, visible on both subcommands. Each subcommand reads the value via `cmd.Flags().GetString("server")`.
**Why**: Cobra idiom for a flag that applies uniformly across a command group. Single registration point, single help-text location, zero chance of per-subcommand drift.
**Rejected**: Per-subcommand registration — one copy of the same flag per subcommand, as many places to update if the description changes.
*Introduced by*: 260417-2fbb-pane-server-flag

### `WithServer` Helper in `internal/pane/pane.go`
**Decision**: A single argv-building helper `WithServer(server string, args ...string) []string` lives in `src/go/fab/internal/pane/pane.go`. It returns `args` unchanged when `server == ""` and `append([]string{"-L", server}, args...)` otherwise. Every `exec.Command("tmux", ...)` site in the pane call tree builds its argv via this helper.
**Why**: `WithServer` is a short pure function that eliminates per-file conditional logic and ensures the `-L` prepend is identical at every call site. Scope is exactly one helper for one flag; introducing an `internal/tmuxutil/` package or a `TmuxClient` struct type would be over-engineering for a single-flag change and can be promoted later if tmux-helper surface grows.
**Exported** (rather than unexported as drafted in the spec): the helper is used from the `cmd/fab` package (e.g., inside `listPanesArgs`) to keep a single canonical argv builder across packages. Cross-package argv builders in this codebase are exported from `internal/pane` when consumed outside the pane package — future tmux-helper additions should follow the same pattern.
*Introduced by*: 260417-2fbb-pane-server-flag

### Helper Named `WithServer`, Not `tmuxArgs`
**Decision**: The helper is named `WithServer`.
**Why**: At introduction, `tmuxArgs` was already a local variable name in a pane command file; a free function of the same name would shadow or collide, and renaming the local variable creates churn outside the flag's scope. `WithServer` also reads naturally at call sites: `exec.Command("tmux", WithServer(server, "list-panes", "-a")...)`.
*Introduced by*: 260417-2fbb-pane-server-flag

### Pass the Server Name Verbatim to Tmux
**Decision**: The `--server` value is passed to tmux without fab-side validation, escaping, or normalization.
**Why**: Tmux owns the semantics of socket labels. Any pre-validation in fab (e.g., `tmux -L <server> has-session`) would duplicate tmux's own error handling and introduce race conditions (socket created/destroyed between check and use). Propagating tmux's native error is simpler and more accurate.
**Rejected**: Pre-check via `tmux has-session` — extra subprocess, and fab would still need to handle the real tmux error from the actual command anyway.
*Introduced by*: 260417-2fbb-pane-server-flag

### `-L <name>` Only — No `-S <path>` in First Cut
**Decision**: Only `--server <name>` (maps to `tmux -L <name>`) is exposed. A `--socket-path` / `-S` equivalent is a non-goal for the first cut.
**Why**: `-L` covers the motivating HexoKit case and every named-socket scenario. Callers that truly need a full path rather than a label are rare; adding `-S` later is cheap and non-breaking.
**Rejected**: Env-var alternative (`FAB_TMUX_SERVER`) — adds hidden env coupling; CLI flag is more discoverable via `--help` and easier to plumb through subprocess-style callers that already build argv slices.
*Introduced by*: 260417-2fbb-pane-server-flag

### Target the Plain Split at the Invoking Pane

**Decision**: `fab pane open` passes `-t "$TMUX_PANE"` for a plain split. `OpenPlainPane` takes a target pane ID and opens an unnamed window when the target is empty.

**Why**: An untargeted `split-window` from a subprocess with no attached tmux client resolves to the session's selected window. `$TMUX_PANE` identifies the invoking pane independently of the session's selection.

**Rejected**: Implicit tmux targeting ties placement to the selected window. A split boolean alongside the target allows conflicting inputs for the same placement decision.

*Introduced by*: 261204-vp94-pane-open-split-invoker-window

### `fab pane open` Pins the CLI and Lets gig Fill the Role
**Decision**: `--cli` is forwarded to gig as `gig who <role> --cli <name>`; `--role` selects whose model/effort gig fills in, defaulting to `session`.
**Why**: A probe spawn wants the same resolved command a pipeline worker would get for that role; gig owns the fills, so the CLI pin and the role fills compose in one call.
**Rejected**: A bare `--cli` that always resolves `session` with no role choice (the probe use case needs one).
*Introduced by*: 260810-1lah-provider-generic-pane-verbs

### One CLI Selector and One JSON Field for the CLI Name

**Decision**: `fab pane open` selects the CLI through the required `--cli` flag and exposes it in JSON as `cli`.

**Why**: The compatibility window has elapsed, and the kit and sibling toolkit audit found zero callers of the compatibility spellings. Each interface has one spelling for the CLI name.

**Rejected**: Retaining a hidden selector alias and a duplicate JSON field would extend the compatibility contract for zero known callers.

*Introduced by*: 261203-76my-small-go-audit-fixes

### Structural parsing for hexokit enumeration

**Decision**: `unwrapRkJSON` accepts a bare pane array or the `result` array
from a hexokit JSON envelope. Malformed responses and error envelopes take the
direct tmux enumeration path.

**Why**: Pane map can consume both supported output shapes using the data it
receives. Bundle and source builds can advertise the same version while
emitting different shapes.

**Rejected**: Inline parsing at each capable reader or a version comparison.

*Introduced by*: 260912-zx5k-rk-json-envelope-tolerance

### HexoKit owns pane interaction

**Decision**: Fab calls hexokit for pane readiness, delivery, capture, and kill.
Process inspection and question classification use `hexokit mux process` and
`hexokit mux capture --classify`. Window marks use `hexokit tab mark` and `hexokit tab note`.

**Why**: HexoKit owns input recognition and the state gate. Keeping those
rules in one engine gives direct callers and Fab dispatch the same
protections and receipt semantics.

**Rejected**: A second Fab implementation of input probing, typing, or process
inspection. An older hexokit triggers dispatch adapter descent.

*Introduced by*: 261206-lx0f-pane-mechanics-via-rk-mux
