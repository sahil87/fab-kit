---
type: memory
description: "`fab pane {map,capture,process,open,ready,deliver,kill}` reference: map delegates enumeration to `rk mux panes` and enriches with change/stage (identity keys `pane`/`window_id`); `open`/`ready`/`deliver` spawn+gate primitives; `--server`/`-L`; exit codes 2/3. capture/process/kill are dispatch-internal; question detection rides `rk mux capture --classify` and window marks ride `rk tab mark/note`, not fab verbs."
---
# Pane Commands

**Domain**: runtime

## Overview

`fab pane` is the parent command grouping seven tmux-pane operations. Four query or manipulate existing panes: `map` enriches a pane enumeration — sourced from `rk mux panes --json` when rk is present — the bare array or the `result` array of run-kit's `{"ok":true,"result":…}` envelope, either shape — fail-open to its own `tmux list-panes` — with fab-specific state (worktree, change, stage resolved from per-pane CWD), `capture` and `process` shell out to `tmux` to query or manipulate panes with the same enrichment, and `kill` is the generic pane-removal verb. The other three — `open`, `ready`, `deliver` — are the CLI-generic spawn / readiness-probe / verified-delivery primitives, addressed by pane id (or CLI name) with no fab context required; `fab dispatch open`/`ready`/`deliver` are thin record-keeping bindings over them (see [dispatch.md](/runtime/dispatch.md)). Sending keystrokes to an agent pane and waiting on one are not fab verbs: agent messaging rides run-kit's `rk mux send` / `rk mux await` — see [agent-primitives.md](/runtime/agent-primitives.md). Nor are pending-question detection or window marking: those ride `rk mux capture --classify` and `rk tab mark`/`rk tab note` (HexoKit's operator owns them — see [operator.md](/runtime/operator.md)). `capture`, `process`, and `kill` are fab verbs but **dispatch-internal** (cli-layering Part 7): kept for the rk-less pane arm — the dispatch sequencer's peek/escalation path, `fab dispatch logs`' suggested capture command, and probe cleanups — while skill-facing peek, process-tree inspection, and pane removal ride run-kit's substrate twins `rk mux capture` / `rk mux process` / `rk mux kill` (usage owned by [agent-primitives.md](/runtime/agent-primitives.md) § Peek).

The command group runs from any directory — including outside a fab-managed repo (scratch tmux tabs, cross-repo orchestration, non-fab daemons). The router routes every non-fab-kit command to `fab-go` regardless of `config.yaml` presence, and `pane` subcommands carry no `resolve.FabRoot()` guard because they resolve state from target pane IDs rather than from the invoker's CWD. See `kit-architecture.md` for the router's always-route policy.

This doc covers the seven subcommands, the `--server` / `-L` persistent flag, and the semantic invariants that govern how pane IDs and server selection interact with tmux's own socket model.

## Requirements

### Parent Command: `fab pane`

`fab pane` is a cobra command group with seven subcommands (`map`, `capture`, `process`, `open`, `ready`, `deliver`, `kill`) and one persistent flag (`--server` / `-L`). Invoking `fab pane` with no subcommand prints the standard cobra help listing the seven subcommands. Source: `src/go/fab/cmd/fab/pane.go`.

### Subcommand: `fab pane map`

`fab pane map [--json] [--session <name>] [--all-sessions]` combines pane enumeration with worktree/change/runtime state into a unified view. Source: `src/go/fab/cmd/fab/pane_map.go`.

**Enumeration is delegated to run-kit when present (cli-layering Part 8)**: `map` sources its pane list from `rk mux panes --json` (appending `-L <server>` when the flag is set) and keeps only the choreography-enrichment role — rk owns the substrate enumeration. The delegation is capability-probed and fail-open: ANY failure — `rk` absent from PATH (`exec.LookPath`), a pre-3.17.18 rk without the subcommand, a non-zero exit, unparseable JSON, or a failed current-session lookup in default mode — falls back **silently** to fab's own `tmux list-panes` enumeration (the attempt IS the probe; no version check, never an error, no warning). Row mapping: `pane`←`pane`, `tab`←`window_name`, `cwd`←`cwd`, `session`←`session`, `index`←`window_index`, `windowID`←`window_id`; rk-only fields (`session_id`, `window_active`, `pane_index`, `pane_active`) are ignored, while the rk row's `command` and `has_agent` are carried snapshot-internally on the fab row (never rendered as columns or JSON keys). Agent state on the delegated path is rk's **reconciled** `agent_state`/`agent_state_duration` taken structurally — the `@rk_pane_agent_state` option is never re-read there; a state token outside `{active, waiting, idle}` maps to unknown, and a `waiting` row's duration is **dropped** (fab's `agent_idle_duration` keeps its published idle-only semantics). Session scoping is fab's own row filter in both cases — rk enumerates the whole server: default mode filters to the current session (resolved via `tmux display-message -p '#{session_name}'`, honoring `--server`; the `$TMUX` guard stays), `--session <name>` filters on equality, `--all-sessions` applies no filter. Two deliberate deltas on the delegated path: the row set is rk's filtered view (`_rk-pin-*` pin-sessions and the `_rk-ctl` anchor excluded; a pinned window listed once via its home session — the fallback keeps the raw view, fab never reimplements rk's filtering conventions), and an unknown `--session` name filters to zero rows (`No tmux panes found.`, exit 0) instead of tmux's unknown-target error. Everything else — table columns, the JSON field set and nullability, the per-cwd enrichment pipeline — is identical on both paths. The delegation seams (`rkPanesRunner`, `currentSessionName`) are injectable package-level vars for deterministic fallback-trigger tests.

**Flags**:

| Flag | Type | Purpose |
|------|------|---------|
| `--json` | bool | Output as JSON array instead of aligned table |
| `--session <name>` | string | Target a specific tmux session by name (skips `$TMUX` check) |
| `--all-sessions` | bool | Query all tmux sessions (skips `$TMUX` check) |
| `--server <name>` | string | Persistent flag — see §`--server` flag below |

`--session` and `--all-sessions` are mutually exclusive. When neither is set, discovery runs against the current tmux session only (`tmux list-panes -s`) and requires `$TMUX` to be set.

**Table columns**: `Session` (only with `--all-sessions`), `Pane`, `WinIdx`, `Tab`, `Worktree`, `Change`, `Stage`, `Agent`. The `Worktree` column displays `(main)` for the main worktree, a relative path from the main repo's parent for other git worktrees, or `basename/` for non-git panes. Non-fab panes render em-dash fallbacks for `Change` and `Stage`. The `Agent` column is **not** a non-fab em-dash case: it resolves from the pane's `@rk_pane_agent_state` option for **every** pane class (including non-git / non-fab panes), so it renders em-dash only when that option is absent or unparseable — not because the pane lacks fab context (see **Agent state resolution** below). The relative `Worktree` path is computed **per repo** — each pane's display path is relative to *its own* repo's main-worktree root, so panes from different repos render correct paths (no human-table `Repo` column is added).

**JSON fields** (snake_case): `session`, `window_index`, `window_id`, `pane`, `tab`, `worktree`, `repo`, `change`, `stage`, `display_state`, `agent_state`, `agent_idle_duration`, `pr_url`, `pr_number`. `repo` is the absolute main-worktree root for the pane's repo, `null` when unresolved (non-git pane); it is exposed in `--json` ONLY (no human-table column) so programmatic callers can group rows by repo without re-deriving. `change` and `stage` are `null` when no active change exists on the pane's worktree. `agent_state` and `agent_idle_duration` populate from the enumeration source — rk's reconciled values on the delegated path (a `waiting` duration is dropped), the pane's `@rk_pane_agent_state` option on the fallback — independent of `change` / `stage`. `agent_state` ∈ `{active, waiting, idle, null}` (`waiting` (ioku); `null` when unknown); `agent_idle_duration` is populated **only** for `idle` (null for `active`/`waiting`/unknown). The JSON is emitted from the **structured** (state, duration) pair carried on the row from discovery time, not by re-parsing the human display string, so a display-format tweak cannot silently break the JSON contract.

`display_state` (`*string`, placed immediately after `Stage` in `paneJSON`) is the state half of `status.DisplayStage` (the `stage` field is the name half). Values: `active`, `ready`, `done`, `failed`, `pending`, `skipped`, or `null`. It is `null` exactly when `stage` is `null` (no resolvable change, no `fab/` dir, or an unloadable `.status.yaml`) — the same em-dash-sentinel → `toNullable()` nullability contract as `repo`/`change`/`stage`. Exposed in `--json` ONLY — no human-table column; the table output is byte-identical to the pre-field rendering. **Why**: the stage name alone cannot distinguish an actively-worked stage from a parked finished change — a completed change renders `"stage": "ship"` indefinitely until archived, byte-identical in the stage column to a change whose ship is actively running; the pair (`ship`, `done`) vs (`ship`, `active`) disambiguates. **Additive shape**: existing JSON consumers ignore unknown keys, matching the `repo` (h3jk) and `pr_url`/`pr_number` (r7ju) precedent. **Consumer**: the run-kit sidebar (`app/backend/internal/sessions/sessions.go` `paneMapEntry`) opts in separately in its own repo — it gains honest per-row attention states (`failed`/`ready` = needs human, `done` + parked = quiet row) instead of heuristics over `agent_state` / `.fab-runtime.yaml` `idle_since`. See [change-lifecycle.md](/pipeline/change-lifecycle.md) "Deriving display stage" for the tier walk that produces the value (including the `failed` tier added alongside this field).

`window_id` (`*string`, placed immediately after `window_index` in `paneJSON`) is the tmux `#{window_id}` (`@N`) — the server-assigned window identifier that is stable for a window's lifetime and travels with the window across `swap-window`/`move-window`. It is `null` only for a legacy/absent input line (a pre-change tmux format string, or a shorter line that omits the field) — a live window always has one, independent of git/fab context (like `agent_state`, it is resolved for every pane class, including non-git rows). It is emitted via the same em-dash/empty-sentinel → `toNullable()` nullability contract as `repo`/`display_state`/`pr_url`, and exposed in `--json` ONLY — no human-table column (the table keeps only `WinIdx`), so table output is byte-identical to the pre-field rendering. **Why**: the positional `(session, window_index)` pair is *not* a stable window identity — a `tmux swap-window` reorder reassigns indexes, so a consumer that joins pane-map rows to its own tmux snapshot by index misattributes one window's fab status to whichever window now occupies that index. `window_id` gives consumers a stable join key that survives reorders, removing the positional coupling. **Consumer**: run-kit's sidebar join saw exactly this bug — it caches the pane map for 5s, so after a swap-window the stale index join lagged the reorder for up to the cache TTL (a sidebar status dot attached to the wrong window); joining on `window_id` fixes it for that and every other index-joining consumer. **Additive shape**: existing JSON consumers ignore unknown keys, matching the `repo` (h3jk), `display_state`, and `pr_url`/`pr_number` (r7ju) `--json`-only precedent; `window_index` is retained unchanged (backward compat). *Introduced by 260713-ueuy.*

**Identity-key contract** (declared in `fab pane map --help`'s `Long` text and `_cli-fab-pane.md` § fab pane map): the row schema **inherits run-kit's contract** — `rk mux panes --json` is the primary declaration (a run-kit companion item); this command consumes and re-emits it. The **identity keys** are `pane` (the tmux `%pane_id`, meaningful only with its `server` socket context) and `window_id`. `session` and `window_index` are **DISPLAY-ONLY** — positional values reassigned by `swap-window`/`move-window`/session rename — and MUST NOT be used as join keys by any consumer; the run-kit StatusDot swap-lag above is the motivating misattribution. Consumers MUST tolerate `window_id: ""`/`null` — a legacy enumeration line carries none.

`pr_url` (`*string`) is the LAST entry of the pane's active change `.status.yaml` `prs:` list (most recent PR), sourced from the SAME `sf.Load(statusPath)` already performed for `stage` derivation — no second read. It is `null` when the `prs:` list is absent or empty, or when the pane has no fab change / no `fab/` dir / unresolved git. `pr_number` (`*int`) is parsed from the URL's trailing `/pull/<n>` segment (via the `parsePRNumber` helper); it is `null` when there is no URL or the URL is unparseable — a malformed URL keeps `pr_url` set but yields `pr_number: null`. Like `repo`, both fields are exposed in `--json` ONLY — no human-table column is added. **Deliberate non-goal**: fab surfaces only the on-disk URL/number written by `/git-pr`; PR *status* (open/merged/closed, CI state) is NOT fab's job and there is no network / `gh` / `git` call — run-kit fetches live status separately. The `toNullable` helper now also nil-maps `""` (alongside the em-dash and `"(no change)"` sentinels), so an empty `prURL` cleanly maps to JSON `null`; the pre-existing `repo` / `change` / `stage` callers are normalized to the em-dash sentinel and never pass `""`, so the new `""` branch only fires for `pr_url`.

**Per-repo `mainRoot` resolution**: `runPaneMap` computes the main-worktree root **per distinct repo**, cached by the pane's `GitWorktreeRoot` via the `mainRootForPane(cwd, wtRoot, cache)` helper (one `git worktree list` lookup per repo, reused across that repo's panes). Each pane is resolved against its own repo's `mainRoot`, fixing the prior bug where one `mainRoot` derived from the first parsable pane was applied to every row — producing garbage relative paths for panes in other repos. `paneRow` carries a `repo` field set to that absolute root (em dash when unresolved); `paneJSON.Repo` is a nullable `*string` emitted via `toNullable`, matching the existing `change`/`stage` nullable-field pattern. Source: `src/go/fab/cmd/fab/pane_map.go`.

**Subprocess economy (hot path)**: each pane's git worktree root is resolved at most **once per distinct pane cwd** via the cwd-keyed `worktreeRootForPane(cwd, cache)` cache, with `""` as the cached non-git sentinel that `resolvePane`'s non-git branch keys off; the resolved root is threaded into both `mainRootForPane` and `resolvePane` (one `git rev-parse --show-toplevel` per pane cwd, not two). On the delegated path, enumeration is a **single `rk mux panes --json`** subprocess (plus one `tmux display-message` for the current-session name in default mode). On the fallback path, `--all-sessions` discovery is a **single `tmux list-panes -a -F <tmuxPaneFormat>`** call (the format carries `#{session_name}`) instead of `list-sessions` plus one `list-panes -s -t <session>` per session — `-a` enumeration also side-steps the prefix/glob target resolution of `-t <session>`.

**Three-axis model**: The map resolves three orthogonal axes independently — **Change** (from `.fab-status.yaml`), **Agent** (from the `@rk_pane_agent_state` tmux pane option), and **Process** (opt-in via `fab pane process`, not in `map` output). See [runtime-agents.md](/runtime/runtime-agents.md) for the full model.

**Agent state resolution**: On the delegated path the Agent column carries rk's reconciled state verbatim (see the enumeration-delegation paragraph above). On the fallback path it reads the agent-state pane option — carried on the **existing** `list-panes -F` format string as two adjacent tab-delimited fields, `#{@rk_pane_agent_state}` (6th, canonical) and `#{@rk_agent_state}` (7th, the legacy name read only when the 6th is empty), both possibly-empty MIDDLE fields ahead of `#{window_id}` as the never-empty 8th field (see `window_id` above); `#{pane_current_command}` follows as the never-empty-in-practice 9th/trailing field, carried snapshot-internally on the row as `command` (never rendered as a column or JSON key — the `rkPaneRow` snapshot-internality design decision below); the fallback path has no `has_agent` source, so the row's tri-state reads `null` there; `parsePaneLines` tolerates legacy 5–8-field lines, which parse with `command == ""`. Agent state therefore costs **zero extra subprocesses** there, and the tmux-server disambiguation problem does not arise because a pane option lives on exactly one server's pane. The raw option value is resolved at parse time (`parsePaneLines`) by the shared `internal/pane` helper (see [runtime-agents.md](/runtime/runtime-agents.md)): `active` → `active`; `waiting` → `waiting`; a well-formed `idle:<epoch>` → `idle (<duration>)` (duration from the epoch via `FormatIdleDuration`); absent/unparseable/unknown-token → `—`. Both paths land in the same structured (state, duration) pair on the row — one downstream render/JSON seam. This resolution is **independent of whether the pane has an active change**, and it is computed for **every** pane class (including non-git rows), so `map` agrees with `capture` on non-fab panes. See [runtime-agents.md](/runtime/runtime-agents.md) for the read contract, the three states + unknown, and epoch-derived duration.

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

### Subcommand: `fab pane capture`

`fab pane capture <pane> [-l N] [--json] [--raw]` captures terminal content from a tmux pane with fab context enrichment. **Dispatch-internal** — skill-facing capture rides `rk mux capture` (see the Overview's dispatch-internal note). Source: `src/go/fab/cmd/fab/pane_capture.go`.

**Flags**: `<pane>` (required tmux pane ID, e.g. `%5`); `-l`/`--lines` (int, default 50) — returns the **last N lines** of the pane's content: the raw `tmux capture-pane -p -S -N` fetch (N scrollback lines + the entire visible screen) is tailed internally by the shared `pane.TailLines` helper, which strips the visible screen's trailing blank padding (empty or whitespace-only trailing rows) and takes the last N of what remains, preserving interior blank lines — so callers never need `| tail -N`; `--json` (structured output with pane metadata); `--raw` (captured text only, no header, no enrichment). `--json` and `--raw` are mutually exclusive.

**Default output**: Header block (pane ID, worktree, change, stage, agent state) followed by the captured text. The agent line reads `@rk_pane_agent_state`, falling back to the legacy `@rk_agent_state` when unset (same contract as `map`; see [runtime-agents.md](/runtime/runtime-agents.md)), and shows `agent: <state>` — e.g. `agent: waiting`, or `agent: idle (<dur>)` for a completed turn.

**JSON output** is `pane`, `lines` (the requested limit), `content`, `worktree` (display string), `change`, `stage`, `agent_state`, and `agent_idle_duration`. `change` and `stage` can be null when no active change or stage resolves. `agent_state` is `active`, `waiting`, `idle`, or null. Only idle panes carry `agent_idle_duration`.

**Error behavior**: Pane not found → `Error: pane <id> not found` (**exit 2**); any other tmux validation failure (dead server, bad socket) → **exit 3** — the pane-family scheme, so scripts can branch on cause uniformly across the pane family (260612-ye8r). `--lines < 1` → `ERROR: --lines must be >= 1` (exit 1, via RunE). Pane existence is validated via the targeted `display-message` probe (see §Shared Pane Package `ValidatePane`); a failed `tmux capture-pane` surfaces the child's trimmed stderr alongside the pane ID. `--raw` output is byte-identical to tmux's stdout **within the returned window** — the tail selects which lines are returned, but no byte inside them is trimmed (trailing spaces within a line survive; a non-empty window keeps tmux's per-line `\n` termination).

**Copy-mode immunity**: `tmux capture-pane` reads the pane's live grid, not the copy-mode viewport — a pane a human left scrolled up (`#{pane_in_mode}` = 1) still captures the live bottom, tracking new output while the human-visible display stays frozen (verified empirically on tmux 3.7c). Captures therefore need no pane-mode guard; the mode hazard is on the **send** path only (see § Shared Pane Package).

### Subcommand: `fab pane process`

`fab pane process <pane> [--json]` detects the process tree running in a tmux pane via OS-level process inspection. **Dispatch-internal** — skill-facing process inspection rides `rk mux process` (see the Overview's dispatch-internal note). Source: `src/go/fab/cmd/fab/pane_process.go` (plus platform-specific `pane_process_linux.go` / `pane_process_darwin.go`).

**Discovery**: Linux walks the process tree through `/proc`. macOS uses one process listing for the tree and one for full command lines. A process that disappears between listings can leave `cmdline` empty.

**Classification** checks the normalized process name and the basenames of at most the first two command-line tokens. `agent` matches the fixed set `claude`, `claude-code`, `codex`, `agy`, and `kimi`. Other processes classify as `node`, `git` (including `gh`), or `other`. The tree scan includes the root. (o6ke)

**Default output**: Tree-formatted process listing with PID, command name, and classification.

**JSON output** is `{pane, pane_pid, processes, has_agent}`. Each node in `processes` carries `pid`, `ppid`, `comm`, `cmdline`, `classification`, and `children`. `has_agent` is true when any node classifies as `agent`.

Platform-specific process discovery is tmux-server-independent — once the pane's shell PID has been resolved via `GetPanePID`, the `/proc` walk or `ps` traversal operates on the OS process table, not tmux.

**Error behavior**: Pane not found → `Error: pane <id> not found` (**exit 2**, in-handler via the typed `*PaneNotFoundError` branch); any other tmux validation failure (dead server, bad socket) → **exit 3** — the pane-family scheme, shared with `capture`/`ready`/`deliver`.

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

### Subcommand: `fab pane ready`

`fab pane ready <pane>` runs the readiness classifier against the named pane id — the same gate `fab dispatch ready` binds over, with no dispatch record to load. Source: `src/go/fab/cmd/fab/pane_ready.go`.

A foreground shell reports `booting` before either classification arm sends any input. This covers interactive shell startup for panes launched by `open`. The check uses the [foreground command](/runtime/agent-primitives.md#requirement-fab-launches-cli-commands-under-the-users-interactive-shell), so an external command run by an rc file can satisfy takeover early and a live agent under an rk wrapper can still read `booting`. After takeover the probe uses two classification paths.

1. When `rk mux await --help` advertises `parked`, run a bounded `rk mux await --ready` on the selected socket. The state-present and sentinel-echo reports map to `ready`, `parked` maps to `parked`, timeout `running` maps to `booting`, and `gone` reports a missing pane. `narrow` falls through silently. Unexpected errors fall back with at most one stderr warning per process.
2. The direct tmux fallback types a literal sentinel without Enter, checks for echo, compares two captures for stability, and clears the input with `C-u` after both captures. `ready` means the sentinel echoed. A blank or changing screen without an echo gives `booting`. A stable, nonblank screen without an echo gives `parked`.

The first text line reports the state. Non-ready reports add `pane: %N`, the named `server: <name>` if set, and `--- last 20 lines ---` followed by fab's own capture when nonempty. Trailing blank padding is trimmed before taking the tail. All three classifications exit `0`. `--json` emits `{state,pane,server,snippet}` with a null server for the default socket and an empty string for a blank snippet. The dispatch wrapper applies its [record gates](/runtime/dispatch.md#requirement-deliver-and-ready-refuse-mid-stage-input) before calling the same classifier.

**Side effect**: the probe TYPES into the target pane once a non-shell process owns it (the sentinel — rk's own on the delegated arm, `C-u`-cleared before return on the raw arm) — a shell-foreground pane is only read, never typed into — so run it only against panes you own — never one an agent or a human is actively working in.

**Error behavior**: pane missing (including rk's `gone` on the delegated arm) → **exit 2** (`Error: pane <id> not found` via `ValidatePane`); any other tmux failure (dead server, bad socket, failed probe) → **exit 3** — the pane-family scheme.

### Subcommand: `fab pane deliver`

`fab pane deliver <pane> (--prompt-file <path> | --text <string>)` runs the verified typed-delivery choreography against the named pane — the same gate `fab dispatch deliver` binds over, with no dispatch record and no completion signals to stash. Source: `src/go/fab/cmd/fab/pane_deliver.go`.

Per attempt: readiness probe → `C-u` → capture the cleared baseline → type the payload literally → wrap-tolerant echo-verify (`countWrapped`, whitespace + box-drawing runes dropped) → `Enter` → confirm the screen advanced, with exactly **one retry**. Stderr reports `warning: delivery attempt 1 failed (…); retrying` even when the retry succeeds. Exhausted verification exits `1` and prints the pane's last 20 lines when available. Every keystroke rides the shared send seam's pre-send pane-mode guard (see § Shared Pane Package), so a pane a human left scrolled up in copy-mode is returned to its live tail before typing rather than eating the keys as mode bindings. `--prompt-file` checks the file exists first (missing → exit 1, nothing typed) and types the dispatch-parity pointer line `Read <path> and execute it.` (`pane.PointerPrompt`) — the path is typed **as supplied** (a generic pane's cwd is unknown to fab), so make it meaningful from the pane's own cwd; `--text` types its argument literally. The two flags are mutually exclusive and exactly one is required (usage error otherwise).

Each attempt captures its baseline after its own `C-u`, so an unsubmitted pointer from an earlier attempt cannot satisfy the count or prevent a fresh echo from being counted. In narrow panes, a hard wrap can split a payload across two lines and insert vertical framing runes between them. The echo comparison drops the Unicode box-drawing block and whitespace, preserving ordinary punctuation.

**Output**: `delivered <pane> (prompt <path>)` or `delivered <pane> (text)`. `--json` instead emits a single JSON object on verified delivery — `{"pane": "%N", "source": "prompt", "path": "<path>"}` or `{"pane": "%N", "source": "text"}` (`path` is present only for `prompt`). Failures keep the stderr + non-zero contract and emit no JSON. Plain-text output is byte-identical without `--json`.

**Error behavior**: pane missing → **exit 2**; other tmux failure → **exit 3**; verification exhausted or a missing prompt file → exit 1 through RunE.

### Subcommand: `fab pane kill`

`fab pane kill <pane>` kills a tmux pane — the generic, record-free exposure of the `pane.KillPane` helper with the family's validated exit-code contract. **Dispatch-internal** — skill-facing pane removal rides the agent-state-gated `rk mux kill` (see the Overview's dispatch-internal note); this verb backs rk-less probe cleanups and the pane arm. Source: `src/go/fab/cmd/fab/pane_kill.go`.

**Validation**: `pane.ValidatePane` first (the targeted `display-message` probe) — a missing pane prints `Error: pane <id> not found` and exits **2** in-handler via the `*PaneNotFoundError` branch; any other tmux failure (dead server, bad socket) exits **3** — the family scheme.

**Output**: `killed <pane>` on success, plus a `server: <name>` line when the socket is non-default (matching `open`'s form).

**Scope**: generic and record-free — no dispatch-record interaction, no `.fab-dispatch/` state. `fab dispatch kill` (record-keyed, ungated recovery) is unaffected and remains the pipeline's kill.

### Usage-Error Coexistence with the Binary-Wide Exit-2 Convention (swon)

The pane-family 2/3 scheme above (`2` = pane missing, `3` = other tmux failure, across `capture`/`process`/`ready`/`deliver`/`kill`) is set via an **in-handler `os.Exit`** from inside each verb's `RunE`. The `fab`/`fab-go` binary also has (swon) a **binary-wide usage-error convention** — `0` success / `1` operational failure / **`2` usage error** — where a *usage* error (an unknown/malformed flag, or a cobra arg-count violation on any pane verb) is caught at **parse/validation time, before the handler runs**, and exits `2` via the classifier in `main()`'s testable `run()` helper (execution-phase classification, no string matching — see [kit-architecture.md](/distribution/kit-architecture.md) § Binary-Wide Exit-Code Convention).

The two `2`s **coexist without renumbering**: the in-handler pane `os.Exit(2|3)` calls **bypass `run()`'s usage/operational mapping entirely**, so the pane 2/3 scheme is **unchanged** — a missing pane still exits `2` in-handler, any other tmux failure still exits `3`, and `pane_exitcode_test.go` stays green unmodified. On a pane verb, exit `2` is therefore intentionally ambiguous between "usage error" (at parse time) and "pane missing" (in-handler); the codes are not renumbered because downstream consumers (run-kit scripts) branch on the pane codes. Disambiguate on stderr wording (`Error: pane <id> not found` for the in-handler case vs. cobra's usage/flag error text for the parse-time case). `map` alone uses plain `ERROR:`-formatted exit `1` for its in-handler errors (multi-pane discovery has no single target pane to be "missing") and is unaffected — a *usage* error on it likewise exits `2` at parse time under the binary-wide convention.

### `--server` / `-L` Flag

**Registration**: `paneCmd` registers a persistent string flag `--server` (short `-L`) with default `""`. Because it is a persistent flag on the parent, it is automatically visible on all seven subcommands' `--help`. Source: `src/go/fab/cmd/fab/pane.go:29`.

**Help text**: `Target tmux socket label (passed as 'tmux -L <name>'). Defaults to $TMUX / tmux default socket.`

**Behavior**:

- When the flag is **absent or empty**, every `exec.Command("tmux", ...)` invocation in the pane call tree runs with no `-L` argument. Tmux inherits socket selection from `$TMUX` (when set) or falls back to its default socket. This is byte-for-byte identical to pre-flag behavior.
- When the flag is **non-empty**, every `exec.Command("tmux", ...)` invocation in the pane call tree is prepended with `-L <value>`. The flag is passed to tmux verbatim — fab does not inspect, validate, or normalize the server name. Tmux owns the semantics; any error (e.g., `no server running on /tmp/tmux-1001/nonexistent`) is propagated to stderr.

**Short form**: `fab pane map -L runKit` is identical to `fab pane map --server runKit`.

**Motivating use case**: The run-kit daemon runs inside a tmux session named `rk-daemon` (so its `$TMUX` points to one socket) while the user's sessions it is inspecting live on a different socket (`runKit`). Without `--server`, `fab pane map --json --all-sessions` invoked by `rk serve` enumerates panes from the wrong socket — the one in its own `$TMUX` — and every key lookup misses. With `fab pane map --json --all-sessions --server runKit`, every internal tmux invocation runs with `-L runKit` and the correct pane set is returned. More generally, the flag enables any programmatic caller that needs to inspect a tmux server different from the one it inherits.

**Workarounds that don't work** (and why the flag is the right fix): Setting `$TMUX` as a socket selector is incorrect — `$TMUX` means `socket,pid,pane_id`, not a socket path, and some tmux code paths behave differently when `$TMUX` is set (e.g., refusing nested `attach`). `$TMUX_TMPDIR` only helps for default-named sockets in a dedicated tmpdir. Unsetting `$TMUX` and relying on the default socket only works when the target is in fact the default.

### Semantic Invariants

**Pane IDs are per-server.** Tmux allocates pane IDs (e.g., `%3`, `%5`) within each tmux server's own scope. The same `%3` can exist on two different servers and refer to unrelated panes. When `--server <S>` is passed with a pane ID argument, the ID is interpreted in the context of server `<S>`. Callers are responsible for pairing the correct pane ID with the correct server.

**`--server` takes precedence over `$TMUX`.** When both are set, the explicit CLI flag wins. This matches tmux's own behavior — `tmux -L <label>` explicitly selects a socket, overriding any inherited selection.

**Non-tmux operations are unaffected by `--server`.** File reads (`.status.yaml`), git-worktree detection (`git rev-parse --show-toplevel`, `git worktree list`), and OS-level process discovery (`/proc` on Linux, `ps` on macOS) key off the pane's CWD or the resolved folder name, not the tmux server. The `--server` value is never used as a filesystem lookup key. (Agent state is a tmux pane option, not a file read — so it *does* flow through the `--server`-prefixed tmux calls.)

### Shared Pane Package (`internal/pane`)

Shared pane machinery lives in `src/go/fab/internal/pane/` — the pane-resolution helpers in `pane.go`:

- `RunCmd(name string, args ...string) (stdout string, stderr []byte, err error)` — the single subprocess-capture implementation for any child command (tmux, git, wt): captures stdout and stderr separately, returning stdout **untrimmed** so capture-style output is never altered
- `StderrError(err error, stderr []byte) error` — appends the trimmed child stderr to an exec error when present (`%w: <stderr>`; returns `err` unchanged when stderr is empty, the original error stays unwrappable via `errors.Is/As`), so failures surface the child's diagnostic — the agent self-correction signal — instead of a bare `exit status 1`
- `IsPaneMissing(stderr []byte) bool` — case-insensitive substring matcher for tmux's missing-pane stderr ("can't find pane" / "no such pane" / pane…not found); shared by `ValidatePane` and the pane-family exit-code mapping
- `ValidatePane(paneID, server string) error` — a single **targeted probe** `tmux display-message -t <pane> -p '#{pane_id}'`, comparing the trimmed output to the argument (ID-exact: window-name / target-grammar args resolve to a *different* pane ID and are rejected). Version-robust via two detection branches: on tmux ≥3.6 a missing pane exits 0 with **empty output** (caught by the output==arg comparison — the load-bearing check, verified empirically on 3.6a); older tmux errors with "can't find pane" stderr (caught by `IsPaneMissing`). Missing pane → the typed `*PaneNotFoundError` (message `pane <id> not found`, byte-identical to the historical string; detectable via `errors.As`, which is how the validated verbs map it to exit 2 vs. 3 — no string matching); other tmux failures (dead server, bad socket) surface stderr via `StderrError`. Pure decision half extracted as `validatePaneResult` for tmux-free tests
- `GetPanePID(paneID, server string) (int, error)` — resolves shell PID via `tmux display-message`
- `ListPanePIDs(server string) (map[string]int, error)` — every pane's shell pid on the server keyed by pane id, from ONE batched `tmux list-panes -a -F '#{pane_id} #{pane_pid}'` call (argv-only, bounded timeout, injectable `panePIDsRunner` seam; malformed lines are skipped — a partial map degrades those panes to "unreadable", which the fingerprint rule treats as not-a-mismatch); O(1) subprocesses regardless of fleet size, plain tmux so rk-less servers work
- `CurrentCommand(server, paneID string) (string, error)` (+ its `CurrentCommandArgs` argv builder) — reads a pane's foreground command via `tmux display-message -p -t <pane> '#{pane_current_command}'`, trimmed; server-first, `RunCmd` + `StderrError`, matching the `Capture`/`SendLiteral` conventions. It backs the readiness gate's agent-takeover precondition
- `IsShellCommand(cmd string) bool` — the shared shell-name predicate: case-sensitive basename match against the fixed nine-name set `sh bash zsh fish dash ksh tcsh csh nu`, empty string never matches. One home for the pane-foreground shell check — the gate's takeover precondition
- `ResolvePaneContext(paneID, mainRoot, server string) (*PaneContext, error)` — resolves worktree, change, stage, and agent state from the pane's CWD
- `FindMainWorktreeRoot(cwds []string) string` — derives the main worktree root from pane CWDs via `git worktree list --porcelain`
- `WithServer(server string, args ...string) []string` — the canonical argv-building helper (see Design Decisions)
- The **pre-send pane-mode guard**: `SendLiteral`/`SendKey` first run `ensureNoMode(server, paneID)` — probe `#{pane_in_mode}` (`InModeArgs` builder; `paneInMode` pure decision, trimmed output `== "1"`) and, only when set, exit the mode via `send-keys -X cancel` (`CancelModeArgs`) before sending. Keys sent into a pane in a tmux mode (copy-mode from a human scrolling up, choose-tree, …) are consumed as mode key bindings — `send-keys` exits 0 and nothing reaches the application — so every Go send path (the gate choreography, `fab pane deliver`/`ready`, `fab dispatch deliver`) clears the mode first. The cancel is conditional because `-X cancel` errors against a pane not in a mode; probe failures surface via `StderrError` naming the pane. Mode commands (`send-keys -X`) are not blocked by a read-only tmux client, so the guard still works in environments where ordinary sends are blocked
- The **readiness gate and verified-delivery choreography** (`gate.go` + `gate_rk.go`): `Gate`/`NewGate`, `Probe` (two-arm — past the shell-foreground takeover precondition, the rk arm in `gate_rk.go` delegates classification to a sentinel-capable `rk mux await --ready`, fail-open with warn-once to the raw-tmux arm, and a silent hand-off to it on rk's `narrow` report; see § `fab pane ready` for the shared classification contract), `Deliver`, `DeriveReadiness` (the raw arm's pure classifier), the `Readiness` constants (`ReadyReady`/`ReadyBooting`/`ReadyParked` — the exact report strings `fab pane ready` and `fab dispatch ready` print), `ReadySentinel`, `SnippetLines`, `Snippet`, `PaneIO`, the wrap-tolerant echo counter (`countWrapped`/`squeeze`, dropping whitespace and U+2500–U+257F box-drawing runes), and `Tail`. `gate_rk.go` owns the delegation seams: the `exec.LookPath` gate, the sentinel-capability probe (`rk mux await --help` mentioning `parked`, cached per process), the `rkAwaitArgs` argv builder with the unexported `rkReadyTimeout` constant, and the injectable package-level runner vars (`rkAwaitRunner`/`rkSentinelProbe` — the `rkPanesRunner` precedent). One copy of the classifier and choreography serves both the `fab pane` primitives and the `fab dispatch` bindings
- The **pane creators and lifecycle mechanics** (`create.go`): `OpenWindow`, `OpenSplitPane`, `OpenPlainPane(server, target, dir, cmd)` (the plain spawn behind `fab pane open`, targeting a pane ID for an unsized, untitled split and opening an unnamed window for an empty target), `OpenManualWindow` (the geometry-floor fallback: a **detached** `new-window` pinned by `set-option -w window-size manual` + `resize-window` to the `ManualWindowCols`/`ManualWindowRows` constants, sizing failures non-fatal — used only by the floor-demotion path, existing `OpenWindow` callers unchanged), `SplitPlacement` (+`Describe`) with its package-scope `splitArgs` argv renderer, `ServerReachable`, `PaneAlive`, `KillPane`, and `PointerPrompt` (the `Read <path> and execute it.` pointer-line composer `fab pane deliver --prompt-file` and `fab dispatch deliver` share). The pane creators receive the CLI command already wrapped by `spawn.WithInteractiveShell`. The placement *decision* half (`SplitTarget`/`SelectPaneShape`/`SiblingDispatchPane`) stays in `internal/dispatch` — it reads dispatch records and config
- The **geometry probe** (`geometry.go`): `ProbeGeometry(server, target)` — one `display-message -p -t <target> -F '#{window_width} #{window_height} #{pane_width} #{pane_height}'` query (a `-t` pane resolves the window formats to its window) with the pure `parseGeometry` half strict about malformed rows. It feeds `internal/dispatch`'s geometry floor ([dispatch.md](/runtime/dispatch.md) § Split placement) and is fail-open by contract: a caller that cannot read geometry proceeds with the unsized-split behavior rather than failing the dispatch

Tmux helpers pass the `server` argument to `WithServer` when building argv. Callers in `cmd/fab/pane*.go` read the flag via `cmd.Flags().GetString("server")` and thread the value through. The `RunCmd`/`StderrError` pair is applied at the capture (`capturePaneContent`), batch-new (`wt create`, `tmux new-window`), and batch-switch (`wt create` — added by 260717-otol when `batch switch` moved off `.Output()` to surface wt's typed exit-2 error in its warn-and-skip line) subprocess sites — errors include the trimmed child stderr and the relevant identifier (pane ID / target).

## Design Decisions

### Map Enumeration Delegated to `rk mux panes`, Fail-Open In-Binary
**Decision**: `fab pane map` sources its enumeration from `rk mux panes --json` when rk is present — an in-binary exec (capability-probed via `exec.LookPath`, silent fallback to the internal `tmux list-panes` path on any failure) — keeping fab as the change/stage enrichment layer per cli-layering's two-layer model. Session scoping is applied as a fab-side row filter over rk's whole-server view.
**Why**: rk owns the tmux substrate; its enumeration is strictly richer (reconciled agent state, internal-session exclusion, pinned-window dedup) and duplicate enumeration is the drift liability the layering plan removes. In-binary delegation keeps the hot path a single command, matching how consumers already invoke `map`.
**Rejected**: A new stdin-filter verb / skill-level piping (the change/stage join is Go logic inside fab; two commands on the hot path); requiring rk (fab must work rk-less, delegation rule 2); reimplementing rk's session filtering on the fallback path (rule 1 cuts both ways — the fallback keeps the raw view).
*Introduced by*: 260820-89vn-pane-map-rk-enumeration

### Structured Agent-State Pair Replaces the Raw-Option Thread in Map Rows
**Decision**: `paneEntry`/`paneRow` carry a resolved `(agentState, agentIdleDur)` pair instead of the raw `@rk_pane_agent_state` string; the internal path resolves the pair at parse time via `pane.AgentDisplayFromOption`, the delegated path fills it from rk's JSON (dropping a `waiting` duration to keep `agent_idle_duration` idle-only).
**Why**: rk rows carry no raw option — reconciled state + formatted duration only — so the raw string cannot remain the shared row representation; resolving once at discovery gives both paths one downstream render/JSON seam.
**Rejected**: Synthesizing a fake `state:epoch` value from rk rows (cannot reconstruct an epoch from a formatted duration); dual-field rows with a source discriminator (two render paths to keep in sync); surfacing rk's waiting duration (changes the published JSON contract).
*Introduced by*: 260820-89vn-pane-map-rk-enumeration

### The Snapshot Row Carries `command` and `has_agent` Internally, Never as Output
**Decision**: The pane-map/tick snapshot row carries the pane's current foreground command as a `command` field and rk's liveness reading as a `has_agent` tri-state (`*bool`: `true`/`false`/`null`, nil = unknown/uninstrumented) on BOTH enumeration paths — the rk row's own `command`/`has_agent` on the delegated path, and on the internal path `#{pane_current_command}` appended as the ninth tab-separated field of the `list-panes -F` format with `has_agent` left `null` (no source) (`window_id` stays field 8; legacy 5–8-field lines still parse with `command == ""`). Both fields are snapshot-internal: `fab pane map`'s human table and `--json` output carry no new column or key, and no fab consumer reads them.
**Why**: The tick needs cheap CLI-agnostic liveness evidence, and both fields are inputs the delegated enumeration already carries; keeping them off the rendered output preserves rk-contract parity while nothing consumes them externally.
**Rejected**: New `fab pane map` columns or JSON keys (output surface for internal predicate inputs, against the delegation parity rule); re-deriving the signals per tick from separate `display-message` probes (extra subprocesses on the hot path).
*Introduced by*: 260829-1xqx-agent-exit-shell-fallback

### Agent Classification Uses Shipped CLI Names and Bounded Arguments
**Decision**: `fab pane process` matches the fixed shipped CLI-name set and inspects only the process name and the first two command-line token basenames.

**Why**: The process probe stays independent of config and gig resolution. The argument window recognizes an agent under an interpreter without treating prompt text later in argv as process evidence.

**Rejected**: Resolving a roster through gig on each probe, which adds latency and a failure dependency. Matching the command line as an unrestricted substring, which can treat arguments as running agents.

*Introduced by*: 260902-ssyf-operator-liveness-process-tree
*Updated by*: 261204-o6ke-prose-sweep-cli-references

### Unknown `--session` Name Yields an Empty Result on the Delegated Path
**Decision**: `--session bogus` with rk present filters to zero rows and prints `No tmux panes found.` (exit 0); the fallback path keeps tmux's own error for an unknown `-t` target.
**Why**: the filter model has no "session exists but is empty vs. doesn't exist" probe without an extra subprocess on the hot path; the empty-result answer is honest under the whole-server view.
**Rejected**: a `tmux has-session` pre-check per invocation (extra subprocess to preserve an error message).
*Introduced by*: 260820-89vn-pane-map-rk-enumeration

### Capture Tail Lives in the Shared `pane.Capture`, Not the CLI Layer
**Decision**: The last-N tail (`pane.TailLines`: strip trailing blank screen-padding, take the last N lines, bytes within the window untouched) is applied inside `internal/pane.Capture`, so all three capture consumers — `fab pane capture`, the dispatch readiness probe, and the delivery choreography (`gate.go`) — share one corrected "last N lines" semantic. The tmux argv is unchanged: `-S -N` remains the raw-material fetch (it guarantees ≥N lines of material whenever the pane has that much history), and the tail is pure post-processing. `TailLines` is deliberately distinct from `gate.go`'s `Tail` (the `[]byte` log-file tailer with no padding strip) — the two are cross-referenced in comments and must not be consolidated.
**Why**: `-S -N` sets only the capture-window START, so the raw output is N scrollback lines plus the entire visible screen — `-l 5` used to return ~45 lines, pushing callers to `| tail -N` or raw tmux. `internal/pane` pins builder+runner together precisely so consumers cannot drift on the capture range; gate comparisons are transform-symmetric (both sides of every before/after check pass through the same tail), so the gate needed no code change.
**Rejected**: Tailing only in `cmd/fab/pane_capture.go` — keeps the gate byte-identical but forks capture semantics across consumers, re-introducing exactly the drift the shared package exists to prevent.
*Introduced by*: 260819-y4mu-pane-capture-tail-last-lines

### Targeted `display-message` Probe with Two Detection Branches (ValidatePane)
**Decision**: `ValidatePane` is a single `tmux display-message -t <pane> -p '#{pane_id}'` probe whose trimmed output must equal the argument, with two detection branches for a missing pane: the output==arg comparison (load-bearing on tmux ≥3.6, where `display-message` exits **0 with empty output** for a missing pane) and the `IsPaneMissing` stderr mapping (older tmux, which errors with "can't find pane").
**Why**: The previous `tmux list-panes -a` pre-check enumerated every pane on the server before each `capture`/`process` invocation and was TOCTOU-ineffective anyway. The probe keeps both contracts the enumeration provided — existence checking and **ID-exactness** (`-t` alone accepts the full tmux target grammar: window names, `session:win.pane` — a behavioral loosening) — at O(1) subprocess cost. Empirical verification on tmux 3.6a contradicted the originally assumed stderr-only error path, so both branches are required for version robustness; error-path equivalence (at the time: missing pane → `Error: pane <id> not found` exit 1; dead server → exit 1 with stderr detail now included) was re-verified before the old path was removed. (The flat exit-1 codes described here were subsequently split into the pane-family 2/3 scheme by 260612-ye8r — see the Error behavior sections above.)
**Rejected**: Bare `-t` targeting without the output comparison (accepts the full target grammar — loosens ID-exactness). Keeping the `list-panes -a` pre-check (O(server) per invocation, race-prone). New helpers in a fresh `internal/tmuxutil` package (over-engineering for three helpers; `internal/pane` is the documented home for cross-package tmux helpers per the `WithServer` decision below).
*Introduced by*: 260612-pw3k-operator-pane-perf-error-surfacing

### Persistent Flag on the Parent, Not Per-Subcommand
**Decision**: `--server` is registered as a persistent flag on `paneCmd` via `cmd.PersistentFlags().StringP("server", "L", "", "...")`, visible on all seven subcommands. Each subcommand reads the value via `cmd.Flags().GetString("server")`.
**Why**: Cobra idiom for a flag that applies uniformly across a command group. Single registration point, single help-text location, zero chance of per-subcommand drift.
**Rejected**: Per-subcommand registration — one copy of the same flag per subcommand, as many places to update if the description changes.
*Introduced by*: 260417-2fbb-pane-server-flag

### `WithServer` Helper in `internal/pane/pane.go`
**Decision**: A single argv-building helper `WithServer(server string, args ...string) []string` lives in `src/go/fab/internal/pane/pane.go`. It returns `args` unchanged when `server == ""` and `append([]string{"-L", server}, args...)` otherwise. Every `exec.Command("tmux", ...)` site in the pane call tree builds its argv via this helper.
**Why**: `WithServer` is a short pure function that eliminates per-file conditional logic and ensures the `-L` prepend is identical at every call site. Scope is exactly one helper for one flag; introducing an `internal/tmuxutil/` package or a `TmuxClient` struct type would be over-engineering for a single-flag change and can be promoted later if tmux-helper surface grows.
**Exported** (rather than unexported as drafted in the spec): the helper is used from the `cmd/fab` package (e.g., inside `listPanesArgs`, `capturePaneArgs`) to keep a single canonical argv builder across packages. Cross-package argv builders in this codebase are exported from `internal/pane` when consumed outside the pane package — future tmux-helper additions should follow the same pattern.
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
**Why**: `-L` covers the motivating run-kit case and every named-socket scenario. Callers that truly need a full path rather than a label are rare; adding `-S` later is cheap and non-breaking.
**Rejected**: Env-var alternative (`FAB_TMUX_SERVER`) — adds hidden env coupling; CLI flag is more discoverable via `--help` and easier to plumb through subprocess-style callers that already build argv slices.
*Introduced by*: 260417-2fbb-pane-server-flag

### CLI-Generic Primitives in the Pane Family, Dispatch as the Record-Keeping Binding
**Decision**: The readiness classifier, the verified-delivery choreography, the tmux pane creators/liveness/kill helpers, `Tail`, and `PointerPrompt` live in `internal/pane` and are exposed as the record-free `fab pane open`/`ready`/`deliver` verbs; `fab dispatch open`/`ready`/`deliver` are thin bindings over them that add only dispatch-record bookkeeping. Placement *policy* and all record state stay in `internal/dispatch`.
**Why**: CLI probes, warm-ups, and operator-style interactions need the gate and verified delivery addressed by pane id with no active change — before this split every piece of that choreography was reachable only through a change+stage dispatch record, so probes were hand-rolled with raw tmux. The import graph allows the move cleanly (`internal/pane` has no dispatch dependency and the gate needs none), and one home for the tmux mechanics means the echo-verify cannot grow a divergent second copy.
**Rejected**: Ad-hoc `--no-record`/`--pane-id` flags on the dispatch verbs (muddies the five-state dispatch contract); a new sibling package (no import cycle exists to force one); worker-column placement on `fab pane open` (placement is pipeline policy and stays dispatch-owned — the primitive does a plain split).
*Introduced by*: 260810-1lah-provider-generic-pane-verbs

### Echo Matching Drops Whitespace and Box-Drawing Runes

**Decision**: The direct readiness probe and verified delivery both normalize captures and payloads with `countWrapped`. It strips whitespace and the U+2500–U+257F box-drawing block.

**Why**: A TUI can insert vertical frame characters into a hard-wrapped payload. The narrow normalization range handles this layout and preserves ordinary punctuation in the comparison.

**Rejected**: Dropping all non-alphanumeric characters would hide more mismatches. Per-CLI echo patterns would make pane delivery depend on the rendering of each CLI.

*Introduced by*: 260810-ki9v-kimi-pane-enablement
*Updated by*: 260904-b4j7-gate-delegation-rk-await-ready

### Readiness Checks Foreground Ownership Before Classifying Input

**Decision**: The shared probe checks the foreground command before trying either readiness path. It probes for delegated sentinel support using `rk mux await --help` once per process and bounds a delegated call to 20 seconds. The direct tmux fallback uses `DeriveReadiness(echoed, first, second)`. Fab captures the non-ready snippet on either path.

**Why**: A cooked-mode shell echoes a sentinel on its own. The foreground check prevents that echo from being mistaken for agent readiness. The help probe verifies the installed binary's support for the sentinel classifier. A bounded await absorbs ordinary boot churn, while Fab's own capture keeps snippet formatting consistent across rk versions.

**Rejected**: A version check can overstate the capability of a same-version bottle. An indefinite await can stall delivery. A second probe after rk classifies the pane repeats input, and parsing rk's stderr would make Fab's output depend on its formatting.

*Introduced by*: 260829-57mp-pane-readiness-agent-takeover
*Updated by*: 260904-b4j7-gate-delegation-rk-await-ready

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

### Capture/Process/Kill Demoted to Dispatch-Internal, Skill-Facing Use on rk's Twins
**Decision**: `fab pane capture`, `fab pane process`, and `fab pane kill` stay as CLI verbs — behavior, flags, exit codes, and help visibility unchanged (no cobra hiding) — but are documented as **dispatch-internal**: skill-facing **raw peek / process-tree inspection / pane removal** rides run-kit's substrate twins `rk mux capture`/`process`/`kill` (`command -v rk`-gated), with the rk-absent skill-facing fallback being raw tmux (`capture-pane`/`kill-pane`) plus `fab pane map` for agent state — never the dispatch-internal fab pane verbs. The fence covers raw peek only: policy-bearing detection (pending-question classification) and window marking are not fab pane verbs at all — they ride `rk mux capture --classify` and `rk tab mark`/`rk tab note` (see the deletion decision below).
**Why**: cli-layering's two-layer model gives rk the pane substrate; the rk twins are also strictly richer for skill-facing use (`rk mux kill` is agent-state-gated, `rk mux process` classifies the agent from instrumentation, `rk mux capture` reports reconciled state and classifies pending prompts). Unlike the retired `send`/`await`, these verbs are genuinely invoked by the dispatch sequencer's rk-less pane arm (`_dispatch.md` § CLI-Adapter Dispatch peek, `fab dispatch logs`' suggested command), so deletion would break a supported rk-less path; rule 2 makes rk optional. The raw-tmux skill-facing fallback (not `fab pane capture`) is what actually drops the verbs from skill-facing guidance — naming them as fallback would keep the duplicate-guidance drift alive.
**Rejected**: Deleting the three verbs (the pane arm must work rk-less); hiding them in cobra (a CLI surface change with tests + standards audit for zero layering gain — the demotion mechanism is guidance-level); `fab pane capture` as the rk-absent skill-facing fallback (contradicts "dropped from skill-facing guidance").
*Introduced by*: 260820-4un7-guidance-repoint-rk-mux-twins (scoped to raw peek, with `fab pane questions` then carved out as a policy-bearing exception by 260823-dckc-pane-questions-sweep); *Updated by*: 260911-4a8m-operator-generic-tracked-items (operator consumption of `questions`/`window-name` ended), 260916-uzvg-delete-pane-questions-window-name (`questions` and `window-name` deleted — the exception is closed)

### Pre-Send Pane-Mode Guard at the `SendLiteral`/`SendKey` Seam
**Decision**: The `#{pane_in_mode}` probe + conditional `send-keys -X cancel` guard runs inside `SendLiteral`/`SendKey` (via the shared `ensureNoMode` helper), not per-choreography and not inside `runSend`.
**Why**: All Go senders funnel through these two exported functions (gate.go's `tmuxPaneIO` delegates to them; no other `send-keys` exists in the Go tree), so every current and future sender inherits the guard for free; `runSend` receives a prebuilt argv without the server string, so the guard sits one level up where `server`/`paneID` are in hand. Per-send guarding also covers a human re-entering copy-mode between a choreography's keystrokes. The guard is transparent (no output on cancel) — delivery's capture-verify remains the observable correctness check. Captures deliberately carry no guard: `capture-pane` reads the live grid during copy-mode, and auto-cancelling on capture would yank a human out of scrollback on every peek.
**Rejected**: Guarding inside `Gate` (misses non-gate senders); probing once per delivery (races mid-choreography mode entry); a capture-side guard (empirically unnecessary and human-hostile); a stderr warning on cancel (noise in choreography retries).
*Introduced by*: 260902-13qo-pane-send-copy-mode-guard

### Agent Messaging Verbs Retired to run-kit's `rk mux`
**Decision**: `fab pane send` and `fab pane await` are retired as CLI verbs; agent messaging (gated send, record-free await) rides run-kit's `rk mux send` / `rk mux await` — every use `command -v rk`-gated and fail-open to raw `tmux send-keys` plus the manual delivery probe / poll-capture await when rk is absent (never an error). The gate matrix (`--answer` permits `waiting`, refuses `active`; unknown warns-and-sends; `--force` skips; `--key` covers key-name input) and the await contract (`--until`/`--file`/`--timeout`; report `gone` = exit 1) are rk-owned — the run-kit repo's memory (`agent-messaging.md`) carries the full contract; do not restate it here. `internal/pane`'s send builders (`SendLiteral`/`SendKey` and their argv builders) and the gate/deliver choreography stay — they back `fab pane deliver` / `fab dispatch deliver`; `fab dispatch wait` keeps its own record-keyed loop. The orphaned record-free `Await` control loop (`internal/pane/await.go`, whose only non-test consumer was the deleted verb) went with it.
**Why**: rk owns the tmux substrate (the `@rk_pane_agent_state` convention, pane interaction verbs); fab owns choreography. Two implementations of one gate matrix is a standing version-skew and maintenance liability, and rk's sender is strictly stronger — probe-verified delivery (baseline capture → bracketed paste → novelty echo probe → probe-gated Enter), `--key`, stdin multi-line paste, and `--await` ask-and-wait composition.
**Rejected**: Keeping fab-side aliases or a fab-binary fallback for the retired verbs (defeats the retirement; two gate implementations is the liability being removed — the rk-absent path degrades to the caller's own state read + raw tmux, never to a fab-binary gate).
*Introduced by*: 260815-4i0n-retire-pane-send-await

### rk JSON Reads Are Shape-Sniffed, Never Version-Gated
**Decision**: every `rk … --json` document fab reads (`rk cron list`, `rk mux panes`) passes through one pure helper, `unwrapRkJSON` in `cmd/fab`, that accepts the bare document and run-kit's `{"ok":true,"result":<doc>}` / `{"ok":false,"error":{code,message}}` envelope, discriminating on the presence of `ok`; each call site keeps its pre-existing fail-silent degrade branch (an unwrap error takes the path an unmarshal error takes). The readiness gate's rk arm treats rk's `narrow` report — rk declining to classify a pane under its own geometry floor — as a silent hand-off to the raw-tmux arm, no warning.
**Why**: run-kit moved its CLI output contract under fab; a shape sniff keeps fab working against both old and new rk with no version compare (the same posture as probing sentinel capability from help text). Three inline sniffs would be the duplicated-utility anti-pattern. fab's raw classifier has no geometry floor, so `narrow` is correctly answered by falling through, and the fail-open warning it used to trigger was noise.
**Rejected**: per-site inline unwrapping (three drifting copies); an rk version gate (bottle/source skew makes version strings lie); mapping `narrow` to `parked` (stalls the gate and spends judgment rounds sending keystrokes at a geometry problem); unwrapping inside the generic tracked-shell-probe contract (a user's `done_when` path points at `result.…` instead — changing it would alter semantics for non-rk probes).
*Introduced by*: 260912-zx5k-rk-json-envelope-tolerance

### No Question-Detection or Window-Mark Verbs in `fab pane`
**Decision**: `fab pane` carries no pending-question sweep and no window-rename primitive. Pending-prompt classification is run-kit's `rk mux capture <pane> --classify --json`; window marks are `rk tab mark @<window_id> …` / `rk tab note @<window_id> …`. There is no `questions` verb, no `window-name` (`ensure-prefix`/`replace-prefix`) verb group, and no `internal/pane.ReadWindowName` helper; the pane-family exit-code scheme (`2` = pane missing / `3` = other tmux failure) is owned by the surviving validated verbs via `paneValidationExitCode` + `IsPaneMissing`.
**Why**: rk owns capture, the reconciled agent-state read, and the readiness sentinel, so a classifier belongs beside them (`--classify` is the substrate form); window marks are sidebar state rk renders, so rk's setter verbs own them. HexoKit's operator is the consumer and already depends on rk — an rk-absent fallback in fab would serve no caller. A verified census (kit skills, Go, run-kit) found zero consumers of either verb; keeping ~1,100 lines with no caller only advertised surface the skills never invoke.
**Rejected**: Cobra-hiding the verbs (a surface change with tests + standards audit for zero gain); keeping `window-name` as a dispatch primitive (`internal/dispatch.WindowName` composes a name string and never renames a window — dispatch has no rename caller); keeping `questions` as an rk-absent fallback (the path it would serve does not exist); a migration (no user data changes shape).
*Introduced by*: 260916-uzvg-delete-pane-questions-window-name
