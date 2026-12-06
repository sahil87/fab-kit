# Intake: Pane Mechanics Through rk mux

**Change**: 261206-lx0f-pane-mechanics-via-rk-mux
**Created**: 2026-12-06

## Origin

> [lx0f] Delivery robustness — one task, two repos. (2) fab-kit: one way to type into a pane. Keep 'fab dispatch' (stage records, wait, restart, reap) but make it call 'rk mux' for pane mechanics, and delete fab's own 'fab pane ready/deliver/capture/kill/process' typing and probing code. This drops fab's rk-less pane arm, reversing docs/specs/cli-layering.md § fab command surface (update that spec).

This is the **fab-kit half** of backlog item lx0f, which lives in the hexokit repo's backlog. The hexokit half is hexokit change `261206-lx0f-inject-delivery-robustness` (hexokit PR #1300, in ship at the time of writing). The two halves share the change ID `lx0f` on purpose.

Conversational: a `/fab-discuss` session in hexokit on 2026-12-06 analysed both repos and the user made the decisions below. They are recorded in hexokit's plan doc `fab/plans/sahil/26-12-06-pane-delivery-in-xk.md` (not in this repo). A second session then surveyed fab-kit `main` at `68d58c59` (v2.33.5) and the hexokit PR head (`ab9332072`), probed the PR-head binary on a private tmux server, and wrote this intake.

User decisions:
1. **Owner of pane mechanics: hexokit, not gig and not fab.** Typing a prompt into a tmux pane (readiness, paste, verified submit, capture, kill, process inspection) lives in hexokit's injection engine, reached through `rk mux …`. `xk` and `hexokit` are the same binary as `rk`.
2. **fab keeps choreography.** `fab dispatch` keeps stage records, `wait`, `restart`, reap/reuse decisions, locking and history. It calls `rk mux` for pane mechanics.
3. **Delete, do not port.** `fab pane ready`, `fab pane deliver`, `fab pane capture`, `fab pane kill` and `fab pane process` are deleted, with fab's raw-tmux readiness/delivery arm.
4. **Pane dispatch requires rk.** When rk is missing or too old, pane dispatch falls back to native (Agent-tool) dispatch. There is no rk-less pane arm.
5. **`Gate.BeforeSubmit` replacement.** fab saves the dispatch record as delivered *before* calling `rk mux send` and settles it from rk's JSON receipt. After a crash the record means "maybe delivered": capture, never resend blind.
6. **Both halves are done one after the other**, as one change per repo.

## Why

Two separate implementations type into panes today, and both had the same weaknesses:

| | hexokit `internal/inject` (`Engine.Send`) | fab-kit `internal/pane/gate.go` (`Gate.Deliver`) |
|---|---|---|
| Paste | named buffer + bracketed `paste-buffer` | `send-keys -l` (typed) |
| Unsent draft already in the input | pasted after it and submitted with it | `C-u` clears it first (destroys it) |
| Submit verified by | any change of the captured frame | "screen changed within 800 ms" |
| Readiness | sentinel paste + echo, hook state | `FAB-READY-PROBE` typed with `send-keys -l`, cleared with `C-u` |

hexokit PR #1300 fixes its column: a send is refused when the input holds an unsent draft (`draft_present`), a submit is confirmed only on positive evidence (the input no longer holds the message, or the pane's agent state went active), the readiness sentinel is pasted only into a recognized empty input, and a plain shell is classified without typing. fab's column keeps every one of those defects, and fixing them a second time in fab would keep two copies of per-CLI screen knowledge (input-box layouts, wrap widths, placeholder styling) that must then be kept in step.

If fab keeps its own arm: `fab dispatch deliver` goes on wiping whatever a person typed into a worker pane, goes on calling a swallowed Enter "delivered" whenever a spinner repaints, and a readiness probe goes on typing into panes it cannot read.

Rejected alternatives:
- **Port the fixes into fab's gate.** Duplicates the per-CLI scanner; the two copies drift.
- **Keep the raw arm as a fallback when rk is absent.** The user decided against it (decision 4). Native dispatch never types into a pane, so there is nothing to port, and the fallback keeps the defective code alive.
- **Move delivery into gig.** gig resolves and starts agent CLIs and never touches tmux.

## What Changes

All Go paths are under `src/go/fab/`.

### 1. The contract fab now consumes from rk

Probed on a private tmux socket against a binary built from hexokit PR #1300's head. fab calls `rk` (see Assumption 9 on the name). Every call passes `-L <server>` when the dispatch record names a tmux socket.

**`rk mux await --ready <pane> [-L s] --timeout <secs> --json`** — one JSON document on stdout.

```json
{"ok":true,"result":{"report":"settled","target":"%1","elapsed_ms":656}}
{"ok":true,"result":{"report":"ready","target":"%5","elapsed_ms":40,"detail":"state"}}
{"ok":false,"error":{"code":"operational","message":"pane gone: …","reason":"gone"}}
```

| `report` | exit | Meaning |
|---|---|---|
| `ready` (`detail` `state` or `echo`) | 0 | Agent hook state present, or the sentinel echoed in a recognized empty input and was cleaned up |
| `settled` | 0 | Stable screen with no recognized input box; nothing was typed |
| `parked` | 0 | A known login wall |
| `narrow` (`detail` `WxH`) | 0 | Pane below rk's 80x20 readiness floor; reached only when no hook state is present |
| `running` | 0 | The timeout expired; no `target` key |
| failure, `reason: gone` | 1 | The pane died |
| failure, other | 1 | An uncertain probe, or a draft in the input. At the PR head these carry `code` and `message` and **no `reason`** |

**`rk mux send <pane> [-L s] --force --json <message>`**

```json
{"ok":true,"result":{"report":"delivered","target":"%5","server":"…","enter":true}}
{"ok":false,"error":{"code":"operational","message":"…","hint":"…","reason":"submit_unverified"}}
```

Failure `reason` values: `draft_present`, `composer_unrecognized`, `composer_changed`, `probe_failure`, `staged_send_failure`, `submit_unverified`. Exit 1 on every failure. A draft blocks the send even with `--force`. A send to a pane that does not exist fails with a tmux parse message and no `reason` at the PR head, so fab keeps its own liveness check ahead of the call.

**`rk mux capture <pane> [-L s] --raw -l <n>`** — the captured text only, byte-identical to tmux. Missing pane: exit 1, `can't find pane` on stderr.

**`rk mux kill <pane> [-L s] --force --json`** — `{"ok":true,"result":{"report":"killed","target":"%1"}}`. Missing pane: exit 1, message contains `can't find pane`.

**`rk mux process <pane> [-L s] --json`** — the process tree; fab does not call it (see §4).

**Capability probe.** `rk mux send --help` contains the token `draft_present` at the PR head and not in the installed v3.28.1. This is the same style as today's `rkSentinelToken` probe (`rk mux await --help` mentions `parked`): probe the binary, never the version string.

### 2. Readiness: `fab dispatch ready` delegates to `rk mux await --ready`

Today `Gate.Probe` (`internal/pane/gate.go:240`) checks the foreground command, then runs the rk arm (`gate_rk.go`) or the raw arm (`send-keys -l FAB-READY-PROBE`, capture, `C-u`).

After this change there is one arm:

1. **Agent-takeover precondition stays in fab, unchanged.** Read `#{pane_current_command}` (`pane.CurrentCommand`). While it is a shell (`pane.IsShellCommand`), report `booting` with a snippet and call nothing else. This is a read-only tmux query in the same class as the pane-PID identity read, which also stays.
2. Otherwise call `rk mux await --ready <pane> [-L s] --timeout 20 --json` and map the result onto the unchanged report contract (`ready` / `booting` / `parked`, all exit 0):

| rk result | fab result |
|---|---|
| `ready` | `ready`, no snippet |
| `parked` | `parked` + snippet |
| `settled` | `parked` + snippet. A non-shell process owns the pane and shows a stable screen with no recognizable input: a dialog, survey or wall. The sequencer judges it from the snippet |
| `running` | `booting` + snippet |
| `narrow` | **error**, exit 1: `pane %N is WxH, below rk's 80x20 readiness floor; widen the pane and re-probe, or set dispatch.min_cols / dispatch.min_rows to 80 / 20 so the worker opens in its own sized window` <!-- assumed: narrow is an error and the config defaults stay at 50x18 — raising the defaults to 80x20 would move workers of hooked agents, which never hit the floor, out of the dispatcher's window --> |
| failure, `reason: gone` | the existing dead-pane error (`pane.PaneNotFoundError`) |
| failure, `reason: draft_present` | `parked` + snippet (a fresh dispatch pane never holds a draft; a person typed into it, which is a judgment case) |
| any other failure, or unparsable stdout | **error**, exit 1, carrying rk's message and the snippet on stderr |

There is no fail-open path and no one-warning-per-process fallback: with no raw arm there is nothing to fall back to.

The snippet stays fab-rendered so the `--- last 20 lines ---` report form is unchanged: fab captures with `rk mux capture <pane> --raw -l 50` and applies `pane.Snippet` (trim trailing blank padding, last 20 lines, newline-terminated).

The bounded timeout stays an unexported constant (`rkReadyTimeout = 20` seconds), not a flag or config key.

### 3. Delivery: `fab dispatch deliver` delegates to `rk mux send`

Today `Gate.Deliver` runs up to two attempts of: probe → `C-u` → baseline capture → `send-keys -l <pointer>` → echo check → `BeforeSubmit` → `Enter` → "screen changed" check.

After this change, `verifyPaneDelivery` (`cmd/fab/dispatch_deliver.go:140`) does this, under the record lock it already holds:

1. Unchanged guards: `loadPaneDispatch` (identity-checked liveness), `refuseMidStageDelivery`, `deliveryPointerPath`, `stashSignals`, `checkDeliveryRecord`.
2. Takeover precondition: if the pane's foreground command is still a shell, fail with `pane is booting, not ready` and the snippet, sending nothing.
3. **Save the record with `Delivered=true` and the new run token before the rk call.** This replaces `Gate.BeforeSubmit`. Status then reads `running`, and a second deliver is refused by the existing mid-stage guard.
4. One call: `rk mux send <pane> [-L s] --force --json "<pointer>"`, where the pointer is `pane.PointerPrompt(path)` (`Read <path> and execute it.`). `--force` because fab's own record-based gate already decided the pane may be typed into; rk's agent-state gate would refuse a continuation whose worker wrote its result a moment before its turn-end hook fired.
5. Settle the record from the receipt:

| rk outcome | Record | Exit and report |
|---|---|---|
| `delivered` | keep `Delivered=true`; write history as today | 0, `delivered <id>/<stage> (pane %N, prompt <path>)` (unchanged) |
| `submit_unverified` | **keep `Delivered=true`** and do not restore the stashed result. Enter was sent and may have landed | 1, rk's message, the snippet, and: `the prompt may have been submitted; inspect the pane before any resend` |
| `draft_present`, `composer_unrecognized`, `composer_changed`, `probe_failure`, `staged_send_failure` | restore the prior record and the stashed signals, as today's failure path does. Enter was not acknowledged | 1, rk's message, the `reason`, and the snippet. For `composer_changed` and `staged_send_failure` add: `the pointer may still be staged in the input` |
| any other failure (rk exec error, unparsable stdout, a missing pane) | restore the prior record and stash | 1, the error and the snippet when capturable |

**No fab-side retry.** Today's "exactly one retry" goes away: rk's engine has its own bounded recovery (one more Enter over exactly-staged input), and rk's contract says an unverified send must be inspected before resending. The `warning: delivery attempt 1 failed (…); retrying` line is removed.

A crash between step 3 and step 5 leaves `Delivered=true` with no result file: "maybe delivered". The existing stall guard and mid-stage guard then stop a blind resend; recovery is `fab dispatch kill` + `restart`, as today for a falsely verified delivery.

No new dispatch state and no new record field: `fab dispatch status` words are unchanged.

### 4. Capture, kill, process

- **`pane.Capture(server, pane, lines)`** is reimplemented over `rk mux capture <pane> [-L s] --raw -l <n>`. Callers: the snippet path only.
- **`pane.KillPane(pane, server)`** is reimplemented over `rk mux kill <pane> [-L s] --force --json`. Callers: `fab dispatch kill` and `fab dispatch reap` (`cmd/fab/dispatch_kill.go:78`, `dispatch_reap.go:110`). `--force` because a dispatch kill targets a live worker by design. A missing pane stays an idempotent no-op (match rk's `can't find pane` message; the callers' identity-checked `paneWorkerAlive` runs first anyway).
- **Process inspection**: fab keeps no process-tree code. `fab pane process` and `pane_process.go`, `pane_process_linux.go`, `pane_process_darwin.go` are deleted with no replacement call; skills already use `rk mux process` (`_cli-agents.md` § Peek).
- **`fab dispatch logs`** for a pane dispatch prints a capture hint (`paneCaptureHint`, `cmd/fab/dispatch_logs.go`). It changes from `fab pane capture [-L <server>] <pane>` to `rk mux capture [-L <server>] <pane>`.

### 5. Deleted commands and code

Deleted verbs: `fab pane ready`, `fab pane deliver`, `fab pane capture`, `fab pane kill`, `fab pane process`.

Each name stays registered as a **hidden stub that exits 2 with a pointer**, following the `fab agent` precedent (`cmd/fab/removed_agent.go`, `removedStub`): flag parsing disabled, absent from `--help` and the help dump.

| Removed | Pointer |
|---|---|
| `fab pane ready` | `rk mux await --ready <pane>` |
| `fab pane deliver` | `rk mux send <pane> "<message>"` |
| `fab pane capture` | `rk mux capture <pane>` |
| `fab pane kill` | `rk mux kill <pane>` |
| `fab pane process` | `rk mux process <pane>` |

Deleted files: `cmd/fab/pane_ready.go`, `pane_deliver.go`, `pane_capture.go`, `pane_kill.go`, `pane_process.go`, `pane_process_linux.go`, `pane_process_darwin.go`, and their tests (`pane_ready_test.go`, `pane_deliver_test.go`, `pane_capture_test.go`, `pane_kill_test.go`, `pane_process_test.go`; `pane_exitcode_test.go` keeps only the cases for verbs that remain).

Deleted from `internal/pane`: the raw readiness arm and typed delivery in `gate.go` (`ReadySentinel`, `PaneIO.SendLiteral`/`SendKey`, `DeriveReadiness`, `deliverOnce`, `newlyEchoed`, `countWrapped`, `squeeze`, `boxDrawing`, the `Settle`/`Stability`/`Busy` timings, `deliveryAttempts`, `Gate.BeforeSubmit`); the fail-open machinery in `gate_rk.go` (`warnRKFallback`, `rkWarn`, the `narrow` fall-through); and in `pane.go` the senders (`SendLiteral`, `SendKey`, `SendLiteralArgs`, `SendKeyArgs`, `runSend`, `ensureNoMode`, `InModeArgs`, `CancelModeArgs`, `paneInMode`, `KeyClear`/`KeyEnter`) and `CaptureArgs` if nothing else uses it. Remove anything else that this leaves without a caller; keep `Snippet`, `Tail`, `SnippetLines`, `PointerPrompt`, `CurrentCommand`, `IsShellCommand`, `PaneNotFoundError`.

**Stays in fab** (raw tmux, unchanged): pane spawn (`pane open`, `create.go`: split vs window, sizing, titles), `ServerReachable`, `PaneAlive`, `GetPanePID` / `LivePanePID` / `ListPanePIDs` (the pane-PID identity check across tmux restarts), `ProbeGeometry`, `pane map`, the agent-state option reads.

`fab pane open` stays. Its help and reference text stop pointing at `fab pane ready` / `deliver` and point at `rk mux await --ready` and `rk mux send`.

### 6. Mode ladder: pane requires a capable rk

`dispatch.SelectMode` (`internal/dispatch/pane_mode.go`) descends pane → native → headless. Its pane rung gains one prerequisite, checked after tmux availability and the start command:

```
pane unavailable: rk not found
pane unavailable: rk too old (rk mux send lacks draft_present)
```

Automatic selection then descends to native (or headless when native is unavailable) with that text in the descent reason, which is how the "fall back to native, with one warning" decision lands: `fab dispatch resolve` shows it in `reason`, and `fab dispatch open`'s automatic-mode message names it, exactly as a missing tmux does today.

Explicit pane (`fab dispatch open`, `restart --pane`, `--server`) hard-errors before any state write, in `validatePane` (`cmd/fab/dispatch_start.go:555`), with a message that names the cause and the remedy (`brew upgrade hexokit`, or pass `--headless`).

`SelectMode` stays pure: the capability is a caller-supplied value like `TmuxAvailability` (for example `RKAvailability` with `available` / `rk not found` / `rk too old`). The probe (the `LookPath` + `rk mux send --help` read, cached once per process, stubbable in tests like `rkSentinelProbe`) lives with the rk seam in `internal/pane`. Both callers of `SelectMode` (`launchFlags.resolveMode` and `dispatchResolutionFor` in `cmd/fab/resolution.go`) supply it.

`fab dispatch ready`, `deliver`, `kill` and `reap` on an existing pane record with rk missing or too old fail with the same cause-and-remedy message.

### 7. Tests

- New table tests for the await mapping and the send-receipt mapping, with the rk runner stubbed (the existing `rkAwaitRunner` var pattern) and the JSON documents from §1 as fixtures.
- `SelectMode` table cases for the new prerequisite (rk missing, rk too old, explicit pane).
- `dispatch_ready_test.go`, `dispatch_deliver_test.go`, `dispatch_kill_test.go`, `dispatch_reap_test.go`, `dispatch_open_test.go`, `dispatch_restart_test.go`, `dispatch_status_test.go`, `dispatch_logs_test.go` updated to stub the rk calls in place of the scripted `PaneIO` fake. The record assertions (stash/restore, `Delivered`, history) keep their meaning; add the `submit_unverified` case (record stays delivered, stash not restored).
- Stub tests for the five removed verbs (exit 2, the pointer text), next to `removed_agent_test.go`.
- `gate_test.go` and `gate_rk_test.go` are rewritten to the single arm; the raw-arm and fail-open cases are deleted.
- The help-dump and any golden files that list `fab pane` verbs.

### 8. Kit skills and docs

- `src/kit/skills/_cli-fab-pane.md`: remove § capture, § process, § ready, § deliver, § kill under `fab pane`; rewrite the `fab pane` intro and § open; rewrite `fab dispatch` § ready, § deliver, § kill, § reap, § logs, § open, § start and § fab dispatch resolve for the single rk arm, the new descent reasons and the new failure reports.
- `src/kit/skills/_dispatch.md`: the pane readiness gate, the judgment-rounds carve-out (it allows raw `tmux … send-keys` to answer a first-run wall; re-point it at `rk mux send <pane> --key <name>` / `rk mux send <pane> "<text>"`), the stall guard, the peek command (`fab pane capture` → `rk mux capture`), and the delivery-failure branch (`submit_unverified`: inspect, never redeliver blind).
- `src/kit/skills/_cli-agents.md`, `_cli-external.md` ("The rk-less dispatch path uses the fab verbs" is no longer true), `_cli-fab.md` where it lists pane verbs.
- The embedded skill page `src/go/fab/cmd/fab/skill.md` and `docs/site/skill.md` if they name the removed verbs.
- Spec `docs/specs/harness-adapters.md`: the rk delegation amendment (`:39-41`) and the two-arm gate rules (`:174-178`, `:298-308`) become the single-arm rule with the native fallback.
- A migration note under `src/kit/migrations/` for the next minor: no user data changes; it tells an upgrading project that the five verbs are gone, that pane dispatch now needs a hexokit release with the delivery fixes, and how to check (`fab dispatch resolve apply`).
- PR evidence per `fab/project/context.md`: a `docs/demos/<name>.demo` exercising the removed-verb stubs and `fab dispatch resolve` with rk absent, run with `just demo <name> --before`.

## Affected Memory

- `runtime/pane-commands`: (modify) the five verbs are removed; `fab pane` keeps `map` and `open`; the readiness and delivery mechanics live in rk
- `runtime/dispatch`: (modify) `ready` / `deliver` / `kill` / `reap` call `rk mux`; the delivered-before-send record rule and receipt mapping; no retry; the rk prerequisite on the pane rung and the native descent
- `runtime/agent-primitives`: (modify) fab no longer owns a typed-delivery or probe primitive
- `runtime/runtime-agents`: (modify) the pointer to `fab pane` verbs
- `pipeline/execution-skills`: (modify) the readiness gate and judgment rounds as the sequencer sees them
- `distribution/kit-architecture`: (modify) only if it lists the pane verbs
- `_shared/context-loading`: (modify) only if it names a removed verb

## Impact

- **Go**: `internal/pane` (`gate.go`, `gate_rk.go`, `pane.go`, `create.go`), `internal/dispatch/pane_mode.go`, `cmd/fab/pane.go`, the five `pane_*` verbs and `pane_process_*`, `cmd/fab/dispatch_ready.go`, `dispatch_deliver.go`, `dispatch_kill.go`, `dispatch_reap.go`, `dispatch_logs.go`, `dispatch_start.go`, `dispatch_open.go`, `resolution.go`, a new removed-verb stub file, and the tests named in §7.
- **Kit**: `src/kit/skills/_cli-fab-pane.md`, `_dispatch.md`, `_cli-agents.md`, `_cli-external.md`, `_cli-fab.md`; a new `src/kit/migrations/` file.
- **Docs**: `docs/specs/harness-adapters.md`, `docs/site/skill.md`, the memory files above, a new `docs/demos/*.demo`.
- **External dependency**: a hexokit release that contains hexokit PR #1300. Until it is installed, the capability probe is false and every pane dispatch descends to native. The change is safe to merge before that release; pane mode simply stays off until rk is upgraded.
- **Toolkit standards**: removing CLI verbs and changing help text is a CLI-surface change — check against `shll standards` before finishing.
- **Not in scope**: hexokit changes; `fab pane map` (cli-layering part 8); pane spawn; renaming `rk` to `xk` across the kit.

## Open Questions

- hexokit's `rk mux await --ready --json` gives no `reason` for a draft or an uncertain probe, and `rk mux send --json` gives no `reason: gone` for a missing pane. fab maps what it gets (§2, §3) and would map the reasons if hexokit adds them. Should hexokit add them before its release?
- Should `dispatch.min_cols` / `dispatch.min_rows` default to rk's 80x20 floor (Assumption 11)?

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Pane mechanics are owned by hexokit and reached through `rk mux`; fab keeps dispatch choreography | Discussed — user decision, recorded in the hexokit plan doc and the hexokit intake | S:95 R:60 A:90 D:95 |
| 2 | Certain | The five `fab pane` verbs and fab's raw-tmux readiness/delivery arm are deleted, not ported | Discussed — user decision; the backlog item names the verbs | S:95 R:65 A:90 D:90 |
| 3 | Certain | Pane dispatch requires a capable rk; otherwise automatic selection descends to native, and explicit pane hard-errors | Discussed — user decision 8 in the plan doc; the ladder already descends pane → native → headless and already hard-errors a forced rung | S:90 R:75 A:90 D:85 |
| 4 | Certain | Stays in fab: pane spawn, the pane-PID identity check, `pane map`, `pane open`, liveness reads | Listed in the plan doc's "Stays in fab"; rk has no spawn counterpart | S:90 R:80 A:90 D:90 |
| 5 | Confident | The `BeforeSubmit` hook is replaced by saving `Delivered=true` before the rk call and settling from the receipt; no new record field or status word | The plan doc proposes a `delivering` marker with "maybe delivered" semantics; the existing `Delivered` flag already means exactly that between `BeforeSubmit` and Enter, so reusing it keeps the status contract unchanged | S:75 R:65 A:80 D:70 |
| 6 | Confident | `submit_unverified` keeps the record delivered and exits 1; every other failure restores the prior record | rk's contract: unverified means Enter was sent and must be inspected before resending; the other reasons mean Enter was withheld or not acknowledged | S:70 R:65 A:80 D:70 |
| 7 | Confident | No fab-side delivery retry | rk's engine owns its bounded recovery; a blind second send is what rk's contract forbids | S:65 R:75 A:80 D:70 |
| 8 | Confident | The capability probe is the token `draft_present` in `rk mux send --help`, cached once per process | Same style as the existing `parked` probe; verified absent in v3.28.1 and present at the PR head; the plan doc allows a help-text probe or a version check | S:70 R:85 A:85 D:75 |
| 9 | Confident | fab invokes the binary as `rk`, and kit prose keeps saying `rk` | Every existing fab call and kit skill uses `rk`; `xk` is the same binary; a rename is a separate sweep | S:55 R:85 A:75 D:65 |
| 10 | Confident | The shell-foreground precondition stays a fab-side tmux read of `#{pane_current_command}` | The plan doc suggested taking it from `rk mux process --json`, but that output has no foreground-command field (probed); the read is in the same read-only class as the identity check that stays | S:60 R:85 A:80 D:65 |
| 11 | Tentative | `narrow` is an error naming the geometry and the remedy; `dispatch.min_cols` / `min_rows` defaults stay 50 / 18 | The raw arm that used to absorb `narrow` is gone. Raising the defaults to 80 / 20 would avoid the error but would move every worker in a medium-width window into its own window, including hooked agents that never reach the floor | S:40 R:75 A:55 D:40 |
| 12 | Confident | `settled` on a non-shell pane maps to `parked`; a `draft_present` readiness failure maps to `parked`; other await failures are errors | The plan doc says to treat a draft as a parked pane for the judgment rounds; a stable screen with no recognizable input is the definition of `parked` | S:65 R:80 A:75 D:65 |
| 13 | Confident | `rk mux send` and `rk mux kill` are called with `--force` | fab's record-based gate has already decided; rk's agent-state gate would refuse a continuation just after the result file appears, and a dispatch kill targets a live worker on purpose. The plan doc says `--force` "where the dispatch gate already decided" | S:70 R:75 A:80 D:70 |
| 14 | Confident | The removed verbs stay as hidden stubs that exit 2 with a pointer | The `fab agent` removal precedent in this repo | S:60 R:90 A:85 D:75 |
| 15 | Confident | The change merges before the hexokit release; pane mode stays off until a capable rk is installed | The capability probe makes it safe; the user asked for the fab-kit half to proceed now | S:65 R:80 A:75 D:70 |

15 assumptions (4 certain, 10 confident, 1 tentative, 0 unresolved).
