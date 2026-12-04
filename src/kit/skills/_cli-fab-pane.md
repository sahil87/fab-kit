---
name: _cli-fab-pane
description: "Fab CLI reference for tmux pane primitives and CLI stage dispatch."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Fab CLI Reference — pane & dispatch

## Contents

- fab pane
  - Agent state
  - map
  - capture
  - process
  - open
  - ready
  - deliver
  - kill
- fab dispatch
  - fab dispatch resolve
  - start
    - Interactive-shell launch
  - open
  - ready
  - deliver
  - restart
  - status
  - wait
  - logs
  - kill
  - reap
  - clean

## fab pane

`fab pane <map|capture|process|open|ready|deliver|kill> [flags...]` takes `--server <name>` or `-L <name>` for a named tmux socket. The default uses `$TMUX` or the default socket. See `_cli-agents.md` § Peek for skill-facing capture, process inspection, and pane removal. The corresponding fab verbs serve the rk-less dispatch path.

For single-pane verbs, target validation uses exit `2` for a missing pane (`Error: pane <id> not found`) and `3` for other tmux failures. `map` uses exit `1` with an `ERROR:` diagnostic. Usage errors on all verbs exit `2`. Use stderr to distinguish invalid usage from a missing pane.

### Agent state

`map` and `capture` report `active` for a turn in progress, `waiting` for a human-input wall, and `idle` for a completed turn. HexoKit's `rk agent setup` hooks write the tmux pane option `@rk_pane_agent_state` for the supported harnesses listed in `rk agent setup --help`. Fab reads it and falls back to `@rk_agent_state` if unset.

Format is `<state>:<epoch_seconds>[:<pid>]`. The epoch is mandatory and only `idle` reports a duration since it. A supplied pid must be a positive integer. An absent or malformed option reports unknown (`—` in tables, `null` in JSON). Fab's direct reads leave the recorded state as-is regardless of age. HexoKit reconciles its own state reports.

### map — `fab pane map [--json] [--session <name>] [--all-sessions] [--server <name>]`

Without an explicit session selector, the current session is required (`ERROR: not inside a tmux session`, exit `1` when `$TMUX` is absent). `--session` and `--all-sessions` are mutually exclusive and skip that prerequisite. An empty result prints `No tmux panes found.` and exits `0` even with `--json`. Session lookup can error when using direct tmux enumeration. HexoKit's view, when available, omits its internal pin/control sessions and lists pinned windows via their home session. Fab uses direct tmux as a silent fallback and the JSON schema is shared.

| JSON field | Type / meaning |
|------------|----------------|
| `pane` | Identity key, the tmux `%pane_id` together with the invocation's socket |
| `window_id` | Stable tmux `@N` identity across swaps and moves. Accept `""` or `null` when unavailable. |
| `session`, `window_index` | Display values. Moves, swaps, and renames can reassign them. Join using the identity keys. |
| `tab`, `worktree`, `change`, `stage` | Table-equivalent context |
| `repo` | Absolute main-worktree root or `null` |
| `display_state` | `active`, `ready`, `done`, `failed`, `pending`, `skipped`, or `null` |
| `agent_state`, `agent_idle_duration` | See § Agent state. Idle duration is floored to `{N}s`, `{N}m`, or `{N}h`. |
| `pr_url`, `pr_number` | Last status-file `prs:` URL and number parsed from its trailing `/pull/<n>`. Either can be `null`. |

Table order is `Session` (only with `--all-sessions`), `Pane`, `WinIdx`, `Tab`, `Worktree`, `Change`, `Stage`, `Agent`. Worktree paths are relative to each repo's main worktree, with `(main)` for main and `basename/` for a non-Git directory. A fab worktree without an active change shows `(no change)`. The change and agent columns are independent, so an instrumented discussion pane can still report agent state. PR metadata is local only. `stage: "ship"` with `display_state: "done"` identifies a completed change.

### capture — `fab pane capture <pane> [-l N] [--json] [--raw] [--server <name>]`

Capture takes the last N lines after removing blank screen padding. It preserves interior blank lines and the bytes in the returned window. The default is 50. `--lines < 1` exits `1` with `ERROR: --lines must be >= 1`. JSON includes `pane`, `lines` (the requested limit), `content`, `worktree`, `change`, `stage`, `agent_state`, and `agent_idle_duration`. See § Agent state for values. `--raw` emits text without the header and is mutually exclusive with JSON.

### process — `fab pane process <pane> [--json] [--server <name>]`

JSON fields are `pane`, `pane_pid`, `processes` (tree), and `has_agent`. Nodes carry `pid`, `ppid`, `comm`, `cmdline`, `classification`, and `children`. The agent names are `claude`, `claude-code`, `codex`, `agy`, and `kimi`. Classification checks the process name and the first two command-line tokens for an agent. The other classes are `node`, `git` (including `gh`), and `other`. A disappearing process can leave an empty command line. Socket selection scopes the pane lookup.

### open — `fab pane open --cli <name> [--role <role>] [-c <dir>] [--json] [--server <name>]`

Opens without a dispatch record. Gig resolves the requested CLI and role (default `session`) in the pane's working directory, including outside a fab repo. A pipeline stage is also accepted as a role selector. Launch uses gig's `start` under § Interactive-shell launch. With `$TMUX_PANE` set and no explicit socket, it splits the caller's pane. Otherwise it opens an unnamed window.

A gig error exits `1` with gig's message. A missing `start` exits `1` with a reference to `gig clis show <name>`. Tmux spawn errors exit `3`. Text success is `opened pane %N (CLI <name>)` plus `server: <name>` for a named socket. JSON success is `{pane,cli,server}`, with `server: null` on the default socket. Probe with § ready before prompt delivery.

### ready — `fab pane ready <pane> [--json] [--server <name>]`

A foreground shell reports `booting` without keystrokes because it can echo by itself. Once a non-shell process owns the pane, one of two arms classifies it:

1. With sentinel-capable HexoKit (`rk mux await --help` advertises `parked`), a bounded `rk mux await --ready` accepts the agent-state or sentinel-echo report as `ready`. `parked` stays `parked`, timeout `running` becomes `booting`, and `gone` is pane missing. `narrow` falls through silently. Unexpected failures fall back with at most one stderr warning per process.
2. The direct tmux fallback types a sentinel without submitting it, checks for echo and screen stability, then clears with `C-u` **after both captures**. Clearing between captures could make a stationary TUI repaint and appear to be booting.

| Report | Meaning |
|--------|---------|
| `ready` | The pane accepts typed input |
| `booting` | Foreground shell, bounded await timed out, or no echo on a blank or changing screen |
| `parked` | No echo on a stable screen. The caller diagnoses the wall. |

The probe can type and clear input. Use it only on panes you own that are available for input. It submits no dialog answers. See `_dispatch.md` § The pane readiness gate for sequencing and escalation.

All three reports exit `0`. The first line is the state. A non-ready report includes `pane: %N`, `server: <name>` when named, and a `--- last 20 lines ---` capture unless the screen is blank. The capture is taken after trimming trailing blank padding. Pane JSON emits `{state,pane,server,snippet}` with `server: null` for the default socket and `snippet: ""` when blank.

### deliver — `fab pane deliver <pane> (--prompt-file <path> | --text <string>) [--json] [--server <name>]`

Per attempt, probe readiness, clear the line with `C-u`, capture that baseline, type literally, verify echo, press Enter, and confirm that the screen advanced. Echo verification tolerates wraps by ignoring whitespace and box-drawing runes. The direct tmux keystrokes here and in § ready exit copy mode before sending so tmux passes them to the pane. A first failure warns on stderr with `warning: delivery attempt 1 failed (…); retrying`. A second failure exits non-zero and shows the pane's last 20 lines on stderr when available.

The prompt-file form checks the file before any typing and sends `Read <path> and execute it.` with the supplied spelling, which must make sense from the pane's cwd. The text form sends its argument literally. Exactly one input selector is required. Text success is `delivered <pane> (prompt <path>)` or `delivered <pane> (text)`. JSON success is `{pane,source,path}` where `source` is `prompt` or `text` and only prompt delivery includes `path`. A missing prompt file or failure to verify exits `1` with stderr and no JSON. The pane-family exits cover target validation.

### kill — `fab pane kill <pane> [--server <name>]`

Validates and kills the pane by ID without touching dispatch files. Success prints `killed <pane>`, with a `server: <name>` line for a named socket. See § fab dispatch for record-keyed recovery.

## fab dispatch

| Mode | Entry | Prompt and completion |
|------|-------|-----------------------|
| Headless | § start | Detached, tmux-independent gig `run` with prompt transport defined in § start. Records exit, liveness, and the worker's result. |
| Pane | § open → § ready → § deliver | Interactive gig `start`. Opens with no prompt, then sends a verified pointer. Completion is the worker's result file. |

See § start for the pane refusal and launch mode rules. See `_dispatch.md` § CLI-Adapter Dispatch and § Dispatch-Prompt Obligations for caller sequencing and the worker contract, including native Agent-tool dispatch. Headless start and kill require a POSIX shell. On Windows they error with `fab dispatch requires a POSIX shell`.

Worktree-local state lives at `.fab-dispatch/{id}/`, with `id` the stable 4-character change ID. Files are keyed by stage.

| File | Contract |
|------|----------|
| `{stage}-prompt.md` | Prompt from stdin, persisted by `start` or `open`. Also the input to `restart`. |
| `{stage}-continuation.md` | Sequencer convention, not required by fab. See `_dispatch.md` § Worker Continuation. |
| `{stage}.yaml` | `spawn_cmd`, `started_at`, and a mode's identity. Headless uses `pid`, `pgid`, and optional `timeout`. Pane uses `pane`, `window`, optional `server` and `pane_pid`, and `delivered` when true. Mode is inferred from identity keys. A fresh pane launch sets `window` to `fab-{id}-{stage}`, the split pane title or new window name. See § open for reuse. A record may also carry `cli`, `model`, `effort`, `kind`, and `run` (§ Worker run history). |
| `{stage}.log`, `{stage}.exit` | Headless combined output and numeric exit code. Pane output stays in tmux scrollback. |
| `{stage}-result.yaml` | Worker-written completion signal. Required for `done` in both modes. |

### Worker run history

`{stage}.yaml` holds the latest attempt. The change's append-only `.history.jsonl` keeps the recorded attempts across resets, restarts, and archive. See `_cli-fab.md` § fab log (extended) for the event shape.

- **Profile and start.** `start` and `open` save the resolved `cli`, `model`, and `effort` with launch `kind: fresh`. `restart` uses `kind: restart`. `open --reuse-pane` copies the source profile with `kind: reuse`. Headless `start` and `restart` append a start after launch and record save. Pane workers get their start and `run` token through § deliver. Their worker time begins at verified delivery. The record's `started_at` still records open time.
- **Relaunch.** After the running-worker guard passes, `start`, fresh `open`, `restart`, and the target of `open --reuse-pane` close the prior run before clearing its attempt files. Pane reuse also closes the source run as `done` using the source result's mtime. Refusals append no events.
- **Terminal observation.** `wait`, `status`, and `reap` append ends for observed terminal states. They read the record's `run` before and after reading result, exit, and liveness signals. The token must be nonempty and match across both reads. An end closes at most one open CLI run with that token. It copies the profile from that run's start. A repeated observation adds no end.
- **End time.** `done` uses the result file's mtime. Headless `failed` and `failed (no-result)` use the exit file's mtime. `orphaned` uses observation time, which is also the fallback when an mtime is unavailable. `kill` records `killed` at kill time before terminating a running worker. For an already-terminal worker it records the observed outcome. A termination error still surfaces after the end is recorded.
- **Record lock.** A bounded exclusive lock on `{stage}.yaml` covers `deliver` from before its first keystroke through history reconciliation. Relaunch verbs hold it from the running-worker check through replacement. `kill` holds it from record load through termination. `ready` loads the record and checks the mid-stage guard under the lock before sending keys. A timeout fails the verb. Observers use the run token and never hold the record lock across a wait. Pane reuse locks the target and reads the source without taking its lock.

History write failures warn on stderr and preserve the host command's output and exit status.

### fab dispatch resolve — `fab dispatch resolve <stage|role> [-o yaml] [--cli <name>] [--model <id>] [--effort <level>]`

This query needs no change argument and creates no dispatch records. See `_dispatch.md` § Stage Dispatch Procedure for call timing. A stage takes precedence over a role with the same spelling.

| Stage | gig role |
|-------|----------|
| `intake` | `session` |
| `apply`, `hydrate`, `review-pr` | `worker` |
| `review` | `review` |
| `ship` | `quick` |

The roles `session`, `worker`, and `quick` produce `kind: role`. `review` resolves as a stage. Other selectors, wrong argument counts, and output formats other than `yaml` exit `2`. Only supplied overrides go to gig, including `--model=`. These flags affect this query. Launch verbs re-resolve with gig's current settings.

`-o yaml` uses a stable key order. This example abbreviates command arrays:

```yaml
selector: apply
kind: stage
role: worker
result:                    # recognized keys from gig's schema-1 result
  role: worker
  registered: true
  preset: claude
  cli: claude
  model: ""
  effort: ""
  command:
    start: [claude]
    run: [claude, -p]
    prompt: stdin
  env: {}
  can: {run: true, effort: [], resume: false, native: true}
  skill_prefix: /
model_alias: ""
dispatch:                  # omitted for native
  rung: pane
  command: claude
```

- Parse `result` as gig's recognized schema-1 fields. Values pass through without fab validating the model or effort. See `_cli-agents.md` § Skill Prompts for `result.skill_prefix`.
- `model_alias` is an Agent-tool alias (`opus`, `sonnet`, `haiku`, `fable`). A bare alias passes through and a versioned Claude model maps by family prefix (for example `claude-opus-`). Empty models and models without an alias yield `""`. On a native result, an empty alias means inherit the session model. Native effort is advisory. See `_dispatch.md` § Stage Dispatch Procedure.
- Selection begins at `dispatch.mode` (default `native`) and descends through `pane → native → headless`. A pane requires `$TMUX` and `result.command.start`. Native requires `result.can.native` and an empty or aliasable model. Headless requires `result.can.run`. A native result omits `dispatch`. The other rungs emit `dispatch.rung` and the shell-quoted gig `start` or `run` command, with env prefixes such as `NAME="$REF"`. `dispatch.reason` is present on descent and joins the skipped-rung reasons from § start with semicolons.
- Without gig, the built-in Claude Code fallback has an empty model and effort and `can.native: true`. Stderr says once per process `fab: gig is not installed; every agent role falls back to Claude Code with its default model (install gig to choose agents per role)`. Gig warnings pass through to stderr.
- The query works outside a project using the project-free cascade. See `_cli-fab-lifecycle.md` § fab config for retired keys and cascade rules.
- Human output uses one line per field: `selector`, `role`, `cli`, `model`, `effort`, `model_alias`, and `rung`. CLI rungs also carry `command` and any `reason`. Use YAML for parsing.

Success exits `0`. Gig errors, unreadable config, and unavailable dispatch exit `1`. If no rung is reachable, the error names the CLI and points at `gig clis show <cli>`.

### start — `fab dispatch start <change> <stage> [--timeout <secs>] [--headless]`

Launches a headless worker in the project root using the prompt supplied on stdin. Gig's `run` and `start` forms are independent. Each launch resolves gig once using the stage's role, with the fallback in § fab dispatch resolve. It accepts no CLI/model/effort override.

`start` refuses `--pane` and `--server` with a pointer to `fab dispatch open`, then `ready` and `deliver`. The same refusal applies to a validated automatic pane landing, with `--headless` as the one-shot override. Validation comes first so stale `$TMUX` can still yield a lower rung. An automatic native landing refuses before state writes and tells the caller to re-run `fab dispatch resolve <stage> -o yaml` and inspect the absent `dispatch` key.

The shared launch selection considers explicit flags before the ladder in § fab dispatch resolve. See § restart for its flag conflicts.

| Priority | Explicit signal | Result |
|----------|-----------------|--------|
| 1 | `--pane` | Pane, accepted by restart |
| 2 | `--headless` | Headless |
| 3 | `--timeout <secs>` including `0` | Headless |
| 4 | `--server <name>` including an empty value | Pane on restart and socket selection on open |

Automatic pane selection also checks that tmux can be reached. A failed reachability probe runs descent again. An explicit pane prerequisite failure is fatal. Explicit headless without a `run` names the stage, role, and CLI and points at `gig clis show <cli>`.

For `start`, fresh `open`, and `restart`, an existing running stage refuses before the prompt and state are replaced, with guidance to run `fab dispatch kill` first. The prior record's own mode determines whether it is running (see § status). A replacement clears the prior exit, result, and log files. Dispatch files track only the latest attempt; history keeps earlier ones (§ Worker run history).

Headless launch survives the sequencer exiting. The wrapper reads the saved prompt file on stdin. Gig's prompt mode determines what the CLI receives. The `stdin` mode passes through stdin, `argument` appends the prompt as one argv token, and `flag:<name>` appends the flag and one prompt token. These two argv forms trim trailing newlines through command substitution. A positive launch timeout uses `timeout -s HUP`. Expiry gives worker exit `124`. `--timeout 0` and an omitted timeout leave the worker unbounded.

Headless stdout is `dispatched <id>/<stage> (pid N, pgid N)`. Automatic launch adds `, mode: <rung> (preferred)` or `, mode: <rung> (descended: <reasons>)` inside the parentheses. A descent also prints `dispatch selection: <mode message>` on stderr. Reasons appear in ladder order, separated by `; `:

- `pane unavailable: no tmux`, `pane unavailable: tmux unreachable`, or `pane unavailable: no interactive_command` (missing gig `start`).
- `native unavailable` or `native unavailable: model has no native alias`.

#### Interactive-shell launch

Fab wraps launch commands for dispatch, `fab pane open`, and batch tabs as `${SHELL:-/bin/sh} -i -c '<resolved-cmd>'`. The interactive shell loads rc exports and resolves the gig environment references. The record's `spawn_cmd` and resolver's `dispatch.command` hold the unwrapped command.

For interactive tab spawns that retain a shell after the CLI exits, place `; exec "$SHELL"` **inside** the wrap. Dispatch workers and `fab pane open` close when the CLI exits. A headless rc file that reads stdin can consume part of the prompt, and rc output can appear before the CLI output in the log. An rc command temporarily taking the pane foreground can make readiness report early. Re-probe after failed verification. Non-POSIX tmux default shells such as fish or nushell can reject the wrapper form.

### open — `fab dispatch open <change> <stage> [--server <name> | --reuse-pane <from-stage>]`

Both forms save stdin as the target stage's prompt and leave delivery to § deliver. Fresh open requires a reachable tmux socket and the resolved CLI's `start` command. Missing prerequisites fail before launch and persistence. The worktree root is the worker's cwd.

With `$TMUX_PANE` set and no explicit socket, fresh workers open as splits in the caller's window, in the worker column governed by `dispatch.column_width`. When a live sibling worker is already in that window, the new split stacks below it in the same column. A planned split under `dispatch.min_cols` or `dispatch.min_rows` (defaults `50`, `18`) opens a detached, manually-sized window (200×50) with a warning. A failed geometry probe keeps the split. Titles label panes for display. Sibling placement and targeting rely on pane identity. With no caller pane or an explicit socket, open uses a new window. The pane ID is stable across placement shapes. Removing a split worker leaves its siblings and the caller's window in place.

Fresh output is `opened <id>/<stage> (pane %N, split, title fab-<id>-<stage>)` or `opened <id>/<stage> (pane %N, window fab-<id>-<stage>)`. See § restart for pane identity checks.

`--reuse-pane <from-stage>` reads stdin before checking dispatch state. It copies `pane`, `window`, `server`, and `pane_pid` from the source record with delivery unset. The reused record keeps the source stage's window label. It skips gig and launches nothing. The completed source must be another stage of the same change with a readable PID matching the source record and a live pane process. Missing, headless, or unfinished sources, unknown or identical stages, a running target, and another running stage occupying the same pane/socket are refused before changes, with guidance to use a fresh `open`. Pairing reuse with `--server` exits `2` since the socket comes from the source.

On a publish failure the prior target files are restored. To recover an interrupted publish, retry `--reuse-pane` for that target so it restores the prior attempt before checking dispatch state. Success prints `opened <id>/<stage> (pane %N, reusing <id>/<from-stage>)`. For cleanup of shared panes, see § kill, § reap, and `_dispatch.md` § CLI-Adapter Dispatch step 3. See § Worker run history for how `open` closes the previous attempt before replacing its record.

### ready — `fab dispatch ready <change> <stage>`

Uses the classifier and text report at § fab pane → § ready. The worker and socket come from the stage record. Apply the shared record gates in § deliver before probing. A record refusal or tmux error exits non-zero.

### deliver — `fab dispatch deliver <change> <stage> [--prompt-file <path>]`

Uses verified prompt delivery from § fab pane → § deliver. The stored stage prompt is the default. An alternate path is relative to the repository root unless absolute. The pointer names a repo-relative path where possible. See `_dispatch.md` § Worker Continuation for which prompt to deliver.

**Record gates for dispatch ready and deliver.** Require a pane record on its recorded socket. A headless record refuses with a pointer to `start`. A dead pane refuses with a pointer to `restart` (see the identity rule there). Missing dispatch records fail as in § status. Refuse before any keystroke when `delivered: true` and the addressed record has no result:

```text
<change>/<stage> already has its prompt and is still running (pane %N); the pipeline never types into a worker mid-stage — wait for its result, or `fab dispatch kill <change> <stage>` first
```

Both verbs also refuse if a running sibling stage of the same change occupies that pane on the same socket, even with a result on the addressed record. The refusal names the occupying stage and asks the caller to wait for its result. Completed siblings are skipped. Unreadable sibling records warn.

Deliver additionally refuses a missing prompt file before typing. Under the per-stage record lock, it sets aside any prior result and exit files and saves the new `run` token before the first keystroke. It writes `delivered: true` immediately before submitting the pointer with Enter. Failed verification restores the prior record, including its token and delivery marker, and restores the result and exit files with their mtimes. After verified delivery, it closes an open prior run whose result was saved, using that file's mtime, and appends the new start with the record's launch kind, or `continuation` when `--prompt-file` was supplied. If the new result is already present, it appends the matching end before returning. See `_dispatch.md` § CLI-Adapter Dispatch for the existing-record check. Success prints `delivered <id>/<stage> (pane %N, prompt <path>)`.

### restart — `fab dispatch restart <change> <stage> [--timeout <secs>] [--pane] [--headless] [--server <name>]`

Relaunches using the current environment and § start's launch and overwrite rules. It reads the persisted prompt without changing its bytes. A running record refuses before the prompt lookup. A missing prompt leaves state intact and errors with ``no persisted prompt at <path> — nothing to relaunch; run `fab dispatch start` (headless) or `fab dispatch open` (pane) with the prompt on stdin``. See § Worker run history for how `restart` preserves the prior run in history when it replaces the dispatch files.

`--pane` and `--headless` together are a usage error (exit `2`). `--pane` with a supplied `--timeout`, including zero, is also refused (exit `1`). `--headless` and `--timeout` compose. Socket selection is ignored if a higher-priority flag selects headless.

Headless restart uses the prompt transport in § start and reports `dispatched …`. Pane restart opens only, leaves `delivered` unset, and reports `opened …`. Stderr adds `note: the pane holds no prompt yet` with the ready, clear-wall, and deliver sequence. An automatic restart can descend to headless or stop for native re-resolution.

**Pane identity across tmux restarts.** Tmux can reuse pane IDs after a server restart. Fresh open records the shell PID as `pane_pid`. A failed PID read warns and leaves it absent. Liveness checks require the pane to exist. An existing pane with a saved PID that differs from its readable current PID belongs to another process. With either PID unavailable, the check falls back to pane existence. The guard applies to § status, § wait, launch refusal, § ready, § deliver, § kill, and § reap. Without a result, observation reports a missing worker as `orphaned` and a replacement launch can proceed. Input operations refuse and kill/reap leave an unrelated pane alone. For an existing pane with a PID mismatch, § logs gives restart guidance without a capture target.

### status — `fab dispatch status <change> <stage> [--json]`

Headless mode reports all five states:

| State | Condition |
|-------|-----------|
| `running` | PID alive and no exit file |
| `done` | Exit `0` with result file present |
| `failed` | Non-zero exit file, including `124` |
| `failed (no-result)` | Exit `0` with no result file |
| `orphaned` | PID dead and no exit file |

Pane mode reports three states and uses no exit file:

| State | Condition |
|-------|-----------|
| `done` | Result file present, regardless of pane liveness |
| `running` | Result absent and pane worker alive |
| `orphaned` | Result absent and pane worker gone |

Text stdout is the bare state. JSON carries `change` (resolved ID), `stage`, `state`, and `mode` (`headless` or `pane`). Headless adds `pid`, `pgid`, and `exit` when recorded. Pane adds `pane`, `window`, `server` for a named socket, `pane_pid` when recorded, and `delivered` **even when false**. Fields for the other mode are omitted. State is independent of delivery bookkeeping. Keys evolve additively without a schema version field.

A missing record exits non-zero with ``no dispatch for <change>/<stage> (run `fab dispatch start` for a headless worker, or `fab dispatch open` for a pane worker, first)``. Unresolvable changes and unreadable records also fail. An observed terminal state is recorded in history (§ Worker run history).

### wait — `fab dispatch wait <change> <stage> [--timeout <secs>] [--json]`

Reports the same state, text or JSON shape, and record errors as § status. Already-terminal states return immediately. Otherwise it checks on a fixed roughly two-second tick. A timeout prints `running` and exits `0`. Any successfully observed terminal state also exits `0`. Omit the timeout or pass zero to wait indefinitely. Wait signals no worker; it records an observed terminal state in history (§ Worker run history). The worker lifetime uses § start's distinct launch timeout.

### logs — `fab dispatch logs <change> <stage> [--tail N]`

Prints the headless log. `--tail 0` prints the whole file. Missing log errors with `no dispatch log for <change>/<stage>`.

For a pane record, logs exits `1` with the scrollback command `fab pane capture <pane>` or `fab pane capture -L <server> <pane>` on its named socket. This hint still appears if the pane or socket is absent. See § restart for the exception when the pane ID has been recycled.

### kill — `fab dispatch kill <change> <stage>`

Use this recovery verb in any state. It uses the recorded mode and sends SIGTERM then SIGHUP to the headless process group, or kills the addressed pane on its recorded socket. A launch using `--timeout` can leave the timed command in a separate process group outside the wrapper's kill. After `open --reuse-pane`, either record can target the shared pane. See § Worker run history for the terminal event `kill` records.

An already-dead worker is a successful no-op, reported as `dispatch <change>/<stage> already dead (pid N); nothing to kill` or `dispatch <change>/<stage> already dead (pane %N); nothing to kill`. Missing records fail. See § restart for pane identity checks. Kill writes no marker, so an ended worker with no result or exit signal reads `orphaned`.

### reap — `fab dispatch reap <change> <stage>`

Reap uses the addressed record's socket. It acts only on a pane-mode record in `done` with effective `dispatch.reap_done: true` (the default). Resolve the preference via the normal config cascade. Config is consulted only for a done pane record. An unreadable config warns and falls back to `true`.

| Condition | Report or action |
|-----------|------------------|
| Headless | `<change>/<stage> is a headless dispatch; nothing to reap (the worker process already exited)` |
| Pane state other than `done` | Reports the state and points to `fab dispatch kill` for termination |
| Disabled | `dispatch.reap_done is false; keeping pane %N for <change>/<stage>` |
| Eligible pane already gone | `pane %N for <change>/<stage> is already gone; nothing to reap`. See § restart for identity checks. |
| Eligible live pane | `reaped pane %N for <change>/<stage>` and all dispatch files remain. The record still reads `done`. |

These outcomes exit `0`. Missing or unreadable records, unresolvable changes, and pane-kill errors exit non-zero. Reaping a completed source after `open --reuse-pane` also ends the stage using the same pane. Follow the shared-pane and deferred-reap rules in `_dispatch.md` § CLI-Adapter Dispatch step 3. See § Worker run history for its terminal observation write.

### clean — `fab dispatch clean [<change>] [--orphans]`

Archive and explicit clean are the state cleanup paths. Clean removes the named dispatch directory, or all dispatch directories with no argument. `--orphans` takes precedence over a supplied change and prunes directories whose IDs no longer resolve to a non-archived change. It prints `removed dispatch state for <id>` for each deletion, or the relevant no-state report. Cleaning either mode leaves live workers running. Use § kill before cleanup when termination is required.
