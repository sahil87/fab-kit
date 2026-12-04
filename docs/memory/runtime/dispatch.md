---
type: memory
description: "`fab dispatch {resolve,start,open,ready,deliver,restart,status,wait,logs,kill,reap,clean}` resolves a stage's dispatch decision and manages headless and pane stage workers: pane launch, verified delivery and reuse across stages, headless start, pane → native → headless descent, identity-checked pane liveness, state layout, the per-stage record lock, worker-run history in `.history.jsonl`, observation, recovery, placement (column invariant and geometry floor), and reaping."
---
# fab dispatch

**Domain**: runtime

## Overview

`fab dispatch` is the **process manager for CLI-dispatched pipeline stages**, in **two launch modes** that share one state directory, one loader, a shared running-target check, a shared fresh-launch path, and one state-string vocabulary:

| Mode | Requirement | Entry | Worker | Command composed | Completion observed via |
|------|-------------|-------|--------|------------------|-------------------------|
| **pane** | reachable tmux + a gig `start` argv | `open` → `ready` → `deliver` | interactive tmux pane | gig's `start` argv, shell-quoted with env prefixes — nothing appended; run under the user's interactive shell | result file + pane liveness |
| **native** | gig `can.native` | (none — the harness) | native Agent-tool subagent | none in this command family | dispatching harness |
| **headless** | gig `can.run` + a `run` argv | `start` | detached `sh -c` process | gig's `run` argv, shell-quoted with env prefixes, plus prompt-mode delivery | exit file + pid liveness + result file |

Headless mode is tmux-independent; pane mode restores watch-and-steer through the interactive CLI surface. **The two modes have separate entries**, because they hand a worker its prompt in fundamentally different ways: `start` launches a headless worker in one step with the prompt on its stdin, while a pane worker is spawned by `open` and handed its prompt afterwards by `deliver`, with the agent-driven readiness gate (`ready`) in between — a freshly spawned agent TUI may still be booting or parked behind a first-run wall, and answering one is judgment a binary cannot run. `deliver --prompt-file` continues the same stage. `open --reuse-pane` prepares a new stage on a completed worker's live pane, and `deliver` hands it the persisted prompt.

`start`, fresh `open`, and `restart` launch the two CLI adapters. Automatic selection evaluates the full catalog: it starts at `dispatch.mode` and descends pane → native → headless. If native is the first possible rung, the command errors before writing prompt or dispatch state and directs the caller back to native dispatch (native is a possible rung only when gig's answer carries `can.native: true` and the stage's resolved model is empty or has a native Agent-tool alias — a model with no alias skips it, so such a stage descends to headless instead); if `start`'s selection lands on **pane**, it errors the same way and names `open`. Fresh `open` selects pane explicitly, and pane reuse reads the source record directly. `restart` relaunches a non-running attempt from the persisted prompt and re-runs the ladder against current capabilities and environment. `status` and `wait` remain one-shot and blocking views of the same derived state.

Dispatch is the runtime for cross-harness stage dispatch. It asks gig once per launch which agent plays the stage's role (`gig who <role> --json`, cwd = repo root), then evaluates that answer's capabilities against the `dispatch.mode` preference and current tmux reachability; the earlier YAML `dispatch:` mapping is visibility for the skill, not an executable handoff. gig's capabilities stay pure data, while `dispatch.mode` owns preference. The stage → gig role map is fixed: `intake`→`session`; `apply`, `review-pr`, `hydrate`→`worker`; `review`→`review`; `ship`→`quick`. fab has no agent config: a retired `agent.*`, `agent_presets` or `clis` key, or a `FAB_AGENT_*` variable, is ignored with one stderr notice per process, and without gig on `PATH` every role falls back to Claude Code with one notice (see [clis-and-profiles.md](/runtime/clis-and-profiles.md)). Headless dispatch stays independent of the tmux-bound `fab pane` family; pane dispatch borrows tmux as a launch surface without joining an operator's tracked set.

The **skill wiring** consumes it: the dispatch-seam skills branch on `dispatch:` key presence and, when present, drive this command family — the wiring covers every dispatched post-intake stage: apply/review/hydrate (via `_pipeline.md` § Stage Dispatch Procedure and `/fab-continue`'s sequencer rows), ship (via `fab-fff.md` Step 4's own two-branch text and `/fab-continue`'s ship row), and review-pr (via `/fab-continue`'s review-pr row — the manual review-pr path) — those `/git-pr` / `/git-pr-review` workers self-manage their own stage's transitions per the `_preamble.md` § Dispatch-Prompt Obligations carve-out, and their panes reap at done-read under the immediate-reap row, never named or continued). The wiring **branches on the labelled rung at `dispatch.rung`**: `rung: headless` goes straight to `start`, `rung: pane` straight to `open`. `start`'s pane-refusal stays as defense-in-depth, not discovery — a pane landing is refused before stdin is read, before the refuse-if-running check, and before any state write, so a mislabelled or stale-environment invocation re-runs as `open` with nothing consumed. From there: `start` (block prompt on stdin) or `open` → `ready` gate → `deliver` → a **blocking `fab dispatch wait <change> <stage> --timeout 300`**, run as a *background* command wherever the harness can re-invoke the agent on exit (foreground blocking is the cross-harness fallback) → the mode's reachable states → read `{stage}-result.yaml` on `done`, then `fab dispatch reap` at the stage-aware moment (§ `fab dispatch reap`). The wiring is **push, not poll**: the sequencer spends turns only when the wait returns, and a `running` return (the bound expired) is its peek-on-suspicion moment, which is why `--timeout 300` is a *peek cadence* rather than a poll interval. It lives in `_preamble.md` § CLI-Adapter Dispatch + § The pane readiness gate + § Dispatch-Prompt Obligations, where **pane mode is an option inside the `dispatch:`-present arm, never a third branch** (see [pipeline/execution-skills.md](/pipeline/execution-skills.md) § Status-transition ownership and [_shared/context-loading.md](/_shared/context-loading.md) § Per-Stage Model Resolution).

Source: the testable core lives in `internal/dispatch` (state read/write, wrapper composition, both state derivations, the `Wait` control loop in `wait.go`, the reap guard in `reap.go`, the reuse decision in `reuse.go`, process signaling, and the pane placement *policy* in `pane_mode.go` — `SelectMode`, `SelectPaneShape`, `SplitTarget`, `SiblingDispatchPane`); the readiness gate, the verified-delivery choreography, and the tmux pane mechanics live in `internal/pane` (`gate.go`, `create.go` — see [pane-commands.md](/runtime/pane-commands.md) § Shared Pane Package), which the pane entry verbs bind over. Thin cobra wiring lives across `cmd/fab/dispatch.go` (parent) + `dispatch_start.go` / `dispatch_open.go` / `dispatch_ready.go` / `dispatch_deliver.go` / `dispatch_restart.go` / `dispatch_status.go` / `dispatch_wait.go` / `dispatch_logs.go` / `dispatch_kill.go` / `dispatch_reap.go` / `dispatch_clean.go` — mirroring the `internal/pane` + `pane*.go` split precedent. `dispatch_start.go` owns the **shared launch path** (`runDispatchLaunch` + the `promptSource` seam) and the **shared flag surface** (`addLaunchFlags`, which binds a `launchFlags` struct to a per-verb flag set — `start` registers `--timeout`/`--headless` plus hidden `--pane`/`--server` that raise the `open` guidance, fresh `open` forces pane and accepts `--server`, `restart` keeps the full set — plus its `resolveMode` method carrying the `SelectMode` and `SelectPaneShape` calls, the one place `$TMUX` and `$TMUX_PANE` are read). `dispatch_open.go` owns the separate reuse path and the shared pane occupancy lookup. `dispatch_reuse_backup.go` owns publication and rollback for reuse. `restart` supplies the `promptFromStateDir` source to the fresh-launch path. The gate's tmux surface is the `PaneIO` interface (`CurrentCommand`/`Capture`/`SendLiteral`/`SendKey`), whose real implementation delegates to `internal/pane`'s shared helpers of the same names — the same helpers the `fab pane` primitives ride — and its direct agent-takeover precondition keys on the package's exported `IsShellCommand` predicate.

## Requirements

### Requirement: `fab dispatch` command family

The `fab` binary SHALL expose a top-level command group `fab dispatch` with twelve subcommands — `resolve`, `start`, `open`, `ready`, `deliver`, `restart`, `status`, `wait`, `logs`, `kill`, `reap`, `clean` — always-routed through the `fab` router. Its top-level name MUST NOT collide with the `fab-kit` `LifecycleCommands` allowlist (pinned by `TestNoTopLevelCommandCollidesWithRouterAllowlist`; `dispatch` is not in the allowlist). It is a new fab-go command group registered via `dispatchCmd()` in `cmd/fab/main.go`'s `newRootCmd()`. See [distribution/kit-architecture.md](/distribution/kit-architecture.md) for its place in the fab-go command inventory.

### Requirement: The pane entry verbs are thin bindings over the `fab pane` primitives

`open`, `ready`, and `deliver` SHALL delegate their tmux mechanics to `internal/pane` — the gate classifier (`NewGate`/`Probe`/`Deliver`/`DeriveReadiness`), the creators (`OpenWindow`/`OpenSplitPane`/`OpenPlainPane`/`SplitPlacement`), liveness/kill (`PaneAlive`/`KillPane`), `Tail`, and the pointer composer (`PointerPrompt`) — the same machinery the CLI-generic `fab pane open`/`ready`/`deliver` verbs run addressed by pane id (see [pane-commands.md](/runtime/pane-commands.md)). What remains dispatch-owned is the record bookkeeping: record load/save, refuse-if-running, the mid-stage and pane occupancy guards, pane reuse bookkeeping, the stash/restore of completion signals around delivery, result-file clearing, the `delivered` marker, and the placement *policy* (`SelectMode`/`SelectPaneShape`/`SplitTarget`/`SiblingDispatchPane`). The verbs' external contract — flags, output forms (`opened …` / `delivered …`, readiness reports carrying pane+socket+snippet), and exit behavior — is unaffected by the layering.

### Requirement: POSIX-only v1 (the headless launch/signal syscalls)

The **headless** `fab dispatch start` (and `kill`) SHALL error clearly on non-POSIX platforms rather than half-working — the message names the POSIX-shell requirement (`setsid`/`timeout`). The guard is a **compile-time platform split**, not a runtime `runtime.GOOS` string check: `dispatch_posix.go` (build tag `!windows`) owns the launch/signal syscalls; `dispatch_windows.go` (build tag `windows`) provides the same signatures returning the POSIX-only error (with `Alive` conservatively `false`), so the package compiles on Windows and the error surfaces at the command layer. This mirrors the `proc_{linux,darwin}.go` / `pane_process_{linux,darwin}.go` precedent.

Pane mode's tmux mechanics (`ServerReachable`, `OpenWindow`, `OpenSplitPane`, `PaneAlive`, `KillPane`) and its placement policy (`SiblingDispatchPane`/`SplitTarget`) live in the platform-**independent** core (`internal/pane/create.go` and `internal/dispatch/pane_mode.go` respectively) for the same reason `WrapperArgv` does: they are plain tmux subprocess calls with no syscall dependency, so they compile everywhere. Pane mode is still unusable where tmux is absent, but that surfaces as `ServerReachable`'s actionable error, not as a compile-time platform split.

#### Scenario: Windows build errors instead of launching

- **GIVEN** a `GOOS=windows` build
- **WHEN** headless `fab dispatch start` is invoked
- **THEN** it returns an error naming the POSIX-shell requirement and launches nothing

### Requirement: `.fab-dispatch/{id}/` state layout

Each dispatch's state SHALL live under `.fab-dispatch/{4-char-change-id}/` at the **repository root** (`filepath.Dir(fabRoot)`), keyed by the stable 4-char change ID (not the slug, so it survives `fab change rename`). This sits alongside the `.fab-status.yaml` repo-root ephemeral-state convention (the `.fab-runtime.yaml` sibling that convention once also named is gone (ioku) — agent-state production is divested — see [runtime-agents.md](/runtime/runtime-agents.md)), and each git worktree naturally gets its own dir. **No gitignore/scaffold/migration work is required** — the scaffold `fragment-.gitignore` `.fab-*` pattern already matches `.fab-dispatch/`. The dir name is the `internal/dispatch` named constant `DirName = ".fab-dispatch"`; per-stage filenames derive from named suffix constants (no magic strings). **Both modes share the dir**, the loader, the save path, and the refuse-if-running check.

Per-stage files under `.fab-dispatch/{id}/`:

| File | Written by | Contents |
|------|-----------|----------|
| `{stage}-prompt.md` | `start` / `open` (from stdin) | the stage prompt — piped to the dispatched command's stdin (headless) or **pointed at** by the one-line prompt `deliver` types into the pane worker. Written identically in both modes; only the hand-over differs. It is also `restart`'s **input**: `restart` reads it and leaves it byte-identical, never re-writing it |
| `{stage}-continuation.md` *(convention)* | the sequencer | a rework-cycle continuation prompt for the pane-arm resume, handed over with `deliver --prompt-file`. fab neither writes nor requires it — the path is the wiring's convention (`_preamble.md` § Pane-arm continuation), the record walker ignores non-`.yaml` files, and it is removed with the rest of the dir by the two cleanup paths |
| `{stage}.yaml` | `start` / `open` (via `internal/atomicfile`), plus `deliver`'s marker flip | the `Dispatch` state struct — `spawn_cmd` (the resolved command, never the interactive-shell wrap) + `started_at`, the worker profile `cli`/`model`/`effort` gig resolved at launch (copied from the source on pane reuse), the launch `kind` (`fresh`/`restart`/`reuse`), and the history token `run` of the attempt's current run (§ Worker run history), plus the mode's identity: `pid`/`pgid`/`timeout` (headless) or `pane`/`window`/`server`/`pane_pid`/`delivered` (pane). `pane_pid` is the pane's shell pid recorded at open-time — the restart-alias liveness discriminator (§ Pane liveness is identity-checked). `window` holds the worker's `fab-{id}-{stage}` **identity string** in both pane shapes, so its meaning is *"tmux window name (new-window shape) or tmux pane title (split shape)"* — the string is identical either way, which is why it stayed one field with no schema change and no migration. See `_cli-fab-pane.md` § deliver for the meaning of `delivered`. Every mode-specific key is `omitempty`, and the mode is **derived** from which keys are present (no stored discriminator). File paths are **derived** from the dir convention, not stored |
| `{stage}.yaml.lock` | the record-lock holders (§ One per-stage record lock) | the `internal/lockfile` flock sibling of `{stage}.yaml`; empty, and covered by the `.fab-*` ignore pattern |
| `{stage}.log` | the wrapper | combined stdout+stderr of the dispatched command — **headless only** (a pane worker's output is tmux scrollback) |
| `{stage}.exit` | the wrapper | the exit code (`echo $? > ...`) — its **presence** is the "process finished" signal; **headless only** |
| `{stage}-result.yaml` | the **dispatched agent** | The YAML envelope mirrors the native block’s return and carries `stage`, `status`, and `summary`. Presence is required for `done` in both CLI modes and is the sole completion signal in pane mode. Apply adds `failed_task` and `reason` on failure. Review success adds `verdict` (`pass`\|`fail`) and `findings` (`must_fix`, `should_fix`, `nice_to_have`). A review result with `status: failure` supplies a `reason` and omits `verdict`. Hydrate can include a `reason` on failure. Ship adds `pr_url` on success or `reason` on failure. Review-pr adds `outcome` (`success`\|`failure`\|`no-reviews`) and a `reason` on `outcome: failure`. |

A completed source and a receiving stage can have separate records and result files for one pane. A receiving record copies the original worker's pane identity, including its original `window` value. `status` and `wait` derive state per stage, while `kill` and eligible `reap` act on the shared pane (§ `fab dispatch open` and § `fab dispatch reap`).

**Review result handling.** After reading a result from a `done` dispatch, the sequencer checks `status` before `verdict`. On `status: failure`, it surfaces `reason` and stops with review still `active` for retry, without a stage transition or a rework cycle. A successful result with `verdict: fail` takes the normal rework path. Review-pr’s `outcome: failure` is also read from a `done` dispatch, and `outcome: no-reviews` is a successful no-op. A dispatch state of `failed` takes the CLI adapter’s worker or infrastructure recovery path. `_preamble.md` § Dispatch-Prompt Obligations defines the result contract.

#### Scenario: a headless record's on-disk shape is unchanged by pane mode's fields

- **GIVEN** a headless dispatch
- **WHEN** `{stage}.yaml` is serialized
- **THEN** it carries `pid`/`pgid`/`spawn_cmd`/`started_at` and **none** of `pane`/`window`/`server`/`pane_pid`/`delivered`
- **AND** GIVEN a pane dispatch, the record carries `pane`/`window`/(`server` when set)/(`pane_pid` when the open-time pid read succeeded)/(`delivered` once true) and no `pid`/`pgid` — every addition is additive on disk, so no migration exists or is needed

### Requirement: `fab dispatch resolve <stage|role>` is the pure resolution query

`resolve` SHALL be the one query that tells a caller **how** to dispatch a stage. It takes no `<change>` argument, writes no `.fab-dispatch/` state and has no side effects, so it is safe at every dispatch site and outside a fab project. It asks gig once for the selector's role (a stage through the fixed map, or one of the four gig roles fab uses), runs the same pure `dispatch.SelectMode` ladder `start` and `restart` use over that answer, and prints gig's answer under `result` plus fab's `dispatch` block (absent exactly when native resolves). fab uses gig's `session`, `worker`, `review` and `quick` roles and does not use gig's `orchestrator` role; the session that sequences a pipeline is an ordinary `session`. The pipeline skills run `fab dispatch resolve <stage> -o yaml` immediately before each dispatch and branch on `dispatch:` key presence and `dispatch.rung`. `start` and `restart` take no override flags, so `resolve`'s `--cli`/`--model`/`--effort` bind the native arm only. A `start`/`restart`/`open` selection that lands on a rung it cannot launch tells the caller to re-run `fab dispatch resolve <stage> -o yaml`. The selector grammar, document shape and error cases are in [clis-and-profiles.md](/runtime/clis-and-profiles.md) § `fab dispatch resolve`.

#### Scenario: native result is queried, not launched

- **GIVEN** a `worker` answer with `can.native: true` and an aliasable model
- **WHEN** `fab dispatch resolve apply -o yaml` runs
- **THEN** the document has no `dispatch:` key, nothing is written under `.fab-dispatch/`, and the exit is 0

### Requirement: `fab dispatch start <change> <stage> [--timeout <secs>] [--headless]` is HEADLESS-ONLY

`start` SHALL launch **only the headless arm**. It runs the **shared prologue**: resolve `<change>` to its 4-char ID (via `internal/resolve` — ID / folder substring / full name), load config (for `dispatch.*` only), map the stage to its gig role and obtain one gig answer (`internal/gig` `Who`, cwd = repo root — the same resolution `fab dispatch resolve <stage> -o yaml` projects), enforce refuse-if-running, obtain the stage prompt through a **`promptSource` seam** (`start`: stdin, persisted into `{stage}-prompt.md`), and clear stale per-stage files; the tail launches the worker and persists `{stage}.yaml` before returning. The prologue SHALL NOT be duplicated across the verbs that run it — `start`, `open`, and `restart` share it via `runDispatchLaunch`.

**Pane mode's entry is `open`, not `start`**, because a pane worker is spawned and delivered to in separate steps with an agent-driven readiness gate between them — a shape a single-shot launch has nothing to map onto. `start` SHALL therefore refuse a pane landing **before any state write**, in both shapes it can arrive:

| Typed / resolved | Result |
|------------------|--------|
| `--pane` or `--server` | a refusal naming `fab dispatch open`, then `ready` and `deliver`. Both flags stay **registered but hidden** precisely so this guidance is reachable, where a removed flag would give cobra's bare `unknown flag` |
| the ladder LANDS on pane (a `dispatch.mode: pane` preference whose prerequisites hold) | an error naming the stage, the CLI, and `fab dispatch open` (plus the `--headless` force), mirroring the automatic-native redirect's shape |

The pane refusal fires **after** the descent has had its chance, which is load-bearing: a stale `$TMUX` makes the ladder pick pane, and descending to headless on the failed reachability probe is exactly what keeps an unattended `start` working there. Only a pane rung that survived validation is a genuine "you wanted a watchable worker" landing.

Output names the launched identity. Automatic success also reports `mode: <rung> (preferred)` or `mode: <rung> (descended: <reasons>)`; forced-mode output carries no automatic-selection suffix.

#### Scenario: a pane landing sends the caller to `open`

- **GIVEN** `dispatch.mode: pane`, a reachable tmux server, and a CLI with an `interactive_command`
- **WHEN** `fab dispatch start <change> <stage>` runs with a prompt on stdin
- **THEN** it exits non-zero naming `fab dispatch open`, launches nothing, and writes no record
- **AND** GIVEN `--pane` or `--server <name>` typed on `start`, it exits non-zero with the same `open` guidance

### Requirement: Explicit signals precede preference-bounded automatic descent

The launch verbs SHALL honor explicit signals first: `--pane` selects pane; `--headless` or `--timeout` selects headless; `--server` selects pane. Explicit selections are hard requirements and continue to key on whether a flag was supplied. With no explicit signal, they use `dispatch.mode`, CLI capabilities, and tmux availability. Selection starts at the configured rung, never ascends, and returns the first possible rung in pane → native → headless order. The pane-selecting signals are live only on `restart`; on `start` they raise the `open` guidance, and `open` needs none of them because pane is its premise.

`dispatch.SelectMode` is pure: it receives explicit signals, preferred mode, gig-answer capabilities, a native-availability value (capability combined with whether the resolved model has a native alias, computed by the caller), and a tmux-availability value, and performs no environment read or tmux probe. `fab dispatch resolve <stage> -o yaml` supplies environment-derived availability; start/restart supply a real reachability result before any state write.

`$TMUX` remains a cheap availability input for the pure resolver, not a reachability guarantee. The launch verbs use `ServerReachable` and re-run the ladder with tmux marked unreachable when the probe fails. An explicitly requested pane — `restart --pane`, or `open`, whose pane mode is forced — still probes and hard-errors instead of descending.

`$TMUX_PANE` is a **separate signal that does not enter this ladder at all** — it selects the pane *shape* (split vs. new window) only after pane mode has already been chosen (see § A pane worker splits the dispatching agent's window). Keeping the two decisions apart is what lets `SelectMode`'s matrix stay unchanged by the split shape.

#### Scenario: automatic selection descends without ascending

- **GIVEN** no mode flag, `dispatch.mode: pane`, unreachable tmux, and a native-capable CLI
- **WHEN** `fab dispatch start <change> <stage>` runs
- **THEN** selection descends to native and the command exits before writes with native-dispatch guidance
- **AND** if native is unavailable but the answer carries `can.run` and a `run` argv, it descends again and launches headless

#### Scenario: a model with no native alias skips native

- **GIVEN** no mode flag, `dispatch.mode: native`, built-in claude, and a stage whose resolved model is `glm-latest[1m]`
- **WHEN** `fab dispatch start <change> <stage>` runs (`restart` and the pane-validation re-descent apply the same rule)
- **THEN** native is skipped with `native unavailable: model has no native alias`, the command launches headless, and stderr prints `dispatch selection: mode: headless (descended: native unavailable: model has no native alias)`
- **AND** if the answer has no headless capability, the shared no-capability error names the model and its missing alias rather than suggesting a CLI-definition change

#### Scenario: an explicit signal always beats auto

- **GIVEN** `$TMUX` set (auto would select pane)
- **WHEN** `--headless` or `--timeout N` is supplied
- **THEN** the mode resolves to headless with no automatic-selection suffix

### Requirement: `--headless` is the explicit opt-out; `--pane` + `--headless` is a usage error

A `--headless` boolean flag SHALL exist as the explicit opt-out from auto pane selection — the escape hatch for an unattended run that happens to live inside a tmux tab. On `restart`, where both pane-selecting flags are live, `--pane` + `--headless` SHALL be a **usage error** (exit 2) enforced by cobra's `MarkFlagsMutuallyExclusive`, which fires during `ValidateFlagGroups` **before any `RunE` work**, so it structurally cannot leave partial state: nothing is launched and no dispatch record is written. `--headless` + `--timeout` SHALL **compose** (both select headless). `--pane` + `--timeout` SHALL likewise be an error on `restart`, raised in `resolveMode` before any launch or file write: `--timeout` is enforced by the headless wrapper, which pane mode never constructs, so accepting it there would advertise a bound nothing enforces. Only the **explicit** `--pane` conflicts — a bare `--timeout` is itself a headless rung of the ladder, so `--timeout` inside tmux selects headless rather than erroring. On `start` neither pairing arises: a pane flag raises the `open` guidance first.

#### Scenario: contradictory mode flags are rejected before anything happens

- **GIVEN** `fab dispatch restart <change> <stage> --pane --headless`
- **WHEN** it runs
- **THEN** it exits non-zero naming both flags, launches nothing, and writes no dispatch record

**Headless tail — detach mechanism — `SysProcAttr{Setsid:true}` on a plain `sh -c`, NOT the `setsid` binary.** The launch runs the wrapper `sh -c '${SHELL:-/bin/sh} -i -c '\''<resolved-cmd>'\'' < {stage}-prompt.md > {stage}.log 2>&1; echo $? > {stage}.exit'` (the resolved command runs under the user's interactive shell, so rc-exported env such as CLI auth tokens is present — [agent-primitives.md](/runtime/agent-primitives.md) § Fab launches CLI commands under the user's interactive shell) via `exec.Command` with `SysProcAttr{Setsid:true}` — Go's syscall attribute puts the child in a **new session/process group** so the dispatch survives the sequencer dying, with no Go supervisor process in the loop (the shell records the exit code itself, so resumability falls out: a resumed skill reattaches via `fab dispatch status` instead of re-running the stage). The recorded `pid`/`pgid` therefore track the **live worker shell**. The intake's `setsid sh -c` string described the *intent* (new session, survives sequencer death); the `SysProcAttr` attribute delivers that intent while keeping the tracked pid on the worker (see Design Decisions — an end-to-end smoke test showed the `setsid` **binary** double-forks, leaving the Go-recorded pid pointing at an immediately-exiting process and breaking liveness/refuse-if-running/kill). `WrapperArgv` is therefore always `[sh -c <script>]` with **no `setsid` prefix**. `WrapperArgv` itself applies `spawn.WithInteractiveShell` to its command slot (`internal/dispatch` imports `internal/spawn`; there is no import cycle), so the whole headless argv contract is pinned in one tested function. The `< {stage}-prompt.md` redirect is applied by the outer `sh` to the interactive shell, which execs (bash, zsh) or forks and waits on (dash) the command, so stdin reaches the CLI and the recorded exit code is the CLI's. Shell startup noise (bash's `no job control in this shell`, rc-file output) can precede the CLI's output in `{stage}.log`; the result file, not the log, is the success token.

**Timeout is enforced entirely inside the wrapper** via `timeout -s HUP N` prefixing the interactive-shell-wrapped command when `--timeout N` is given — self-contained, no Go timer, no background sweep, no daemon. The signal is SIGHUP, not `timeout`'s default SIGTERM, because interactive shells ignore SIGTERM (see Design Decisions → SIGHUP ends a worker that runs under an interactive shell). A timed-out command exits `124` (the `timeout` convention), which surfaces as `failed` via the normal exit-code path.

#### Scenario: detached launch persists tracked state

- **GIVEN** a change/stage whose gig answer carries `can.run` and a `run` argv
- **WHEN** `fab dispatch start <change> <stage>` runs with a prompt on stdin
- **THEN** the prompt is persisted, the command is launched detached in a new session/process group, and `{stage}.yaml` records the pid/pgid/spawn_cmd/started_at
- **AND** with `--timeout N`, the interactive-shell-wrapped command is prefixed with `timeout -s HUP N` inside the same `sh -c` wrapper

### Requirement: `fab dispatch open <change> <stage> [--server <name> | --reuse-pane <from-stage>]`

Both forms of `open` persist stdin to `{stage}-prompt.md` for later delivery. Fresh `open` uses the shared launch prologue — same single gig answer, same refuse-if-running check, same stale exit/result/log clearing, same stdin prompt persisted to `{stage}-prompt.md` — then composes gig's **`start`** argv (shell-quoted, env-prefixed — the same `start` line `gig who <role> --json` carries in `result.command.start`, composed by `gig.StartLine`) and opens it in a tmux **pane** whose cwd is the repo root, persisting the pane's **pane ID**, the `fab-{id}-{stage}` identity string, and the tmux socket label in `{stage}.yaml`. The composed command carries **no prompt argument** and reaches tmux wrapped in the user's interactive shell (`${SHELL:-/bin/sh} -i -c '<cmd>'`, applied once by `launchPane` before its shape branch — [agent-primitives.md](/runtime/agent-primitives.md) § Fab launches CLI commands under the user's interactive shell): `deliver` hands the worker its prompt afterwards, which is what decouples pane capability from whether a CLI tool accepts a positional initial prompt. (WHERE the pane opens — split into the dispatching agent's own window, or a new window — is a second decision; see § A pane worker splits the dispatching agent's window.) Shell expansions the composed command carries (e.g. `$(basename "$(pwd)")` in the built-in claude `start` argv) expand at invocation inside the new pane's interactive shell, after its rc files load — the `_cli-agents.md` § Spawn Composition contract. The **pane ID**, not the identity string, is the recorded identity: it is server-global, stable for the pane's lifetime, and exempt from tmux's target-grammar prefix/glob resolution, so liveness probes and kills are exact where a name-based target could resolve to a window with a matching name. `-P -F '#{pane_id}'` on the creating verb prints it, avoiding a follow-up lookup that could race a fast-exiting worker. `open` also records the pane's shell pid (`#{pane_pid}`) as `pane_pid` in the record — the liveness discriminator against the restart-alias hole (§ Pane liveness is identity-checked); a failed pid read warns on stderr, leaves the key absent, and never fails the launch.

Fresh `open` selects pane mode explicitly. It requires reachable tmux and a gig answer with a `start` command. A missing prerequisite fails the fresh launch before state is written. The missing-command error names the stage, role, and CLI and points to `gig clis show <cli>`.

`--server <name>` / `-L <name>` targets a tmux socket (`tmux -L <name>`), mirroring the `fab pane` family's persistent flag, and is persisted so `status`/`kill`/`ready`/`deliver` reach the same server without re-supplying it. Naming a socket also keeps the **new-window** shape, since the caller's own `$TMUX_PANE` id is meaningless on another server.

Fresh-open output is `opened <id>/<stage> (pane %N, split, title fab-<id>-<stage>)` or `opened <id>/<stage> (pane %N, window fab-<id>-<stage>)`.

**Pane reuse.** `--reuse-pane <from-stage>` reads stdin before checking the source and target dispatch state. It requires a source pane record in the same change with a result file. The source must carry a `pane_pid`, and tmux must report the requested pane with `pane_dead=0` and a readable PID that matches. A `remain-on-exit` pane with a dead process, an aliased pane, and an absent or unreadable PID each cause refusal. The pure `internal/dispatch.DecideReuse` also refuses a missing, headless, or unfinished source, a running target, or another running stage of the same change occupying that pane on the same socket (§ `deliver` and `ready`). Source and target must be distinct known stages, and combining `--reuse-pane` with `--server` is a usage error. A refusal leaves the target attempt and its prompt intact and points to plain `fab dispatch open <change> <stage>`.

On success the target record copies `pane`, `window`, `server`, `pane_pid`, and `spawn_cmd` from the source, with a fresh `started_at` and `delivered` unset. The target prompt replaces any prior prompt, and the prior target's exit, result, and log are cleared. Reuse skips gig and the launch ladder, creates no pane or window, and prints `opened <id>/<stage> (pane %N, reusing <id>/<from-stage>)`.

**Publication and recovery.** Reuse moves prior target files, including the record and prompt, by rename into a deterministic backup directory under `.fab-dispatch/{id}/`. A publication failure restores those files by rename. A retry with `--reuse-pane` recovers an interrupted publication for the target before dispatch eligibility checks. It discards any partial replacement and restores the prior files, with the record restored after its completion signals. Successful publication retires the backup directory by rename before cleanup.

#### Scenario: pane launch persists pane identity and no pointer

- **GIVEN** a change/stage whose gig answer carries a `start` argv, and a reachable tmux server
- **WHEN** `fab dispatch open <change> <stage>` runs with a prompt on stdin
- **THEN** a tmux pane runs the composed interactive command under the interactive-shell wrap (no trailing pointer argument), `{stage}.yaml` records `pane`/`window`/(`server`)/`spawn_cmd`/`started_at` with `delivered` unset, `{stage}-prompt.md` holds the stdin bytes, and no `{stage}.exit` wrapper is involved

#### Scenario: two stage records share one live pane

- **GIVEN** a completed apply dispatch with a verified live pane
- **WHEN** `fab dispatch open <change> hydrate --reuse-pane apply` prepares hydrate
- **THEN** apply still reads `done`, hydrate reads `running`, and `fab dispatch deliver <change> hydrate` uses the persisted hydrate prompt
- **AND** when the hydrate result appears, the hydrate record reads `done` independently of the apply record

### Requirement: `fab dispatch ready <change> <stage>` is a mechanical probe gated on agent takeover

`ready` SHALL answer one question about an opened pane — *can it accept typed input right now?* — and report exactly one of `ready`, `booting`, or `parked`, derived from the pane's foreground command plus a mechanical classification: never from `@rk_pane_agent_state` directly, never from a pattern table of known dialogs. Before any keystroke the probe reads the pane's foreground command (`tmux display-message -p -t <pane> '#{pane_current_command}'`): while its basename is a known shell — for the supported unwrapped pane shape, the CLI binary has not taken the tty — it reports `booting` and types **nothing**, because a shell holds the pty in cooked mode, where the tty echoes typed characters by itself, so the sentinel would echo for a reason that has nothing to do with an agent being ready. This takeover precondition runs fab-side ahead of BOTH classification arms — rk's await deliberately classifies a cooked-shell echo as ready, the exact false-ready this guard closes — and rk is never invoked while it holds. Past the precondition, the classification runs in two arms. The **rk arm** (preferred): when a sentinel-capable run-kit is on PATH — capability probed from the binary, `rk mux await --help` mentioning `parked`, cached at most once per process, never a version compare — the probe runs `rk mux await --ready <pane> [-L <server>] --timeout <bounded internal constant>` and maps the report word: `ready` (state-present or sentinel echo) → `ready`; `parked` → `parked`; timeout `running` → `booting`; `gone` → the dead-pane error, not a classification. Any unexpected rk outcome (non-zero exit, unparsable report) fails OPEN to the raw arm for the same probe with at most one stderr warning per process; a classified rk outcome is an answer and is never re-classified. The **raw-tmux arm** (rk absent, not sentinel-capable, or failed unexpectedly) is fab's own classifier: it sends the sentinel with `send-keys -l` (never submitted), takes the captures, clears the sentinel with `C-u` whether or not it echoed, and presses no other key.

The direct foreground-command precondition is scoped to the panes created by `fab dispatch open` and `fab pane open`, which run the CLI under the interactive-shell wrap with no shell fallback: once the CLI starts it is the pane's foreground command, and while the rc files load the foreground reads as the shell, so `booting` covers rc-loading time. The gate stays text-free — it carries no login-wall matching. One caveat: an rc that runs an external command in the foreground (`keychain`, a bare `sleep`) makes that command the pane's foreground for its duration, which satisfies the takeover precondition before the agent has started (backlog [ow43]). On Linux, an rk-composed interactive spawn keeps its non-interactive wrapper shell as the foreground process-group leader while its live agent child runs, so `fab pane ready` reports `booting` for that shape. Operator sends (HexoKit's) do not use this gate: they ride run-kit's agent-state gate. Wrapped-pane readiness is a backlog candidate outside the current gate contract. (260902-ssyf-operator-liveness-process-tree)

| Report | Condition |
|--------|-----------|
| `ready` | the pane accepts typed input — rk's state-present fast path or sentinel echo on the delegated arm, or the echoed sentinel on the raw arm |
| `booting` | the pane's foreground command is still a shell (the CLI has not taken the tty — no keystroke is sent on this path, and rk is never invoked), rk's bounded await timed out (`running`), or no echo and the screen is blank or **changed** between two captures spaced by an internal stability delay — a TUI still painting itself |
| `parked` | no echo on a **stable, non-blank** screen — a dialog, survey, login wall, or wedged process is holding the input |

On the raw-tmux arm the post-takeover classification is the pure `DeriveReadiness(echoed, first, second)`, matching the package's `SelectMode`/`DerivePaneState` precedent — the foreground-command precondition sits in front of it rather than inside its table; the blank-screen case precedes the difference check because two identical *empty* captures are stable by the letter of the rule while meaning the opposite of parked. **Both stability captures are taken BEFORE the sentinel is cleared**: `C-u` is itself a keystroke, and a TUI that repaints its input line in response would make every straddling capture pair differ, so a genuinely parked pane would read `booting` forever.

Every non-`ready` report SHALL carry the pane ID, the record's socket when non-empty, and a trailing capture snippet — fab's OWN capture on both arms (rk's stderr formatting is not contract) — everything a judgment round needs to answer the wall with `tmux [-L <server>] send-keys` without a second lookup. The snippet is the last 20 lines counted **after** the pane's trailing blank padding is dropped, so a dialog drawn near the top of a tall pane is what a reader sees; an empty snippet prints no header at all.

All three classifications exit **0** — the report string is the sole discriminator, the `fab dispatch wait` precedent. Non-zero is reserved for real errors: no record, a headless record, a dead pane, an addressed mid-stage worker or a pane occupied by another running stage (§ `deliver` and `ready`), or a tmux failure. The probe is idempotent and safe to re-run (Constitution III).

#### Scenario: the three classifications

- **GIVEN** a live pane whose TUI accepts input
- **WHEN** `fab dispatch ready <change> <stage>` runs
- **THEN** stdout is exactly `ready` (rk's state-present or sentinel-echo report on the delegated arm; the echoed sentinel, cleared with `C-u`, on the raw arm)
- **AND** GIVEN a pane parked at a trust dialog that swallows the sentinel on a stable screen, the report is `parked` followed by `pane:`, an optional `server:`, and the snippet
- **AND** GIVEN a pane whose screen is still changing between the two captures (or rk's bounded await timing out), the report is `booting`
- **AND** GIVEN a pane whose foreground command is still a shell, the report is `booting` with the snippet and no keystroke was sent — regardless of what an echo would have shown

### Requirement: `fab dispatch deliver <change> <stage> [--prompt-file <path>]` is the sole, verified delivery

`deliver` SHALL be the **only** mechanism that hands a pane worker its prompt — for initial dispatch, rework-cycle continuation, and handoff to a reused pane — and SHALL verify every step that could silently do nothing. Per attempt: an internal readiness probe → `C-u` → capture the cleared baseline → type the one-line pointer literally → **capture-verify that the pointer newly echoed** → `Enter` → **confirm the screen advanced**. Every keystroke rides `internal/pane`'s shared send seam, whose pre-send pane-mode guard cancels copy-mode (or any tmux mode) a human left the pane in before typing — see [pane-commands.md](/runtime/pane-commands.md) § Shared Pane Package. A failed check costs one attempt; there is exactly **one retry** (reported as a `warning: delivery attempt 1 failed (…); retrying` on stderr even when the retry succeeds), and a second failure exits non-zero with the pane's last lines on stderr. A pane that failed verification twice needs eyes, not a loop.

Two properties of the echo check are load-bearing:

- **The baseline is captured after the attempt's OWN `C-u`**, not from the preceding probe. A pointer typed but never submitted is exactly what a busy-check failure leaves on the input line, so baselining against the probe capture would compare one occurrence against one, report `did not echo`, and kill the retry for the very failure class it exists to recover.
- **Echo counting ignores whitespace AND box-drawing runes** (`countWrapped`, which drops U+2500–U+257F alongside every whitespace rune), because tmux hard-wraps a pane's visible lines at the pane width, so a pointer longer than a narrow pane arrives split across lines — and *what* lands between the halves depends on how the TUI frames its input line. Both shapes are probed live: a **borderless** box inserts nothing but whitespace (claude at 50 and at 30 columns, narrow enough to wrap mid-word, and agy at 50 columns, all drawing the box as horizontal rules), while a **side-bordered** box interleaves its own frame — kimi 0.34.0 draws `│` down both sides of its input box, so a wrap lands `││` between the halves (probed 2026-08-10). Dropping both classes from both sides is what keeps the check wrap-independent without knowing the pane's width *or* its frame style. The drop is range-scoped rather than a broader "ignore non-alphanumerics" normalization: a `ReadySentinel` and a prompt-file pointer line never legitimately contain frame runes, so removing them cannot mask a genuine mismatch, and the failure mode of a wrong answer remains a loud double failure into the gate's escalation, never a false success.

With no flag the pointer names `{stage}-prompt.md`; **`--prompt-file <path>` points it at a continuation prompt instead** for same-stage rework. A receiving stage after `open --reuse-pane` uses its own persisted prompt by default. See [Worker continuation](/pipeline/execution-skills.md#shared-pipeline-bracket-_pipelinemd). A missing prompt file, either spelling, is a refusal before any keystroke: a pointer at a file that is not there would type cleanly, verify cleanly, and leave the worker reading nothing.

**The previous attempt's `{stage}-result.yaml` and `{stage}.exit` are taken out of the way before the first send, and restored if no attempt verifies.** Clearing them is what makes a continuation read `running` again instead of letting the next `wait` return immediately on the last cycle's result; restoring them is what keeps a failed continuation recoverable — a record left at `delivered: true` with no result derives `running`, which both `deliver` (below) and `open` (refuse-if-running) reject, so the pane-arm resume's mandatory fresh-dispatch fallback would need an undocumented `kill` to be executable at all. A partial stash failure returns the entries already removed so the same restore path covers it.

**The record is published before the first keystroke.** `deliver` saves the record with the new run's `run` token and `delivered` unset before typing, then sets `delivered: true` immediately before pressing Enter (after the pointer echo verifies), so no reader ever sees submitted input on an undelivered record. A delivery that never verifies restores the prior record — token and marker — together with the stashed result/exit. After verification `deliver` appends the run's `start` event and reconciles a result that already arrived during verification (§ Worker run history). See `_cli-fab-pane.md` § deliver for the marker's meaning and `_preamble.md` § CLI-Adapter Dispatch for the existing-record check.

#### Scenario: a verified delivery flips the marker

- **GIVEN** a pane opened by `open` with `delivered` unset
- **WHEN** `deliver` runs, the pointer echoes, and the screen advances after Enter
- **THEN** the record records `delivered: true` and stdout is `delivered <id>/<stage> (pane %N, prompt <repo-relative-path>)`
- **AND** GIVEN the pointer does not echo on the first attempt but the retry verifies, delivery succeeds with the retry warning on stderr
- **AND** GIVEN both attempts fail, it exits non-zero with the capture snippet, preserves the recorded `delivered` value, and restores the stashed result/exit files

#### Scenario: a side-bordered input box does not defeat the echo check

- **GIVEN** a pane whose TUI frames its input box with vertical rules, so a wrapped pointer arrives in the capture with `││` interleaved between the halves
- **WHEN** the echo is counted — for `deliver`'s pointer or for the raw arm of `ready`'s sentinel, which share `countWrapped`
- **THEN** the occurrence is found, exactly as for a borderless box that inserts whitespace alone
- **AND** GIVEN a capture whose ordinary ASCII punctuation differs from the needle's, the drop being range-scoped keeps that punctuation in the comparison, so it yields no false match

### Requirement: `deliver` and `ready` refuse mid-stage input

Both mechanical senders SHALL refuse when the record is headless (naming `fab dispatch start`), when the pane is dead or restart-aliased (identity-checked liveness — naming `fab dispatch restart`, so no sentinel or pointer is ever typed into an impostor pane), and when the record is `delivered: true` **and** no result file is present — a worker executing its stage. That last refusal is the **code-level expression of the contract's no-input-injection rule**: the readiness gate may type into a pre-delivery pane (see `_preamble.md` § The pane readiness gate). A completed record can receive a continuation when its pane is free.

Both verbs also refuse before typing if another record for the same change names the same pane and socket and derives `running`. The refusal names the occupying stage and preserves the addressed record's result. Reuse applies the same occupancy check to the source pane. The check skips siblings with result files and skips an unparsable sibling with a stderr warning, so an unrelated malformed record does not block a fresh fallback's `ready` or `deliver`.

#### Scenario: a mid-stage worker's keyboard is unreachable

- **GIVEN** a pane dispatch that has been delivered and whose result file is absent (state `running`)
- **WHEN** `deliver` or `ready` runs
- **THEN** it exits non-zero naming the mid-stage worker and sends nothing
- **AND** GIVEN the same dispatch after its result file appears (state `done`), `deliver … --prompt-file <continuation>` proceeds

#### Scenario: a completed source cannot receive input while hydrate occupies its pane

- **GIVEN** apply has a result and hydrate is running in the shared pane
- **WHEN** `ready` or `deliver` addresses apply
- **THEN** it refuses before any keystroke, names hydrate as the occupant, and leaves the apply result in place

### Requirement: A pane worker splits the dispatching agent's window; a new window is the fallback

**WHERE** the worker pane opens SHALL be a second decision, independent of the mode ladder and made only after pane mode is chosen. It SHALL be resolved by the **pure** `dispatch.SelectPaneShape(paneMode, serverSet, tmuxPane)` — no environment reads, no tmux probe, no I/O, matching `SelectMode`/`DerivePaneState`'s shape in the package — with both env reads (`$TMUX`, `$TMUX_PANE`) performed in the cobra layer and passed down:

| # | Condition | Shape | tmux call | Identity carried by |
|---|-----------|-------|-----------|---------------------|
| 1 | `$TMUX_PANE` non-empty **and** no `--server` | **split** — a pane inside the **dispatching agent's own window** | `tmux split-window {-h -l <n>%\|-v} -t <target> -P -F '#{pane_id}' -c <repo-root> "<resolved-cmd>"`, then `tmux select-pane -t <new-pane> -T fab-{id}-{stage}` | the tmux **pane title** |
| 2 | `--server <name>` supplied | **new window** | `tmux -L <name> new-window -n fab-{id}-{stage} -P -F '#{pane_id}' -c <repo-root> "<resolved-cmd>"` | the tmux **window name** |
| 3 | `$TMUX_PANE` empty | **new window** | `tmux new-window -n fab-{id}-{stage} -P -F '#{pane_id}' -c <repo-root> "<resolved-cmd>"` | the tmux **window name** |

The shell-command argument is gig's quoted `start` line **alone**, wrapped in the user's interactive shell (`spawn.WithInteractiveShell`, applied once before the shape branch so the split, window, and below-floor manual-window creators all receive it) — nothing else is appended to it (§ Prompt delivery is post-spawn, verified, and send-keys-only). Dispatch pane workers deliberately do **not** carry the interactive spawn's `; exec "$SHELL"` shell fallback (see [agent-primitives.md](/runtime/agent-primitives.md) § Spawn composition): the pane mode's `running`/`done`/`orphaned` subset and `dispatch.reap_done` treat pane death as the worker's terminal event, so a surviving fallback shell would read as a live worker.

This realizes the **two-tier tmux hierarchy**: an **operator** opens worktree agents as tmux **windows** (that path is untouched), and each **worktree agent**'s stage workers appear as **panes beside it** — so a stage worker does not consume a window in the operator's (and run-kit's) window list. `--server` may name a socket other than the one the caller's pane lives on, where the caller's `$TMUX_PANE` id is meaningless (pane ids are server-global, not global); an empty `$TMUX_PANE` means the dispatcher — a headless sequencer calling `open` — has no pane of its own to split.

**The identity string is shape-independent.** `WindowName(id, stage)` composes the same `fab-{id}-{stage}` string for both shapes and it is stored in the record's same `window` field, so there is **no schema change and no migration**. In the split shape it rides the **pane title** (`select-pane -T`), because a split pane has no window name of its own — its window is the dispatcher's. A **failed title set is non-fatal** (a stderr warning at most): the worker is already running and its pane ID — the real identity — is already in hand, so refusing the dispatch over a cosmetic label would be strictly worse.

**Everything downstream is pane-ID keyed and therefore shape-blind.** `PaneAlive`, `KillPane`, `fab pane capture`, refuse-if-running, and `DerivePaneState` all target the pane ID and needed **no change**. Killing a split worker's pane leaves the dispatching agent's window — and any sibling worker — intact, by plain tmux `kill-pane` semantics.

`restart` inherits the whole decision from the shared launch path (`resolveMode` resolves mode *and* shape), so it needs no restart-specific branch: a restart issued from inside a tmux pane splits that pane's window even when the prior attempt had opened a window.

#### Scenario: a dispatching agent's worker lands in its own window

- **GIVEN** a dispatching process whose `$TMUX_PANE` names a live pane, and no `--server`
- **WHEN** `fab dispatch open <change> <stage>` runs
- **THEN** the worker's pane shares the dispatcher's `#{window_id}`, no new window is created, the pane's title is `fab-{id}-{stage}`, and the report reads `pane %N, split, title fab-{id}-{stage}`

#### Scenario: `--server` and an absent `$TMUX_PANE` keep the new-window shape

- **GIVEN** either `--server <name>` supplied (whatever `$TMUX_PANE` holds) or an empty `$TMUX_PANE`
- **WHEN** a pane dispatch runs
- **THEN** a tmux **window** named `fab-{id}-{stage}` is created and the report reads `pane %N, window fab-{id}-{stage}` — byte-identical to before the split shape existed

#### Scenario: killing a split worker leaves the dispatcher's window intact

- **GIVEN** a split worker pane in the dispatching agent's window
- **WHEN** `fab dispatch kill <change> <stage>` runs
- **THEN** only that pane dies; the dispatcher's pane, its window, and any sibling worker pane all survive, and the dispatch reads `orphaned`

### Requirement: Split placement is a record-keyed stacked column, carved once at `dispatch.column_width`

**Sibling detection SHALL key on dispatch RECORDS, never on pane titles.** The pane launch collects the `pane:` field of every `.fab-dispatch/*/{stage}.yaml` record in the checkout whose `server:` **equals the socket being probed**, intersects that set with `tmux list-panes -t "$TMUX_PANE" -F '#{pane_id}'` (a `-t` pane target resolves to that pane's window), and keeps the **last** pane present in both — list-panes order is pane-index order, so the last match is the newest worker. A pane ID is the correct identity for the same reason `status`/`kill`/`capture` key on it: it is server-global and stable for the pane's lifetime. A pane **title** is not — a harness running inside the worker pane rewrites it via terminal escapes within seconds of spawn — so titles are **set** at spawn for identification only, and **no code path reads `#{pane_title}` for placement**. `{stage}-result.yaml` is not a record, and records with an empty `pane:` (every headless dispatch) contribute nothing.

The **server filter is exact equality**, because a pane ID is per-**socket** rather than global: a `%17` recorded by a `--server work` dispatch names a different pane from the `%17` on the default socket, so an unfiltered set could stack a worker onto an unrelated pane. Default-socket dispatches record `server: ""` and are matched by a default-socket probe under that same equality test — no special case. Enumeration scope is **every** record dir in the checkout, not only the active change's, since nothing stops one window from hosting two changes' workers; over-collecting is safe because the intersection with one window's live pane list **is** the liveness *and* same-window filter — a dead pane, or a live pane in another window, simply never matches, so no separate `PaneAlive` probe or window lookup is needed.

**The column invariant.** The first worker splits the dispatcher's own pane `-h`, **carving** the Left/Right column at `dispatch.column_width` percent (default 45, so the agent the user is watching keeps the rest); every later worker splits the last live recorded worker `-v`, stacking **inside** that column, unsized. Only the carving split is ever sized — sizing a stacking split would fight the user's own resizes within the column. fab issues **no `select-layout`**, never rearranges user-made panes, and never re-touches the vertical Left/Right separator once carved. This is a **creation-time rule, not an enforcement loop**: an already-mangled window is left alone until its panes die.

**The geometry floor gates the split.** tmux sizes a window to its most recent viewing client (`window-size latest`), so a viewer-shrunk window (a phone attachment) can make a `column_width` percent of it a pane no agent TUI can run in — tmux happily grants the split, and the worker dead-ends there (its composer reflows until the readiness sentinel wraps, and `rk mux await --ready` reads `parked`). Before the split is executed, the launch SHALL probe the geometry of the split target's window — one `tmux display-message -p -t <target> -F '#{window_width} #{window_height} #{pane_width} #{pane_height}'` (`pane.ProbeGeometry`, riding the shared `RunCmd`/`WithServer` helpers) — and price the planned worker pane via the **pure** `dispatch.SplitBelowFloor(placement, geometry, columnWidth, minCols, minRows)`:

| Planned split | Worker width | Worker height |
|---------------|--------------|---------------|
| **carve** (`-h` off the dispatcher) | `window_width × column_width / 100` | `window_height` |
| **stack** (`-v` under a sibling) | the sibling pane's width (the existing column) | the sibling pane's height **halved** (tmux even-splits an unsized `-v`) |

A pane below **either** floor (`dispatch.min_cols` / `dispatch.min_rows`, defaults **50 cols × 18 rows**, scope `both`; a dimension exactly at the floor passes) demotes the launch to a **manually-sized detached window** — `pane.OpenManualWindow`, which runs `new-window -d` printing both ids, then `set-option -w window-size manual` and `resize-window -x 200 -y 50` (the **ManualWindowCols/ManualWindowRows constants** — config would be speculative surface; the floor pair is the policy knob). The demotion warns on stderr naming the measured window, the requested placement, the failing dimension, and the action: `warning: window 100x16 too narrow for a 45% column (45 cols < 50): opening worker in its own window` (height-limited variants read `too short … (N rows < M)`; the stacked variants say `a stacked split`). Sizing follow-up failures after a successful `new-window` are non-fatal warnings, and the report keeps the window form (`pane %N, window fab-{id}-{stage}`) — downstream is shape-blind. Both probe failure and unparseable geometry are **fail-open**: the launch proceeds with today's split byte-for-byte, warning-free, and never demotes on unmeasured evidence. When the floor passes, the split argv sequence — sibling stack, sized carve, unsized retry — is byte-for-byte unchanged.

The apply pane stays available through hydrate (§ `fab dispatch reap`). When a fresh review pane stacks under it, the split is priced at half the apply pane's height. At the default floor that requires **36 rows** in the apply pane. A smaller stack opens in a manually sized window. Hydrate reusing the apply pane performs no split.

The decision is a `pane.SplitPlacement{Target, Direction, SizePercent}` returned by `SplitTarget(server, dispatcherPane, repoRoot, columnWidth)`, whose pure halves — `lastRecordedPane` (the intersection), `splitPlacement` (the decision) — plus `internal/pane`'s `splitArgs` (the argv renderer) are table-testable without a tmux server or a record tree, matching `SelectMode`/`DerivePaneState`'s shape in the package. The width is read from config in the cobra layer (`cfg.GetDispatchColumnWidth()`; see [_shared/configuration.md](/_shared/configuration.md) § `dispatch`) and rides the placement, so the "size the carve, never a stack" rule exists in exactly one place.

`SplitTarget` is `internal/dispatch`'s whole exported placement surface — the decision returns `internal/pane`'s exported `SplitPlacement`, whose tmux flags (`splitRight`/`splitBelow`/`sizeFlag`) and argv composer (`splitArgs`) stay package-scope in `internal/pane`, as does the sibling probe in `internal/dispatch`. The cobra layer reads a placement only through `SplitPlacement.Describe()` — the stacked-column wording its degraded-probe warning prints — so no caller handles a raw `-h`/`-v`.

**Placement is cosmetic, so every failure degrades warn-only** and never fails a dispatch that would otherwise launch. Each warning names both what failed and where the worker actually landed (`worker-column placement probe failed (…); carving a new worker column off pane %N` / `… stacking the worker under pane %N`):

| Failure | Outcome |
|---------|---------|
| `tmux list-panes` fails | no window to intersect ⇒ the **sized** carve off the dispatcher (a fallback column that halved the dispatcher would reintroduce the squeeze the width exists to prevent) |
| an unreadable dispatch dir / corrupt `{stage}.yaml` | the records that **did** read are kept, so a partial failure still stacks when a live sibling is among them — an unread record can only fail to *find* a sibling, never invent one |
| an absent `.fab-dispatch/` tree | the ordinary first-dispatch case, **not** a failure: empty set, no warning |
| tmux rejects `-l <n>%` (every tmux before 3.1, or a window too narrow) | the identical split is retried **unsized**; the first failure becomes the warning |
| `select-pane -T` fails | non-fatal, as for the new-window shape's label |

One consequence is deliberate: when the **dispatcher is itself a pane worker** (a stage worker dispatching a stage of its own), its own pane is in the record set, so it can be its own sibling and the new worker stacks under it rather than carving a second column. That is the wanted outcome — the dispatcher already lives in a worker column — and it is self-limiting, since the next dispatch finds the child below it and stacks under that.

`restart` reaches this placement through the shared launch path with no restart-specific branch, so a relaunched worker stacks in the right column exactly as a fresh `start` would.

#### Scenario: a clobbered pane title does not misplace the next worker

- **GIVEN** a live worker pane recorded in `.fab-dispatch/abcd/apply.yaml` whose pane **title has been rewritten** by the harness running inside it
- **WHEN** a second pane dispatch starts from the same dispatcher pane
- **THEN** the probe still finds that worker, the new pane splits it `-v` (not the dispatcher), and all three panes share one window
- **AND** GIVEN a recorded pane that is dead, or live in another window, or recorded against a different `server:`, it never matches and the dispatch carves a fresh sized column instead

#### Scenario: the carving split is sized and the stacking split is not

- **GIVEN** `dispatch.column_width` resolving to 45
- **WHEN** the first pane worker of a window is dispatched
- **THEN** the split argv carries `-h -l 45%` and the dispatcher keeps ~55% of the window width
- **AND** GIVEN a second worker stacking under it, that argv carries `-v` and no `-l`
- **AND** GIVEN a tmux that rejects the size, the split is retried unsized, the worker still launches, and stderr carries the one-line warning

#### Scenario: a below-floor split demotes to a manually-sized window

- **GIVEN** a dispatcher in a viewer-shrunk 100x16 window, `dispatch.column_width` 45, floor 50x18
- **WHEN** `fab dispatch open <change> <stage>` launches a pane worker
- **THEN** no split occurs: the worker opens in its own detached window with `window-size manual` resized to 200x50, stderr carries `warning: window 100x16 too narrow for a 45% column (45 cols < 50): opening worker in its own window`, and the record carries the new pane's ID exactly as the window shape always has
- **AND** GIVEN a geometry probe that fails or returns unparseable output, the sized split runs exactly as without the floor — no demotion, no warning, no dispatch failure

### Requirement: Prompt delivery is post-spawn, verified, and send-keys-only in pane mode

In **both** modes the full stage prompt arrives on **stdin** and is persisted to `{stage}-prompt.md`. Headless mode pipes that file into the dispatched command's stdin at launch; pane mode SHALL hand the worker a **one-line pointer** naming the repo-relative prompt path (`pane.PointerPrompt` — *"Read <path> and execute it."*), **typed into the pane by `deliver` after the fresh-launch gate or as verified delivery to a reused pane**. No code path appends a prompt argument to `interactive_command`. The prompt **content** is composed identically for every adapter — nothing about the block prompt is written differently for pane mode; only the hand-over differs.

The pointer is rendered **repo-relative** (a path outside the repo root, or an unresolvable root, falls back to the path as given, which still reads correctly from the pane's cwd), so the typed line stays short and portable across worktrees. It is typed **literally** through `send-keys -l`, so no shell escaping applies to it: it is never a word in a shell command. The resolved `interactive_command` carries no prompt argument and is quoted whole into the interactive-shell wrap: its shell expansions are deliberate and must expand inside the new pane's interactive shell (the pass-through philosophy — the command's own quoting is the resolver's/user's concern; fab never validates or rewrites it), and `shellQuote` remains in use for the headless `sh -c` wrapper's paths.

#### Scenario: a multi-thousand-token prompt reaches an interactive worker

- **GIVEN** a full stage prompt on stdin
- **WHEN** `fab dispatch open <change> <stage>` runs and `fab dispatch deliver <change> <stage>` follows
- **THEN** the full prompt lands in `{stage}-prompt.md`, the pane's command carries no prompt at all, and the worker receives only the typed one-line pointer to that path, readable from its cwd (the repo root)

### Requirement: Pane prerequisites hard-error when explicit and trigger re-descent when automatic

Fresh pane launches require a reachable tmux server and a non-empty gig `start` argv. Fresh `open` and explicit `restart --pane`/`--server` fail before writing state if either prerequisite is missing. Automatic selection instead records the failed pane reason and continues down the same ladder: `pane unavailable: no tmux`, `pane unavailable: tmux unreachable`, or `pane unavailable: no interactive_command` (the reason string keeps this spelling; it means an empty `start` argv). A gig CLI definition may omit `start`.

The first possible lower rung wins. A native-capable CLI therefore redirects to native before any write; a non-native answer with a `run` argv and `can.run` launches headless. If neither lower rung is available, the launch verbs return the shared no-reachable-capability error. Command composition occurs only after final selection, so each rung reads only its own capability field.

Reachability is established by `tmux [-L <server>] list-sessions` via `ServerReachable`, not inferred solely from `$TMUX`. Headless and native selections perform no tmux launch work. Native is skipped for two causes: `native unavailable` (the answer's `can.native` is false) and `native unavailable: model has no native alias`.

#### Scenario: unreachable tmux leaves no trace under `open`

- **GIVEN** no reachable tmux server (or an unreachable `--server` socket)
- **WHEN** `fab dispatch open <change> <stage>` runs
- **THEN** it exits non-zero naming tmux reachability and the `--server` option, and creates no `{stage}.yaml`

#### Scenario: a stale `$TMUX` re-runs the ladder

- **GIVEN** `$TMUX` set to a dead socket, no mode flag, and `dispatch.mode: pane`
- **WHEN** `fab dispatch restart <change> <stage>` runs
- **THEN** pane is marked unreachable and selection continues to native or headless according to the CLI's lower capabilities

### Requirement: Each selected rung consumes only its own capability

A fresh pane launch composes only gig's `start` argv; native uses only `can.native`; headless composes only gig's `run` argv with prompt delivery chosen by the answer's `prompt` mode (`stdin`: the wrapper redirects the prompt file into stdin; `argument`: append `"$(cat)"`; `flag:<n>`: append `<n> "$(cat)"`). Automatic descent skips unavailable rungs rather than substituting fields. Explicit pane/headless errors name the stage, its gig role, the CLI and the missing slot, and point at `gig clis show <cli>`; the no-capability error names the same gig definition rather than `clis.<cli>` config keys. Automatic selection with no reachable rung returns one actionable error and writes nothing.

#### Scenario: an interactive-command-only CLI opens a pane and errors without it

- **GIVEN** a role whose gig answer carries a `start` argv but no `run` argv
- **WHEN** `fab dispatch open <change> <stage>` runs with a reachable tmux server
- **THEN** the pane opens on the quoted `start` line
- **AND** GIVEN the same role, explicit `--headless` errors naming the missing `run` slot and `gig clis show <cli>`
- **AND** GIVEN an answer with no `start` argv, fresh `open` errors while automatic selection continues to the next lower capability

### Requirement: Refuse-if-running + last-attempt-only concurrency

Every launch verb — `start`, `open`, and `restart` — SHALL refuse if a dispatch for the exact `(change, stage)` pair is already `running`: reporting the live identity (`pid N` or `pane %N`), directing to `fab dispatch kill`, and leaving the running dispatch untouched (they run one shared check, so they cannot diverge). The check SHALL apply the **prior record's own mode's finished signal** — the *same* signal `status` derives that mode's state from, so a launch verb and `status` can never disagree about whether an attempt is still going:

| Prior record's mode | Still running when | Finished when |
|---|---|---|
| headless | `{stage}.exit` absent **and** pid alive | `{stage}.exit` present (the shell recorded a code) |
| pane | `{stage}-result.yaml` absent **and** pane alive (identity-checked) | `{stage}-result.yaml` present — **result presence wins over pane liveness** |

The pane row's "pane alive" is the identity-checked `paneWorkerAlive` (§ Pane liveness is identity-checked): a restart-aliased prior pane — the ID exists but its shell pid is not the recorded one — is NOT the worker, so the attempt is not running and a fresh launch overwrites it rather than refusing against an impostor.

The pane row's result-presence precedence mirrors `DerivePaneState` and is load-bearing: an interactive worker never exits on task completion, it sits at its prompt, so a liveness-only refusal would fire forever after a successful pane run and make a `done` attempt permanently un-overwritable — `status` reporting `done` while the launch verb insisted it was still running.

A launch verb over a **completed** prior attempt (done / failed / orphaned) SHALL overwrite its files — the dispatch files are **last-attempt-only** (it first closes the prior attempt's open history run with its observed terminal state and artifact timestamp, then removes the stale exit/result/log and re-saves `{stage}.yaml`); per-run history lives only in `.history.jsonl` (§ Worker run history), and the new attempt MAY use either mode regardless of the prior one's. Refuse-if-running checks the exact `(change, stage)` pair. Pane reuse and the input verbs also check for a running stage occupying the shared pane.

#### Scenario: refuses a live dispatch, overwrites a completed one

- **GIVEN** a `(change, stage)` dispatch whose pid is alive and `{stage}.exit` is absent
- **WHEN** `fab dispatch start` runs again for the same pair
- **THEN** it refuses with a clear error and leaves the running dispatch untouched
- **AND** GIVEN a completed prior attempt, a new `start` overwrites the prior `{stage}.*` files, retaining no per-attempt files (the prior run's `end` is already in `.history.jsonl`)

#### Scenario: a finished-but-still-alive pane worker is overwritable

- **GIVEN** a pane dispatch whose pane is still alive (the worker is sitting at its prompt) and whose `{stage}-result.yaml` is absent
- **WHEN** `fab dispatch open` runs again for the same pair
- **THEN** it refuses — the worker is genuinely still executing
- **AND** GIVEN that worker then writes `{stage}-result.yaml` while its pane remains alive
- **THEN** `status` reports `done` **and** a new `open` overwrites the attempt rather than refusing

### Requirement: `fab dispatch restart <change> <stage> [--timeout <secs>] [--pane] [--headless] [--server <name>]`

`restart` SHALL relaunch a **non-running** dispatch from the prompt `start`/`open` persisted at `{stage}-prompt.md`, so the caller does not need the block prompt in context (a sequencer may have lost a multi-thousand-token prompt to compaction). It differs from the entry verbs in **the prompt's source** — all three run the same Go launch path (`runDispatchLaunch`, parameterized by a `promptSource`: `promptFromStdin` for `start`/`open`, `promptFromStateDir` for `restart`) — and in being the **one launch verb that still accepts pane**. Consequently `restart` SHALL carry:

- the **same prologue** — change resolution, stage→role resolution through one fresh gig answer (like the entry verbs, it exposes no `--cli`/`--model`/`--effort`), pane validation, refuse-if-running, and stale `{stage}.exit`/`-result.yaml`/`.log` clearing;
- the **same mode selector** and the full flag set with its exclusions; forced modes hard-error, while automatic mode re-descends against current capabilities and tmux reachability;
- the **same record shape**, and the same preferred/descended automatic reason text.

**A pane landing is HALF a relaunch.** When `restart` lands on headless it relaunches fully, as before. When it lands on **pane** it SHALL perform the `open` step alone: the pane is spawned, `delivered` stays unset, and stdout reports `opened …` rather than `dispatched …`. Go cannot run the readiness gate's judgment, so the missing half is handed back on **stderr** — a note naming `fab dispatch ready` and `fab dispatch deliver`. (`open` prints no such note; its own name says it.)

The launch **mode — and the pane shape — SHALL be re-derived from the current environment**, never inherited from the prior attempt (the record carries no mode or shape discriminator to inherit from), so a restart issued from inside a tmux pane splits that pane's window even when the prior attempt opened a window. A restart **is** a fresh attempt under last-attempt-only, so it SHALL introduce **no new state string, no attempt counter, and no `restarted:` marker** — `status` cannot distinguish a restart from an initial launch, by design. The record's `kind: restart` and the `restart` run in `.history.jsonl` are telemetry that no state derivation reads. The prompt file is the **input**: `restart` reads it and leaves it **byte-identical** (re-writing it with its own bytes would only risk corruption on a partial write), while the *prior attempt's* exit/result/log are still cleared. Refuse-if-running SHALL **precede** the prompt read, and an absent prompt SHALL be a clear error — `no persisted prompt at <path> — nothing to relaunch; run \`fab dispatch start\` (headless) or \`fab dispatch open\` (pane) with the prompt on stdin` — that launches nothing and leaves any prior record intact.

The observation policy that *spends* a restart (one automatic restart on `orphaned`, peek-on-suspicion, escalation) is **skill-side**, not a CLI concern — see `_preamble.md` § CLI-Adapter Dispatch → *Recovery policy* and [_shared/context-loading.md](/_shared/context-loading.md) § Per-Stage Model Resolution.

#### Scenario: an orphaned attempt is relaunched from the persisted prompt

- **GIVEN** an `orphaned` dispatch for `abcd/apply` whose `apply-prompt.md` is on disk
- **WHEN** `fab dispatch restart abcd apply` runs
- **THEN** a new worker is launched with those persisted bytes as its input, the record is overwritten, and the prior attempt's stale exit/result/log are cleared
- **AND** the prompt file itself is left byte-identical

#### Scenario: the mode is re-derived, so a dead tmux server does not re-fail the restart

- **GIVEN** an `orphaned` **pane** dispatch and no reachable tmux server (`$TMUX` unset)
- **WHEN** `fab dispatch restart` runs with no mode flag
- **THEN** pane is marked unreachable and the selector chooses the first possible lower rung; native returns guidance before writes, while headless creates a headless-shaped record
- **AND** the prior pane identity does not leak into the new record
- **AND** GIVEN a configuration that still resolves to pane, the restart opens a fresh pane with nothing delivered, prints the `opened …` line on stdout, and names `fab dispatch ready` + `fab dispatch deliver` on stderr

#### Scenario: a live dispatch refuses, even with no prompt on disk

- **GIVEN** a genuinely running dispatch for `abcd/apply`
- **WHEN** `fab dispatch restart abcd apply` runs
- **THEN** it refuses with the `already running (…); run fab dispatch kill first` message and leaves the record untouched
- **AND** it does so even when `apply-prompt.md` is absent — the refusal check precedes the prompt read

#### Scenario: a missing prompt writes nothing

- **GIVEN** no `{stage}-prompt.md` for the pair
- **WHEN** `fab dispatch restart` runs
- **THEN** it errors naming the path and both entry remedies (`fab dispatch start` for headless, `fab dispatch open` for pane), launches no worker, and writes or overwrites no `{stage}.yaml`

### Requirement: Five byte-stable states, derived per mode

`fab dispatch status <change> <stage> [--json]` SHALL read `{stage}.yaml` and derive the state by the record's **derived mode**. The five state **strings are the cross-adapter contract** and are identical in both modes; what differs is which are reachable. Each mode's derivation is its own **pure function**, so both are independently table-testable: `DeriveState` (headless five-state) and `DerivePaneState` (pane three-state).

**Headless** — reads `{stage}.exit` and probes `pid` liveness (the POSIX-standard `syscall.Kill(pid, 0)` EPERM/ESRCH probe), reporting one of all five:

| State | Condition | Meaning |
|-------|-----------|---------|
| `running` | pid alive AND `{stage}.exit` absent | still executing |
| `done` | `{stage}.exit` == `0` AND `{stage}-result.yaml` present | finished successfully with a result |
| `failed` | `{stage}.exit` present AND != `0` | non-zero exit (includes `124` timeout) |
| `failed (no-result)` | `{stage}.exit` == `0` BUT `{stage}-result.yaml` absent | **contract violation, NOT done** — exited clean but never wrote its result |
| `orphaned` | pid dead AND `{stage}.exit` absent | reboot / `kill -9` / crash — no exit code was ever recorded |

The `failed (no-result)` state is the crux: a clean exit is necessary but **not sufficient** for `done`; the result file must exist. This distinguishes a well-behaved success from an agent that exited 0 without honoring the result contract.

**Pane** — reads result-file presence and **pane** liveness (identity-checked — the shared `paneWorkerAlive`, § Pane liveness is identity-checked); no exit file is ever written or consulted. It reports a **subset of three**:

| State | Condition | Meaning |
|-------|-----------|---------|
| `done` | `{stage}-result.yaml` present | the worker honored the result contract |
| `running` | result absent AND the pane is alive | still working (or sitting idle mid-task) |
| `orphaned` | result absent AND the pane is dead (killed / crashed / tmux server gone) or restart-aliased | no result will arrive |

**Result presence WINS over pane liveness.** An interactive worker never exits on task completion — it finishes and sits at its prompt — so a liveness-first rule would report `running` forever and never terminate. **`failed` and `failed (no-result)` are UNREACHABLE in pane mode**: there is no exit-code channel, so a crashed or killed worker collapses into `orphaned`, and a clean-exit-without-result has no pane analogue. A pane dispatch simply never emits those two strings; no string changed and no new state exists.

#### Scenario: clean exit without a result is not done

- **GIVEN** a headless dispatch that exited `0` with **no** `{stage}-result.yaml`
- **WHEN** `fab dispatch status` runs
- **THEN** it reports `failed (no-result)`, never `done`

#### Scenario: a finished pane worker still at its prompt reads done

- **GIVEN** a pane dispatch whose window is alive with no result file
- **WHEN** `fab dispatch status` runs
- **THEN** it reports `running`
- **AND** GIVEN the result file is then written while the pane still lives, it reports `done`
- **AND** GIVEN the pane (or the whole tmux server) is gone with no result file, it reports `orphaned` rather than erroring out of `status`

### Requirement: Pane liveness is identity-checked (the restart-alias discriminator)

A tmux server's `%N` pane-id space resets on server restart while `{stage}.yaml` persists `pane: %17`, so after a restart the recorded ID can **alias onto an unrelated new pane** — a bare existence probe would then read a dead dispatch as `running`, and a targeting verb could aim a keystroke or a `kill-pane` at the impostor. Against that, ordinary record-keyed liveness observations SHALL be identity-checked: the worker is alive iff the pane exists AND (no `pane_pid` was recorded — a legacy or degraded record — OR the current pid read fails — an unreadable pid is not a mismatch, so the check degrades to existence-only — OR the pane's current `#{pane_pid}` equals the recorded one). The decision is the pure `PaneWorkerAlive(paneExists, recordedPID, currentPID, pidReadOK)` in `internal/dispatch` (no I/O, exhaustively table-testable — the `DeriveState`/`DecideReap` precedent), composed once by the cmd-layer `paneWorkerAlive` helper from `pane.PaneAlive` + `pane.GetPanePID`: the shared liveness read for the ordinary record-keyed consumers, so the call sites cannot drift on what "the worker is alive" means.

A **mismatch means the pane is an impostor and the worker is gone**, and each consumer routes that to its existing gone-worker path: `status`/`wait` (via `observeDispatch`) derive `orphaned` — the existing recovery path — instead of `running`; refuse-if-running (`priorRunning`) does not refuse, so a fresh `open`/`restart` overwrites the orphaned attempt; `kill` and `reap` report already-gone and send no `tmux kill-pane`; `ready`/`deliver` refuse naming `fab dispatch restart` and type nothing — no sentinel or pointer ever lands in an unrelated pane; and `logs` reports the gone worker instead of printing a `fab pane capture` hint aimed at the impostor.

`DerivePaneState` itself is **unchanged** — it is a documented byte-stable cross-adapter contract, so the identity check lives in the computation of its `paneAlive` input, one seam up. Records written by older binaries carry no `pane_pid` (`omitempty`, zero value) and use existence-only liveness in those calls. Pane reuse requires the stricter `LivePanePID` check described under `fab dispatch open`.

#### Scenario: a restart-aliased pane reads orphaned, not running

- **GIVEN** a pane dispatch whose tmux server restarted mid-flight, so the recorded `%17` now names an unrelated pane and `{stage}-result.yaml` is absent
- **WHEN** `fab dispatch status` or `wait` observes it
- **THEN** the state is `orphaned`, not `running`
- **AND** WHEN `fab dispatch open` or `restart` runs for the same pair, it overwrites the orphaned attempt rather than refusing "already running"
- **AND** WHEN `kill` runs, it reports already-dead and sends no `kill-pane` at the impostor

### Requirement: `status --json` carries a `mode` discriminator plus the mode's identity

`--json` SHALL emit `{change, stage, state, mode, …}` where `mode` is `headless` or `pane`, followed by that mode's identity keys — `pid`, `pgid`, `exit?` (headless) or `pane`, `window`, `server?`, `pane_pid?`, `delivered` (pane). The other mode's keys are **omitted**, so a headless object is unchanged apart from the added `mode`, and `exit` stays absent for a pane dispatch (no exit file exists). `delivered` is reported **even when `false`** as bookkeeping (see `_cli-fab-pane.md` § deliver). The `state` field is derived without it. The `mode` discriminator is what tells a consumer which state subset to expect. Keys evolve additively with no `schema_version`.

`server` (`omitempty`) carries the record's tmux socket label for a socket-scoped pane dispatch, so a consumer assembles `fab pane capture -L <server> <pane>` from `--json` alone; `fab dispatch logs` still prints the complete command (below). The key is absent for default-socket and headless dispatches.

`pane_pid` (`omitempty`) mirrors the record's open-time liveness discriminator (§ Pane liveness is identity-checked) — pane-only, absent when the record has none (an older binary's record, or a failed open-time pid read).

#### Scenario: the JSON shape names its mode

- **GIVEN** a pane dispatch
- **WHEN** `fab dispatch status --json` runs
- **THEN** the object carries `mode: "pane"` with `pane`/`window`/`delivered` populated and no `pid`/`pgid`/`exit`
- **AND** GIVEN a headless dispatch, it carries `mode: "headless"` with `pid`/`pgid` as before

### Requirement: `fab dispatch wait <change> <stage> [--timeout <secs>] [--json]`

`wait` SHALL be `status`'s **blocking sibling**: it blocks while the derived state is `running` and returns the moment that state becomes anything else, printing it — and, under `--json`, emitting the same object — **exactly as `status` does**, through the same render path. It SHALL re-derive state on a fixed in-process tick (the named constant `dispatch.TickInterval = 2s`, with no flag and no config field) using the **same loader and the same per-mode derivation** `status` uses (`DeriveState` / `DerivePaneState`, selected by `IsPane()`), so the two verbs **cannot disagree** about state by construction. It SHALL be purely additive — no existing subcommand, record schema, or state string changes — and it SHALL never touch the worker or its record: no signal is sent and `{stage}.yaml` is never written. Its one write is the terminal observation's history `end` (§ Worker run history).

The per-observation logic lives in `internal/dispatch` as a pure control loop (`Wait(ctx, observe Observer, tick, timeout)`), where `Observer` is a function value the cobra layer fills with the same `observeDispatch` composition `status` runs — so the loop itself performs no I/O and is table-testable in milliseconds. The record is re-read **every tick** together with the derived signals — exit file, result file, pid/pane liveness — because `deliver` publishes a new run token into it, so a `wait` armed between `open` and `deliver` observes (and closes) the delivered run rather than a stale tokenless copy.

- **Already-terminal returns immediately.** The first observation precedes any sleep, so a non-`running` state at entry costs no tick. This makes the verb idempotent and safe to re-arm after a `restart` or re-run after an interruption.
- **`--timeout <secs>` bounds the block; expiry is not an error.** On expiry `wait` SHALL observe **once more** and print that still-current state — necessarily `running`, since any other would already have ended the wait — exiting **0**. Re-observing at the bound (rather than reporting the last tick's cached state) is what keeps a transition landing in the sub-tick window from going unreported. Absent, or `0`, waits indefinitely.
- **The state string is the sole discriminator.** A consumer reading `running` knows the bound expired; every other string is a terminal state reached. There is no timeout-specific exit code and no timeout error.
- **Errors mirror `status`.** An unresolvable change or no dispatch record for the pair exits non-zero with `status`'s own message; only real errors do. An observe error aborts the wait rather than being re-polled, and ctx cancellation returns the last observed state with `ctx.Err()`, so a cancelled wait stays distinguishable from a timeout.
- **`wait --timeout` bounds the OBSERVER, never the worker** — unlike `start`/`restart`'s `--timeout`, which is a `timeout -s HUP` inside the headless wrapper that kills the dispatched command.

Both modes are observed identically: a pane dispatch's state comes from the same result-presence-plus-pane-liveness rule, so the wiring is byte-identical across modes and `failed`/`failed (no-result)` are simply never returned there. The observation *policy* built on `wait` — the `--timeout 300` peek cadence, the single restart budget, escalation — is **skill-side**, not a CLI concern: see `_preamble.md` § CLI-Adapter Dispatch → *Recovery policy*.

#### Scenario: a blocking wait wakes on the transition

- **GIVEN** a `running` dispatch for `abcd/apply`
- **WHEN** `fab dispatch wait abcd apply` is blocking and the worker writes its exit + result files
- **THEN** the command returns within a tick, prints `done`, and exits 0

#### Scenario: timeout expiry reports `running` and succeeds

- **GIVEN** a dispatch that stays `running`
- **WHEN** `fab dispatch wait <change> <stage> --timeout 1` runs
- **THEN** it returns at the bound, prints `running`, and exits 0
- **AND** GIVEN a dispatch already `done` (or `failed` / `failed (no-result)` / `orphaned`), it prints that state and exits 0 without consuming a tick

#### Scenario: a worker's death surfaces within a tick

- **GIVEN** a headless dispatch whose worker dies without writing `{stage}.exit`
- **WHEN** `fab dispatch wait` is blocking on it
- **THEN** the next liveness probe derives `orphaned` and the command returns — the same state `status` would report at that instant

### Requirement: `fab dispatch logs <change> <stage> [--tail N]`

`logs` SHALL print `.fab-dispatch/{id}/{stage}.log`. `--tail N` prints the last N lines and `--tail 0` prints all lines. A missing log SHALL produce a clear "no dispatch log" message rather than erroring opaquely.

**A pane dispatch keeps no log file** — an interactive worker's output is tmux scrollback, not a redirected stream — so `logs` SHALL report that fact and name the equivalent read (`fab pane capture <pane>`) instead of the generic missing-log message. When the record carries a `server`, the printed command SHALL carry the socket too (`fab pane capture -L <server> <pane>`), since a socket-scoped pane is unreachable from a default-socket capture. This report remains one copy-pasteable source for the capture command; the other is `status --json`, whose `server` key carries the same socket. The hint names a TARGET, so one identity guard applies: a record whose pane ID exists but whose `pane_pid` no longer matches (the restart-alias) gets a gone-worker report naming `fab dispatch restart`, with **no** capture command aimed at the impostor (§ Pane liveness is identity-checked).

#### Scenario: pane-mode logs points at the pane

- **GIVEN** a pane dispatch started with `--server work`
- **WHEN** `fab dispatch logs <change> <stage>` runs
- **THEN** it reports the no-log fact and ends with ``read it with `fab pane capture -L work <pane>` ``

### Requirement: `fab dispatch kill <change> <stage>`

`kill` SHALL terminate the dispatch by the mechanism its **derived mode** implies, and SHALL be **idempotent** in both cases — an already-dead target is a benign no-op with a clear report, and a missing dispatch record is a clear error rather than a panic or a signal to pid 0:

- **Headless** — `SIGTERM` then `SIGHUP` to the **process group** (`pgid` from `{stage}.yaml`, via `dispatch.KillGroup`: `syscall.Kill(-pgid, SIGTERM)` then `syscall.Kill(-pgid, SIGHUP)`) so the detached command and its children die together. Both signals are graceful (never SIGKILL); SIGHUP is load-bearing because the worker runs under the user's interactive shell, which ignores SIGTERM. Already dead (ESRCH on both) → an already-dead report. Known gap: a worker started with `--timeout` is not fully reached — GNU `timeout` moves itself into its own process group, so the group signals reach only the outer wrapper shell (backlog [13cw]).
- **Pane** — kills the **tmux pane** (`tmux kill-pane -t <pane>`), taking the interactive worker down with it. Already gone → an already-dead report naming the pane. The liveness probe is identity-checked (§ Pane liveness is identity-checked): a restart-aliased pane — the ID exists but its `pane_pid` mismatches — is the SAME already-dead no-op, so no `kill-pane` is ever sent at the impostor.

**No marker file is written in either mode**: with no result file present, a killed dispatch simply reads `orphaned` on the next `status`. `kill` holds the stage's record lock and, when the worker is `running`, appends the run's `end` with `state: killed` **before** terminating it, so an observer that then sees the dead worker finds the run already closed and appends no `orphaned` end; an already-terminal worker gets its observed state instead (§ Worker run history).

`kill` is the family's **recovery** verb, valid in any state and ungated by config. When records share a pane, `kill` through either ends the worker in that pane. It is distinct from `reap` (below), the **hygiene** verb, which fires only on `done`, only for a pane record, and only when `dispatch.reap_done` allows it.

#### Scenario: killing a pane leaves the dispatch orphaned

- **GIVEN** a live pane dispatch with no result file
- **WHEN** `fab dispatch kill <change> <stage>` runs
- **THEN** the pane is killed, a killed report is printed, and a subsequent `status` reports `orphaned`
- **AND** GIVEN the pane is already gone, `kill` exits 0 with an already-dead report

### Requirement: `fab dispatch reap <change> <stage>`

`reap` SHALL reclaim the tmux pane named by a **done pane-mode dispatch record** — the pane-hygiene counterpart to `kill`. A pane worker never exits on completion (it writes `{stage}-result.yaml` and sits at its prompt, deliberately, so it can still be steered), so across a multi-stage pipeline every finished stage keeps its slice of the carved worker column and the panes the user actually watches shrink with each completed stage.

The sequencer reaps at done-read by default, including for manual `/fab-continue` review. It defers the apply reap until hydrate is done or the run stops or escalates for good. Auto-rework review panes stay available until review passes, the loop exhausts, or the run stops for good. The sequencer advancing past review takes the deferred review reap, and the one finishing hydrate takes the deferred apply reap. Manual `/fab-continue` checks the existing hydrate record and takes a still-due apply reap before launching hydrate fresh. Deferred reaps are gated to pane launches. `_preamble.md` § CLI-Adapter Dispatch step 3 owns timing and the arm gate.

**Shared-pane rule.** Reap's guarantee applies to the addressed record. An eligible reap of a completed source through its own record also kills the pane of a running stage that reused it. The sequencer leaves apply alone while hydrate occupies the pane, including on takeover or a final stop. Reaping through the done hydrate record satisfies the deferred apply reap. A subsequent reap of apply sees an already-gone pane.

Before any fresh launch on either branch, every sequencer follows the existing-record check in `_preamble.md` § CLI-Adapter Dispatch. It kills a pane with unconfirmed delivery only when a read-only capture clearly shows that no work was submitted. It waits under the bounded recovery policy when a worker may be live and calls reap on terminal records before replacement. It checks stage progress immediately before launch and returns completion if the stage is already `done`. The reuse handoff runs both checks with the shared hydrate record handled as described in [Worker continuation](/pipeline/execution-skills.md#shared-pipeline-bracket-_pipelinemd).

It takes exactly two positional arguments and **no flags** — no `--json`, and no `--server`, because the socket comes from the record, so a `--server`-started dispatch is reaped on the right socket with nothing extra passed.

`reap` applies the guard to the addressed record and kills the pane only when **all three** conditions hold.

1. the record is **pane-mode** (`IsPane()` — a `pane:`-bearing record), **and**
2. the **derived state is `done`** (`DerivePaneState`: `{stage}-result.yaml` present — pane liveness is irrelevant to the state), **and**
3. **`dispatch.reap_done` resolves `true`** (default `true`) through the four-tier config cascade.

Every other case SHALL be a **no-op with a one-line report naming its reason**, exiting 0:

| Case | Behavior |
|------|----------|
| record is **headless** | no-op — the detached process already exited; there is nothing visual to reclaim |
| addressed pane record is `running` or `orphaned` | no-op with a pointer to `fab dispatch kill` |
| **`dispatch.reap_done: false`** | no-op — the user opted to keep done-worker panes and their scrollback |
| **pane already gone** (killed by hand, tmux server died) — or **restart-aliased** (pane ID exists, `pane_pid` mismatches) | benign already-gone report — mirroring `kill`'s idempotence, so a re-reap is safe, and no `kill-pane` is ever aimed at the impostor |
| all three hold | `KillPane(rec.Pane, rec.Server)` — `tmux kill-pane` on the record's own socket, reporting `reaped pane %N for <change>/<stage>` |

**Exit codes**: 0 for the reap and for every no-op above; non-zero **only** for real errors — no dispatch record for the pair, or an unresolvable change — sharing `status`/`wait`'s message surface via the same `loadDispatchRecord` loader. An **unreadable `fab/project/config.yaml` is deliberately not in that set**, for any of the call sites in the timing paragraph above. The knob is resolved **lazily**, only once the mode and state conditions already hold (a headless or non-`done` no-op reads no config at all), and where it is read an unparseable file **warns on stderr and fails open** to `DefaultDispatchReapDone` — the same value an absent key resolves to.

**Reap kills the pane only; it cleans no state.** The record (`{stage}.yaml`), the result (`{stage}-result.yaml`), the prompt file, and the log all remain. That is exactly why a reaped dispatch still derives `done` forever (result presence wins over pane liveness) and why reap is pane **hygiene**, not state cleanup — the no-automatic-GC posture and its two deterministic cleanup moments are untouched (§ Two cleanup paths). `reap` introduces **no new state string, no record-schema field, and no migration**, and `restart` after a reaped attempt needs no special handling: last-attempt-only overwrite already covers a completed attempt.

Because `KillPane` is pane-ID keyed, reap is **shape-blind**: killing a **split**-shape worker's pane leaves the dispatching agent's pane, its window, and any sibling worker intact, while killing the only pane of a **new-window**-shape worker takes the window with it (plain tmux semantics).

The decision itself is the **pure** `DecideReap(isPane bool, state State, reapDone bool) ReapVerdict` in `internal/dispatch/reap.go` — no I/O, no config read, no tmux probe — so the mode × state × knob matrix is exhaustively table-testable, matching `SelectMode`/`SelectPaneShape`/`DerivePaneState` in the same package. Each skip is a **named verdict constant** (`ReapSkipHeadless` / `ReapSkipNotDone` / `ReapSkipDisabled` alongside `ReapPane`), so the command layer never recomposes a reason from raw booleans. The guard checks mode, then state, then policy. A non-`done` addressed record skips reaping independently of configuration. The cobra wiring (`cmd/fab/dispatch_reap.go`) reuses `resolveDispatchDir` / `loadDispatchRecord` / `KillPane`, and reads the knob through `resolve.FabRoot()` + `config.Load` in a small local helper — a second cheap upward walk that leaves `resolveDispatchDir`'s signature and its other call sites untouched. That helper **cannot fail**: it warns and falls back to `DefaultDispatchReapDone`, and the command calls it only when mode and state have already passed, so the config read sits behind the same short-circuit the pure guard applies (the placeholder value passed otherwise is never consulted). Both halves are what keep the exit contract above true: an eager, error-returning read would fail even a headless no-op whenever the project config will not parse.

#### Scenario: a done pane worker's pane is reclaimed and the dispatch stays done

- **GIVEN** a pane dispatch whose `{stage}-result.yaml` is present and `dispatch.reap_done` unset
- **WHEN** `fab dispatch reap <change> <stage>` runs
- **THEN** the worker's pane is killed on the record's own socket, the report names the pane, and the exit code is 0
- **AND** a subsequent `fab dispatch status` still reports `done`, with every `.fab-dispatch/{id}/` file it held before still present

#### Scenario: reap skips an addressed record that is running

- **GIVEN** a pane dispatch that is still `running`
- **WHEN** `reap` runs
- **THEN** nothing is killed, the report names the state and points at `fab dispatch kill`, and the exit code is 0
- **AND** the same holds for a headless record, for `dispatch.reap_done: false`, and for a pane already gone

#### Scenario: reaping a split worker leaves the dispatcher and its siblings intact

- **GIVEN** a dispatcher pane with two stacked worker panes, one of them `done`
- **WHEN** the `done` worker is reaped
- **THEN** only that worker's pane disappears; the dispatcher pane and the sibling worker survive

### Requirement: A pane dispatch's identity is `fab-{id}-{stage}` and carries no operator marker

A freshly launched worker SHALL take its pane identity from the dispatch convention — `fab-{4-char-change-id}-{stage}`, composed by `WindowName` — and that string MUST NOT carry an operator mark, in **either** pane shape. The string's **carrier** varies by shape (the tmux **window name** in the new-window shape, the tmux **pane title** in the split shape) but the string does not. The operator's marks — `rk tab mark` / `rk tab note` window options — assert that a window is in the operator's tracked set and that the operator owns its lifecycle, neither of which a pipeline dispatch has. An operator that genuinely tracks a window applies the marks itself. A reused pane keeps the original worker's identity.

#### Scenario: a dispatch window is identifiable without claiming operator ownership

- **GIVEN** `fab dispatch open abcd apply --server work` (the new-window shape)
- **WHEN** the window is created
- **THEN** its name is `fab-abcd-apply` and carries no operator mark

#### Scenario: a split worker's pane title is identifiable and equally unmarked

- **GIVEN** `fab dispatch open abcd apply` from inside a tmux pane (the split shape)
- **WHEN** the worker's pane is created
- **THEN** its pane title is `fab-abcd-apply` and carries no operator mark, and no window is renamed

### Requirement: Steering a pane worker is contract-neutral

A user MAY converse with a running pane worker mid-stage. This changes **no** contract: the worker still owes `{stage}-result.yaml`, still ends with the terminal `fab status refresh <change>` epilogue, and still runs no `fab status` **transition** command — **the sequencer owns every transition** (ship/review-pr workers excepted: they self-manage their own stage's transitions per the `_preamble.md` § Dispatch-Prompt Obligations carve-out; see [pipeline/execution-skills.md](/pipeline/execution-skills.md) § Status-transition ownership). Steering is human input into the worker's context, exactly like answering a native sub-agent's question. A worker steered away from producing a result needs no new state: it never reaches `done` and surfaces through the never-`done` escalation the sequencer already owns. This is **documentation only** — no code detects, gates, or reports a steered worker.

The sequencer may type directly only during a judgment round for a freshly opened pane that has received no stage context. Continuation uses verified delivery. The mechanical senders refuse mid-stage input and a pane occupied by another running stage. `_preamble.md` § The pane readiness gate owns the judgment-round rule.

#### Scenario: a steered worker owes the same artifacts

- **GIVEN** a user typing into a running pane worker's window
- **WHEN** the worker finishes
- **THEN** the same result-file and refresh-epilogue obligations apply and the sequencer's transition ownership is unchanged
- **AND** GIVEN the worker never produces a result, the dispatch stays `running`/`orphaned` and the sequencer escalates by its existing never-`done` path

### Requirement: Two cleanup paths, no automatic GC

**State** cleanup SHALL happen at exactly **two deterministic moments** and never on a timer (throttled/timer sweeps were explicitly rejected — matching fab's no-magic-background-work posture). `fab dispatch reap` is **not** a third moment: it kills a finished pane worker's tmux pane and removes **no files at all**, so it reclaims visual space without touching `.fab-dispatch/` state (§ `fab dispatch reap`).

1. **Archive-time deletion.** `fab change archive` deletes `.fab-dispatch/{id}/` as part of the archive move — dispatch artifacts are transient comms, not history — so `fab change restore` does **NOT** recreate them. The deletion lives in `internal/archive.Archive()` (best-effort, immediately after the folder move, computing the repo root as `filepath.Dir(fabRoot)`); an absent dir is a no-op and a removal error never undoes the completed move. See [pipeline/change-lifecycle.md](/pipeline/change-lifecycle.md) § archive/restore and [pipeline/execution-skills.md](/pipeline/execution-skills.md) § `/fab-archive`.
2. **Manual `fab dispatch clean [<change>] [--orphans]`.** `clean <change>` removes that change's dir; `clean` (no arg) removes all `.fab-dispatch/*/` dirs; `clean --orphans` prunes any `.fab-dispatch/{id}/` whose ID does not resolve to a **non-archived** change (via `resolve.ToFolder`, which excludes `archive/`), covering the case where a change was archived upstream and a local `git pull` left the state dir orphaned.

`clean` is **mode-blind**: it removes state dirs and never inspects a record's mode, so a pane dispatch's dir (prompt file included) is cleaned exactly like a headless one's. As with a live headless process, cleaning a **live** pane dispatch removes the state without killing the worker — `kill` is the verb for that.

#### Scenario: `--orphans` prunes only unresolvable IDs

- **GIVEN** several `.fab-dispatch/*/` dirs, one whose ID does not resolve to an active change
- **WHEN** `fab dispatch clean --orphans` runs
- **THEN** only the orphaned dir is pruned; live dirs are left intact

### Requirement: Worker run history in `.history.jsonl`

Every dispatched worker run SHALL leave a `dispatch` **start/end event pair** in the change's `.history.jsonl` (event shape: [change-lifecycle.md](/pipeline/change-lifecycle.md) § Event History). The dispatch files stay last-attempt-only and are deleted at archive; the history is append-only, survives `reset`/`restart`/rework and moves with the change folder, so it is the one durable record of which CLI, model and effort ran each worker and for how long. All history writes are **best-effort telemetry**: a failure prints one `Warning: …` line on stderr and never changes the host command's stdout or exit code.

| Verb | Event |
|------|-------|
| headless `start` / `restart` | `start` after the launch and record save; the token is saved in `{stage}.yaml` before the event is appended |
| `deliver` | the pane `start` at verified delivery — `kind: continuation` with `--prompt-file`, otherwise the record's `kind`; first closes a still-open prior run whose stashed result proves it finished (`done` at that result's mtime), and afterwards reconciles a result that arrived during verification |
| `start`, fresh `open`, `restart`, `open --reuse-pane` | before clearing the prior attempt's files, the prior run's `end` with its observed terminal state; reuse also closes the source run (`done`) |
| `wait`, `status`, `reap` | `end` on observing `done`, `failed`, `failed (no-result)` or `orphaned` |
| `kill` | `end` with `state: killed` before terminating a running worker, else the observed terminal state |

**Run binding.** Each start carries an 8-hex `run` token. A CLI-arm `end` closes exactly the still-open start whose token is in `{stage}.yaml`: the observer reads the token, then the terminal signals, then the token again, and writes only when both reads match and are non-empty — a stale observer of an attempt that was replaced mid-observation writes nothing, and a CLI observation can never close a native start. An `end` copies rung, kind, profile and token from the matched start and adds `state` and `duration_s`. **End timestamps** come from the artifact where one exists: `{stage}-result.yaml` mtime for `done`, `{stage}.exit` mtime for headless `failed`/`failed (no-result)`, observation time for `orphaned`, and the moment before termination for `killed` (observation time when an mtime read fails). A pane run's `start` is its verified delivery, so readiness gating and first-run walls are not counted as worker time. Native workers write no record; skills log them with `fab log dispatch` (`_preamble.md` § Native worker history).

#### Scenario: two observers close a run once

- **GIVEN** a headless review whose exit file and result were written 40s before `wait` returned
- **WHEN** `wait` returns `done` and `status` runs afterwards
- **THEN** history holds exactly one `end` for that run, timestamped at the result file's mtime

#### Scenario: a stale observer cannot close a continuation

- **GIVEN** a `wait` that observed run A `done`, and a `deliver --prompt-file` that then closed A and started continuation B
- **WHEN** the delayed observer writes its end
- **THEN** its two token reads differ, nothing is appended, and B stays open while `status` reads `running`

### Requirement: One per-stage record lock serializes the record's writers

The exclusive `internal/lockfile` lock on `{stage}.yaml` (sibling `{stage}.yaml.lock`) SHALL serialize every verb that replaces, terminates or types into a stage's worker: `deliver` holds it from before its first keystroke through record save, `start` event and reconciliation; `start`, fresh `open`, `restart` and the `--reuse-pane` target hold it from before refuse-if-running through closing the prior run and clearing its files; `kill` holds it through the `killed` end and termination; `ready` takes it, reloads the record, and applies the mid-stage refusal to that reloaded record before sending any key. Observers (`status`, `wait`, `reap`) take no record lock — their correctness rests on run binding — and history appends serialize separately on the change folder's `.fab-dispatch-history.lock`. The lock order is always record → history, and no verb holds two stages' record locks. The record-lock wait is bounded by `dispatchRecordLockTimeout`, derived from `pane.DeliveryTimingBudget` (both delivery attempts' probe and verification sleeps) plus three history-lock waits and a margin, so a `kill` or `restart` queued behind a slow delivery waits it out instead of failing at `lockfile`'s 10s default; a timeout is the verb's error, never a silent skip.

#### Scenario: a kill queued behind a delivery

- **GIVEN** `deliver` has submitted the pointer and is verifying
- **WHEN** `kill` runs for the same stage
- **THEN** it blocks until delivery records its `start`, then appends exactly one `killed` end for that run and terminates the pane; the next `status` reads `orphaned` and appends nothing

#### Scenario: `ready` during a continuation

- **GIVEN** a continuation delivery holding the record lock
- **WHEN** `ready` runs for the same stage
- **THEN** it waits, reloads the now-delivered record, refuses mid-stage input, and sends no key

## Design Decisions

### A done pane worker's column space is reclaimed by default, with the knob as the opt-out

**Decision**: The default posture for a finished pane worker is **space-reclaimed** — `dispatch.reap_done` defaults to `true`, so `fab dispatch reap` reclaims an eligible pane when the sequencer calls it at the stage-specific time defined above. Anyone who wants a done worker's scrollback sets the knob `false` and keeps the pane untouched.

**Why**: The pane-worker column exists to keep the dispatching agent readable, and a pipeline that leaves one dead pane per completed stage erodes exactly that: after three stages the panes the user actually needs to watch have been squeezed by three panes nobody is reading. The evidence a reaped pane holds is not lost — the result file, prompt, log, and record all survive, and they are what a sequencer and a human actually read after the fact. The sequencer invokes reap at the stage-specific points above, using its existing dispatch and result-handling steps.

**Rejected**: **Zoom / shrink-in-place** (`resize-pane -y 2`) — a two-line stub still holds a slot in the column, so the squeeze returns with enough stages. **`break-pane` parking** to a held window — it preserves scrollback but re-clutters the window list the two-tier hierarchy was built to clean up, trading one clutter surface for another. **Defaulting to `false`** (evidence-preserved) — it makes the common case the broken one and requires every user to opt into hygiene they already expected.

*Introduced by*: 260807-zfl7-dispatch-reap-done-panes

### Reap is a distinct verb from kill, and owns its whole guard in Go

**Decision**: `fab dispatch reap` owns the guard conditions for pane cleanup: a pane-mode record, derived state `done`, and `dispatch.reap_done: true`. The sequencer follows the stage-specific call timing in § `fab dispatch reap <change> <stage>` above.

**Why**: `kill` is a **recovery** verb, valid in any state and already in the pipeline's sanctioned verb set with a documented never-kill-a-worker-awaiting-input rule; reap is **hygiene**, fires only on `done`, and is policy-gated. Folding them would put a config-gated no-op inside a verb whose contract is "terminate this now". Putting the guard in Go is what lets the call site stay dumb: the knob resolves through the four-tier cascade (environment > system `~/.config/fab-kit/config.yaml` > project > defaults), and a skill reading `fab/project/config.yaml` directly would miss both process-local and machine-wide `both`-scope preferences. A headless record produces a reported no-op, which lets the sequencer use the same command at done-read when the stage's timing calls for it.

**Rejected**: `kill --if-done` (one verb with two contracts, and a config knob silently modulating a recovery command). A skill-side conditional `if pane && done && knob` (three chances to drift from the runtime, and a wrong config read on the layer that matters most). Making reap a *recovery* verb the Recovery policy may spend (it would blur the never-kill-a-live-worker invariant the policy rests on).

*Introduced by*: 260807-zfl7-dispatch-reap-done-panes

### Worker placement keys on the record's pane ID, and the live `list-panes` intersection is the whole filter

**Decision**: `SiblingDispatchPane` collects the `pane:` field of every `.fab-dispatch/*/{stage}.yaml` record in the checkout that was recorded against the socket being probed, then keeps the **last** pane in `tmux list-panes -t <dispatcherPane> -F '#{pane_id}'` that appears in that set.

**Why**: Pane IDs are server-global and stable for the pane's lifetime — the same reason `status`/`kill`/`capture` key on them — whereas a pane title is rewritten by the harness running inside the worker. That is what makes a title-keyed probe unusable: it finds no sibling, so every worker takes the no-sibling branch and re-splits the dispatcher, degrading the window into N equal-width columns with the session agent squeezed to a sliver. Intersecting with the window's own live pane list collapses three filters into one probe — liveness (a dead pane is absent), same-window scoping (a `-t <pane>` target resolves to that pane's window), and the geometric "last" ordering the stacked column is built in — which is also what makes the all-record-dirs enumeration scope safe: a pane recorded by another change in another window never matches. Filtering on `Server` equality is required because pane IDs are per-socket, so a `--server`-recorded `%N` would otherwise false-match an unrelated default-socket pane.

**Rejected**: Per-record `PaneAlive` probes plus a separate window lookup (N tmux calls for the answer one `list-panes` already gives, and it would still need the list order to define "last"). Scanning only the active change's record dir (a window can host two changes' workers). Keeping the title scan as a fallback — it is the broken signal, so a fallback would silently resurrect the bug. Enforcing the layout with `select-layout main-vertical` after every pane event (rearranges the user's hand-made panes and resets manual resizes on every dispatch). A repair pass over an already-mangled window (fab only stops creating new mess; existing columns stay until their panes die). Workers in a separate `fab-{id}-workers` window (loses side-by-side glanceability).

*Introduced by*: 260807-g4a5-pane-worker-column-invariant

### The size rides the resolved placement, so one rule also covers the degraded path

**Decision**: `SplitTarget` returns a `SplitPlacement{Target, Direction, SizePercent}` and sets `SizePercent` only on the column-carving `splitRight` decision; `splitArgs` renders `-l {n}%` from it, and `OpenSplitPane` merely executes the placement.

**Why**: "Size the carving split, never a stacking split" then exists once — in the decision — rather than at each call site, and the degraded branch (probe failed ⇒ carve off the dispatcher) is the *same* `splitRight` decision, so it inherits the size for free instead of needing its own copy of the rule. That matters because an unsized fallback column would halve the dispatcher and reintroduce exactly the squeeze the width exists to prevent. Bundling also keeps `OpenSplitPane`'s parameter list from growing another argument, and the percentage form (rather than a cell count) keeps the column proportional across window resizes.

**Rejected**: A `sizePercent` parameter threaded separately through `SplitTarget` and `OpenSplitPane` (two places to remember the direction condition). Sizing inside `OpenSplitPane` by re-deriving the direction (a second copy of the rule, free to drift from `SplitTarget`).

*Introduced by*: 260807-g4a5-pane-worker-column-invariant

### A rejected size retries unsized rather than probing the tmux version

**Decision**: `OpenSplitPane` runs the sized split and, when tmux rejects it while a size was requested, retries the identical split with the size dropped, returning the first failure as a non-fatal warning.

**Why**: It covers the whole class of "this tmux will not take this size" — pre-3.1 with no `-l N%` syntax, a window too narrow for the requested percentage — with no version string to parse (`3.1a`, `next-3.4`, distro forks) and no extra tmux round-trip on the happy path. It is also exactly the existing degradation contract: placement is cosmetic, so it warns and proceeds.

**Rejected**: A `tmux -V` version probe (a second call on every dispatch, plus version-string parsing that rots). Failing the dispatch (contradicts placement-is-cosmetic). Silently dropping the size (the user set a knob; a silent no-op is unexplainable from output).

*Introduced by*: 260807-g4a5-pane-worker-column-invariant

### A record-read failure returns its partial set alongside the error

**Decision**: `recordedPanes` returns `(map[string]bool, error)`. An absent `.fab-dispatch/` tree is the benign empty-set/nil-error case; every real read or parse failure is joined into `SiblingDispatchPane`'s error and surfaced by the cobra layer's warning, which names both the failure and the resolved placement — while the records that *did* read are still returned.

**Why**: Discarding the partial set on any failure would turn one corrupt record into a forced carve, whereas keeping it is strictly safer: a record that could not be read can only fail to *find* a sibling, never invent one, because the caller still intersects with the window's live pane list. So the degraded answer is either the clean answer or the sized carve — never a misplacement. Distinguishing `os.IsNotExist` on the tree root from a real failure is what keeps the ordinary first dispatch silent instead of warning on every run.

**Rejected**: Returning only the set and swallowing errors (a corrupt record then degrades placement invisibly, against the warn-only contract). Returning only the error and dropping the set (loses a usable answer for a partial failure). Warning on an absent tree (the common case is not a problem).

*Introduced by*: 260807-g4a5-pane-worker-column-invariant

### The geometry floor prices the planned split after `SplitTarget`, and demotes to a manually-sized window

**Decision**: The floor verdict (`SplitBelowFloor`) is a pure function in `internal/dispatch` evaluated by `launchPane` AFTER `SplitTarget` resolves the placement: the cobra layer probes the target's window geometry (`pane.ProbeGeometry`), the pure decision prices the planned worker pane against `dispatch.min_cols`/`min_rows`, and a below-floor verdict opens the worker via `pane.OpenManualWindow` — a detached `new-window` pinned by `window-size manual` + `resize-window` to the `ManualWindowCols`/`ManualWindowRows` constants (200x50) — with a stderr warning naming the measured geometry, the computed dimension vs. the floor, and the action.

**Why**: The verdict depends on WHICH split was planned (carve vs. stack, and the stack's sibling dimensions), which only exists after `SplitTarget`. Keeping the decision pure and the probe/demotion in the cobra layer preserves the package's pure-policy/mechanics split (the `SelectMode` precedent: env and probe I/O live in the cobra layer). The manually-sized detached window is exactly the escape an operator improvises by hand from a viewer-shrunk window (`window-size latest` means the most recent viewer — a phone — sets the size); automating it inside the existing shape ladder keeps every other behavior byte-for-byte. The size is a constant because the floor pair is the policy knob and the escape window's size has no demonstrated tuning need.

**Rejected**: Folding the floor into `SelectPaneShape` — it runs before the sibling probe, so it cannot price the stacking case, and it would need geometry inputs threaded through `resolveMode` where no tmux probe belongs. `dispatch.window_cols`/`window_rows` config keys — speculative surface; addable later without migration if a need appears.

*Introduced by*: 260906-cxe0-pane-dispatch-geometry-floor

### Geometry-probe failure is fail-open to the split

**Decision**: A failed or unparseable geometry probe proceeds with today's split byte-for-byte (no demotion, no demotion warning), and never fails the dispatch.

**Why**: Placement is cosmetic and must never fail an otherwise-launchable dispatch (the package's standing posture); demoting on an unmeasured window would change layout on flaky evidence — every transient tmux hiccup would reroute the worker.

**Rejected**: Demote-on-unknown — safer against tiny windows but changes layout for every transient probe failure, violating the fine-geometry byte-for-byte guarantee.

*Introduced by*: 260906-cxe0-pane-dispatch-geometry-floor

### The geometry defaults admit a 120-column window by value, not by formula

**Decision**: The shipped `dispatch.column_width` / `dispatch.min_cols` pair is `45` / `50`, chosen so an ordinary 120-column tmux window carves a 54-col worker column (≥ the 50-col floor) and splits; the smallest window that still splits is 112 cols (112 × 45 / 100 = 50, exactly at the floor), and 111 cols and below demote to the manual window. The dispatcher keeps 55% of the width.

**Why**: 120 columns is a very common terminal width, and the two existing policy knobs already govern the outcome — so admitting it is a defaults choice, not a mechanism change. 50 cols is the narrowest worker column judged usable for the shipped agent TUIs. Both values live only in `defaults.yaml` (see [_shared/configuration.md](/_shared/configuration.md) § Design Decisions → "Dispatch Defaults Are Parsed from `defaults.yaml` at Init"), so the bump touches no Go logic and needs no migration: the advert is commented reference text and a user's explicit override keeps winning.

**Rejected**: An absolute-column fallback — carving `-l max(pct%, min_cols)` and demoting only when `window < 2 × min_cols` — would reach the same 120-col threshold but changes the carve formula, the split argv, the warning grammar, and every doc and test that describes them, for a marginal gain over better defaults.

*Introduced by*: 260909-tdij-pane-geometry-defaults-45-50

### The row floor is sized for a worker stacked under the held-open apply pane

**Decision**: The shipped `dispatch.min_rows` is `18`, so a stacked worker splits whenever its sibling pane is at least 36 rows tall (36 / 2 = 18, exactly at the floor) and a carving worker splits in any window at least 18 rows tall.

**Why**: The stacked split sets the binding floor. The apply pane stays open through review for rework and through hydrate for the handoff. A fresh review pane stacked under apply requires 2 × `min_rows` rows in the worker column. A hydrate handoff uses that existing pane without a split. 36 rows keeps that pair as panes on ordinary desktop terminal heights, with one row of margin under a 39-row column (39 / 2 = 19). The value lives only in `defaults.yaml` (see [_shared/configuration.md](/_shared/configuration.md) § Design Decisions → "Dispatch Defaults Are Parsed from `defaults.yaml` at Init"), so it touches no Go logic and needs no migration: a user's explicit override keeps winning.

**Rejected**: A 20-row floor — it needs a 40-row column, which demotes review to its own window on common desktop heights and leaves the documented pane layout reachable only through a per-machine override. A 19-row floor — it admits a 39-row column with no margin. Correcting the stacking price for the separator row tmux spends on an even `-v` split (a 36-row sibling yields 17- and 18-row panes) — a formula change for one row. How the agent TUIs behave at 17–18 rows is unverified.

*Introduced by*: 261202-7l6i-dispatch-min-rows-default-18

### Observation is a blocking `wait` over an internal derivation tick, not an fsnotify watch

**Decision**: `fab dispatch wait` blocks by re-deriving state on a fixed ~2s in-process tick (`dispatch.TickInterval`) over the existing loader plus `DeriveState`/`DerivePaneState`, with the loop expressed as a pure control structure (`Wait(ctx, observe, tick, timeout)`) whose `Observer` the cobra layer fills with `status`'s own composition.

**Why**: The cost being eliminated is **inference turns** — a sequencer waking every 30s to run `fab dispatch status` burns a full turn per poll, so a 90-minute stage costs ~180 turns observing that nothing happened — not filesystem syscalls, and a 2s stat-plus-liveness probe inside one Go process is free. Reusing the derivation `status` already owns is what makes the two verbs structurally incapable of disagreeing, and injecting the observer keeps the loop table-testable in milliseconds without launching a process or a tmux server. The 2s value also buys orphan latency: a dead worker surfaces in ~2s instead of at the next poll, so the recovery policy's single automatic restart fires almost immediately.

**Rejected**: An fsnotify watch on `{stage}-result.yaml` — a watcher can see a worker *finish* but never see one *die*, and `orphaned` is derived from pid/pane liveness, so a periodic probe would still be needed alongside it: a new dependency that removes nothing. A configurable tick (the user-visible knob is `--timeout`, which bounds the block; the tick is an implementation detail of the blocking contract, not a tuning surface). Returning the last tick's cached state at the bound (a transition in the sub-tick window would go unreported, letting `wait` print `running` while `status` printed `done` at the same instant).

*Introduced by*: 260806-mkfj-dispatch-wait-event-driven

### Timeout expiry exits 0, discriminated by the printed state string

**Decision**: On `--timeout` expiry `wait` prints the still-current state (`running`) and exits 0; non-zero exits stay reserved for the same real errors `status` raises.

**Why**: The consuming skill reads stdout either way and the state string already carries the fact, so a second channel would be redundant. It also keeps the common "timed out, go peek" path from looking like a failure to any shell-level `set -e` wrapper — and that path is the *normal* one, since the wiring's `--timeout 300` exists precisely to produce periodic peek moments.

**Rejected**: A dedicated timeout exit code such as POSIX `timeout`'s `124` — in this family `124` already means "the **worker** was killed by its own `start --timeout` wrapper", so reusing it for the **observer**'s bound would invert the meaning of the one exit code the family already assigns. A timeout error return (turns an expected outcome into an exceptional one).

*Introduced by*: 260806-mkfj-dispatch-wait-event-driven

### `restart` is a prompt-source seam on `start`'s launch path, not a second command implementation

**Decision**: `fab dispatch restart` shares `start`'s entire launch path (`runDispatchLaunch`) and differs only through a `promptSource` function — `promptFromStdin` vs `promptFromStateDir`. The source also reports whether the shared path should persist the bytes: `start` does, `restart` does not (the file it read *is* the input).

**Why**: Every semantic a restart needs is already `start`'s — prompt persistence, refuse-if-running, last-attempt-only overwrite, the mode ladder, the output shape. Copying that tail would have created two places to change every one of them, and the byte-shape parity the design promises would have been an assertion rather than a structural fact. Threading **bytes** (not an `io.Reader` or a strategy interface) keeps the seam minimal: both sources are fully read into memory before the launch anyway, since the file must exist on disk by the time a pane worker follows its pointer.

**Rejected**: A `--from-prompt-file` flag on `start` (overloads one command with two contradictory input contracts and makes the recovery verb unnameable in a poll loop); a duplicated `runDispatchRestart` tail (the drift the shared prologue was extracted to prevent).

*Introduced by*: 260806-mnri-dispatch-worker-lifecycle-supervision

### A restart re-derives its mode and adds no state

**Decision**: A restart resolves its launch mode from the *current* environment through the same ladder, and adds no state to the record — no attempt counter and no `restarted:` marker. `status` cannot tell a restart from a `start`; only the telemetry fields (`kind: restart`, the history run) record it.

**Why**: Capabilities and reachability may have changed when a worker died, so inheriting the prior attempt's mode would reproduce the failure. Re-running the configured descent ladder can land on native or headless after a pane server dies. A restart is still a fresh last-attempt-only run; counters stay out of the state model, and run history lives in `.history.jsonl`, which no state derivation reads.

**Rejected**: Persisting the prior mode and reusing it (re-fails on the condition that killed the worker); a `restarts:` key in `{stage}.yaml` (breaks last-attempt-only and invites a supervisor-shaped design); a `--same-mode` flag (no demonstrated need, and no stored discriminator to read).

*Introduced by*: 260806-mnri-dispatch-worker-lifecycle-supervision

### SIGHUP Ends a Worker That Runs Under an Interactive Shell
**Decision**: The headless `--timeout` is `timeout -s HUP N`, and `dispatch.KillGroup` sends SIGTERM and then SIGHUP to the worker's process group. Both exist because every headless worker runs as `${SHELL:-/bin/sh} -i -c '<cmd>'`.
**Why**: Interactive shells ignore SIGTERM. With a compound command (`a; b`), a TERM kills `a` and leaves the shell alive to run `b`; a kill landing while the shell is still loading rc files would leave it alive to start the CLI afterwards, unsupervised. SIGHUP ends the shell and the CLI alike, and a timed-out worker still exits 124. SIGTERM is still sent first so a non-interactive or non-shell target gets its graceful signal.
**Rejected**: SIGKILL (not graceful; loses the CLI's own shutdown); SIGTERM alone (live-verified to let an rc-loading or compound-command worker continue).
*Introduced by*: 261111-u1ev-launch-provider-interactive-shell

### Setsid syscall attribute, not the `setsid` binary
**Decision**: Detach via Go's `exec.Command(...).SysProcAttr = &syscall.SysProcAttr{Setsid: true}` on a plain `sh -c '...'` wrapper — a single detach mechanism — rather than prefixing the `setsid` binary as the intake's `setsid sh -c` string literally suggested.
**Why**: An end-to-end smoke test showed the `setsid` **binary** double-forks (its caller is already a process-group leader under Setsid), so the Go-recorded pid pointed at an immediately-exiting `setsid` process — breaking liveness, refuse-if-running, and kill. One trackable detach mechanism is the correctness fix; the observable behavior (detached, survives sequencer death, resumable) matches the intake exactly.
**Rejected**: The literal `setsid` binary prefix (untrackable pid); a long-lived Go supervisor process that waits on the child (re-introduces a process that must itself survive the sequencer — defeats the point; the shell wrapper's `echo $? > exit` makes the shell the supervisor with no Go process in the loop).
*Introduced by*: 260702-6sgj-fab-dispatch-command

### Parallel family, not a headless mode on `fab pane`
**Decision**: `fab dispatch` is a command family independent of `fab pane`; the `fab pane` command surface and HexoKit's operator machinery carry no dispatch concerns. Pane-mode dispatch consumes `internal/pane`'s tmux helpers (`RunCmd`/`WithServer`/`StderrError`) as a library and borrows tmux as a launch surface, without joining the operator's tracked set or adding a headless mode to `fab pane`.
**Why**: Pane *observation* (tmux capture, operator ownership) and *stage dispatch* (a state dir, a result-file contract, an observation loop over derived state) are different models with different owners; conflating the command surfaces would burden the interactive-operator path with pipeline concerns. Sharing the tmux argv builder at the library level gets the reuse without the conflation — one tmux invocation convention in the binary, two independent command families.
**Rejected**: Extending `fab pane` with a headless mode (model conflation — the inverse of the one `fab dispatch` was created to avoid). Re-implementing tmux invocation inside `internal/dispatch` (a second argv builder and a second stderr-enrichment convention). Automatic GC of state dirs on a timer (cleanup is exactly two deterministic moments).
*Introduced by*: 260702-6sgj-fab-dispatch-command

### `internal/dispatch` package with thin cmd wiring
**Decision**: Extract state read/write, wrapper composition (`WrapperArgv`), both state derivations (`DeriveState`, `DerivePaneState`), process signaling, and the pane placement policy (`pane_mode.go`) into `internal/dispatch`, with thin `cmd/fab/dispatch*.go` cobra wiring. The gate, the delivery choreography, and the tmux pane mechanics live in `internal/pane` (`gate.go`, `create.go`), shared with the `fab pane` primitives.
**Why**: The status-state machines and wrapper composition are the testable core; the `internal/pane` / `internal/archive` precedent and the need to table-test the pure state machines independent of a launched process or a live tmux server make extraction the clear default. The tmux primitives sit in the platform-independent core (not the build-tagged split) because they are plain subprocess calls with no syscall dependency.
**Rejected**: Inline in `cmd/fab` (harder to table-test the state derivations without launching a real process).
*Introduced by*: 260702-6sgj-fab-dispatch-command; *Updated by*: 260810-1lah-provider-generic-pane-verbs

### Primitives in `internal/pane`, Policy in `internal/dispatch`
**Decision**: The gate, the verified-delivery choreography, the tmux pane creators/liveness/kill helpers, `Tail`, and `PointerPrompt` live in `internal/pane`; mode/shape/placement *decisions* and all record bookkeeping stay in `internal/dispatch`.
**Why**: The CLI-generic `fab pane open`/`ready`/`deliver` verbs run the same mechanics addressed by pane id with no dispatch record; the import graph allows the split cleanly (`internal/pane` has no dispatch dependency and the gate needs none), so no sibling package is needed. One home for the tmux mechanics means the echo-verify cannot grow a divergent second copy, and the dispatch verbs keep their byte-identical external contract as record-keeping bindings.
**Rejected**: Ad-hoc `--no-record`/`--pane-id` flags on the dispatch verbs (muddies the five-state contract); a new sibling package (no import cycle exists to force one); moving `SplitTarget`/`SelectPaneShape` (they read dispatch records and config — pipeline policy).
*Introduced by*: 260810-1lah-provider-generic-pane-verbs

### Pane and Headless Share One Process-Manager Family
**Decision**: Interactive pane dispatch and detached headless dispatch share `fab dispatch`, state layout, concurrency, observation, and cleanup. Pane composes gig's `start` argv; headless composes gig's `run` argv; `dispatch.mode` controls automatic preference and flags force a single invocation. What the two modes do **not** share is the entry: headless launches in one step (`start`), pane in three (`open` → `ready` → `deliver`).
**Why**: Both non-native adapters owe the same result artifact and lifecycle state. Sharing the command family avoids duplicate machinery while keeping adapter capability grammar independent. The entries diverge because the hand-over does: a headless worker is handed its prompt on stdin at launch, while a pane worker must be typed into once its TUI is ready — an interval no single-shot verb can bound.
**Rejected**: A parallel pane-dispatch family, a duplicate `pane_command`, or CLI-command presence as mode policy. One shared entry verb for both modes (it would have to either skip the readiness gate or block on a human).
*Introduced by*: 260805-zxe0-interactive-pane-stage-dispatch; *Updated by*: 260808-yilt-dispatch-mode-descent-ladder, 260809-3oz7-pane-readiness-gate-sendkeys-delivery

### One Pure Selector Owns Preference-Bounded Adapter Descent
**Decision**: `dispatch.SelectMode` handles forced signals first, then starts at `dispatch.mode` and descends pane → native → headless against independent gig-answer and environment capabilities (pane = non-empty `start`, headless = `can.run`, native = `NativeAvailabilityFor(can.native, HasNativeModel(model))`). `fab dispatch resolve`, `fab dispatch start`, and `fab dispatch restart` share it; `open` short-circuits it with pane forced, since pane is its premise rather than a result.
**Why**: A single pure matrix keeps resolver output and runtime launch aligned while allowing the launch verbs to contribute a real tmux reachability probe. Preference as a ceiling prevents the runtime from choosing a more interactive or native adapter than the user requested.
**Rejected**: Command-presence policy, `$TMUX` as the entire default, ascending fallback, skill-side selection, and separate resolver/runtime matrices.
*Introduced by*: 260808-yilt-dispatch-mode-descent-ladder

### fab Composes gig's argv for Pane, Headless, and Batch Launches
**Decision**: A launch resolves once with `gig who <role> --json` and shell-quotes `command.start` / `command.run` (env-prefixed, prompt delivered per the answer's `prompt` mode) inside fab's existing launch wraps.
**Why**: One resolution per launch feeds both the dispatch ladder and the command, so the rung chosen and the command launched cannot disagree.
**Rejected**: Running `gig start` / `gig run` as the worker command, which resolves twice and can disagree with the ladder's decision.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### Forced Failures Are Hard; Automatic Failures Continue the Ladder
**Decision**: Forced pane/headless selections hard-error on missing prerequisites. Automatic pane failures become named reasons and re-enter the selector with the failed capability removed; native or headless may then win. No command or state is written until a non-native launch rung is final.
**Why**: Forced flags express an exact request, while automatic mode expresses a preference ceiling. Re-descent preserves that distinction and lets a native-capable CLI avoid an unnecessary headless launch.
**Rejected**: Silent downgrade of a forced mode, direct pane-to-headless fallback that skips native, and command composition before selection is final.
*Introduced by*: 260808-yilt-dispatch-mode-descent-ladder

### An Unlaunchable Landing Is a Pre-Write Redirect Boundary
**Decision**: When a launch verb's automatic selection lands on a rung it cannot execute, it returns actionable guidance before prompt persistence, stale-file clearing, process launch, or record writes. Two rungs qualify: **native** for every launch verb (redirect to the harness's Agent-tool arm), and **pane** for `start` (redirect to `open`).
**Why**: Native execution belongs to the harness, and a pane launch belongs to the three-step entry; treating each as a redirect keeps the shared ladder honest without creating a fake record or a half-delivered pane. Redirecting before any write is what makes the refusal free — the caller re-runs the identical invocation on the right verb with nothing consumed, which is what keeps `start`'s pane-refusal a costless defense-in-depth net under the labelled-rung choreography.
**Rejected**: Persisting a placeholder record, silently jumping past native to headless, attempting to launch the Agent tool from Go, or having `start` quietly perform the `open` half of a pane dispatch.
*Introduced by*: 260808-yilt-dispatch-mode-descent-ladder; *Updated by*: 260809-3oz7-pane-readiness-gate-sendkeys-delivery

### Consumers Branch on the Labelled Rung; Start's Refusal Is Defense-in-Depth
**Decision**: Stage-dispatch consumers branch on `dispatch:` key presence and, inside the CLI-adapter arm, on the labelled `dispatch.rung` — `rung: headless` goes straight to `fab dispatch start`, `rung: pane` straight to `fab dispatch open`. `start`'s pre-write pane-refusal remains as defense-in-depth for a mislabelled or stale-environment landing, never as the discovery mechanism.
**Why**: The label is computed by the same `SelectMode` ladder the launch verbs re-resolve, so reading it loses no correctness while saving a refused-`start` invocation per pane dispatch and removing probe-and-branch indirection; the retained refusal still catches resolution-to-launch environment skew, and branching on the label is a read of the surfaced resolution, not a duplication of adapter-selection semantics.
**Rejected**: Keeping the start-probe as the primary discovery mechanism — an interim posture 260901-u6es held deliberately (so the mechanical YAML migration and this semantic simplification stayed independently reviewable) that pays a wasted probe per pane landing once the label ships.
*Introduced by*: 260901-u6es-fab-agent-yaml-skill-migration; *Updated by*: 260902-0i4x-labelled-rung-dispatch-choreography

### Real-tmux dispatch tests isolate by a scrubbed environment plus a verified private socket, never by `-L` alone
**Decision**: Every `cmd/fab` and `internal/pane` test that starts a real tmux server runs against a **private socket** under a per-test `TMUX_TMPDIR`, with `$TMUX`/`$TMUX_PANE` **scrubbed by `tmuxSocketDir`** — a documented contract carried by both per-package copies of that helper (`cmd/fab` and `internal/pane`, deliberately not unified) — so opting into private-socket isolation implies the scrub (empirically, tmux treats an empty `$TMUX` as unset, so `t.Setenv("TMUX", "")` suffices). A test that must issue **unscoped** `tmux new-session` / `kill-server` (the default-socket tests, which prove behavior reachable only without `-L`) additionally **verifies the server actually bound the private socket** (`os.Stat`) before registering its cleanup, and scopes every destructive call — `kill-server` included — with an explicit `-S <verified-socket>`. A test that simulates a dispatcher inside a pane sets `$TMUX` itself after the scrub, once its destructive cleanup is socket-scoped.
**Why**: fab's own tmux tests run on whatever server the developer — or an agent worker, which lives in a tmux pane by design — is attached to. `$TMUX` outranks `TMUX_TMPDIR` in tmux's socket resolution (`-L`/`-S` > `$TMUX` > `TMUX_TMPDIR`), so an inherited `$TMUX` silently redirects unscoped tmux calls onto the attached server, and an unscoped `kill-server` cleanup then kills a live server — real data loss from a test cleanup. Scrubbing inside `tmuxSocketDir` removes the hazard for the whole class (a future private-socket test cannot reintroduce it), keeps the suite runnable — not merely safe — from inside panes, and the socket verification remains the checked-precondition backstop: no destructive call is registered until the private socket is proven, and the verified path (not a name or a label) is what every destructive call targets. The same discipline is why the pane tests that *can* be scoped use `-L` with a private, empty `TMUX_TMPDIR` — an unreachable-server assertion then rests on the socket genuinely having no server rather than on the host happening to run none.
**Rejected**: Relying on `-L <label>` alone (a label under the shared default `TMUX_TMPDIR` can collide with a real server). A refuse-if-`$TMUX`-set assertion in each default-socket test (hard-fail up front) — safe where present, but it turns every in-pane suite run into a red test instead of a passing one, and per-test guards apply non-uniformly: the one default-socket test lacking the guard killed a live multi-agent server when the suite ran from a pane (the 260812-kgam incident). Skipping the tmux tests when a server is present (the auto-inside-tmux path would go unasserted on exactly the hosts it ships for — all pane integration tests must RUN, not skip into a false pass). Giving the environment-dependent `interactive_command` test its own ephemeral server (a second `kill-server` cleanup for coverage the tmux-isolated sibling already asserts — the assertions were folded in there instead).
*Introduced by*: 260805-l9ng-auto-pane-dispatch-in-tmux; *Updated by*: 260812-kgam-pane-ready-test-host-kill

### Pane completion keys on the result file, with liveness only separating running from orphaned
**Decision**: A pane dispatch is `done` when `{stage}-result.yaml` exists, `running` when it does not and the pane lives, and `orphaned` when it does not and the pane is gone. Result presence wins over liveness, and `failed` / `failed (no-result)` are simply unreachable rather than remapped or renamed.
**Why**: An interactive worker never exits on task completion — it finishes and sits at its prompt — so no exit-code channel exists to key on, and a liveness-first rule would report `running` forever. The result file is already the contract's success token for the other adapters, so reusing it keeps **one** success definition across all three. Leaving the two exit-code-derived states unreachable keeps the state strings byte-stable, so every existing consumer of `fab dispatch status` reads a pane dispatch without changes; a mode-specific string would have forked the cross-adapter contract.
**Rejected**: Screen-pattern detection via `tmux capture-pane` (scrollback-dependent and ambiguous — the `_cli-agents` § Await guidance explicitly prefers an artifact over a screen pattern). Requiring the worker to exit after writing its result (throws away the steer-after-finish property that motivates the adapter). New pane-only state strings (forks the byte-stable contract).
*Introduced by*: 260805-zxe0-interactive-pane-stage-dispatch

### The liveness discriminator is the pane's shell pid, not a start time
**Decision**: `open` records the pane's shell pid (`#{pane_pid}`) as `pane_pid` on the dispatch record at launch, and identity-checked liveness compares it against the pane's current pid at observation time.
**Why**: tmux exposes no `pane_start_time` format variable (verified against the tmux 3.7c man page — only `pane_pid`/`pane_start_command`/`pane_start_path` exist); the shell pid is tmux-native, stable for the pane's lifetime, and already readable through the existing `pane.GetPanePID`. A recorded pid that no longer matches proves the pane the ID now names is not the pane the dispatch opened.
**Rejected**: `pane_start_time` (does not exist in tmux). Recording the spawn timestamp fab-side (proves nothing about which pane the recycled ID currently names).
*Introduced by*: 260822-m461-pane-identity-keying-contract

### Identity checking computes the `paneAlive` input; the state machine is untouched
**Decision**: `DerivePaneState` keeps its signature and derivation table byte-stable; identity-checked liveness replaces the bare `PaneAlive` call inside one shared cmd-layer helper (`paneWorkerAlive`) that every record-keyed consumer — `status`/`wait`, refuse-if-running, `reap`, `kill`, `ready`/`deliver`, `logs` — calls in its place.
**Why**: The three-state derivation is a documented cross-adapter contract with in-code contract comments; changing its signature would ripple through the harness-adapters spec for zero semantic gain. One shared helper keeps the six call sites from drifting on what "the worker is alive" means.
**Rejected**: A fourth parameter on `DerivePaneState` (couples identity into a documented byte-stable machine). Per-call-site inline checks (six sites — a drift liability).
*Introduced by*: 260822-m461-pane-identity-keying-contract

### Pane Reuse Requires a Verified Live Process

**Decision**: Fresh launch and ordinary record-based liveness checks tolerate a missing PID read. Handing a new stage to a pane requires a recorded PID, a readable matching current PID, and a live process.

**Why**: A transient tmux read error during observation should leave an existing worker eligible to finish. Handoff needs positive evidence that the source pane and its process can receive new work. A pane retained by `remain-on-exit` can still exist after its process dies.

**Rejected**: Applying the strict handoff check to observation would false-orphan live workers on transient tmux errors. Accepting existence alone for handoff could deliver to a dead or aliased pane.

*Introduced by*: 260822-m461-pane-identity-keying-contract (czgr)

### No migration for the `pane_pid` record field
**Decision**: `pane_pid` ships as an additive `omitempty` field with no `src/kit/migrations/` file.
**Why**: `.fab-dispatch/` is transient per-change runtime state (archive-deleted, `clean`-able), not user data being restructured; an absent field keeps existence-only behavior by construction, so records written by older binaries behave byte-identically at every consumer.
**Rejected**: A migration stamping pids into existing records (a stored pid for a pane opened before the migration is unverifiable and could itself alias).
*Introduced by*: 260822-m461-pane-identity-keying-contract

### Prompt file plus a one-line pointer, typed in after spawn and verified
**Decision**: The full stage prompt is persisted to `{stage}-prompt.md` — the path the headless launch already writes — and the pane worker receives a one-line pointer to it, **typed into the pane by `fab dispatch deliver` after the pane is open**, with every step verified against the screen (echo, then submission). The composed `interactive_command` carries no prompt argument, and one delivery engine serves both the initial dispatch and a rework-cycle continuation. Prompt *content* is composed identically for every adapter.
**Why**: A spawn-time positional pointer is **fire-and-forget and unverifiable** — a CLI that silently drops it (observed with agy) leaves a worker at an empty prompt while the dispatch reads `running`, undetectable short of the stage orphaning — and requiring one made pane capability hostage to whether a CLI tool happens to accept a positional initial prompt, an implicit requirement validated nowhere. Typing the pointer through tmux and *checking* that it landed makes delivery observable, decouples the pane rung from CLI grammar, and gives resume for free: a continuation is the same choreography pointed at a different file, so the one engine is hardened by every dispatch. The prompt file still doubles as a debugging artifact and rides the existing cleanup paths, so `.fab-dispatch/` gains no new file type and no GC change.
**Rejected**: A hybrid preferring the positional one-shot where supported (it needs a per-CLI "accepts positional prompt" capability bit — exactly the presence-as-policy coupling the dispatch-mode ladder eliminated — and keeps an unverifiable arm). Sending the whole prompt via send-keys rather than a pointer (send-keys length limits, and a multi-thousand-token prompt cannot ride argv reliably either). Passing the prompt on the interactive command's stdin (an interactive TUI reads stdin as keystrokes, not as a prompt). Composing a shorter prompt for pane mode (would fork the dispatch-prompt obligations that bind all three adapters).
*Introduced by*: 260805-zxe0-interactive-pane-stage-dispatch; *Updated by*: 260809-3oz7-pane-readiness-gate-sendkeys-delivery

### The echo check normalizes away frame runes by range, not by character class
**Decision**: `countWrapped`'s `squeeze` drops runes in the Unicode box-drawing block (U+2500–U+257F) alongside every whitespace rune, on both the capture and the needle — one predicate covering both shapes a wrap can insert, at both call sites (the raw-tmux arm of `ready`'s sentinel echo and `deliver`'s pointer echo — the delegated rk arm runs rk's own probe and does not count an echo fab-side).
**Why**: What a tmux hard-wrap inserts between the halves of a pointer is decided by the TUI's own frame, so a whitespace-only normalization silently makes pane capability depend on a CLI drawing its input box without side rules — a boxed TUI reads 0 for a pointer plainly on screen and escalates a working delivery. The needle is always a `ReadySentinel` or a prompt-file pointer line, neither of which legitimately contains a frame rune, so dropping the block from both sides cannot mask a genuine mismatch; the range is the narrowest normalization that admits a side-bordered box.
**Rejected**: A broader "ignore all non-alphanumerics" normalization (grows the false-positive surface with no probed need). Verifying submission instead of echo (a larger contract change that gives up the pre-Enter safety check). Per-CLI delivery choreography (CLI-specific and unautomatable, and it is the workaround the range drop retires).
*Introduced by*: 260810-ki9v-kimi-pane-enablement; *Updated by*: 260904-b4j7-gate-delegation-rk-await-ready (the `ready` call site scopes to the raw-tmux arm — the rk arm delegates the probe)

### First-run walls are classified mechanically and answered by agent judgment
**Decision**: `fab dispatch ready` classifies a pane by its foreground command first — a shell foreground is `booting` with zero keystrokes sent, since a cooked-mode shell echoes the sentinel by itself — and, once a non-shell process owns the pane, by a two-arm mechanical classification — delegated to a sentinel-capable `rk mux await --ready` when one is on PATH, fail-open to fab's raw-tmux sentinel echo + screen stability — `ready` / `booting` / `parked` — and reports a capture snippet with every non-`ready` answer. It never presses Enter, never answers anything, and carries no table of known dialogs; deciding what a parked screen wants is the sequencer's judgment, bounded by the wiring's 2-round budget with login walls escalating immediately.
**Why**: Dialog text is a version treadmill and CLI-specific, and a half-matched pattern pressing Enter into an unknown screen is worse than stalling. An agent already reads screens for a living, and the snippet gives it everything it needs in the same call. Keeping the binary's half purely mechanical is also what keeps it CLI-neutral: nothing in Go knows what a trust prompt looks like. The foreground-command half exists because the echo is only trustworthy post-takeover: a tmux pane starts with a shell holding the pty in cooked mode, so in the window before the CLI TUI takes the tty the sentinel echoes with no agent ready, and every downstream verification built on the echo false-verifies with it.
**Rejected**: A Go pattern table of known dialogs (version treadmill, blind keypresses). CLI-specific trust-store pre-seeding — probed and working for agy, but undocumented-format CLI machinery inside a CLI-neutral binary. Consulting `@rk_pane_agent_state` (couples dispatch to the operator's agent-state reader for an answer the foreground command already gives).
*Introduced by*: 260809-3oz7-pane-readiness-gate-sendkeys-delivery; *Updated by*: 260829-57mp-pane-readiness-agent-takeover (the foreground-command precondition joins the classification — shell foreground ⇒ `booting`, zero keystrokes), 260904-b4j7-gate-delegation-rk-await-ready (the post-takeover classification is two-arm — rk-delegated, raw-tmux fallback)

### The takeover precondition sits in front of both classification arms, not inside either
**Decision**: `Probe` checks `IsShellCommand(CurrentCommand(pane))` ahead of BOTH arms — rk is never invoked while a shell owns the pane; `DeriveReadiness` keeps its pure `(echoed, first, second)` signature and table as the raw-tmux arm's classifier.
**Why**: Two unrelated axes — who owns the pane vs. what the screen shows — should not share one classifier table; the package's pure-classifier precedent is one decision per function. rk's await deliberately classifies a cooked-shell echo as `ready (echo)` (terminals-are-one-standard — correct for rk's send use case), which for a dispatch pane is exactly the false-ready this guard closes; the precondition is also not part of the classification the agent-messaging spec delegates (state-present / sentinel echo / parked).
**Rejected**: A fourth `DeriveReadiness` parameter — spreads the ownership question across every existing table row. Pushing the guard upstream into rk (a run-kit change — rk's terminals-too standard is deliberate; noted as a run-kit follow-up idea).
*Introduced by*: 260829-57mp-pane-readiness-agent-takeover; *Updated by*: 260904-b4j7-gate-delegation-rk-await-ready (the precondition now fronts the rk arm too — rk is never invoked while it holds)

### Readiness classification delegates to a sentinel-capable `rk mux await --ready`, fail-open
**Decision**: Past the takeover precondition, `Probe` prefers the rk arm — `rk mux await --ready <pane> [-L <server>] --timeout <bounded constant>` — branching on the first token of rk's stdout report line and mapping onto the frozen contract: `ready` (state-present or sentinel echo) → `ready`, `parked` → `parked`, timeout `running` → `booting`, `gone` (exit 1) → the dead-pane error (never a classification, never fallback), `narrow` (rk declining to classify a pane under its own geometry floor) → a silent hand-off to the raw-tmux arm with no warning. Any other rk outcome — non-zero exit, empty or unparseable stdout — fails open to the byte-identical raw-tmux arm for the same probe, with at most one stderr warning per process; a classified rk outcome is an answer and is never re-classified.
**Why**: The agent-messaging spec assigns mechanical classification to run-kit ("fab consumes, never reimplements"), and rk's classifier is strictly stronger on rk-equipped machines — a state-present fast path that types nothing into an instrumented agent, and one bounded call absorbing boot churn. Two live copies of one classifier drift; delegating inside `Gate.Probe` upgrades all three consumers (`fab pane ready`, `fab dispatch ready`, `Gate.Deliver`'s precondition) at once with every report-word, exit-code, and JSON contract frozen.
**Rejected**: A skill-side rewrite (the gate's callers are Go verbs whose frozen report contract the skills branch on — a rewrite would fork it); requiring rk (fab must work rk-less — the raw arm is byte-identical); re-running the raw arm after rk answered (double-types sentinels into the pane).
*Introduced by*: 260904-b4j7-gate-delegation-rk-await-ready

### Sentinel capability is probed from rk's help text, never a version compare
**Decision**: The rk arm's availability is decided by `exec.LookPath("rk")` plus `rk mux await --help` mentioning `parked` (present in the sentinel classifier's `--ready` flag help, absent from the earlier capture-settle one), computed at most once per process; the runner/probe seams are injectable package-level vars (the `rkPanesRunner` precedent) for tmux-free, rk-free tests.
**Why**: `--ready` predates the sentinel classifier with weaker capture-settle semantics (the `ready (settled)` false-fire hazard), so flag presence is not capability; and a version string can lie — a bottle can predate a same-version source change. Verify the binary, not the version.
**Rejected**: An `rk --version` compare (version-skew hazard); probing by invoking `--ready` against a scratch pane (side-effectful, slow).
*Introduced by*: 260904-b4j7-gate-delegation-rk-await-ready

### Snippets stay fab-captured on both arms
**Decision**: Non-`ready` snippets come from fab's own `Capture`+`Snippet` path on the rk arm too (one extra capture per non-ready probe); rk's stderr surfaces only in the fail-open warning.
**Why**: The `--- last 20 lines ---` text form and the `--json` `snippet` field are published contract; deriving them from rk's stderr would couple fab's output bytes to rk's stderr formatting across rk versions.
**Rejected**: Passing rk's stderr snippet through verbatim (contract coupling); dropping snippets on the rk arm (judgment rounds need the screen).
*Introduced by*: 260904-b4j7-gate-delegation-rk-await-ready

### Bounded rk timeout; `running` maps to `booting`
**Decision**: The rk call rides an unexported 20-second constant (`rkReadyTimeout` — mechanics, not policy; no flag, no config field), and its expiry (rk's `running`) maps to `booting`.
**Why**: rk's await blocks through boot churn, so one probe call absorbs most boots; mapping the bound's expiry to `booting` preserves every documented report word and the skill-side gate loop's re-probe cadence and 5-consecutive-booting allowance unchanged.
**Rejected**: Blocking indefinitely inside `ready` (changes the verb's latency contract and stalls `deliver`'s precondition); exposing the timeout as a flag or config field (the gate-timings precedent — mechanics stay unexported constants).
*Introduced by*: 260904-b4j7-gate-delegation-rk-await-ready

### Two verbs for the pane entry, not one flag
**Decision**: Pane mode enters at `open` (spawn or reuse), and prompt delivery is a separate step, rather than `start --no-deliver` plus a delivery flag; `start` is narrowed to headless and refuses a pane landing with `open` guidance, keeping `--pane`/`--server` registered but hidden so the guidance is reachable.
**Why**: The gate between spawn and delivery is an agent-driven loop of unknown length, which a single-shot launch verb has no shape for; naming the three steps makes the sequence executable and inspectable one call at a time, and makes `restart`'s pane arm expressible as "the `open` half, with the rest handed back". Hiding rather than deleting the retired flags is what turns a bare cobra `unknown flag` into an actionable route.
**Rejected**: `start --no-deliver` plus `start --deliver-only` (one verb with two contradictory contracts, and no name for the probe). Leaving `--pane` on `start` as an alias for the whole sequence (Go cannot run the gate's judgment, so the alias would either skip the gate or block on a human). Deleting the flags outright (loses the guidance at the exact moment a caller needs it).
*Introduced by*: 260809-3oz7-pane-readiness-gate-sendkeys-delivery

### The delivery marker is bookkeeping, never a state
**Decision**: `delivered` is an additive `omitempty` bool on the existing `Dispatch` record, set by `deliver` immediately before Enter (after the pointer echo verifies) under the stage's record lock, and rolled back with the rest of the prior record when verification fails. The five-state machine and the pane three-state derivation are untouched; `status --json` exposes it for pane records only.
**Why**: Takeover also uses pane evidence per the existing-record check in `_preamble.md` § CLI-Adapter Dispatch. An undelivered pane still derives `running` from liveness and result presence. A separate state would fork the byte-stable cross-adapter string set for a bookkeeping fact.
**Rejected**: A `delivering`/`undelivered` state string (forks the cross-adapter contract every consumer reads). Inferring delivery from the screen at read time (a capture is not durable, and `status` performs no tmux work beyond a liveness probe). Writing the marker before the choreography (a failed delivery would then read as a mid-stage worker, which every recovery verb refuses). Writing it only after verification (an unlocked reader could see submitted input on an undelivered record and type into a working pane).
*Introduced by*: 260809-3oz7-pane-readiness-gate-sendkeys-delivery

### The Sequencer Owns Reap Timing for Shared Panes

**Decision**: The sequencer retains the review worker through auto-rework and the apply worker through hydrate. Reuse gives hydrate its own dispatch record for the apply pane. The sequencer reaps a shared pane through the receiving record at done-read. `DecideReap` checks the addressed record's mode, state, and reap policy.

**Why**: Each stage needs its own result for `status`, `wait`, and the sequencer. The completed apply record stays eligible for reap while hydrate runs, so the sequencer uses hydrate's completion to schedule the shared pane's reap. Releasing a manual review pane at done-read frees the space when review has no continuation.

**Rejected**: Delivering the hydrate prompt through the apply record would replace apply's result. A separate handoff verb would duplicate prompt persistence and the running-target check. A stage list or shared-pane timing guard in Go would duplicate the sequencer's decision.

*Introduced by*: 260809-3oz7-pane-readiness-gate-sendkeys-delivery (2izi) (czgr)

### Pane identity extends the existing record; the mode is derived, never stored
**Decision**: `pane`, `window`, and `server` are `omitempty` fields on the existing `Dispatch` record, `pid`/`pgid` become `omitempty` too, and the mode is **derived** from `Pane` being non-empty (`IsPane()`/`Mode()`, with named `ModeHeadless`/`ModePane` constants) rather than persisted as a discriminator.
**Why**: Extending the record keeps one loader, one save path, and one refuse-if-running check. `omitempty` on both sides makes a headless record's on-disk bytes identical to before, so the change is purely additive and **no migration exists or is needed** — and a record written before pane mode existed reads as `ModeHeadless` with no backfill. A stored discriminator would be a second source of truth that could disagree with the identity fields.
**Rejected**: A second state file for pane dispatches (two loaders, two concurrency checks, two things to clean). A persisted `mode:` key (redundant with the identity fields and able to drift from them; would also require a migration to stamp onto existing records).
*Introduced by*: 260805-zxe0-interactive-pane-stage-dispatch

### Pane dispatches get a `fab-{id}-{stage}` identity, not an operator mark
**Decision**: A pane dispatch's identity string is `fab-{id}-{stage}` and carries no operator mark — in both pane shapes, whether the string rides a window name or a pane title.
**Why**: The operator's marks (`rk tab mark` / `rk tab note` window options) assert the window is in the operator's tracked set and that the operator owns its lifecycle. A pipeline dispatch has neither property, so pre-marking would make the operator's tab bar lie about what it tracks. A distinct, greppable name convention gives the same at-a-glance identification without the false claim, and an operator that genuinely tracks a window still applies the marks itself.
**Rejected**: Marking at creation (falsely signals operator ownership). Leaving the window/pane unlabelled (indistinguishable from an ad-hoc shell tab, and the string is what makes a worker greppable at a glance).
*Introduced by*: 260805-zxe0-interactive-pane-stage-dispatch; *Updated by*: 260911-4a8m-operator-generic-tracked-items (the operator's marks are rk window options, not name prefixes)

### Pane workers split the dispatching agent's window, with the new window as fallback
**Decision**: A pane-mode worker opens as a **pane split into the dispatching agent's own window** whenever `$TMUX_PANE` is non-empty and no `--server` was supplied; otherwise it keeps opening as a **new window** named `fab-{id}-{stage}`. The decision is the pure `SelectPaneShape`; both env reads stay in the cobra layer. WHERE inside that window the pane lands is a separate decision — the stacked right column of § Split placement.
**Why**: The tmux hierarchy is genuinely **two-tier** — an operator opens worktree agents as windows, and each agent dispatches its own stage workers — but pane dispatch collapsed both tiers onto windows, so every stage worker surfaced as another window in the operator's and run-kit's window list, drowning the tier that actually maps to worktrees. Splitting the dispatcher's window puts a worker exactly where its dispatcher is, which is also the layout the native agent-team UI uses, so it reads as intended rather than as clutter. The new-window shape is kept — not replaced — because the two conditions that select it are the two where a split is *impossible*, not merely undesirable: with `--server` the caller's pane id is meaningless on the named socket (pane ids are server-global), and with `$TMUX_PANE` unset there is no pane to split at all. Keeping it as the fallback makes the change additive: every pre-existing caller's output and layout is byte-identical. The stacked column, rather than repeated splits of the dispatcher's own pane, keeps the dispatcher's pane from halving with every worker. Placement degrades rather than fails (a failed sibling probe falls back to `-h`, a failed title set only warns) because both are cosmetic and the worker is already running by then.
**Rejected**: Replacing the new-window shape outright (breaks headless sequencers and `--server` callers, which have no pane to split). A `--split`/`--window` flag (the environment already answers the question, and a flag would have to be threaded through every dispatching skill for no added expressiveness). A second record field for the pane title (the string is identical to the window name, so a second field carries no information and would break every existing record's schema for nothing). Splitting `$TMUX_PANE` every time (each worker would halve the dispatcher's pane again, so the third worker leaves the dispatcher unreadable).
*Introduced by*: off-pipeline follow-up to 260806-mnri-dispatch-worker-lifecycle-supervision (pane dispatch splits the dispatching agent's window)

### A pane dispatch takes no worker timeout
**Decision**: `--timeout` exists only where it is enforceable — as `timeout -s HUP N` inside the headless `sh -c` wrapper. The pane entry `open` does not register it at all; `restart`, the one verb where a pane flag and `--timeout` are both live, rejects the pair as a usage error before any launch or file write.
**Why**: Pane mode constructs no wrapper to enforce a bound in, and accepting the flag anyway would let a sequencer believe a bound is enforced when nothing enforces it — precisely the class of silent non-enforcement the `failed (no-result)` state exists to prevent elsewhere. Omitting the flag from a pane-only verb is a stronger guarantee than rejecting a combination, so the rejection is kept only where omission is impossible.
**Rejected**: Accepting and ignoring `--timeout` on the pane path (a false guarantee). Implementing a pane-side timer (re-introduces the supervisor process the dispatch design deliberately has none of).
*Introduced by*: 260805-zxe0-interactive-pane-stage-dispatch; *Updated by*: 260809-3oz7-pane-readiness-gate-sendkeys-delivery

### `status --json` carries `server` (omitempty); `logs` remains the copy-pasteable capture source
**Decision**: The `--json` surface carries `mode` plus `pane`/`window`/`server`/`delivered` for pane dispatches — `server` sourced from the record, omitted when empty. The complete, socket-aware `fab pane capture [-L <server>] <pane>` command is ALSO printed by `fab dispatch logs` on a pane dispatch.
**Why**: The socket is now first-class in the JSON surface (the additive-field precedent — existing consumers ignore unknown keys), so programmatic consumers assemble a socket-scoped capture from `--json` alone; `logs` keeps printing the exact command because it is where a reader lands at the moment of need, and it cannot be assembled wrong.
**Rejected**: Omitting `server` and pointing readers at `logs` (the original shape — it forced every programmatic consumer through a second command for a value the record already holds). Telling readers to hand-assemble the capture command from `--json` without the socket (they would silently omit `-L` and get an empty capture against the wrong socket).
*Introduced by*: 260805-zxe0-interactive-pane-stage-dispatch; *Updated by*: 260811-yxyi-pane-dispatch-surface-completion

### Ship/review-pr result schemas mirror their skills' native return contracts
**Decision**: The dispatched ship worker's result file carries `status` + `pr_url` (+ `reason` on failure); the review-pr worker's carries `status` + a three-class `outcome` (`success|failure|no-reviews` — git-pr-review's own Step 6 classes) + `summary` (+ `reason` on `outcome: failure`). `outcome: failure` is dispatch-state `done` (result present), never dispatch-state `failed`.
**Why**: Reusing git-pr-review's own Step 6 class set adds no new taxonomy, and routing a stage outcome through `status: failure` or dispatch-state `failed` would spend the one-restart recovery budget on a non-failure. `no-reviews` is an ordinary outcome of a manual triage skill that never requests a review — a review-less PR exits as a successful no-op.
**Rejected**: Overloading `status: failure` for stage outcomes (routes a healthy outcome into the restart budget); extra dispatch states for stage outcomes (the five-state machine is byte-stable — the outcome rides inside a `done` result).
*Introduced by*: 260903-0y4c-ship-reviewpr-cli-dispatch; *Updated by*: 261007-4p4z-retire-review-pr-stage (the `timeout` class retired with the Copilot request/poll it reported — three classes remain)

### Worker runs are history events, not dispatch-record or status fields
**Decision**: Each worker run appends a `dispatch` start/end pair to `.history.jsonl`; the dispatch record carries only the current attempt's profile and token.
**Why**: One stage has many worker runs (rework continuations, restarts, reused panes). History is append-only and survives reset, restart and archive; the dispatch record is last-attempt-only and deleted at archive.
**Rejected**: `stage_metrics` (one slot per stage, cleared on reset, measures sequencer-inclusive stage time); per-attempt files under `.fab-dispatch/` (deleted at archive).
*Introduced by*: 261204-4h6m-record-dispatch-worker-history

### Ends bind to a run token read twice around the terminal signals
**Decision**: CLI-arm ends close the start whose token `{stage}.yaml` held both before and after the terminal-signal read; native ends close only the stage's latest native start.
**Why**: Several observers can see one finish, a stage can switch arms between attempts, and `deliver` replaces the token on a continuation. Binding at observation time is what keeps a late observer from closing a newer run or crossing arms.
**Rejected**: Closing the stage's latest open start (crossed arms and attempts); reading the token at write time only (a delayed write closed a newer continuation); a token threaded through skill prose for the native arm (native runs never overlap within a stage).
*Introduced by*: 261204-4h6m-record-dispatch-worker-history

### One record lock instead of per-race fixes
**Decision**: `deliver`, relaunch, `kill` and `ready` serialize on the existing per-stage `{stage}.yaml` lock, with a wait bound derived from delivery's own timing budget.
**Why**: Each verb racing an in-flight delivery lost or misattributed an end (or, for `ready`, typed into a working pane); patching each window separately kept exposing the next one. One lock makes "delivery is in progress" invisible to every writer.
**Rejected**: Per-race ordering fixes (did not converge across three review cycles); `lockfile`'s 10s default bound (a slow delivery would make `kill`/`restart` fail spuriously); taking the lock in observers (would block `status` behind a delivery for no correctness gain).
*Introduced by*: 261204-4h6m-record-dispatch-worker-history
