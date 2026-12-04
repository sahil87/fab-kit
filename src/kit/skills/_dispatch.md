---
name: _dispatch
description: "Stage dispatch procedures for pipeline drivers, including model resolution, worker continuation, CLI adapters, pane readiness, prompt obligations, and escalation."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Pipeline Stage Dispatch

> Loaded by `/fab-ff`, `/fab-fff`, and `/fab-adopt` via `helpers:`, and by the `/fab-continue` sequencer before post-intake dispatch. `/fab-incognito` loads it as process context.

## Contents

- [Subagent Dispatch (Driver Skills)](#subagent-dispatch-driver-skills)
  - [Standard Subagent Context](#standard-subagent-context)
  - [Per-Stage Model Resolution](#per-stage-model-resolution)
  - [Worker Run History](#worker-run-history)
  - [Worker Continuation (native and pane arms)](#worker-continuation-native-and-pane-arms)
    - [Pane-arm continuation](#pane-arm-continuation-the-dispatch-present-branch)
  - [CLI-Adapter Dispatch](#cli-adapter-dispatch)
    - [The pane readiness gate](#the-pane-readiness-gate)
  - [Dispatch-Prompt Obligations](#dispatch-prompt-obligations-bind-all-three-adapters)
- [Stage Dispatch Procedure](#stage-dispatch-procedure)
- [Self-Managed Stage Dispatch (ship/review-pr)](#self-managed-stage-dispatch-shipreview-pr)
- [HexoKit (rk) Reference](#hexokit-rk-reference)

---

## Subagent Dispatch (Driver Skills)

Driver skills `/fab-ff` and `/fab-fff` dispatch stages in their multi-stage brackets; `/fab-adopt` dispatches the stages it runs, and `/fab-continue` sequences one stage at a time. `/fab-proceed` uses the native dispatch core in `_preamble.md` for its prefix steps and delegates pipeline-stage dispatch to `/fab-fff`.

Use the Agent tool and prompt pattern in `_preamble.md` § Subagent Dispatch (core) for native dispatch. A `general-purpose` subagent has full tool access (Read, Edit, Write, Bash, Agent) and can execute skill behaviors, modify files, and dispatch nested subagents.

### Standard Subagent Context

The required and optional project files and how to handle missing files are specified in `_preamble.md` § Subagent Dispatch (core).

### Per-Stage Model Resolution

Use the native model and effort seams in `_preamble.md` § Subagent Dispatch (core). The Agent tool accepts the Claude aliases `opus`/`sonnet`/`haiku`/`fable`. Native effort is advisory because session effort dominates (GitHub #64033/#39220). Effort is binding only when `--effort` rides a composed CLI command. Resolved strings pass through verbatim — fab validates no effort enum and corrects no incompatible pair. See `_cli-fab-pane.md` § fab dispatch resolve for the stage-to-gig-role map, the YAML schema, and when a model has no native alias.

User-directed overrides are per invocation and ride the same single `fab dispatch resolve <stage> -o yaml` call (`--cli`, `--model` and `--effort` are forwarded to gig only when supplied):

| Override kind | Binds where | Executable path |
|---------------|-------------|-----------------|
| Within-Claude `--model` / `--effort` | Native Agent-tool arm when the model is empty or aliasable | Use the two native seams above; an alias-less `--model` can produce a query-only `dispatch:` mapping because launch re-asks gig |
| Cross-CLI `--cli` | Native arm only; it **CANNOT move a stage onto CLI dispatch** because `fab dispatch start` takes no override flags and re-asks gig for the stage's role | A `dispatch:` mapping caused only by the override is not actionable; a non-Claude model has no native Agent-tool seam |
| gig setting (`gig preset`, a repo `gig.yaml`, a context hook) | gig, and so `fab dispatch resolve` and `fab dispatch start` alike | The cross-CLI lever, and the only one that reaches `fab dispatch start`; gig re-derives the model and effort from the new CLI's own fills, while a CLI with no fills resolves empty/inherit unless the preset also pins them |

A stage skill genuinely run without dispatch MAY report the configured profile but MUST NOT attempt to switch the session model.

### Worker Run History

On the native branch (`dispatch:` absent), the sequencer records every Agent-tool stage dispatch and every SendMessage continuation. Immediately before the tool call, run:

```sh
fab log dispatch <change> <stage> start --rung native --kind <fresh|continuation> [--cli <cli>] [--model <model>] [--effort <effort>]
```

Use `fresh` for an Agent call, with the surfaced `fab dispatch resolve <stage> -o yaml` values `result.cli`, `result.model` and `result.effort`. Omit flags whose values are empty. Use `continuation` for SendMessage and reuse the original worker's values from its launch. Log the receiving stage, such as `hydrate` for a handoff to `apply-{id}`.

When the stage result arrives, run `fab log dispatch <change> <stage> end --rung native --state done`. A returned `verdict: fail` or `status: failure` still counts as `done`. If the tool call itself errors, log the end with `--state failed`. A SendMessage acknowledgement leaves the run open until the receiving worker returns its stage result.

On a CLI landing (`dispatch:` present), `fab dispatch` records both events. The sequencer calls `fab log dispatch` only on the native branch. Inline stages in the light lane have no worker run to record.

### Worker Continuation (native and pane arms)

An auto-rework-capable driver continues its **apply** and **review** workers across rework cycles when reachable. In the full lane it also hands hydrate to the apply worker. See `_pipeline.md` § Auto-Rework Loop and Step 3.

The native arm reaches the worker by its named handle in the current sequencer session. The pane arm reaches the worker through its still-live tmux pane (§ Pane-arm continuation). Both arms use the same prompt rules, fallback, and profile fixity.

- **Naming.** On a native dispatch from an auto-rework-capable driver (`/fab-ff`, `/fab-fff`, and `/fab-adopt` when it consumes the loop), pass `name: "apply-{id}"` for apply in the full lane and `name: "review-{id}"` for review in both lanes. `{id}` is the 4-char change ID (e.g. `apply-tv3g`, `review-tv3g`).
- **Continuation.** On the native arm, use SendMessage to send the new instructions to the named worker and follow § Worker Run History. Build the prompt for the receiving stage.
  - **Apply.** Carry the **triaged findings** and the chosen **rework action**. Instruct the worker to re-read from disk every artifact the sequencer edited at that item, including `plan.md` each time, since its in-context copies predate the edits.
  - **Review.** Use the `pass: re-review` prompt inputs from `_pipeline.md` § Auto-Rework Loop item 4 and direct the worker to `_review.md` § Re-Review Pass.
  - **Hydrate (in the apply worker).** Target `apply-{id}` on the native arm. Instruct the worker to run `/fab-continue` Hydrate Behavior for this change and re-read `plan.md` and every memory file it will edit from disk.
  - **Every continuation prompt** carries § Dispatch-Prompt Obligations 1 and 3 (the native return value or the new stage's result file, `.fab-dispatch/{id}/hydrate-result.yaml` for a hydrate pane, and terminal `fab status refresh <change>`). Restate the block contract (return results only and run no `fab status` transition command). For native continuations and same-stage pane rework, omit the standard context files already held by the worker. A hydrate pane handoff carries all three obligations so the persisted prompt also works for a fresh worker on restart.
- **Fallback rule (load-bearing).** Continuation is an **optimization, never a correctness dependency**. On the native arm, attempt the send directly. A failed send is the unreachable signal. Dispatch fresh per the ordinary Stage Dispatch Procedure, including the full § Dispatch-Prompt Obligations, whenever the stage's worker is unreachable:

  | Unreachable because | Consequence |
  |---------------------|-------------|
  | The sequencer session was resumed or restarted (handles do not survive) | Fresh dispatch |
  | The harness has no named-agent / SendMessage capability | Fresh dispatch |
  | The send errors | Fresh dispatch |
  | The worker was never named (e.g. the stage went through the CLI adapter) | Fresh dispatch |

  For a fresh apply or review dispatch, re-establish the name wherever the native branch and naming capability exist so subsequent work can continue it. For a fresh re-review, include the same item-4 prompt inputs, including the previous findings and both tree OIDs, so the worker can run the same pass without prior context.
- **Profile fixity.** A continued worker keeps its original model and effort. Use § Stage Dispatch Procedure only on fresh dispatches, including fresh hydrate. Continued hydrate inherits the apply profile. Both stages map to the gig role `worker`.
- **Scope guard.** Apply continuation covers full-lane rework and hydrate. Review continuation covers rework in both lanes. Manual `/fab-continue` names and continues no worker. Dispatched ship and review-pr start fresh, and headless workers are non-resumable.

#### Pane-arm continuation (the `dispatch:`-present branch)

A pane worker writes its result and sits at its prompt after completion. Use verified delivery directly for continuation.

1. **Apply or review rework.** Write `.fab-dispatch/{id}/<stage>-continuation.md` using the continuation rules above. Run `fab dispatch deliver <change> <stage> --prompt-file .fab-dispatch/{id}/<stage>-continuation.md`. Verified delivery clears the previous cycle's result. A failed delivery leaves that result in place for the existing-record check.
2. **Hydrate.** Before the pane handoff, run the Existing-record check for `hydrate` in § CLI-Adapter Dispatch. Use its normal rows for an absent record or a record for a different worker. For a hydrate record sharing the apply pane, preserve that pane during the check. Compare the recorded pane and socket, and use `pane_pid` to distinguish a restart alias when both records carry it.
   - For a terminal shared record, proceed to the stage-progress check without reaping it. The handoff replaces that record.
   - For a running shared record, hold the replacement and continue observing hydrate. If the record is undelivered and read-only capture clearly shows its prompt was never submitted, use the persisted prompt to finish the existing handoff. Skip kill and reap during this check.
   - Run the stage-progress check for `hydrate` before replacing the record or delivering the unsubmitted prompt. If hydrate is already `done`, return its completion. For a new handoff, pipe the complete prompt into `fab dispatch open <change> hydrate --reuse-pane apply`. On successful open or when finishing an unsubmitted handoff, run `fab dispatch deliver <change> hydrate` directly against the persisted `hydrate-prompt.md`. Skip the sequencer's `ready` loop and judgment rounds.
3. After verified delivery, wait for and handle the result under the receiving stage per § CLI-Adapter Dispatch steps 2 and 3, including its restart budget. If a continued review qualifies for an automatic restart, use the fresh re-review fallback from § Worker Continuation within that budget. `fab dispatch restart` replays the launch prompt, which may describe an earlier pass.
4. **Fallback.** A reuse refusal or failed delivery is an unreachable signal and overrides the standing Failure rule. When falling back after reuse created the hydrate record, first run `fab dispatch kill <change> hydrate` to end the abandoned worker and unblock a fresh launch. Then follow the existing-record check and dispatch fresh with the full obligations, including the normal readiness gate on a pane landing.

### CLI-Adapter Dispatch

This section owns the launch, wait, recovery, and reap procedure. `_cli-fab-pane.md` § fab dispatch owns the commands' runtime details.

**Existing-record check.** Every sequencer (`/fab-ff`, `/fab-fff`, `/fab-adopt`, and manual `/fab-continue`) runs this check before any fresh launch for any stage on either branch (native Agent call, headless `start`, or pane `open`), regardless of reap timing. Check for `.fab-dispatch/{id}/<stage>.yaml`. If it exists, read its state with `fab dispatch status <change> <stage> --json`.

| Existing `<stage>` record | Before the fresh launch |
|--------------------------|-------------------------|
| None (no `.fab-dispatch/{id}/<stage>.yaml`) | Proceed to the stage-progress check below. |
| `running` with `delivered: false` | See `_cli-fab-pane.md` § deliver for marker semantics. Inspect the pane read-only with `fab pane capture [-L <server>] <pane>`, using `pane` and the optional `server` from the status JSON. If the screen clearly shows no work was submitted (still booting, at a first-run wall, or at an idle prompt with nothing submitted), run `fab dispatch kill <change> <stage>`, then launch. If it shows submitted work, the evidence is ambiguous, or capture fails, follow the live-worker row below. Never send keys to the pane during this check. |
| `running` otherwise | Hold the fresh launch. Observe the dispatch with step 2's `wait`, following the recovery policy below for timeout classification and the one-restart budget. A second worker for the same stage could edit `plan.md` and return a conflicting result. When the dispatch leaves `running`, re-read its status and follow the matching row. |
| `done`, `failed`, `failed (no-result)`, or `orphaned` | Run `fab dispatch reap <change> <stage>` before any replacement launch. See `_cli-fab-pane.md` § reap for the guard and its no-op cases. A CLI launch overwrites the record, so reap while it still identifies the old pane. |

On hydrate takeover, check the existing hydrate record before releasing a deferred apply pane. The two records can address the same pane. Follow § Pane-arm continuation if this sequencer opened a reused record and delivery failed.

Immediately before any fresh launch, re-read the stage's progress (`fab status progress-map <change> --json`). If the stage is `done`, return stage completion. Ship and review-pr workers finish their own stage. Otherwise, proceed and use only the result from the worker this sequencer prompts for that launch.

When `dispatch:` is present:

1. **Launch, by rung.** The two modes have different entries, because a pane worker is spawned and delivered to in separate steps. Defense-in-depth, not discovery: a mislabelled or stale-environment landing cannot launch wrong — `fab dispatch start` refuses a pane landing cleanly, naming `open` — and `_cli-fab-pane.md` § fab dispatch owns that refusal's mechanics.
   - **`rung: headless` — `fab dispatch start`.** Send the full stage prompt on stdin to `fab dispatch start <change> <stage>`. Pass no `--timeout` by default: `start`/`restart --timeout` bounds and KILLS the headless worker; `wait --timeout` in step 2 bounds only the OBSERVER. Use a start timeout only on explicit direction.
   - **`rung: pane` — `fab dispatch open`.** Run § The pane readiness gate below — `open` → gate → `deliver` — then continue at step 2. **Remember the landing for this stage** for step 3's deferred reaps.
2. **Wait (push, not poll).** Run blocking `fab dispatch wait <change> <stage> --timeout 300`, preferably as a background command through the harness notify-on-exit seam; use the same call in the foreground when that seam is unavailable. See `_cli-fab-pane.md` § wait for its timing, states, and exit codes. Never replace it with a `sleep`/`status` poll loop, and change the peek cadence only on explicit direction. A pane-mode no-progress timeout-return is the **stall guard**'s case — § The pane readiness gate owns it.
3. **Handle the printed state.** Use the table below. On `done`, read the result and follow the stage's reap timing. Deferred reaps keep panes available for continuation.

   | Stage | Reap `fab dispatch reap <change> <stage>` |
   |-------|-------------------------------------------|
   | apply | Defer until **hydrate is done** or the run stops or escalates for good |
   | review, sequencer with an auto-rework loop | Defer until **review passes**, the loop exhausts, or the run stops for good |
   | review, sequencer with no rework loop (manual `/fab-continue`) | Immediately after reading its `done` result |
   | every other stage | immediately after reading its `done` result, as before |

   At **done-read** the call needs no mode or config check: you are inside the `dispatch:`-present branch that just wrote this stage's record, so the record is there. The guard in `_cli-fab-pane.md` § reap handles mode, state, and config.

   The sequencer advancing past review takes any deferred **review** reap still due. The sequencer finishing hydrate takes the deferred **apply** reap. Manual `/fab-continue` takes any still-due apply reap before launching hydrate fresh, after the existing-record check.

   **Shared pane.** When hydrate reuses the apply pane, the hydrate record's reap at done-read satisfies the deferred apply reap. Never reap the apply record while hydrate occupies the pane, including during takeover or a stop with hydrate still running. On replay, reap a completed shared pane through the hydrate record if its reap is still due.

   **Arm gate.** For either deferred reap, call `fab dispatch reap <change> <stage>` only for a pane launch. If the landing is no longer in context, require an existing `.fab-dispatch/{id}/<stage>.yaml` with `pane:` for that launch. See `_cli-fab-pane.md` § reap for the runtime guard and re-reap behavior.

4. **Keep state after `done`.** See `_cli-fab-pane.md` § clean and § reap for the cleanup paths and state retained after reap.

| State | Meaning | Action |
|-------|---------|--------|
| `running` | Worker is live, or the wait bound expired | On timeout, take the read-only peek below, classify, and re-arm `wait` |
| `done` | Result exists; review `verdict: fail` remains a review outcome | Read `.fab-dispatch/{4-char-change-id}/{stage}-result.yaml`, reap per step 3's stage-aware timing, then follow § Stage Dispatch Procedure for transition ownership |
| `failed` | Worker/infrastructure exited non-zero, including `124`; not a review verdict | Surface `fab dispatch logs <change> <stage> --tail N`; restart only for a clearly transient signature and within budget |
| `failed (no-result)` | Clean exit without the required result; contract violation | Never treat as done and never restart; surface logs and escalate |
| `orphaned` | Worker died without a recorded exit | Spend the one automatic restart if available, then re-arm `wait`; otherwise escalate |

**Recovery policy — bounded, and the sequencer's alone.** A restarted stage resumes from artifact checkpoints and the persisted `{stage}-prompt.md`. For continued review, see § Pane-arm continuation step 3. `fab dispatch restart` re-derives mode from the current environment.

| State/event | Automatic restart? | Budget |
|-------------|--------------------|--------|
| `orphaned` | Yes | Spend the single restart, then re-arm `wait` |
| `failed` | No | MAY spend that same restart only when the log tail is clearly transient (provider 5xx, overload, or rate-limit exhaustion) |
| `failed (no-result)` | Never | Escalate; a contract violation needs eyes |
| Parked/dead-ended `running` worker | Kill, then restart | Spend the same single restart |

The budget is exactly ONE restart per stage dispatch. Track it exclusively in this sequencer's context and never read it back from disk or worker history. After context loss, at worst one extra restart occurs.

On every timeout-return of `fab dispatch wait`, take a read-only peek (`fab dispatch logs <change> <stage> --tail 40` for headless; the pane command below for pane mode) and classify:

| Classification | Action |
|----------------|--------|
| (a) Visibly progressing | Re-arm `wait`; peek again on its next timeout-return |
| (b) Parked at an error banner / dead-ended | `fab dispatch kill <change> <stage>`, then restart within the same budget; escalate if spent |
| (c) Waiting on genuine human input | Escalate without killing; a human may answer |
| (d) Delivered but silent — no result file, screen unchanged against the previous round | Follow the **stall guard** in § The pane readiness gate |

Escalation surfaces per-mode evidence, sends `rk notify` per § HexoKit (rk) Reference behind the fail-silent `command -v rk` gate, and stops on the existing failure path; it creates no state or transition. **The pipeline NEVER sends keys to a WORKER.** Its verb set against one is exactly **peek** (read-only), **kill**, **restart**, **notify**, **stop**, **reap**. Nudging and answering a delivered worker remain operator/user actions. The single carve-out is the **pre-delivery pane** — see § The pane readiness gate, where a pane that has not yet been delivered to is not yet a worker. Use `kill` for ungated recovery. Follow step 3 for the arm gate and shared-pane rule.

**Pane mode is an option inside the `dispatch:`-present branch, never a third branch:**

- Automatic mode passes no flag. Force `--pane` or `--headless` on `restart` only for a one-shot override. Forced prerequisites hard-error. See `_cli-fab-pane.md` § restart for re-resolution, § start for shared launch rules, flag exclusions, and exact automatic mode messages and descent reasons, § open for fresh pane prerequisites, and § fab dispatch resolve for the ladder and `reason` field.
- See `_cli-fab-pane.md` § status for the states reachable in pane mode. It inherits the same prompt, wait, recovery, and one-restart budget. Step 3 owns its immediate and deferred reaps.
- Pane output is tmux scrollback, not `{stage}.log`. Use `fab pane capture [-L <server>] <pane>` for peek/escalation — the socket rides `fab dispatch status <change> <stage> --json` (the `server` key) and the exact socket-included command is printed by `fab dispatch logs <change> <stage>`. A non-`ready` `fab dispatch ready` report carries the pane and its socket inline, so the gate needs no separate lookup.
- For the worker contract during steering, see § Dispatch-Prompt Obligations. Pane placement, column/sibling mechanics, identities, fallbacks, and the `opened …` / `delivered …` output forms live only in `_cli-fab-pane.md` § fab dispatch.

#### The pane readiness gate

Step 1's pane branch is **open → gate → deliver**, and only then step 2's `wait`. It exists because a freshly spawned agent TUI is not necessarily ready to be typed at: it may still be booting, or parked behind a trust dialog, a survey, or a login wall. Classifying that screen is mechanical (the runtime's job — delegated to `rk mux await --ready` when a sentinel-capable rk is on PATH, fail-open to fab's own raw-tmux probe; mechanics owned by `_cli-fab-pane.md` § fab dispatch ready); deciding what it wants is judgment (yours).

1. **`fab dispatch open <change> <stage>`** with the full stage prompt on stdin. The pane opens; nothing is delivered.
2. **Loop `fab dispatch ready <change> <stage>`** and branch on the reported word. Every non-`ready` report carries the pane, its socket, and a capture snippet, so you never need a second capture call.

   | Report | Do |
   |--------|-----|
   | `ready` | proceed to step 3 |
   | `booting` | wait briefly and re-probe. Boot re-probes do **NOT** consume judgment rounds; after **5 consecutive** `booting` reports treat the pane as `parked` and enter the rounds, so a TUI that never finishes starting cannot spin the loop forever |
   | `parked` | spend a **judgment round** (below) |

3. **`fab dispatch deliver <change> <stage>`**, then continue at step 2 of the numbered procedure (`wait`).

**Judgment rounds — the carve-out, and its bounds.** A freshly opened pane holds no stage context before successful delivery. In that window you MAY answer the wall yourself with raw `tmux [-L <server>] send-keys -t <pane> …`, reading the snippet to decide what it wants (raw sends first clear any pane mode — `_cli-agents.md` § Pre-Send Validation step 3 owns that guard). A reused pane holds stage context and must receive input only through verified delivery. If delivery fails, follow § Pane-arm continuation.

- **Budget: at most 2 rounds per gate.** Re-probe after each. Still not `ready` after the second ⇒ escalate.
- **Login and credential walls escalate IMMEDIATELY and are never answered** — no round is spent, whatever the budget's state.
- **Escalate, do not descend.** Gate exhaustion surfaces the capture evidence, sends `rk notify` behind the fail-silent `command -v rk` gate, and stops on the existing failure path, leaving the pane **alive** for a human. It does NOT fall back to headless: descent is a pre-launch capability decision, and re-making it here would silently change which adapter ran the stage.
- A wall that appears mid-stage escalates. When delivery was falsely verified, judgment rounds may resume only for a freshly opened pane that never received its prompt. A reused pane retains the apply context even if the hydrate prompt never landed. Follow the fresh-worker fallback in § Pane-arm continuation for that pane.

**Stall guard for a delivered-but-silent worker.** Apply this guard when the `wait` bound expires with `running`, the result file is absent, and the captured screen is unchanged from the previous round. Diagnose the stall from the capture before choosing an action. Readiness probes can type into a possibly live worker and must not be used for this check.

- If hydrate reused the apply pane, follow the fresh-worker fallback in § Pane-arm continuation. On resume, the shared pane identity in the apply and hydrate records identifies this case.
- For a freshly opened pane, a first-run wall or a bare shell prompt indicates that delivery never landed. Follow the judgment-round rules above. For any other screen, re-arm `wait`.

The gate **amortizes**: first-run walls are mostly workspace-scoped (trust is per-worktree-path), so the first gate pass in a checkout clears them for every later pane worker there and subsequent gates read `ready` on the first probe. It MAY also be run ahead of apply as a warm-up — same three steps, no special casing.

### Dispatch-Prompt Obligations (bind ALL THREE adapters)

**Whatever adapter dispatches a stage** — native Agent-tool, headless CLI, or interactive pane — the prompt handed to the worker MUST:

1. **Instruct the worker to produce `{stage}-result.yaml`** — for **both `fab dispatch` modes** a real file at `.fab-dispatch/{4-char-change-id}/{stage}-result.yaml`; for the **native adapter** the structural equivalent (the returned result). The result is the contract's success token — its **presence** is required for `done` (a clean exit without it is `failed (no-result)`). On the **pane** mode the result file is the *sole* completion signal (an interactive worker never exits on completion), so the obligation is load-bearing there rather than merely contractual. Minimal schema (3d):

   ```yaml
   # apply (mirrors "returns completion status or failure with task ID and reason")
   stage: apply
   status: success            # success | failure  — the WORKER/infra outcome
   summary: "12/12 tasks complete, tests green"
   # on failure only:
   failed_task: T007
   reason: "tests failing in internal/x after 3 attempts"
   ```

   ```yaml
   # review (mirrors "merged prioritized findings + pass/fail verdict")
   stage: review
   status: success            # the review RAN to completion (infra outcome)
   verdict: fail              # pass | fail  — the REVIEW outcome (distinct from status)
   findings:
     must_fix:
       - "basis: failing test — go test ./src fails TestSave at src/save_test.go:41"
     should_fix:
       - "src/x.md:41 — stale claim Y"
     nice_to_have: []
   summary: "1 must-fix, 1 should-fix, verdict fail"
   ```

   ```yaml
   # hydrate (mirrors "returns completion status")
   stage: hydrate
   status: success
   summary: "updated docs/memory/{domain}/{file}.md, regenerated indexes"
   ```

   ```yaml
   # ship (mirrors "returns PR URL or error")
   stage: ship
   status: success            # success | failure — the WORKER/infra outcome
   pr_url: "https://github.com/{owner}/{repo}/pull/{N}"
   summary: "committed, pushed, draft PR created"
   # on failure only:
   reason: "push rejected: …"
   ```

   ```yaml
   # review-pr (mirrors git-pr-review's three-class Step 6 outcome)
   stage: review-pr
   status: success            # the WORKER/infra outcome
   outcome: success           # success | failure | no-reviews — the Step 6 outcome class
   summary: "3 comments triaged: 2 fixed, 1 deferred"
   # on outcome: failure only:
   reason: "no PR found on this branch"
   ```

   The **`status` vs `verdict` split is load-bearing**: a completed review with `verdict: fail` is dispatch-state `done` (result present) — the sequencer then takes the normal review-fail path. Dispatch-state `failed` is reserved for worker/infrastructure failure. **A review result with `status: failure` carries no verdict** — the review could not run (e.g. `_review.md`'s diff-base preparation failed). The rule applies once the dispatch has reported `done` (a `failed` dispatch never reaches it — the recovery table in § CLI-Adapter Dispatch handles that). Every sequencer checks `status` before reading `verdict`: on `failure`, surface the result's `reason` and STOP with review left `active` for retry — run no `fail`, `reset` or `finish`, and count no rework cycle. Only a `status: success` result reaches the pass/fail branches. The review-pr **`status` vs `outcome` split mirrors it**: `outcome: failure` is dispatch-state `done` (result present), never dispatch-state `failed`; `outcome: no-reviews` is a successful no-op — `/git-pr-review` is a manual triage skill and never requests a review.
2. **Instruct the worker to read the standard subagent context files** from § Standard Subagent Context. Carry that instruction in every dispatch prompt on all adapters. For continuation prompts, follow § Worker Continuation.
3. **End with a terminal `fab status refresh <change>` epilogue** (the worker substitutes the 4-char change ID it was dispatched with) so the worker recomputes state from artifacts after finishing (the 3a pull-based recompute). This is the sole `fab status` command a dispatched block runs — see the block-contract carve-out below.

**Delivery mechanism varies; the obligations do not.** *How* the prompt reaches the worker is adapter-specific — the dispatched prompt itself (native), the command's **stdin** (headless CLI), or a **prompt file** plus a one-line **pointer** to it that `fab dispatch deliver` types into the interactive worker after `open` (pane). Compose the **dispatch** prompt content **identically in every case**: the pane worker that follows its pointer is reading the same block prompt, with the same three obligations above. Nothing about the prompt is written differently for the pane arm; only `fab dispatch` chooses how it is handed over. (A continuation message is not a dispatch — see obligation 2's carve-out.)

**Block-contract carve-out.** The universal block-contract line the dispatch sites carry — "do NOT run `fab status` commands; return results only" — is refined to prohibit `fab status` **transition** commands (`start`/`advance`/`finish`/`reset`/`fail`/`skip`) while **REQUIRING** the terminal `fab status refresh <change>`: refresh is a pull-based recompute, not a transition, so it does not violate the invariant that **the sequencer owns all transitions**. Every adapter's block prompt carries this carve-out — including a pane dispatch, where a user may converse with the worker mid-stage: **steering is contract-neutral**, so a steered worker still owes its result file and its terminal refresh, and still never runs a transition command.

For the transition exemption in ship and review-pr worker prompts, see § Self-Managed Stage Dispatch (ship/review-pr).

---

## Stage Dispatch Procedure

Use this procedure for each fresh post-intake stage dispatch, including continuation fallbacks. Intake runs in the main session. For the inline stages in `/fab-ff` and `/fab-fff`, see `_pipeline.md` § Light Lane.

1. Resolve the stage per `_preamble.md` § Subagent Dispatch (core). The surfaced YAML must show at least `result.cli`, `result.model`, `model_alias`, `result.effort`, and whether `dispatch:` is present. See `_cli-fab-pane.md` § fab dispatch resolve for the preference ladder, capability checks, descent reasons, and no-rung errors.
2. Run the existing-record check and re-read stage progress per § CLI-Adapter Dispatch, including for a native launch.
3. Branch only on the presence of the `dispatch:` key. If absent, use the native Agent tool through the model and effort seams in § Per-Stage Model Resolution and follow § Worker Run History. If present, use the CLI adapter in § CLI-Adapter Dispatch and select the launch verb by `dispatch.rung`. The mapping already carries the composed command with the resolved model and effort. Apply neither native seam, never execute `dispatch.command`, and do not resolve again for this dispatch.
4. Name the specific `/fab-continue` Behavior section in the worker prompt and carry § Dispatch-Prompt Obligations. For ship and review-pr, use § Self-Managed Stage Dispatch (ship/review-pr).
5. For review, use the one resolution for the single review worker. Include `change_type` from the change's `.status.yaml` in its prompt (preflight does not emit it; the reviewer uses it for the parsimony and deletion-candidate skip condition).
6. Read the result. The sequencer owns the stage transitions, with the ship and review-pr exceptions in § Self-Managed Stage Dispatch (ship/review-pr).

---

## Self-Managed Stage Dispatch (ship/review-pr)

Follow § Stage Dispatch Procedure for `ship` or `review-pr`. Use the same skill invocation on either branch:

| Stage | Worker invocation |
|-------|-------------------|
| `ship` | `/git-pr {name}` |
| `review-pr` | `/git-pr-review {name}` |

Pass the change's full folder name, as the caller already holds it, as `{name}`. A 4-char ID may match a PR type word such as `feat`, `docs`, or `test`. The skill uses the explicit name as a transient change override and checks the checked-out branch against it.

On the native arm, prompt a `general-purpose` subagent to invoke the skill with that argument. On the CLI arm, follow § CLI-Adapter Dispatch: launch with `fab dispatch start` on a headless landing or `open` → readiness gate → `deliver` on a pane landing, then follow its blocking wait and state handling. These stages are never named or continued (see § Worker Continuation). The "every other stage" row in § CLI-Adapter Dispatch step 3 reaps at done-read.

Carry § Dispatch-Prompt Obligations 1–3, including the `ship-result.yaml` or `review-pr-result.yaml` result (structural return value on native) and terminal refresh. Omit the block-contract transition prohibition. On every adapter the worker performs its own stage's `fab status` start, finish, or fail as applicable under the invoked skill. The sequencer uses its caller's only-if-still-active guard where specified to reconcile a transition the worker left outstanding. A pane worker still owes its result file and terminal refresh if steered mid-stage.

**Publish the dispatch end.** After the worker returns and the end is recorded by § Worker Run History (native) or by `fab dispatch wait` / `status` (CLI), the sequencer publishes history only when both conditions hold:

- Ship returned `status: success` with a nonempty `pr_url`, or review-pr returned `outcome: success` or `outcome: no-reviews`.
- `git branch --show-current` returns `{name}` or a branch containing `{name}` as a literal substring.

Check `git status --porcelain -- "fab/changes/{name}/.history.jsonl"`. If it reports a change, run `git add -- "fab/changes/{name}/.history.jsonl"`, then `git commit --only -m "Record {stage} dispatch end" -- "fab/changes/{name}/.history.jsonl"`, then plain `git push`. A clean file needs no commit or push. Unsuccessful outcomes and mismatched branches leave the end local. If a Git check, add, commit or push fails, warn and preserve the worker's outcome. Inline ship skips this step.

---

## HexoKit (rk) Reference

### Command Reference (delegated to `rk skill`; fab-owned usage in `_cli-external.md`)

Use `rk skill` for the tool's command surface. Follow `_cli-external.md` § Delegation and binary gate for the capability probe and version fallback. Its § Pipeline escalation send owns the `rk notify` message and title.
