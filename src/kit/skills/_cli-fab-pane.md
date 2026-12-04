---
name: _cli-fab-pane
description: "Fab CLI reference — the `fab pane` and `fab dispatch` command families (pane primitives: map/capture/process/open/ready/deliver/kill; the two-mode stage-dispatch manager). Split out of _cli-fab so operator and dispatch consumers load only this slice."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Fab CLI Reference — pane & dispatch

> Loaded via a skill's `helpers: [_cli-fab-pane]` frontmatter. Core commands (change/status/score/preflight/log/resolve/config/…) are in `_cli-fab`. Which agent plays a role is **gig's** decision (`gig who`/`start`/`run`/`preset`); the one query fab keeps for it is `fab dispatch resolve` (§ fab dispatch resolve).

## Contents

- fab pane
- fab dispatch

---

## fab pane

Tmux pane operations with fab context enrichment. `fab pane <map|capture|process|open|ready|deliver|kill> [flags...]`

**Dispatch-internal verbs (cli-layering Part 7)**: `capture`, `process`, and `kill` are kept for the **rk-less pane arm** — the dispatch sequencer's peek/escalation path (`_preamble.md` § CLI-Adapter Dispatch), `fab dispatch logs`' suggested capture command, and probe cleanups. Skill-facing guidance rides HexoKit's substrate twins `rk mux capture`/`rk mux process`/`rk mux kill` instead (`command -v rk`-gated, raw-tmux fallback; usage owned by `_cli-agents.md` § Peek). Command behavior, flags, and exit codes below are unchanged by the demotion.

**Pane-family exit codes** (capture, open, ready, deliver, kill, process): pane validation failures use a shared scheme so callers can branch on cause — `2` = pane missing, `3` = any other tmux failure (dead server, bad socket). `map` alone uses plain `ERROR:`-formatted exit 1 (multi-pane discovery has no single target pane to be "missing"). **Usage-error coexistence**: a *usage* error on any pane verb — a bad flag or a cobra arg-count violation — exits `2` at parse time (the binary-wide convention above), caught before the handler runs; the in-handler `2` = pane-missing / `3` = tmux-failure scheme is a separate, in-handler `os.Exit` path that bypasses the usage/operational mapping. Exit `2` on a pane verb is therefore ambiguous between "usage error" (at parse time) and "pane missing" (in-handler) — disambiguate on stderr wording; the codes are not renumbered.

**Persistent flag** (all subcommands): `--server <name>` / `-L <name>` (default `""`) — target tmux socket (`tmux -L <name>`). Defaults to `$TMUX` / tmux default. Lets daemons on one tmux server inspect panes on another.

**§ agent state (`@rk_pane_agent_state` convention — read-only).** `map`/`capture` resolve a pane's agent lifecycle state by READING the tmux pane user option `@rk_pane_agent_state` (value `"<state>:<epoch_seconds>[:<pid>]"`, `state ∈ active | waiting | idle`), written by HexoKit's `rk agent setup` global agent-harness hooks (covering Claude Code, Codex, Copilot, Gemini, OpenCode — not just Claude). The name follows HexoKit's `@rk_<scope>_<name>` scheme (tmux format expansion resolves `#{@opt}` by walking pane → window → session → global, so scope is encoded in the name). **Legacy fallback**: the retired unscoped name `@rk_agent_state` is still read when the canonical option is unset — hook generations installed before the rename write only the retired name, and HexoKit dual-writes both during its deprecation window; when both are set the canonical value wins. The canonical name is written by HexoKit from the first release after v3.18.7 (the one carrying run-kit PR #755, its dual-read change); older `rk agent setup` hooks write only `@rk_agent_state`. Dropping the fallback is a follow-up sequenced after HexoKit removes its own legacy reads. fab is a pure CONSUMER: it never writes the option and needs no HexoKit software installed — it reads with plain tmux (`map` via the `#{@rk_pane_agent_state}` + `#{@rk_agent_state}` fields on its `list-panes -F` call on the rk-absent fallback path — the delegated path below takes rk's already-reconciled state instead; `capture` via `tmux show-options -pv -t <pane> @rk_pane_agent_state`, then the same read of `@rk_agent_state` only if that is unset). `active` = turn in progress, `waiting` = blocked on a human (permission prompt / menu / elicitation), `idle` = turn complete. The epoch segment is mandatory — idle duration is `now - epoch`; only `idle` carries a duration. The optional third `:<pid>` segment (the agent process pid, written by current hooks) is validated as a positive integer and otherwise ignored by fab — PID-liveness reconciliation is rk's. An absent option, unknown token, wrong segment count, missing/non-integer epoch, or malformed pid is **unknown** (`—` in tables, `null` in JSON — an uninstrumented or foreign-agent pane is ordinary, not an error). No staleness heuristic: a stale `active` (e.g. an Esc-interrupted agent) is reported as-is.

### map — `fab pane map [--json] [--session <name>] [--all-sessions] [--server <name>]`

All tmux panes with pipeline state. Non-git/non-fab panes included with `---` fallbacks.

**Enumeration is delegated to HexoKit when present (cli-layering Part 8)**: `map` sources its pane list from `rk mux panes --json` (appending `-L <server>` when set) and keeps only the change/stage enrichment role. The row array is read from either shape run-kit prints — the bare document or the `{"ok":true,"result":[…]}` envelope (an `{"ok":false,…}` envelope counts as unparseable). ANY failure — rk absent, a pre-3.17.18 rk, non-zero exit, unparseable JSON, or a failed current-session lookup in default mode — falls back SILENTLY to fab's own `tmux list-panes` enumeration (the attempt is the capability probe; no version check, never an error). Two deliberate deltas on the delegated path: the row set is rk's filtered view (`_rk-pin-*` pin-sessions and the `_rk-ctl` anchor excluded, a pinned window listed once via its home session) and agent state is rk's RECONCILED value; also, an unknown `--session` name filters to zero rows (`No tmux panes found.`, exit 0) instead of tmux's unknown-target error. Session scoping is fab's own row filter in both cases — rk enumerates the whole server. Everything else — table columns, the JSON field set and nullability, enrichment — is identical on both paths.

| Flag | Description |
|------|-------------|
| `--json` | Emit the snake-case JSON field set below |
| `--session <name>` | Target specific session (skips `$TMUX` check) |
| `--all-sessions` | Query all sessions (skips `$TMUX` check; mutually exclusive with `--session`) |

| JSON field | Type / meaning |
|------------|----------------|
| `pane` | **Identity key** (with the invocation's `server` socket context): the tmux `%pane_id`. Join rows to a tmux snapshot on this |
| `window_id` | **Identity key**: `string\|null`; stable server-assigned tmux `@N` identity that follows `swap-window`/`move-window`; JSON-only. Consumers MUST tolerate `""`/`null` — a legacy enumeration line carries none |
| `session`, `window_index` | **DISPLAY-ONLY** — positional, reassigned by `swap-window`/`move-window`/session rename; MUST NOT be used as join keys. The motivating bug: run-kit once joined pane state by `session:window_index` and misattributed one window's fab state to whichever window slid into the old position (the StatusDot swap-lag) |
| `tab`, `worktree`, `change`, `stage` | Table-equivalent context fields |
| `repo` | `string\|null`; absolute main-worktree root; JSON-only |
| `display_state` | `string\|null`; `active` / `ready` / `done` / `failed` / `pending` / `skipped`, or `null` with no stage; JSON-only |
| `agent_state` | `string\|null`; `active` / `waiting` / `idle` from `@rk_pane_agent_state`, else `null` |
| `agent_idle_duration` | `string\|null`; populated only for `idle` |
| `pr_url` | `string\|null`; last `.status.yaml` `prs:` entry; JSON-only |
| `pr_number` | `number\|null`; trailing `/pull/<n>` parsed from `pr_url`; JSON-only |

**Identity-key contract**: the row schema inherits HexoKit's contract — `rk mux panes --json` is the primary declaration (a HexoKit companion item); this command consumes and re-emits it. The identity keys are `pane` (+ `server` context) and `window_id`; `session`/`window_index` ride along as display columns only (Non-goal: they are not removed).

PR fields come from the already-loaded status file: **no `gh`/`git`, no network, no PR status (open/merged/CI)**. Consumers fetch live state themselves. `stage: "ship"` plus `display_state: "done"` distinguishes a completed change from `display_state: "active"` pipeline work.

Without `--session`/`--all-sessions` → current session only (`-s` scope, requires `$TMUX`). Table columns: `Session` (only with `--all-sessions`), `Pane`, `WinIdx`, `Tab`, `Worktree` (relative; `(main)` for main; `basename/` non-git), `Change`, `Stage`, `Agent`. The `Worktree` relative path is computed **per repo** — each pane's display path is relative to its own repo's main-worktree root (cached by git worktree root), so panes from multiple repos render correct paths. Agent: `active`, `waiting`, `idle ({dur})`, or `—` (em dash for unknown). Change: folder name, `(no change)` for fab worktree with no active change, or `—` for non-fab panes. Idle duration: `{N}s`/`{N}m`/`{N}h` floor division (idle only). Change and Agent resolve on independent axes: Change comes from `.fab-status.yaml`; Agent arrives with the enumeration — rk's reconciled `agent_state`/`agent_state_duration` on the delegated path (a `waiting` duration is dropped: `agent_idle_duration` keeps its published idle-only semantics), or the pane's `@rk_pane_agent_state` option on the fallback path (read from the SAME `list-panes` call via the `#{@rk_pane_agent_state}` format field — zero extra subprocesses, and server disambiguation evaporates since a pane option lives on exactly one server's pane; see § agent state above) — so a pane running any instrumented agent in discussion mode (no active change) shows `(no change)` in Change but a populated Agent column. `$TMUX` unset without targeting flag → exit 1 (`ERROR: not inside a tmux session`). No panes → exit 0 `No tmux panes found.`

### capture — `fab pane capture <pane> [-l N] [--json] [--raw] [--server <name>]`

*Dispatch-internal — skill-facing capture rides `rk mux capture` (see the § fab pane note above).*

`<pane>` required (e.g., `%5`). `-l/--lines N` (default 50) = the **last N lines** of the pane's content: the raw tmux fetch is tailed internally — trailing blank screen-padding stripped, then the last N taken — so no `| tail -N` is needed; interior blank lines and every byte within the window are preserved. `--json` = content + metadata (`worktree`/`change`/`stage`/`agent_state`/`agent_idle_duration` — `agent_state` ∈ `active`/`waiting`/`idle`/`null`, read from the pane's `@rk_pane_agent_state` option; see § agent state above). `--raw` = the captured text only, no enrichment header (byte-identical to tmux's output within the returned window). `--json`/`--raw` mutually exclusive. Pane not found → exit 2 (`Error: pane <id> not found`); other tmux validation failure → exit 3. `--lines < 1` → exit 1 (`ERROR: --lines must be >= 1`).

### process — `fab pane process <pane> [--json] [--server <name>]`

*Dispatch-internal — skill-facing process inspection rides `rk mux process` (see the § fab pane note above).*

OS-level process tree. Linux: walks `/proc/<pid>/task/<tid>/children`, reads `/proc/<pid>/comm` + `/cmdline`. macOS: `ps -o pid,ppid,comm -ax` PPID traversal, plus one batched `ps -axo pid=,args=` pass joined by PID for full cmdlines (two `ps` spawns total — no per-node lookups; a process exiting between the passes degrades to cmdline `""`). Classification: `claude`/`claude-code` → `agent`, `node` → `node`, `git`/`gh` → `git`, else `other`. JSON: `{pane, pane_pid, processes (tree), has_agent}`. Pane not found → exit 2 (`Error: pane <id> not found`); other tmux validation failure → exit 3 — the family scheme. `--server` scopes tmux lookup only; `/proc`/`ps` walk is socket-independent.

### open — `fab pane open --cli <name> [--role <role>] [-c <dir>] [--json] [--server <name>]`

The CLI-generic pane spawn — no dispatch record, no `.fab-dispatch/` state. Asks **gig** which agent plays `--role` with the CLI pinned at invocation time (`gig who <role> --cli <name>`, run in the pane's working directory — `--role` takes a pipeline stage or one of gig's shipped roles, default `session`; works outside a fab repo), and spawns gig's quoted `start` command (env prefixes included) — under the user's interactive shell, per § fab dispatch § Interactive-shell launch — as a **plain split** of the invoking pane (`split-window -t $TMUX_PANE`) when `$TMUX_PANE` is set and `--server` is omitted. In other cases it opens an **unnamed new window**. No worker-column placement, no `fab-{id}-{stage}` title — placement and identity are dispatch policy; `fab dispatch open` is the record-keeping binding over this primitive (§ fab dispatch). gig's own error (an unknown CLI, with its `known:` list) → fab's error, exit 1; a CLI whose gig definition has no `start` command → hard error naming it and pointing at `gig clis show <name>` (exit 1); unreachable tmux or a failed spawn → exit 3. Usage errors exit 2. Success: `opened pane %N (CLI <name>)`, plus a `server: <name>` line when non-default; `--json` instead emits `{"pane","cli","server"}` (server `null` for the default socket). Probe the new pane with `fab pane ready`, then hand it a prompt with `fab pane deliver`.

### ready — `fab pane ready <pane> [--json] [--server <name>]`

The readiness gate addressed by pane id — the same classifier `fab dispatch ready` binds over (§ fab dispatch), with no dispatch record to load. First checks who owns the pane: while the foreground command is still a shell (the CLI binary has not taken the tty yet) it reports `booting` and types NOTHING — a cooked-mode shell echoes typed characters by itself, so the sentinel echo would be a false signal (this precondition runs fab-side ahead of both classification arms — rk's await deliberately classifies a cooked-shell echo as ready). Once a non-shell process owns the pane the mechanical classification runs in two arms: when a sentinel-capable HexoKit is on PATH (probed from the binary — `rk mux await --help` mentions `parked`, cached once per process, never a version compare) it delegates to `rk mux await --ready <pane>` under a bounded internal timeout and maps rk's report (`ready` (state|echo) → `ready`, `parked` → `parked`, timeout `running` → `booting`, `gone` → the pane-missing error, `narrow` (the pane is under rk's own geometry floor) → a silent hand-off to the raw arm, no warning); any unexpected rk failure fails OPEN to the raw arm with at most one stderr warning per process. The raw-tmux arm — the rk-less fallback — types a sentinel literally (never submitted), checks the echo against two screen-stability captures, clears with `C-u`, and reports `ready` / `booting` / `parked`. Non-`ready` reports add `pane: %N`, a `server: <name>` line when set, and a `--- last 20 lines ---` capture snippet (fab's own capture on BOTH arms; omitted on a blank screen). `--json` instead emits one object `{"state","pane","server","snippet"}` — `state` ∈ `ready`/`booting`/`parked`, `snippet` the same capture (`""` when blank), `server` `null` for the default socket. **All three classifications exit 0** — the report string (or `state` key) is the sole discriminator. Pane missing (including rk's `gone`) → exit 2; any other tmux failure → exit 3. **Side effect**: once an agent owns the pane the probe TYPES into it (the sentinel — rk's on the delegated arm, fab's `C-u`-cleared one on the raw arm) — run it only against panes you own, never one an agent or human is actively working in; a shell-foreground pane is never typed into at all.

### deliver — `fab pane deliver <pane> (--prompt-file <path> | --text <string>) [--json] [--server <name>]`

Verified delivery addressed by pane id — the same choreography `fab dispatch deliver` binds over: readiness probe → `C-u` → type the payload literally → wrap-tolerant echo-verify → Enter → screen-advance confirm, with exactly one retry. Every keystroke in the choreography (here and in `ready`'s raw-arm sentinel — the delegated rk arm types its own) rides the shared Go send seam, which first clears any tmux pane mode (`#{pane_in_mode}` probe + conditional `send-keys -X cancel`) — a pane a human left scrolled up in copy-mode would otherwise consume the keys as mode bindings and silently eat the delivery. `--prompt-file` checks the file exists first (missing → exit 1, nothing typed) and types the dispatch-parity pointer line `Read <path> and execute it.` — the path is typed **as supplied**, so make it meaningful from the pane's own cwd; `--text` types its argument literally. Exactly one of the two flags is required (mutually exclusive — usage error otherwise). Retry warnings go to stderr even when the retry succeeds; a second failure prints the pane's last 20 lines to stderr and exits 1. Success: `delivered <pane> (prompt <path>)` or `delivered <pane> (text)`; `--json` instead emits `{"pane","source","path"}` on VERIFIED delivery only (`source` ∈ `prompt`/`text`; `path` present only for `prompt`) — failures keep the stderr + non-zero contract with no JSON. Pane missing → exit 2; other tmux failure → exit 3.

### kill — `fab pane kill <pane> [--server <name>]`

The record-free generic kill — exposes the shared `KillPane` helper with the family's validated exit-code contract. *Dispatch-internal — skill-facing pane removal rides the agent-state-gated `rk mux kill` (see the § fab pane note above); this verb backs rk-less probe cleanups and the pane arm.* Validates the pane first, then kills it. Success: `killed <pane>`, plus a `server: <name>` line when non-default. Pane missing → exit 2 (`Error: pane <id> not found`); other tmux failure → exit 3. No dispatch-record interaction, no `.fab-dispatch/` state — `fab dispatch kill` (record-keyed, ungated recovery) is unaffected and remains the pipeline's kill.

---

## fab dispatch

Process manager for CLI-dispatched pipeline stages, in **two modes** — the two non-native adapters of cross-harness stage dispatch. `fab dispatch <resolve|start|open|ready|deliver|restart|status|wait|logs|kill|reap|clean> [args...]`. Full cross-adapter contract (three adapters: native Agent-tool / headless CLI / interactive pane): `_preamble.md` § CLI-Adapter Dispatch and § Dispatch-Prompt Obligations.

**The two modes have separate ENTRIES**, because they hand a worker its prompt in fundamentally different ways. `start` (§ start) launches **headless** in one step, with the prompt on stdin. **Pane** mode takes three — `open` (§ open) spawns the pane and delivers nothing, `ready` (§ ready) probes whether it can accept typed input (the mechanical classification delegates to `rk mux await --ready` when a sentinel-capable rk is on PATH, fail-open to fab's own raw-tmux probe), `deliver` (§ deliver) types the prompt pointer and verifies it landed — because a freshly spawned agent TUI may still be booting or parked behind a first-run wall, and answering one is the sequencer's judgment rather than the binary's. `deliver --prompt-file` is also the **pane-arm resume**. The gate's wiring, budget, and escalation rules are `_preamble.md` § The pane readiness gate. **Primitives vs. bindings** (260810-1lah): `open`/`ready`/`deliver` are thin record-keeping bindings over the CLI-generic pane primitives `fab pane open`/`ready`/`deliver` (§ fab pane) — the readiness classifier, the verified-delivery choreography, the tmux pane creators, liveness/kill, and the pointer-line composer relocated from `internal/dispatch` to `internal/pane`, while placement *policy* (`SelectMode`/`SelectPaneShape`/`SplitTarget`) and the dispatch-record bookkeeping stay dispatch-owned. Their external contract — flags, output forms, exit behavior — is unchanged by the relocation.

`restart` is the family's **recovery** verb (§ restart) — it relaunches a non-running dispatch from the prompt `start`/`open` persisted; the observation policy that spends it lives in `_preamble.md` § CLI-Adapter Dispatch → *Recovery policy*. `status` and `wait` are the family's two **observation** verbs over one derivation: `status` is the one-shot probe, `wait` its blocking sibling (§ wait). `reap` is the family's **hygiene** verb (§ reap) — it reclaims a *done* pane worker's tmux pane and is a reported no-op for every other dispatch, which is what keeps it distinct from `kill` (§ kill), the *recovery* verb valid in any state.

| Mode | Entry | Worker | Command composed | Completion observed via | tmux |
|------|-------|--------|------------------|-------------------------|------|
| **headless** | `start` (`--headless`, `--timeout`, or automatic descent to the headless rung) | detached `sh -c` process | gig's `run` command (quoted argv, env prefixes, prompt delivered per gig's `prompt` mode) | `{stage}.exit` + pid liveness + result file | never touched |
| **pane** | `open` → `ready` → `deliver` (`restart` also lands here and performs `open` alone) | an interactive agent session in a tmux pane you can watch and steer — **split into your own window** when you are a tmux pane on the target server, else a new window | gig's `start` command (quoted argv, env prefixes) — nothing is appended to it; launched under the user's interactive shell (§ Interactive-shell launch) | **result file** + pane liveness | **required** — as is a `start` command; either prerequisite missing is a hard error on `open` and a skipped rung under `restart`'s automatic selection |

gig's `start` and `run` commands are **never merged and never substitute for each other**; `can.native` is a third, explicit CLI capability. Headless mode stays **tmux-independent**; pane mode borrows tmux. Automatic selection starts at `dispatch.mode` (default `native`) and descends only through `pane → native → headless`. `fab dispatch` can launch the two non-native rungs; if its fresh selection lands on native it stops before writing state and tells the caller to re-run `fab dispatch resolve <stage> -o yaml` and use native dispatch when `dispatch:` is absent. Headless dispatch remains parallel to and independent of `fab pane`; pane dispatch borrows tmux only as a launch surface. **POSIX-only (v1)** — headless `start`/`kill` error clearly on Windows (`fab dispatch requires a POSIX shell (setsid/timeout); Windows is not supported in v1`) rather than half-working.

**Pane liveness is identity-checked (the restart-alias guard).** A tmux server's `%N` pane-id space resets on server restart while `{stage}.yaml` persists `pane: %17`, so after a restart the recorded ID can **alias onto an unrelated new pane**. Against that, `open` records the pane's shell pid (`#{pane_pid}`) as `pane_pid` in the record (additive, `omitempty` — a failed read warns on stderr, leaves the key absent, and never fails the launch). Every record-keyed liveness observation — `status`/`wait`'s derivation, refuse-if-running, `reap`'s state check, and the `kill`/`ready`/`deliver` gates — then treats the pane as the worker only when the pane exists **and** (no `pane_pid` was recorded **or** the pid read fails right now **or** the pane's current pid matches the record). A **mismatch means the pane is an impostor and the worker is gone**: `status`/`wait` derive `orphaned` (the existing recovery path) instead of `running`; a fresh `open`/`restart` overwrites the attempt instead of refusing "already running"; and the targeting verbs never touch the impostor — `kill`/`reap` report already-gone and send no `kill-pane`, `ready`/`deliver` refuse naming `fab dispatch restart` and type nothing, and `logs` reports the gone worker instead of printing a `fab pane capture` hint aimed at it. Records written by older binaries carry no `pane_pid` and behave exactly as before (existence-only) at every consumer — the field is additive on transient per-change state, so **no migration** ships.

**State layout** — `.fab-dispatch/{4-char-change-id}/` at the **repo root** (alongside `.fab-status.yaml`, already gitignored via the scaffold `.fab-*` pattern — no gitignore/scaffold/migration work). Keyed by the stable 4-char change ID (stable across `fab change rename`); one dir per worktree. Both modes share the dir, the loader, and the refuse-if-running check. Per-stage files:

| File | Written by | Contents |
|------|-----------|----------|
| `{stage}-prompt.md` | `start`/`open` (from stdin) | the stage prompt — piped to the dispatched command's stdin (headless) or **pointed at** by the one-line prompt `deliver` types into the pane worker. Also **`restart`'s input**, which reads it and leaves it byte-identical (see § restart) |
| `{stage}-continuation.md` *(convention)* | the sequencer | a rework-cycle continuation prompt for the pane-arm resume, handed over with `deliver --prompt-file`. fab neither writes nor requires it; the path is the wiring's convention (`_preamble.md` § Pane-arm continuation) and it is cleaned with the rest of the dir |
| `{stage}.yaml` | `start`, `open`, `restart`, and `deliver` | `spawn_cmd`, `started_at`, the optional worker profile fields `cli`, `model`, `effort`, and `kind`, and the optional history token `run`. The mode-specific fields are `pid`/`pgid`/`timeout` (headless) or `pane`/`window`/`server`/`pane_pid`/`delivered` (pane). `window` holds `fab-{id}-{stage}` as the tmux window name or split pane title. Empty optional fields are omitted. Fab derives the mode from the identity fields. |
| `{stage}.log` | the wrapper | combined stdout+stderr of the dispatched command — **headless only** (a pane worker's output is tmux scrollback) |
| `{stage}.exit` | the wrapper | the exit code (`echo $? > ...`) — its presence is the "process finished" signal; **headless only** |
| `{stage}-result.yaml` | the dispatched agent (contract) | the stage result; presence is required for `done` in both modes, and is the **sole** completion signal in pane mode |

`deliver`, `ready`, `kill`, `start`, `open`, and `restart` share an exclusive lock on the addressed `{stage}.yaml` record, held using the sibling `{stage}.yaml.lock` file. `open --reuse-pane` locks its target stage. Delivery holds the lock from before sending any key through history reconciliation. `ready` reads the record under the lock and refuses mid-stage input. Relaunch holds the lock through publication of the replacement, and `kill` holds it through termination. Lock waits are bounded and a timeout is reported as a command error.

### Worker run history

`fab dispatch` appends run telemetry to the change's `.history.jsonl`. The [event fields](_cli-fab.md#fab-log-extended) are shared across rungs. A launch records `cli`, `model`, and `effort` from gig, with `kind` set to `fresh` for `start` and `open`, or `restart` for `restart`. `open --reuse-pane` copies the source profile and records `kind: reuse`.

| Command | History event |
|---------|---------------|
| `start`, headless `restart` | `start` after the successful launch and record save |
| `deliver` | `start` at verified pane delivery. `--prompt-file` selects `continuation`; otherwise the launch record supplies the kind. A stashed result closes a still-open prior run before the new start. A result from the new run that arrives during verification closes it after the start. Both ends use their result's mtime. |
| `start`, fresh `open`, `restart`, `open --reuse-pane` | After the launch guards pass, close the prior target run with its observed terminal state and timestamp before clearing its files. Reuse also closes the source run at its result's mtime. |
| `wait`, `status`, `reap` | `end` when they observe `done`, `failed`, `failed (no-result)`, or `orphaned` |
| `kill` | `end` with `state: killed` before terminating a running worker, or with the observed state for an already terminal worker |

Each CLI start saves its `run` token in `{stage}.yaml` before appending the event. Terminal observers read the token before checking the result, exit, and liveness signals, then check it again before writing the end. They close only the still-open run identified by the same nonempty token in both reads. Each wait tick reads the current record, so a wait armed before delivery can observe the delivered run.

The terminal timestamp comes from `{stage}-result.yaml` mtime for `done`, `{stage}.exit` mtime for headless `failed` and `failed (no-result)`, observation time for `orphaned`, and the time just before termination for `killed`. If an artifact mtime is unavailable, Fab uses observation time. Telemetry failures print a stderr warning and preserve the command's stdout and exit code.

### fab dispatch resolve — `fab dispatch resolve <stage|role> [-o yaml] [--cli <name>] [--model <id>] [--effort <level>]`

Pure query — no side effects, no `.fab-dispatch/` state, no `<change>` argument. It is the structured query the pipeline skills run **immediately before every dispatch** (`_preamble.md` § Per-Stage Model Resolution): it returns the stage's gig role, **gig's own answer** for that role, and fab's **dispatch rung** — the decision of *how* to dispatch the stage, which is fab's, made from `dispatch.mode` and the CLI's capabilities. **Which agent plays the role is gig's decision** (`gig preset`, a repo `gig.yaml`, a context hook), never fab config; fab runs `gig who <role> --json` in the current directory and echoes gig's schema-1 `result` keys unchanged — no validation against any CLI's accepted set (CLI neutrality).

**Selector.** One positional, required — a pipeline **stage**, mapped through the fixed stage → gig role map (fab policy, not overridable), or one of the four gig **roles** fab uses, passed through as itself:

| Stage | gig role |
|-------|----------|
| `intake` | `session` |
| `apply` | `worker` |
| `review` | `review` |
| `hydrate` | `worker` |
| `ship` | `quick` |
| `review-pr` | `worker` |

fab uses gig's `session`, `worker`, `review` and `quick` roles; it does not use gig's `orchestrator` role, and the session that sequences a pipeline is an ordinary `session`.

The roles `session`, `worker`, `review` and `quick` resolve as themselves (`kind: role`) — except `review`, which is also a stage name and reports `kind: stage` because a stage name wins (it asks gig for the same `review` role either way); this is how `/fab-proceed`'s prefix steps resolve — `session` for the `_intake` procedure, `quick` for `/fab-switch` and `/git-branch`. Anything else — including the retired aliases `default`, `operator`, `doing`, `fast` — exits **2**, naming the valid stages and roles.

**Flags.** `--cli <name>`, `--model <id>` and `--effort <level>` are forwarded to `gig who` **only when supplied** (so `--model=` explicitly clears the model). `--cli` is query-only: `fab dispatch start` re-asks gig without override flags, so it can never move a stage onto another CLI. `-o yaml` selects the structured document; any other `-o` value is a usage error (exit 2).

**`-o yaml` document** — key order fixed, byte-stable for the same gig answer:

```yaml
selector: review          # what was typed
kind: stage               # stage | role
role: review              # the gig role asked for
result:                   # gig's schema-1 `result` object (the keys gig emits and fab knows)
  role: review
  registered: true
  preset: claude-codex
  cli: codex
  model: gpt-5.6-sol
  effort: xhigh
  command:
    start: [codex, --dangerously-bypass-approvals-and-sandbox, -m, gpt-5.6-sol, -c, model_reasoning_effort=xhigh]
    run: [codex, exec, --dangerously-bypass-approvals-and-sandbox, -m, gpt-5.6-sol, -c, model_reasoning_effort=xhigh]
    prompt: stdin
  env: {}
  can: { run: true, effort: [low, medium, high, xhigh], resume: false, native: false }
  skill_prefix: $
model_alias: ""           # fab-derived: the native Agent-tool alias (opus/sonnet/haiku/fable) for a Claude model, else ""
dispatch:                 # ABSENT exactly when the native rung resolves
  rung: headless          # pane | headless
  command: codex exec --dangerously-bypass-approvals-and-sandbox -m gpt-5.6-sol -c model_reasoning_effort=xhigh
  reason: "pane unavailable: no tmux; native unavailable"   # omitted when there was no descent
```

- `model_alias` — a versioned Claude ID maps to its family alias and a bare alias passes through as itself (prefix match: `claude-opus-` → `opus`, …); empty for an empty or non-Claude model. A non-empty model with an empty alias cannot resolve native and descends to a CLI rung; an empty alias on the native arm therefore means an empty model → inherit.
- `dispatch` — the `dispatch.mode` ladder fed by gig's capabilities: pane when `$TMUX` is set and `result.command.start` is non-empty; native when `result.can.native` is true and the model is empty or aliasable; headless when `result.can.run`. Selection starts at the `dispatch.mode` preference (default `native`) and descends only through `pane → native → headless`. `command` is gig's `start` line (pane) or `run` line (headless), shell-quoted with env prefixes as `NAME="$REF"`; `reason` carries the semicolon-joined causes of any descent. Skills branch only on key presence and never execute `dispatch.command` (`_preamble.md` § CLI-Adapter Dispatch). A CLI with no reachable rung exits **1**, naming the CLI and pointing at its gig definition (`gig clis show <cli>`: a `start` command for pane, `can.native` for native, a `run` command for headless).
- **Effort is advisory on the NATIVE arm.** `result.effort` is reliably honored only where it rides a composed CLI command (`fab dispatch` headless/pane). On native Agent-tool dispatch it can only be injected as a prompt instruction and the session-level effort dominates (a known Claude Code limitation, GitHub #64033/#39220); model differentiation works on both arms.
- **gig not installed:** `result` is the built-in Claude Code fallback (no model, no effort, `can.native: true`) and one notice per process goes to stderr — ``fab: gig is not installed; every agent role falls back to Claude Code with its default model (install gig to choose agents per role)``. A gig error (exit 1 — an unknown CLI, a bad definition) is fab's error carrying gig's message; gig's warnings pass through to stderr.
- **Retired config keys.** When a config file carries a retired key (`agent`, `agent_presets`, `clis`, `providers`) or a `FAB_AGENT_*` / `FAB_CLIS` / `FAB_PROVIDERS` variable is set, fab says once per process that it is ignored, that `gig preset` replaces it, and that `fab config upgrade` deletes it.
- **Runs OUTSIDE a fab project** — a config-only command: with no `fab/` up the tree it does not fail closed; gig answers from the current directory and `dispatch.mode` degrades to the project-free cascade (env > system `~/.config/fab-kit/config.yaml` > built-in).
- **Human form** (no `-o`): one `key: value` line per field — `selector`, `role`, `cli`, `model`, `effort`, `model_alias`, `rung` (`native` when `dispatch:` would be absent), plus `command` and `reason` when the rung is not native. For people; not a parsed contract.
- **`skill_prefix`** — `result.skill_prefix` is the explicit-skill-invocation prefix of the resolved CLI (the shipped `codex` uses `$`, the others `/`); consumers compose `<skill_prefix><skill>[ <args>]` (`_cli-agents.md` § Skill Prompts owns receiver selection and quoting).

**Exit codes**: `0` success; `1` operational (gig failure, no reachable rung, unreadable config); `2` usage (unknown selector, missing/extra positional, bad `-o`).

The former agent-launcher and line-protocol resolver commands are removed: they exit 2 with a pointer here and to gig (`gig start [role]`, `gig run [role]`, `gig preset ls`, `gig models`, `gig who <role>`).

### start — `fab dispatch start <change> <stage> [--timeout <secs>] [--headless]`

Launches a **HEADLESS** stage worker. Resolves `<change>` → 4-char ID; reads the stage prompt on **stdin** → `{stage}-prompt.md`; asks gig which agent plays the stage's role (`gig who <role> --json`, run in the repo root; stage → role per § fab dispatch resolve — `apply`/`review-pr`/`hydrate` → `worker`, `review` → `review`, `ship` → `quick`, `intake` → `session`) and composes gig's returned argv — the same answer `fab dispatch resolve <stage> -o yaml` projects. **One gig answer per launch feeds both the mode ladder and the command. `start` has no `--cli`/`--model`/`--effort` surface**, so `fab dispatch resolve`'s invocation-time overrides do NOT reach it: an override binds the **native Agent-tool arm** only, and moving a stage onto another CLI means changing what gig resolves for its role (`gig preset`, a repo `gig.yaml`, a context hook), not passing a flag. The retired `agent.*`/`clis` config keys are not read; a stale one prints a one-time notice. With gig not installed the stage resolves to the built-in Claude Code fallback.

**Pane mode's entry is `open`, not `start`.** A pane worker is spawned and delivered to in two steps with an agent-driven readiness gate between them, which a single-shot launch has nothing to map onto. `start` therefore refuses a pane landing, always before any state write, in both shapes it can arrive:

| Typed / resolved | Result |
|------------------|--------|
| `--pane` or `--server` | refusal naming `fab dispatch open`, then `ready` and `deliver`. The flags stay registered (hidden) precisely so this guidance is reachable instead of cobra's bare `unknown flag` |
| the ladder LANDS on pane (a `dispatch.mode: pane` preference whose prerequisites hold) | `stage "<stage>" resolves to pane mode for CLI "<p>", but \`fab dispatch start\` launches only the headless arm; run \`fab dispatch open …\` (then \`fab dispatch ready\` and \`fab dispatch deliver\`) …, or pass --headless to force this launch headless` |

The refusal fires **after** the descent has had its chance, which is load-bearing: a stale `$TMUX` makes the ladder pick pane, and descending to headless on the failed reachability probe is exactly what keeps an unattended `start` working there. Only a pane rung that survives validation is a genuine "you wanted a watchable worker" landing. The `--pane`/`--timeout` mutual-exclusion rule dissolved with the flag; `--timeout` and `--headless` are unaffected and still compose.

**Mode selection = explicit overrides, then the configured descent ladder** — the same pure `dispatch.SelectMode` ladder `restart` and `fab dispatch resolve <stage> -o yaml` use. Evaluated in order, the first explicit match wins (each keys on whether the flag was **supplied**, not its value, so `--timeout 0` / `--server ""` still count). With no explicit signal, selection starts at `dispatch.mode` and chooses the first possible rung at or below it:

| # | Signal | Mode | Selection is |
|---|--------|------|--------------|
| 1 | `--pane` | pane | explicit *(refused on `start`; valid on `restart`)* |
| 2 | `--headless` | headless | explicit |
| 3 | `--timeout <secs>` | headless | explicit (the timeout is enforced by the headless wrapper, so it can only mean headless) |
| 4 | `--server <name>` | pane | explicit *(refused on `start`; valid on `restart`; on `open` it names the socket without selecting anything)* |
| 5 | *(none of the above)* | first possible rung in `pane → native → headless`, beginning at `dispatch.mode` | **automatic** |

- Pane is possible when tmux is available and gig's answer has a `start` command; native when `can.native` is true and the resolved model is empty or maps to an Agent-tool alias; headless when `can.run` is true. A missing prerequisite skips that rung, and automatic selection never ascends. At the resolver seam `$TMUX` presence represents tmux availability; the pane path validates with a real reachability probe before launch, and under `restart`'s automatic selection a failed probe re-runs the same descent with `tmux unreachable`. An empty `$TMUX` reads as unset. **`$TMUX_PANE` is separate**: it chooses pane shape only after pane mode resolves.
- An automatic native result is not launchable by this command family: `start`/`restart` error before state writes and tell the caller to re-run `fab dispatch resolve <stage> -o yaml`, whose absent `dispatch:` key selects the native Agent-tool adapter.
- **`--pane` + `--headless` is a usage error** on `restart` (exit 2, cobra flag group — fired before any work, so nothing is launched and nothing persisted). `--headless` + `--timeout` **composes** (both select headless).

**The headless launch** runs gig's quoted `run` command **DETACHED**, cwd = repo root. The prompt file is the wrapper's stdin; gig's `prompt` mode decides how the CLI reads it — `stdin`: nothing is added; `argument`: ` "$(cat)"` is appended as the last argument; `flag:<name>`: ` <name> "$(cat)"` is appended (the `$(cat)` runs inside the interactive shell, where stdin is the prompt file). gig's `env` (`NAME: "$REF"`) is rendered as `NAME="$REF"` prefixes inside the wrap, so references resolve after the rc files load:

```sh
sh -c '${SHELL:-/bin/sh} -i -c '\''<resolved-cmd>'\'' < {stage}-prompt.md > {stage}.log 2>&1; echo $? > {stage}.exit'
```

The shell is launched with `setsid` semantics (Go's `SysProcAttr{Setsid:true}`, not a `setsid` binary prefix — prefixing it would double-fork and leave the recorded pid pointing at a process that exits immediately), detaching it into a new session/process group so the dispatch **survives the sequencer dying** — no Go supervisor remains, the shell records the exit code itself and the recorded `pid`/`pgid` track the live worker. `--timeout N` prefixes the interactive-shell-wrapped command with `timeout -s HUP N` **inside the wrapper** (no Go timer/daemon); a timed-out command exits `124`, surfacing as `failed`.

- **No reachable capability → actionable error:** explicit headless hard-errors on its own missing command (an error naming the stage, its gig role and the CLI, and pointing at `gig clis show <cli>`). Automatic selection skips unavailable rungs; if none remains, it errors naming the CLI and pointing at its gig definition (`gig clis show <cli>`: a `start` command for pane, `can.native` for native, a `run` command for headless). Neither names `clis.<name>` config keys — fab no longer reads them. This is mode descent, never command substitution.
- Output: `dispatched <id>/<stage> (pid N, pgid N)`. Automatic success appends its exact selection reason; explicit selection carries no suffix. The selector's complete reason set (some forms become an actionable error rather than a `dispatched` line) is:

  - Direct: `mode: pane (preferred)`, `mode: native (preferred)`, `mode: headless (preferred)`.
  - One-rung pane descent: `mode: native (descended: pane unavailable: no tmux)`, `mode: native (descended: pane unavailable: tmux unreachable)`, `mode: native (descended: pane unavailable: no interactive_command)` *(the ladder's own reason string; it means gig gave no `start` command)*.
  - Native descent: `mode: headless (descended: native unavailable)` or `mode: headless (descended: native unavailable: model has no native alias)`.
  - Two-rung descent: `mode: headless (descended: pane unavailable: no tmux; native unavailable)`, `mode: headless (descended: pane unavailable: tmux unreachable; native unavailable)`, `mode: headless (descended: pane unavailable: no interactive_command; native unavailable)`; when the model has no native alias, the final reason is `native unavailable: model has no native alias` instead.

#### Interactive-shell launch

Every place fab hands a resolved CLI command to tmux or to `sh` for a dispatch, pane, or batch launch — the pane worker (`start` pane mode, `open`, `restart`, including the below-floor manual-window demotion), the headless wrapper above, `fab pane open`, and the interactive spawns of `fab batch new` / `fab batch switch` — runs it as `${SHELL:-/bin/sh} -i -c '<resolved-cmd>'` (single-quoted, embedded `'` written `'\''`). tmux's shell-command argument and the headless `sh -c` are both **non-interactive**, so without the wrap env exported only by interactive-shell startup (CLI auth tokens such as `CLAUDE_CODE_OAUTH_TOKEN`, PATH additions in `~/.zshrc`) is missing and a worker boots at a login wall. `${SHELL:-/bin/sh}` resolves to the user's shell (inside tmux, the server's `default-shell`), `/bin/sh` when unset.

- **Pane:** the interactive shell execs (bash, zsh) or forks and waits on (dash) the CLI, so the CLI becomes the pane's foreground process once started — while rc files load the pane reads as the shell, which the readiness gate classifies `booting`. Caveat: an rc that runs an external command in the foreground (e.g. `keychain`, a bare `sleep`) makes that command the pane's foreground for its duration, so the gate's takeover precondition is satisfied early and `fab pane ready` / `fab dispatch ready` can report `ready` before the agent has started — keep interactive rc steps fast, or expect a re-probe after delivery fails to verify. Likewise an rc that `exec`s another shell or auto-attaches tmux takes the launch over, and in headless mode an rc that reads stdin consumes part of the prompt — and the pane still dies with the CLI. Dispatch workers and `fab pane open` get **no** shell fallback.
- **Interactive spawns:** the `; exec "$SHELL"` fallback and gig's env prefix (`NAME="$REF"`) go **inside** the wrap — `${SHELL:-/bin/sh} -i -c 'NAME="$REF" <agent> <prompt>; exec "$SHELL"'` — so the shell that owns the terminal takes the pane over after the agent exits. Outside the wrap, bash and zsh die on their first tty read and the pane closes.
- **Headless:** the prompt redirect and the recorded exit code still reach the CLI. `--timeout` uses `timeout -s HUP`, and `fab dispatch kill` sends SIGTERM then SIGHUP, because interactive shells ignore SIGTERM — a TERM alone could leave the shell alive to start (or continue) the CLI. Shell startup noise (bash's `no job control in this shell`, rc-file output) may precede the CLI's output in `{stage}.log`.
- The record's `spawn_cmd` and `fab dispatch resolve -o yaml`'s `dispatch.command` stay the **unwrapped** resolved command.
- A gig CLI definition that hand-wraps its `start`/`run` the same way no longer needs to — the double wrap still works (it nests, sourcing the rc twice).
- **Limitation — POSIX shells only:** on the tmux paths `${SHELL:-/bin/sh}` is expanded by tmux's `default-shell`, so a non-POSIX `default-shell` (fish, nushell) rejects the syntax and the launch fails.

### open — `fab dispatch open <change> <stage> [--server <name> | --reuse-pane <from-stage>]`

**Pane mode's entry.** Opens a fresh tmux pane or records an existing pane for the target stage. Both forms persist the prompt from **stdin** to `{stage}-prompt.md` and leave delivery to § deliver.

Fresh open uses gig's composed `start` command with the interactive-shell launch wrap of § start. It passes no positional prompt, so delivery works with CLIs that expect prompts through their interactive input.

- **Fresh open selects pane mode explicitly.** An unreachable tmux server or a CLI with no `start` command is a hard error with nothing launched or persisted. The error names the unreachable socket or the missing command and points at `gig clis show <cli>` for the latter.
- **`--server` / `-L`** targets and persists a tmux socket, exactly as before; naming one also keeps the **new-window** shape, since the caller's own `$TMUX_PANE` id is meaningless on another socket. There is no `--pane` (redundant), no `--headless`, and no `--timeout` (a headless-wrapper bound pane mode never constructs).
- **`--reuse-pane <from-stage>`** copies the source stage's `pane`, `window`, `server`, and `pane_pid` into the target record in the same change, with `delivered` unset. It uses the ordinary prompt persistence and stale target exit/result/log clearing. This path skips gig and spawns nothing. Output is `opened <id>/<stage> (pane %N, reusing <id>/<from-stage>)`.
  - Reuse requires a completed pane source. Tmux must report the pane's process as live (`pane_dead=0`), and the current PID must be readable and match the source record's `pane_pid`. Reuse also refuses a running target, identical or unknown stages, and a pane already occupied by another running stage of the same change on the same socket. Refusals exit non-zero before modifying state and point to plain `fab dispatch open <change> <stage>`. Combining `--reuse-pane` with `--server` is a usage error (exit 2) because the socket comes from the source record.
  - Reuse reads the prompt before checking dispatch state. It renames the prior target record, prompt, exit, result, and log aside within the dispatch directory. If publishing fails it restores them by rename. A successful publish removes the backups. After an interruption, retry `--reuse-pane` for the target stage to restore the prior attempt and discard any partial replacement before checking dispatch state.
  - Two stage records can name the same pane after reuse. A `kill` or eligible `reap` through either record reaches that pane. See `_preamble.md` § CLI-Adapter Dispatch step 3 for sequencer reap timing.
- **WHERE the pane opens** is unchanged and decided from `$TMUX_PANE` and `--server`:

| # | Condition | Shape | tmux call | Identity carried by |
|---|-----------|-------|-----------|---------------------|
| 1 | `$TMUX_PANE` set **and** no `--server` | **split** — a pane inside the **dispatching agent's own window** | `tmux split-window {-h -l <n>%\|-v} -t <target> -c <repo-root> "<resolved-cmd>"` then `select-pane -T fab-{id}-{stage}` | the **pane title** |
| 2 | `--server <name>` supplied | **new window** | `tmux -L <name> new-window -n fab-{id}-{stage} -c <repo-root> "<resolved-cmd>"` | the **window name** |
| 3 | `$TMUX_PANE` unset | **new window** | `tmux new-window -n fab-{id}-{stage} -c <repo-root> "<resolved-cmd>"` | the **window name** |

  This is the two-tier tmux hierarchy: an operator opens worktree agents as windows; a worktree agent's stage workers appear as panes beside it. **Placement:** split workers form a stacked right column keyed on same-socket dispatch-record pane IDs, never mutable pane titles. Intersect recorded panes with the caller window's live panes; split the last live sibling with unsized `-v`, or carve once from `$TMUX_PANE` with `-h -l <n>%` at `dispatch.column_width` (default 45). **Geometry floor:** before the split runs, the planned worker pane is priced from the window geometry (carve = a `window_width × column_width / 100`-col-wide column spanning the window's full height; stack = the column's width × half the sibling's height — width and height are priced separately against their own floor) against `dispatch.min_cols`/`dispatch.min_rows` (defaults 50/18) — a below-floor pane opens in its own detached window pinned to a manual 200x50 size instead, with a warning naming the reason, and a failed geometry probe keeps the split (fail-open). This is a creation-time column invariant: never `select-layout`, repair, rearrange user panes, or fight manual resizes. Placement is cosmetic and warn-only: probe/read failures retain usable records and name the chosen fallback; absent state is the normal first run; a failed `list-panes` still makes a sized carve; tmux versions rejecting percentage size retry unsized. **Identity and lifecycle:** `fab-{id}-{stage}` is the `window` record value, pane title in the split shape and window name in the new-window shape. The pane ID is the downstream identity, making `status`, `kill`, capture, reap, and refuse-if-running shape-blind; a failed title-set only warns. A split kill leaves the agent window intact.
- **Refuse-if-running + last-attempt-only** apply exactly as on `start`, reading the PRIOR record's own mode's finished signal — for a pane record `{stage}-result.yaml` absent **and** the pane alive, since result presence wins over pane liveness there (an interactive worker sits at its prompt after finishing, so a liveness-only rule would refuse forever after a successful run).
- Fresh-open output is `opened <id>/<stage> (pane %N, split, title fab-<id>-<stage>)` or `opened <id>/<stage> (pane %N, window fab-<id>-<stage>)`. Fresh open also records the pane's shell pid as `pane_pid` (see § fab dispatch → *Pane liveness is identity-checked*). A failed pid read warns on stderr and leaves the launch intact.

### ready — `fab dispatch ready <change> <stage>`

Answers one question about an opened pane: **can it accept typed input right now?** Before any keystroke the probe checks who owns the pane: while the foreground command is still a shell (the CLI binary has not taken the tty yet) it reports `booting` and types NOTHING — a shell in cooked mode echoes typed characters by itself, so the sentinel would echo for a reason that has nothing to do with an agent being ready. This takeover precondition runs fab-side ahead of BOTH classification arms and rk is never invoked while it holds. Past the precondition the classification is TWO-ARM, and both arms are purely MECHANICAL. The preferred **rk arm**: when a sentinel-capable HexoKit is on PATH — capability is probed from the binary (`rk mux await --help` mentions `parked`; cached once per process; never a version compare, which can lie across bottle/source skew) — the probe delegates to `rk mux await --ready <pane>` under a bounded internal timeout and maps rk's report word: `ready %N (state)` or `ready %N (echo)` → `ready`; `parked %N` → `parked`; a timeout `running` → `booting`; `gone %N` → the dead-pane error (not a classification); `narrow %N (WxH)` — rk declining to classify a pane under its own geometry floor — hands off SILENTLY to the raw arm for that probe (no warning: nothing failed, and the raw arm has no geometry floor). An unexpected rk failure (non-zero exit, unparsable report) fails OPEN to the raw arm for that probe with at most one stderr warning per process — a *classified* rk outcome is an answer and is never re-classified by the fallback. The **raw-tmux arm** (rk absent, not sentinel-capable, or failed) is the unchanged fab classifier — it types a sentinel literally (`send-keys -l`, never submitted), checks whether the sentinel echoed, looks at whether the screen is still moving between two captures, and clears the sentinel with `C-u` whether or not it echoed. The clear comes **after both captures**: `C-u` is itself a keystroke, and a TUI that repaints its input line in response would make a straddling capture pair differ every time, so a parked pane would report `booting` forever. Neither arm carries **a table of known dialogs**, presses any other key, or answers anything: dialog text is a version treadmill, and a half-matched pattern pressing Enter into an unknown screen is worse than stalling. Re-running it is always safe (Constitution III).

| Report | Meaning | The wiring's response |
|--------|---------|-----------------------|
| `ready` | the pane accepts typed input (rk's state-present fast path or a sentinel echo, on either arm) | hand the worker its prompt with `deliver` |
| `booting` | the pane's foreground command is still a shell (the CLI has not taken the tty), rk's bounded await timed out (`running`), or no echo on a screen blank or changed between the two captures | wait briefly and re-probe |
| `parked` | no echo on a stable screen — a dialog, survey, login wall, or wedged process holds the input | spend a judgment round, or escalate |

- **Output**: the bare word on `ready`. Every non-`ready` report adds `pane: %N`, a `server: <name>` line when the record carries a socket, and a `--- last 20 lines ---` capture snippet — fab's OWN capture on both arms (rk's stderr formatting is not contract), counted after the pane's trailing blank padding is dropped, so a dialog drawn near the top of a tall pane is still what you see — everything a judgment round needs to answer the wall with `tmux [-L <server>] send-keys -t <pane> …` without a separate lookup (`status --json` also carries the socket, as `server`).
- All three classifications exit `0`. Errors include a missing or headless dispatch record, a dead or restart-aliased pane, and tmux failure. Before sending the sentinel, the probe applies § deliver's shared guard and refuses a mid-stage worker or a pane occupied by another running stage.
- The gate's budget, its never-answer classes (login and credential walls), and the escalation path are **skill-side policy**, not this command's: `_preamble.md` § The pane readiness gate.

### deliver — `fab dispatch deliver <change> <stage> [--prompt-file <path>]`

Types a one-line pointer to the stage prompt into a pane worker and **VERIFIES that it landed**. This is the sole prompt delivery mechanism for a pane worker, including continuations.

**The choreography**, per attempt: readiness probe (§ ready mechanics, inline) → `C-u` → type the pointer literally → **capture-verify that it echoed** → `Enter` → **confirm the screen advanced**. Any failed check costs one attempt; there is exactly **one retry** (reported as a `warning: delivery attempt 1 failed (…); retrying` on stderr even when the retry succeeds), and a second failure exits non-zero with the pane's last 20 lines on stderr. Echo checks ignore whitespace **and box-drawing runes**, so a pointer tmux hard-wrapped across lines is still found — including inside a TUI that frames its input box with vertical rules, where a wrap interleaves those frame runes between the halves.

Verification is the point: a spawn-time positional prompt either is or is not ingested and fab cannot tell, so a CLI that silently drops one strands a worker at an empty prompt while the dispatch reads `running`.

- **`--prompt-file <path>`** points the worker at a different prompt. For a pane-arm resume, it delivers the continuation prompt to the stage's still-live pane. See `_preamble.md` § Worker Continuation for the prompt rules and fallback. With no flag the pointer names `{stage}-prompt.md`.
- **The previous attempt's `{stage}-result.yaml` and `{stage}.exit` are taken out of the way before the first send** — so a continuation reads `running` again rather than letting the next `wait` return immediately on the last cycle's result — and **restored if no attempt verifies**. Only a delivery that landed has superseded them; a failed continuation that kept `delivered: true` with no result would read `running`, which `deliver` and `open` both refuse, leaving the mandatory fresh-dispatch fallback unexecutable without a `kill`.
- **The delivery record** carries the new `run` token with `delivered` unset before the first keystroke. After the pointer echoes, `deliver` sets `delivered: true` just before pressing Enter. Failed delivery restores the prior token and delivery marker. See `_preamble.md` § CLI-Adapter Dispatch (existing-record check) for how the sequencer uses the marker on takeover.
- **Worker history.** Verified delivery appends the pane `start` event and then checks for a result that already arrived. See [Worker run history](#worker-run-history) for kinds and continuation behavior.
- Delivery refuses before any keystroke for a headless record, a dead pane, a missing prompt file, or a mid-stage worker (`delivered: true` with no result). A completed record can receive a continuation when its pane is free. If another running stage of the same change names the same pane and socket, the shared guard names the occupying stage and leaves the addressed stage's result in place. The occupancy check skips siblings with results and warns on unreadable sibling records.
- Output: `delivered <id>/<stage> (pane %N, prompt <repo-relative-path>)` — the resolved 4-char ID, whatever spelling of the change was typed, as with `dispatched …` and `opened …`.

### restart — `fab dispatch restart <change> <stage> [--timeout <secs>] [--pane] [--headless] [--server <name>]`

Relaunches a non-running dispatch through the shared prologue, validation, flag exclusions, launch, save, record/output shape, stale-attempt clearing, refuse-if-running rule, and last-attempt-only semantics. It has three unique behaviors:

- **Current-environment mode:** mode and pane shape are re-derived from current config, CLI capabilities, and environment, never inherited. A pane dispatch orphaned by a dead server descends again; it may relaunch headless or stop for native re-resolution. A restart issued from a tmux pane can split that pane's window when pane is still at or below the configured preference.
- **A pane landing is HALF a relaunch.** `restart` is the one launch verb that still accepts pane, but it performs the `open` step alone — the pane is spawned, `delivered` stays unset, and stdout reports `opened …` rather than `dispatched …`. Go cannot run the readiness gate's judgment, so the missing half is handed back on **stderr**: `note: the pane holds no prompt yet — run \`fab dispatch ready …\`, clear any wall it reports, then \`fab dispatch deliver …\``. (`open` prints no such note: its own name says it.) A headless landing relaunches fully, as before.
- **Persisted-prompt input:** reads `.fab-dispatch/{id}/{stage}-prompt.md` instead of stdin and leaves it byte-identical. Refuse-if-running is checked before prompt presence. Missing prompt returns `no persisted prompt at <path> — nothing to relaunch; run \`fab dispatch start\` (headless) or \`fab dispatch open\` (pane) with the prompt on stdin` and touches no state.

### status — `fab dispatch status <change> <stage> [--json]`

Byte-stable poll surface. Reads `{stage}.yaml`, then derives the state by the record's **mode**. The five state **strings are the cross-adapter contract** — identical in both modes; what differs is which are reachable.

**Headless** — reads `{stage}.exit`, probes `pid` liveness (POSIX `kill(pid,0)`), reports one of all five:

| State | Condition |
|-------|-----------|
| `running` | pid alive AND `{stage}.exit` absent |
| `done` | `{stage}.exit` == `0` AND `{stage}-result.yaml` present |
| `failed` | `{stage}.exit` present AND != `0` (includes `124` timeout) |
| `failed (no-result)` | `{stage}.exit` == `0` BUT `{stage}-result.yaml` absent — a **contract violation, NOT done** |
| `orphaned` | pid dead AND `{stage}.exit` absent (reboot / `kill -9` / crash) |

A clean exit (code 0) is necessary but **not sufficient** for `done` — the result file must exist.

**Pane** — reads result-file presence and **pane** liveness (no exit file is ever written or consulted), reporting a **subset of three**:

| State | Condition |
|-------|-----------|
| `done` | `{stage}-result.yaml` present |
| `running` | result absent AND the pane is alive |
| `orphaned` | result absent AND the pane is dead (killed / crashed / tmux server gone) |

**Result presence WINS over pane liveness** — an interactive worker that produced its result and is still sitting at its prompt reads `done`, not `running` (a liveness-first rule would never terminate). **`failed` and `failed (no-result)` are UNREACHABLE in pane mode**: there is no exit-code channel, so a crashed or killed worker collapses into `orphaned`.

Human output is the bare state string on stdout. `--json` emits `{change, stage, state, mode, …}` where `mode` is `headless` or `pane` and the mode's identity keys follow: `pid`, `pgid`, `exit?` (headless) or `pane`, `window`, `server?`, `pane_pid?`, `delivered` (pane). Keys for the other mode are **omitted**, so a headless object is unchanged apart from the added `mode`. **`server`** carries the record's tmux socket label when the pane dispatch was started with `--server`/`-L` (omitted for a default-socket dispatch) — additive (the `repo`/`window_id`/`pr_url` precedent), so a socket-scoped `fab pane capture -L <server> <pane>` assembles from `--json` alone. **`pane_pid`** mirrors the record's open-time liveness discriminator (omitted when the record has none — an older binary's record or a failed open-time read). **`delivered` is reported even when `false`** as bookkeeping (see § deliver). The `state` field is derived without it.

### wait — `fab dispatch wait <change> <stage> [--timeout <secs>] [--json]`

`status`'s **blocking** sibling: it blocks until the dispatch's state leaves `running`, then prints that state **exactly as `status` does** (same text output, same `--json` object) and exits 0. It exists so a sequencer can be **woken by a state change** instead of burning an inference turn every 30s asking whether one happened — the wiring in `_preamble.md` § CLI-Adapter Dispatch step 2 runs it as a **background command** (the harness's notify-on-exit seam) and falls back to a plain foreground blocking call on harnesses without one.

- **One derivation, shared with `status`.** The block re-derives state on an internal **~2s tick** through the same record loader and the same pure derivations `status` uses — `DeriveState` (headless: `{stage}.exit` + result file + pid liveness) or `DerivePaneState` (pane: result file + pane liveness), selected by the record's derived mode. `wait` and `status` therefore **cannot disagree** about state, by construction. The tick is an internal constant with **no flag and no config field**.
- **Not a file watcher.** A watcher on `{stage}-result.yaml` would see a worker *finish* but never see one *die* — `orphaned` is derived from pid/pane liveness, which needs a periodic probe regardless. The cost being eliminated is inference turns, not syscalls.
- **`--timeout <secs>` bounds the block, and expiry is NOT an error.** On expiry `wait` prints the still-current state — necessarily `running`, since any other state would already have ended the wait — and exits **0**. **The state string is the sole discriminator**: read `running` ⇒ the wait timed out (the wiring treats that wake as its peek-on-suspicion moment); read anything else ⇒ a terminal state was reached. Absent (or `0`) ⇒ wait indefinitely.
- **Already-terminal returns immediately** — no tick is consumed when the state is non-`running` at entry, so the verb is idempotent and safe to re-arm after a `restart` or re-run after an interruption.
- **Exit codes**: 0 for any successfully observed state (terminal **or** timeout); non-zero only for real errors — no dispatch record for the pair, or an unresolvable change — with the **same message surface as `status`** (`no dispatch for <change>/<stage> (run \`fab dispatch start\` for a headless worker, or \`fab dispatch open\` for a pane worker, first)`).
- **`--json`** emits the same object `status --json` emits, through the same render path (mode discriminator + that mode's identity keys).
- **Observation only.** `wait --timeout` bounds the observer. Waiting leaves the worker and its dispatch record alone and records a terminal observation in [Worker run history](#worker-run-history).

### logs — `fab dispatch logs <change> <stage> [--tail N]`

Prints `.fab-dispatch/{id}/{stage}.log`. `--tail N` prints the last N lines (Go-side, no external `tail`). `--tail 0` prints all lines. Missing log → `no dispatch log for <change>/<stage>`.

**Pane dispatches keep no log file** — an interactive worker's output is tmux scrollback, not a redirected stream — so `logs` reports that and names the equivalent: ``<change>/<stage> is a pane dispatch and keeps no log file (an interactive worker's output is tmux scrollback); read it with `fab pane capture <pane>` ``. When the record carries a `server` (the dispatch was started with `--server`/`-L`), the hint ends with ``read it with `fab pane capture -L <server> <pane>` `` because a socket-scoped pane is unreachable from a default-socket capture. This report is therefore the copy-pasteable source for the capture command (equivalently, `status --json` exposes both `pane` and `server`). The hint names a TARGET, so one identity guard applies: a record whose pane ID exists but whose `pane_pid` no longer matches (the restart-alias) gets a gone-worker report naming `fab dispatch restart`, with **no** capture command aimed at the impostor (see § fab dispatch → *Pane liveness is identity-checked*).

### kill — `fab dispatch kill <change> <stage>`

Terminates the dispatch by the mechanism its recorded **mode** implies, idempotently in both cases (an already-dead target is a benign no-op with a clear report; a missing record is a clear error `no dispatch for <change>/<stage>`):

- **Headless** — `SIGTERM` then `SIGHUP` to the **process group** (`pgid` from `{stage}.yaml`) so the detached command and its children die together — SIGHUP because the worker runs under the user's interactive shell, which ignores SIGTERM (§ Interactive-shell launch). Known gap: a worker started with `--timeout` is not fully reached — `timeout` moves itself into its own process group, so only the outer wrapper shell receives the signals. Already dead → `dispatch <change>/<stage> already dead (pid N); nothing to kill`.
- **Pane** — kills the **tmux pane** (`tmux kill-pane -t <pane>`), taking the interactive worker down with it. Shape-blind: the target is the pane ID, so a **split** worker's pane dies while the dispatching agent's window (and any sibling worker) survives, and a **new-window** worker's window closes with its only pane. Already gone → `dispatch <change>/<stage> already dead (pane %N); nothing to kill`. The liveness read is identity-checked, so a restart-aliased record (pane ID exists, `pane_pid` mismatches) is the SAME already-dead no-op — no `kill-pane` is ever sent at the impostor.

No marker file is written in either mode: with no result file present, a killed dispatch simply reads `orphaned` on the next `status`.

> **`kill`** is the recovery verb and accepts a record in any state. See § reap for the addressed-record guard and shared-pane rule.

### reap — `fab dispatch reap <change> <stage>`

Reclaims the tmux pane named by a **done dispatch record**. A pane-mode worker writes `{stage}-result.yaml` and sits at its prompt after completion. Reaping frees its space in the worker column.

`_preamble.md` § CLI-Adapter Dispatch step 3 owns the call timing, arm gate, and shared-pane rule. The guard below checks only the addressed record. An eligible reap of a completed source record also ends any running stage that reused its pane.

**No flags.** No `--json`, and no `--server`: the socket comes from the record, so a `--server`-started dispatch is reaped on the right socket with nothing extra passed.

It kills the pane **only when all three** hold — and owns the whole guard itself, which is why the skill-side call is unconditional and dumb:

1. the record is **pane-mode** (a `pane:`-bearing record), **and**
2. the **derived state is `done`** (`{stage}-result.yaml` present — pane liveness is irrelevant to the state), **and**
3. **`dispatch.reap_done` resolves `true`** (default `true`) through the four-tier config cascade (environment > system > project > built-in defaults) — the reason the policy check lives in Go: a skill reading `fab/project/config.yaml` directly would miss the higher-precedence environment tier and the machine-wide system tier `~/.config/fab-kit/config.yaml`, which for a `both`-scope preference is exactly where it is usually set — and which now outranks the project file.

Every other case is a **no-op that names its reason and exits 0**:

| Case | Behavior |
|------|----------|
| record is **headless** | no-op — the worker process already exited; there is nothing visual to reclaim |
| addressed record's state is **not `done`** (`running` / `orphaned`, or any headless state) | no-op, reported with a pointer to `fab dispatch kill` |
| **`dispatch.reap_done: false`** | no-op — the user opted to keep done-worker panes and their scrollback |
| **pane already gone** (killed by hand, tmux server died) — **or restart-aliased** (pane ID exists, `pane_pid` mismatches) | benign already-gone report — mirrors `kill`'s idempotence, so a re-reap is safe, and no `kill-pane` is ever aimed at the impostor |
| all three hold | `tmux kill-pane -t <pane>` on the record's own socket; reports `reaped pane %N for <change>/<stage>` |

**Exit codes**: 0 for the reap and for every no-op above; non-zero **only** for real errors — no dispatch record for the pair, or an unresolvable change — sharing `status`/`wait`'s message surface (`no dispatch for <change>/<stage> (run \`fab dispatch start\` for a headless worker, or \`fab dispatch open\` for a pane worker, first)`). An **unreadable `fab/project/config.yaml` is deliberately NOT in that set**: the knob is resolved only once conditions 1–2 already hold, so a headless or not-`done` no-op reads no config at all, and where it *is* read a config that will not parse **warns on stderr and falls back to the built-in default** (`true`) — the same value an absent key resolves to. The wiring calls reap without inspecting mode or config wherever it calls it at all, so a broken config must not turn pane hygiene into a pipeline failure.

**Reap kills the pane only — it cleans no state.** The record (`{stage}.yaml`), the result (`{stage}-result.yaml`), the prompt file, and the log all remain. That is exactly why a reaped dispatch still reads **`done`** forever (`DerivePaneState` gives result presence precedence over pane liveness) and why reap is pane *hygiene*, not state cleanup: the no-automatic-GC posture — archive-time deletion plus explicit `fab dispatch clean` as the only two cleanup moments (§ clean) — is untouched. It is also **shape-blind**, like `kill`: killing a split worker's pane leaves the dispatching agent's pane, its window, and any sibling worker intact, while killing the only pane of a new-window worker takes the window with it. A `restart` after a reaped attempt needs no special handling — last-attempt-only overwrite already covers a completed prior attempt.

### clean — `fab dispatch clean [<change>] [--orphans]`

Manual cleanup — one of exactly **two** cleanup paths (the other is archive-time deletion; there is **no automatic GC** anywhere):

- `fab dispatch clean <change>` — removes `.fab-dispatch/{id}/` for the named change.
- `fab dispatch clean` (no arg) — removes all `.fab-dispatch/*/` dirs.
- `fab dispatch clean --orphans` — prunes any `.fab-dispatch/{id}/` whose ID no longer resolves to a non-archived change (covers a change archived/deleted upstream leaving a local state dir orphaned).

`clean` is **mode-blind** — it removes state dirs and never inspects a record's mode, so a pane dispatch's dir (prompt file included) is cleaned exactly like a headless one's. As with a live headless process, cleaning a **live** pane dispatch removes the state without killing the worker; `kill` is the verb for that.

---

