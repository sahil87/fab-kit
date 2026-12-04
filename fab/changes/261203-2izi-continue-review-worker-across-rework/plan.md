# Plan: Continue the Review Worker Across Rework Cycles

**Change**: 261203-2izi-continue-review-worker-across-rework
**Intake**: `intake.md`

## Requirements

> Source of detail: `intake.md` § What Changes carries the current text, HEAD line refs and the
> intended wording for every edit below. The binding design is the plan doc
> `fab/plans/sahil/26-12-03-skill-optimization.md` (§ Decisions, § Rules, P1 Brief) — read it first.
> All skill edits are made in `src/kit/skills/`, never in `.claude/skills/` or `.agents/skills/`.

### Pipeline: Resume-first re-review

#### R1: Auto-Rework Loop item 4 continues the review worker
`src/kit/skills/_pipeline.md` § Auto-Rework Loop item 4 MUST be a resume-first re-review: the
sequencer reaches the existing review worker by the arm's own mechanism — the native handle
`review-{id}` (SendMessage) or the still-live review pane
(`fab dispatch deliver <change> review --prompt-file .fab-dispatch/{id}/review-continuation.md`) —
and falls back to a fresh Stage Dispatch Procedure run for `review` in every unreachable case. It
MUST state that the reviewer is continued whatever rework action item 2 chose, and that this holds
in both lanes. It MUST point at `_preamble.md` § Worker Continuation for the mechanics instead of
restating them. Items 1, 2, 3 and 5 and the cycle-count invariant blockquote MUST NOT change.

- **GIVEN** a `/fab-ff` or `/fab-fff` run whose first review returned `verdict: fail` on the native arm
- **WHEN** the rework cycle reaches item 4
- **THEN** the sequencer sends a continuation message to `review-{id}` instead of dispatching a new review worker
- **AND** if the send fails, it dispatches a fresh review worker with the full dispatch-prompt obligations

- **GIVEN** the same run with rework action "revise requirements"
- **WHEN** item 4 runs
- **THEN** the reviewer is still continued (no branch on rework type)

#### R2: Step 2 names the first review worker
`_pipeline.md` Step 2 MUST instruct the native branch to name the review worker `review-{id}` per
`_preamble.md` § Worker Continuation, in both lanes, and note that on the pane branch the pane
itself is the handle.

- **GIVEN** a light-lane run on the native arm
- **WHEN** Step 2 dispatches review
- **THEN** the Agent call names the worker `review-{id}`

#### R3: Light Lane and Worker release reflect review continuation
`_pipeline.md` § Light Lane MUST say review stays a dispatched worker in both lanes (never inline),
with the first review a fresh dispatch and each re-review continuing it; its Rework bullet MUST
scope "full-lane-only" to apply-worker continuation. § Worker release MUST release the review
worker at the same moments as the apply worker (review passes, or the loop stops at exhaustion), in
both lanes, pointing at `_preamble.md` § CLI-Adapter Dispatch step 3 for the pane reap. The Shared
Error Handling "Review fails" row MUST NOT say "fresh re-review".

- **GIVEN** a reader of § Light Lane
- **WHEN** they read the Dispatched and Rework bullets
- **THEN** nothing claims a re-review is a fresh worker or that continuation is full-lane-only for review

### Dispatch: Worker Continuation covers review

#### R4: § Worker Continuation owns review continuation
`src/kit/skills/_preamble.md` § Worker Continuation (including § Pane-arm continuation) MUST cover
both the apply and the review worker: naming (`review-{id}`), the review continuation prompt's
content rules, the fallback, profile fixity (no `fab dispatch resolve review -o yaml` on the resume
path), and a scope guard that reads: apply and review workers, inside the auto-rework loop only;
apply continuation full-lane-only; review continuation in both lanes; a sequencer with no rework
loop (manual `/fab-continue`) continues nothing; hydrate and every other stage dispatch fresh;
headless non-resumable. The sentence "Review workers are never named and never continued" and the
reviewer-independence parenthetical MUST be removed. The existing apply rules MUST remain intact.

The review continuation prompt's content rules MUST be: re-compute the diff against the base;
re-read `plan.md` and any file the sequencer edited from disk; review the current state in full
(every applicable `_review.md` check, earlier findings being context, not a checklist); return a
complete findings set and verdict; carry Dispatch-Prompt Obligations 1 and 3 and the block
contract; not re-carry the standard subagent context files.

- **GIVEN** a sequencer on the pane arm whose review pane is still live after a fail verdict
- **WHEN** it follows § Pane-arm continuation
- **THEN** it writes `.fab-dispatch/{id}/review-continuation.md` under the review content rules and runs `fab dispatch deliver <change> review --prompt-file …`
- **AND** any delivery failure sends it to a fresh open → gate → deliver

#### R5: Review joins apply as a deferred reap
`_preamble.md` § CLI-Adapter Dispatch step 3 MUST defer the review pane's reap when the dispatching
sequencer runs the auto-rework loop: not at done-read; reaped when review passes, or when the loop
exhausts or the run stops for good; and only when the review launch landed on the pane arm
(`.fab-dispatch/{id}/review.yaml` exists and carries a `pane:`). A review dispatched by a sequencer
with no rework loop (manual `/fab-continue`) MUST still be reaped at done-read. The arm gate MUST be
stated once for both deferred reaps. The apply row MUST be unchanged in substance.

- **GIVEN** a `/fab-fff` run on the native arm (no `.fab-dispatch/{id}/review.yaml`)
- **WHEN** review passes
- **THEN** no `fab dispatch reap <change> review` is run

- **GIVEN** a manual `/fab-continue` review on the pane arm
- **WHEN** the verdict is read
- **THEN** the review pane is reaped immediately

### Skills: Consistency of the manual path and the reviewer's own file

#### R6: `/fab-continue` states that manual reviews dispatch fresh
`src/kit/skills/fab-continue.md` Review Behavior MUST say, in one clause where it describes
dispatch, that a manual `/fab-continue` review always dispatches a fresh worker and that only the
drivers' Auto-Rework Loop continues its reviewer.

- **GIVEN** a reader comparing `/fab-continue` with `_pipeline.md`
- **WHEN** they read Review Behavior's opening blockquote
- **THEN** the difference between the manual path and the driver loop is stated

#### R7: `_review.md` tells a continued reviewer to re-run the whole procedure
`src/kit/skills/_review.md` § Review Agent Dispatch MUST carry one line saying a continued reviewer
re-runs the whole procedure on the current diff, pointing at `_preamble.md` § Worker Continuation
for the prompt rules.

- **GIVEN** a continued reviewer that re-reads `_review.md`
- **WHEN** it reaches § Review Agent Dispatch
- **THEN** it finds the instruction to re-run every check on the current diff

#### R8: The CLI reference is stage-accurate
`src/kit/skills/_cli-fab-pane.md` MUST NOT describe continuation delivery or the deferred reap as
apply-only (§ deliver `--prompt-file` bullet; § reap "deferred apply reap"). No command signature
changes.

- **GIVEN** `_cli-fab-pane.md` § deliver and § reap
- **WHEN** read after this change
- **THEN** both name apply and review (or are stage-neutral)

### Docs: Memory, specs and user-facing text state present truth

#### R9: Memory is rewritten, not appended
`docs/memory/pipeline/execution-skills.md` MUST describe worker continuation as covering apply and
review; the Design Decision on continuation MUST include review continuation, drop "Reusing the
review worker too" from **Rejected**, and record the trade-off (a continued reviewer is not
independent of its own earlier verdict; accepted for speed and simplicity, user decision
2026-12-03); "Review Never Runs Inline in Either Lane" MUST keep the dispatch rule and drop the
always-fresh claim. `docs/memory/runtime/dispatch.md` MUST describe review as a deferred reap
inside the rework loop and update the "Stage-aware reap timing is wiring" decision accordingly.
Memory bodies MUST state present truth with no transition narration.

- **GIVEN** `docs/memory/pipeline/execution-skills.md` after this change
- **WHEN** grepped for "never named", "fresh-worker rule" or "Reusing the review worker too"
- **THEN** no hit claims review workers are excluded from continuation

#### R10: Specs and user-facing docs carry no stale fresh-reviewer claim
`docs/specs/harness-adapters.md`, `docs/specs/skills.md` and `docs/specs/glossary.md` MUST be
updated wherever they say review is always fresh, never continued, or that continuation and
deferred reap are apply-only. `README.md` and `docs/site/workflows.md` MUST NOT say each re-review
uses a fresh sub-agent. Statements that remain true (review is dispatched in both lanes; a manual
`/fab-continue` review is fresh; the first review is fresh) MUST be kept.

- **GIVEN** the verification grep in `intake.md` § Verification
- **WHEN** run over `src/kit docs/specs docs/memory docs/site README.md`
- **THEN** every remaining hit outside historical files is true as written

### Non-Goals

- Any Go change (`fab dispatch deliver` already accepts the review stage)
- The cycle-count choreography and the invariant blockquote's Go citations (C1)
- `fab-adopt.md` edits beyond fixing a direct contradiction (it inherits through the loop)
- Hydrate-in-apply-worker (P2), moving dispatch text into `_dispatch` (L1), prose trimming (S1)
- Migrations — no user data changes

### Design Decisions

#### Worker Continuation Covers Apply and Review, With a Mandatory Fresh Fallback
**Decision**: The auto-rework loop continues both its apply worker (full lane) and its review worker (both lanes) across cycles on the native and pane arms; every unreachable case falls back to a fresh dispatch with the full dispatch-prompt obligations. The reviewer is continued whatever rework action was chosen.
**Why**: A fresh reviewer per cycle pays a cold start (re-reading the always-load layer, `_review.md`, the artifacts and the whole diff) for a small rework delta — re-reviews measured a 6.3 min median against 5.1 min for first reviews. A continued reviewer is not independent of its own earlier verdict; this is accepted for speed and simplicity (user decision 2026-12-03) and mitigated by a continuation prompt that forces a full re-review of the current state. Independence from the apply author is kept: review is never inline.
**Rejected**: Continuing the reviewer only for "fix code" and dispatching fresh for plan or requirements revisions — a branch on rework type; one simple rule was chosen. Keeping review always fresh — the reviewer-independence design this reverses.
*Introduced by*: 261203-2izi-continue-review-worker-across-rework

#### Review Reap Is Deferred Only Where a Rework Loop Runs
**Decision**: The review pane's reap is deferred (until review passes or the loop exhausts) only for a sequencer running the auto-rework loop; a manual `/fab-continue` review is reaped at done-read. The timing stays skill wiring; `DecideReap` is untouched.
**Why**: The pane must survive to be a continuation target, but a sequencer with no loop never continues its reviewer, so deferring there would leave a pane nothing reaps.
**Rejected**: Deferring for every review dispatch (strands the manual pane). A stage list or flag in Go (duplicates a decision the caller owns).
*Introduced by*: 261203-2izi-continue-review-worker-across-rework

## Tasks

### Phase 1: Setup

- [x] T001 Read `fab/plans/sahil/26-12-03-skill-optimization.md` in full (Decisions, Current state, Rules, P1 Brief) and `intake.md` § What Changes; re-verify the HEAD line refs in `src/kit/skills/_pipeline.md`, `_preamble.md`, `fab-continue.md`, `_review.md`, `_cli-fab-pane.md` before editing <!-- R1 -->

### Phase 2: Core Implementation

- [x] T002 `src/kit/skills/_preamble.md` § Worker Continuation and § Pane-arm continuation: widen to the review worker — intro, Naming (`review-{id}`), review continuation prompt content rules, stage-neutral Fallback wording, Profile fixity for review, rewritten Scope guard, per-stage continuation prompt file and `deliver` command (intake § 6) <!-- R4 -->
- [x] T003 `src/kit/skills/_preamble.md` § CLI-Adapter Dispatch: add the review row(s) to the step 3 reap table, state the arm gate once for both deferred reaps, and adjust the "deferred apply reap" wording in step 1's pane bullet, step 3's lead-in and the pane-mode bullet (intake § 7) <!-- R5 -->
- [x] T004 `src/kit/skills/_pipeline.md`: Step 2 names `review-{id}`; Auto-Rework Loop item 4 becomes the resume-first re-review (always continue, both lanes, pointer to § Worker Continuation); leave items 1, 2, 3, 5 and the invariant blockquote untouched (intake § 1, § 2) <!-- R1 R2 -->
- [x] T005 `src/kit/skills/_pipeline.md`: § Light Lane "Dispatched" and "Rework" bullets, § Worker release (review worker, both lanes, same moments), Shared Error Handling "Review fails" row (intake § 3, § 4, § 5) <!-- R3 -->
- [x] T006 [P] `src/kit/skills/fab-continue.md` Review Behavior blockquote: one clause that manual reviews dispatch fresh; confirm Normal Flow contract item 3 and § Verdict Pass need no edit (intake § 8) <!-- R6 -->
- [x] T007 [P] `src/kit/skills/_review.md` § Review Agent Dispatch: one line for a continued reviewer (intake § 9) <!-- R7 -->
- [x] T008 [P] `src/kit/skills/_cli-fab-pane.md`: § deliver `--prompt-file` bullet and § reap wording, no signature change (intake § 10) <!-- R8 -->

### Phase 3: Integration & Edge Cases

- [x] T009 `docs/memory/pipeline/execution-skills.md`: rewrite the worker-continuation paragraph and bullets, the per-cycle choreography and light-lane paragraphs, the continuation Design Decision (review included, trade-off recorded, Rejected updated) and "Review Never Runs Inline in Either Lane"; check the rework-option bullets and the `_pipeline.md` extraction decision; present-truth style, no transition narration (intake § 11) <!-- R9 -->
- [x] T010 [P] `docs/memory/runtime/dispatch.md`: § `fab dispatch reap` timing paragraph, the "Stage-aware reap timing is wiring" decision, and any other apply-only continuation or deferred-reap sentence (intake § 12) <!-- R9 -->
- [x] T011 [P] `docs/specs/harness-adapters.md`: continuation scope, pane-arm "apply-only scope", stage-aware reap moment, following the file's amendment convention (intake § 13) <!-- R10 -->
- [x] T012 [P] `docs/specs/skills.md` (lines ~73, 115, 117, 532, 548, 550, 598, check 805) and `docs/specs/glossary.md` Worker continuation entry; re-grep `architecture.md` and `stage-models.md` (intake § 13) <!-- R10 -->
- [x] T013 [P] `README.md` (~line 383) and `docs/site/workflows.md` (~line 81): one-sentence fixes, after reading `shll standards readme-extraction` (intake § 14) <!-- R10 -->

### Phase 4: Polish

- [x] T014 Sibling sweep and verification: read `src/kit/skills/fab-adopt.md`, `fab-ff.md`, `fab-fff.md`, `fab-proceed.md` for contradictions; run the verification grep from `intake.md` § Verification and resolve every stale hit; run `go test ./...` in `src/go/fab-kit` and `src/go/fab`; confirm no `src/kit/**` edit cites a fab-kit-only path <!-- R1 R3 R4 R5 R9 R10 -->

### Phase 5: Rework (cycle 1)

<!-- rework: review cycle 1 failed with 3 must-fix and 1 should-fix; action "revise plan" -->

- [x] T015 `src/kit/skills/_review.md` § Review Agent Dispatch: make the reviewed state the **current worktree**, in the one place every review prompt (initial, restarted, fallback, continued) reads it — diff from the resolved merge base to the worktree (`git diff "$base"`, so staged and unstaged rework is included), changed-file list from the same range, plus new files from `git ls-files --others --exclude-standard`. Then make `src/kit/skills/_preamble.md` § Worker Continuation's Review rule point at that owner instead of restating the commands, and drop "include the same instructions for reviewing the current state" from `src/kit/skills/_pipeline.md` item 4 (the fresh prompt gets it from `_review.md`). Reason: `fab dispatch restart` re-delivers the persisted `review-prompt.md`, not `review-continuation.md`, so a restarted re-review would otherwise review `...HEAD` and miss the cycle's uncommitted rework <!-- R4 -->
- [x] T016 `src/kit/skills/_preamble.md` § Pane-arm continuation step 3: before opening a replacement pane on the fallback path, reap the superseded pane — `fab dispatch reap <change> <stage>` under the same arm gate as the deferred reaps (the stage's record exists and carries `pane:`), while that record still identifies the old pane; a fresh `open` overwrites the record, after which nothing can reap the old pane. Confirm the wording against `src/kit/skills/_cli-fab-pane.md` § reap (exit 0 for an already-gone pane and for a not-`done` state; non-zero only for a missing record) <!-- R4 -->
- [x] T017 `src/kit/skills/_pipeline.md` § Worker release: remove the closing sentence "Hydrate (Step 3) and every later stage always dispatch a fresh worker." — the section now covers both lanes, and the light lane runs hydrate (and ship) inline; Step 3 and the driver's ship step own their execution path <!-- R3 -->
- [x] T018 `src/kit/skills/_pipeline.md` Auto-Rework Loop item 4 fallback: the fresh replacement reviewer is dispatched with the same target **and review mode** as the worker it replaces (an autonomous `/fab-adopt` run reviews in `mode: diff-only`), not unconditionally "the Step 2 target" <!-- R1 -->
- [x] T019 Propagate T015–T018 to the restatements: `docs/memory/pipeline/execution-skills.md`, `docs/memory/runtime/dispatch.md`, `docs/specs/harness-adapters.md`, `docs/specs/skills.md`, `docs/specs/glossary.md` wherever they describe the review continuation prompt, the fallback, or worker release; then re-run the verification grep from `intake.md` § Verification, `go test ./...` in `src/go/fab-kit` and `src/go/fab`, and `fab docs-index docs/memory --check` <!-- R9 R10 -->

### Phase 6: Rework (cycle 2)

<!-- rework: review cycle 2 failed with 2 must-fix; action "revise plan" -->

- [x] T020 `src/kit/skills/_preamble.md` § CLI-Adapter Dispatch step 3 (the deferred-reap paragraph, which owns the arm gate): state the supersede rule once — whenever a stage with a deferred reap is about to be launched **fresh** on the pane arm while `.fab-dispatch/{id}/<stage>.yaml` already exists and carries `pane:` (a continuation fallback, **or a resumed sequencer re-dispatching the stage**, e.g. a run interrupted between `fail review` and `reset apply` whose failed reviewer's pane is still live), run `fab dispatch reap <change> <stage>` on the existing record first, because the fresh launch overwrites the record and nothing can reap the old pane afterwards. Make § Pane-arm continuation step 3 (the T016 sentence) point at that rule instead of carrying its own copy, and make `src/kit/skills/_pipeline.md` § Resumability point at it in one clause where a resumed run re-enters Step 2 <!-- R5 -->
- [x] T021 `docs/memory/runtime/dispatch.md`: remove the two unconditional-reap statements — the § `fab dispatch reap` Exit codes paragraph ("the sequencer calls reap unconditionally after every `done`") and the Design Decision "Reap is a distinct verb from kill, and owns its whole guard in Go" ("calls it unconditionally and dumbly after reading a `done` result") — and state the stage-specific timing by reference to the timing paragraph in the same section; then sweep `docs/memory/` and `docs/specs/` for any other "reap after every `done`" claim <!-- R9 -->
- [x] T022 Propagate T020 to the restatements (`docs/memory/pipeline/execution-skills.md`, `docs/memory/runtime/dispatch.md`, `docs/specs/harness-adapters.md`) where they describe the deferred reaps or resumability; re-run the verification grep from `intake.md` § Verification, `go test ./...` in `src/go/fab-kit` and `src/go/fab`, and `fab docs-index docs/memory --check` <!-- R9 R10 -->

### Phase 7: Rework (cycle 3)

<!-- rework: review cycle 3 failed with 3 must-fix and 1 should-fix; action "revise plan" -->

- [x] T023 `src/kit/skills/_preamble.md` § CLI-Adapter Dispatch step 3 "Superseding a deferred pane": make the rule adapter-neutral — it applies before **any** fresh replacement dispatch of a deferred-reap stage (pane `open`, headless `start`, or native), not only before a pane launch; a headless `start` also overwrites the pane record with its own PID record, leaving the old pane unreachable by reap. Update the pointer wording in `src/kit/skills/_pipeline.md` § Resumability ("before a fresh pane launch") to match <!-- R5 -->
- [x] T024 `src/kit/skills/_pipeline.md` § Resumability (Boundary replay): when a resumed run finds review already `done`, replay **Worker release** (idempotent and arm-gated — an already-reaped or absent pane is a no-op) before replaying the review-pass boundary, so a stop between `finish review` and the release (e.g. a failing review post-hook) cannot leave the apply or review pane open through hydrate <!-- R3 -->
- [x] T025 `docs/memory/pipeline/change-lifecycle.md` (~line 174, "Pipeline shortcuts"): remove the claim that review stays a fresh dispatched worker in both lanes, or limit it to the initial dispatch and the fallback. Then sweep **every** file under `docs/memory/` and `docs/specs/` (not only the ones in the intake's list) for a fresh-reviewer, apply-only-continuation or reap-after-every-done claim; a claim about manual `/fab-continue` or about the first review stays <!-- R9 R10 -->
- [x] T026 `docs/specs/harness-adapters.md` (~line 397, the standard-context obligation): the exemption for continuation covers a continuation prompt delivered to a completed **pane** worker as well as a message to a named native worker, consistent with the pane contract earlier in the same file <!-- R10 -->
- [x] T027 Pane-lifetime audit, then verification. Enumerate every point at which an apply or review pane can be left alive — pass, exhaustion, a stop for good, each fallback on each adapter, and each resume point (`review: failed`, between `fail review` and `reset apply`, review `done` with release not yet run) — and confirm each has exactly one owner that reaps it under the arm gate; fix any gap in `src/kit/skills/_preamble.md` / `_pipeline.md` and propagate to `docs/memory/pipeline/execution-skills.md`, `docs/memory/runtime/dispatch.md`, `docs/specs/harness-adapters.md`. Then re-run the verification grep from `intake.md` § Verification, `go test ./...` in `src/go/fab-kit` and `src/go/fab`, and `fab docs-index docs/memory --check` <!-- R5 R9 R10 -->

### Phase 8: Manual rework (after loop exhaustion)

<!-- rework: review failed after 3 auto-rework cycles with 1 must-fix; user chose "revise plan" via /fab-continue and added three items (fab-adopt diff consistency, untracked-file scope, restore preamble rationale) -->

- [x] T028 `src/kit/skills/_preamble.md` § CLI-Adapter Dispatch step 3 "Superseding a deferred pane": a dispatch that still reads `running` is never superseded. Before reaping and dispatching a replacement **on any adapter** (native Agent call, headless `start`, pane `open`), check the existing record's state; while it is `running`, apply the existing wait and recovery procedure (step 2's `wait`, the timeout classification and the one-restart/kill budget) until it is no longer running, and only then reap and dispatch the replacement — `fab dispatch reap` is a no-op on a running pane, so reaping alone would leave two workers for one stage, both able to edit `plan.md` and return different verdicts. State this once in the supersede rule; § Pane-arm continuation step 3's sentence "If the old dispatch is still running, use … wait and recovery rules …" becomes part of its pointer to that rule rather than a second copy <!-- R5 -->
- [x] T029 `src/kit/skills/fab-adopt.md` Step 0 item 4 (~lines 64–72): capture the adopted diff from the merge base to the **current worktree** — `git diff "$base"`, `git diff --name-only "$base"`, plus new files from `git ls-files --others --exclude-standard` — so the reconstructed intake and plan describe the same changes the reviewer reviews and `/git-pr` ships (it stages uncommitted work with `git add -u`). Update the matching input description in `src/kit/skills/_generation.md` § Intake-from-Diff Procedure ("Inputs", ~lines 157–160) and any other `...HEAD` statement of the adopted diff in those two files. Do not otherwise change `/fab-adopt` <!-- R4 -->
- [x] T030 `src/kit/skills/_review.md` § Review Agent Dispatch: replace "Add untracked files in scope to the changed-file list" with a defined scope — every file `git ls-files --others --exclude-standard` lists is part of the change (the boundary commit stages it), **except**, in `diff-only` mode, the change's own `fab/changes/{name}/` folder, which holds artifacts reconstructed from the diff rather than adopted work <!-- R4 -->
- [x] T031 `src/kit/skills/_preamble.md`: restore two explanations trimmed earlier in this change, each as one sentence beside the rule it explains — (a) in step 3's deferred-reap paragraph: on the native arm (the default `dispatch.mode`) the stage wrote no record, so an ungated `fab dispatch reap` exits non-zero and the Failure rule halts the pipeline right after a passing review; (b) in § Worker Continuation "Profile fixity": re-resolving on a resume would surface a value the cycle cannot honor. No other rewording <!-- R4 R5 -->
- [x] T032 Propagate T028–T030 to the restatements — `docs/memory/pipeline/execution-skills.md` (worker continuation, § `/fab-adopt`), `docs/memory/runtime/dispatch.md` (reap and supersede), `docs/specs/harness-adapters.md`, `docs/specs/skills.md` (`/fab-adopt` section, review diff) and any other memory or spec file that states the adopted diff as `...HEAD` or describes superseding a pane; memory states present truth with no transition narration. Then re-run the verification grep from `intake.md` § Verification, `go test ./...` in `src/go/fab-kit` and `src/go/fab`, and `fab docs-index docs/memory --check` <!-- R9 R10 -->

### Phase 9: Manual rework 2 (state table)

<!-- rework: fifth review failed with 2 must-fix and 1 should-fix; user chose "revise plan — rewrite the supersede rule as a state table" via /fab-continue -->

- [x] T033 `src/kit/skills/_preamble.md` § CLI-Adapter Dispatch: **replace** step 3's "Superseding a deferred pane" paragraph with one **existing-record check**, placed where both branches pass through it — after the `dispatch:`-absent/present branch table and its ladder paragraph, before "When `dispatch:` is present:" — and stated as binding **before any fresh launch of a stage, on either branch (native Agent call, headless `start`, pane `open`), by any sequencer (`/fab-ff`, `/fab-fff`, `/fab-adopt`, manual `/fab-continue`), for every stage**. It is not conditioned on the deferred-reap rows or on the incoming sequencer's reap policy. Content: read `.fab-dispatch/{id}/<stage>.yaml`; if present, read its state with `fab dispatch status <change> <stage> --json`; then act by this table, which covers every state `status` can report:

  | Existing `<stage>` record | Before the fresh launch |
  |---|---|
  | None (no `.fab-dispatch/{id}/<stage>.yaml`) | Nothing — launch |
  | `running` with `delivered: false` (a pane that was opened but never handed its prompt) | `fab dispatch kill <change> <stage>`, then launch. The pane holds no stage context (§ The pane readiness gate), so nothing is lost, and waiting on it would never end — it has no prompt to answer |
  | `running` otherwise (a live worker: a delivered pane, or a headless process) | Do **not** launch. Observe it per step 2 (`wait`) and the recovery policy, including the timeout classification and the one-restart budget, until it leaves `running`; then re-read this table. A second worker for the same stage could edit `plan.md` and return a conflicting result |
  | Any other state (`done`, `failed`, `failed (no-result)`, `orphaned`) | `fab dispatch reap <change> <stage>`, then launch. The Go guard reaps a live `done` pane and reports a no-op for everything else (a headless record, a pane already gone, `dispatch.reap_done: false`), exiting 0; a CLI launch overwrites the record, after which the old pane could no longer be reaped |

  Add one sentence after the table: a result produced by a worker this sequencer did not hand its prompt to is not taken as this launch's result — the launch proceeds after the check. Keep step 3's reap-timing table and the arm-gate paragraph for the deferred reaps as they are (they govern release at pass/exhaustion, which is a different moment). Verify the table against `src/kit/skills/_cli-fab-pane.md` § status, § kill, § reap and § open (refuse-if-running) and correct any row that contradicts the reference <!-- R5 -->
- [x] T034 Point the existing references at the new owner and delete their own copies: `src/kit/skills/_preamble.md` § Pane-arm continuation step 3 (the "If the old dispatch is still running…" and "supersede rule" sentences collapse to one pointer at the existing-record check), `src/kit/skills/_pipeline.md` § Resumability (the clause added earlier in this change), and anywhere else `src/kit/skills/` says "supersede rule". `_pipeline.md` § Stage Dispatch Procedure and `fab-continue.md`'s dispatch contract already send every launch through § CLI-Adapter Dispatch; confirm their wording still reaches the check on the native branch and add at most one clause where it does not <!-- R5 -->
- [x] T035 `src/kit/skills/fab-adopt.md` Step 0 item 4: before reading any untracked file's contents or creating the change, apply `/git-pr`'s expected-area guard for untracked files (`git-pr.md` Step 3a item 1 owns the definition of the expected write areas — point at it, do not restate the areas): an untracked file outside the expected areas → STOP before any mutation, with a message in the idiom of that guard ending "…then re-run /fab-adopt". Staged additions and untracked files inside the expected areas still take part in the adopted diff <!-- R4 -->
- [x] T036 Propagate T033–T035 to the restatements — `docs/memory/pipeline/execution-skills.md`, `docs/memory/runtime/dispatch.md`, `docs/specs/harness-adapters.md`, `docs/specs/skills.md` and any other memory or spec passage that describes superseding a pane, waiting on a running dispatch before a replacement, or `/fab-adopt`'s Step 0 guards; state present truth, no transition narration, and prefer one short statement plus a pointer at the skill over a second copy of the table. Then re-run the verification grep from `intake.md` § Verification, `go test ./...` in `src/go/fab-kit` and `src/go/fab`, and `fab docs-index docs/memory --check` <!-- R9 R10 -->

### Phase 10: Manual rework 3 (final pass)

<!-- rework: sixth review failed with 2 must-fix and 2 should-fix; user chose "fix these four, then accept" via /fab-continue -->

- [x] T037 `src/kit/skills/_preamble.md` existing-record check, row "`running` with `delivered: false`": do not kill on the flag alone — the CLI submits the prompt before it records delivery, so a delivering process that died in between leaves `delivered: false` on a worker that is already executing. Make the row: peek read-only first (`fab pane capture`, with the socket from the status JSON); if the screen shows a pane that has not been handed work (still booting, a first-run wall, an idle prompt with nothing submitted) → `fab dispatch kill <change> <stage>`, then launch; if it shows submitted work, or the state is ambiguous → treat it as a live worker and follow the next row (wait and recovery). Never send keys to it <!-- R5 -->
- [x] T038 Worker release on takeover: `src/kit/skills/_preamble.md` § CLI-Adapter Dispatch step 3 (the deferred-reap paragraph, the owner) states that a deferred reap still due is taken by **whichever sequencer next advances the change past review** — it is idempotent and arm-gated, so replaying it is safe. `src/kit/skills/fab-continue.md`: where the hydrate row dispatches (and beside the existing § Verdict **Pass** pointer), add one clause that manual `/fab-continue` takes any deferred apply/review reap still due before dispatching hydrate, pointing at that owner. `_pipeline.md` § Resumability already replays Worker release for the drivers — leave it, apart from making it point at the same sentence if it restates it <!-- R3 R5 -->
- [x] T039 `src/kit/skills/_review.md` § Review Agent Dispatch, untracked files: before opening any untracked file's contents, apply the expected-area check that `/git-pr` Step 3a item 1 owns (point at it; do not restate the areas). Untracked files inside the expected write areas are part of the change, as now; untracked files outside them are not reviewed — report them together as one finding that names the paths, since the boundary commit will stop on them. Keep the `diff-only` exclusion of the change's own `fab/changes/{name}/` folder <!-- R4 -->
- [x] T040 `src/kit/skills/_preamble.md` existing-record check, row "`running` otherwise": when the dispatch leaves `running`, re-read the change's stage progress as well as the table — a ship or review-pr worker finishes its own stage, so if the stage is already `done` there is nothing to launch (a second `/git-pr` must not run on a shipped change). Adjust the sentence after the table so it does not contradict this <!-- R5 -->
- [x] T041 Propagate T037–T040 to the restatements in `docs/memory/pipeline/execution-skills.md`, `docs/memory/runtime/dispatch.md`, `docs/specs/harness-adapters.md`, `docs/specs/skills.md` (one short statement plus a pointer at the skill, not a second copy of the table; present truth, no transition narration). Then re-run the verification grep from `intake.md` § Verification, `go test ./...` in `src/go/fab-kit` and `src/go/fab`, and `fab docs-index docs/memory --check` <!-- R9 R10 -->

### Phase 11: Manual rework 4 (closing fixes)

<!-- rework: seventh review failed with 1 must-fix and 2 should-fix; user chose "fix all three, then accept" via /fab-continue — no further review round follows this phase -->

- [x] T042 `src/kit/skills/_review.md` § Review Agent Dispatch (the untracked-file rule): an untracked path that is a **symlink** is reviewed as the link itself — its target path as text (`readlink`), which is what git would commit — and its target is never opened, whether the target is inside or outside the expected write areas or missing (a dangling link). `src/kit/skills/fab-adopt.md` Step 0 item 4 already takes its diff procedure from `_review.md`; make it say the same symlink rule applies to adoption by pointing at that rule, not by restating it <!-- R4 -->
- [x] T043 `src/kit/skills/_preamble.md` existing-record check: the stage-progress recheck applies before **every** launch the check permits, not only after a wait — a ship or review-pr worker can finish between the sequencer's preflight and its first status read, in which case the terminal row would reap it and relaunch a stage that is already `done`. State it once, in the sentence after the table (immediately before launching, re-read the change's stage progress; if the stage is already `done`, do not launch), and reduce the "`running` otherwise" row's own recheck wording to rely on that sentence <!-- R5 -->
- [x] T044 `src/kit/skills/_cli-fab-pane.md` § deliver (~line 280): describe the `delivered` marker as the **last recorded verification**, not as proof that the worker never received its prompt — submission can succeed before the marker is saved, and a failed continuation keeps the previous `true`. Point at `_preamble.md` § CLI-Adapter Dispatch (existing-record check) for how a sequencer interprets the marker on takeover. No command signature changes <!-- R8 -->
- [x] T045 Propagate T042–T044 to any restatement in `docs/memory/pipeline/execution-skills.md`, `docs/memory/runtime/dispatch.md`, `docs/specs/harness-adapters.md`, `docs/specs/skills.md` (present truth; one short statement plus a pointer at the skill). Then re-run the verification grep from `intake.md` § Verification, `go test ./...` in `src/go/fab-kit` and `src/go/fab`, and `fab docs-index docs/memory --check` <!-- R9 R10 -->

## Execution Order

- T002 and T003 (the owner, `_preamble.md`) precede T004–T008, which point at it
- T009–T013 restate the final skill wording, so they follow Phase 2
- T014 runs last

## Acceptance

### Functional Completeness

- [x] A-001 R1: `_pipeline.md` Auto-Rework Loop item 4 is a resume-first re-review naming `review-{id}` and `fab dispatch deliver <change> review --prompt-file .fab-dispatch/{id}/review-continuation.md`, with a fresh-dispatch fallback and a pointer to `_preamble.md` § Worker Continuation
- [x] A-002 R2: `_pipeline.md` Step 2 names the native review worker `review-{id}` in both lanes
- [x] A-003 R3: § Light Lane, § Worker release and the Shared Error Handling row describe review continuation in both lanes and release at review pass or exhaustion.
- [x] A-004 R4: `_preamble.md` § Worker Continuation covers the review worker — naming, the six review continuation prompt content rules, fallback, profile fixity, scope guard — and § Pane-arm continuation names `review-continuation.md`
- [x] A-005 R5: the step 3 reap table defers the review reap inside the rework loop, keeps done-read reap for a loop-less sequencer, and states the arm gate once for both deferred reaps
- [x] A-006 R6: `fab-continue.md` Review Behavior says manual reviews dispatch fresh, in one clause
- [x] A-007 R7: `_review.md` § Review Agent Dispatch has the continued-reviewer line
- [x] A-008 R8: `_cli-fab-pane.md` § deliver and § reap no longer read as apply-only
- [x] A-009 R9: both memory files state review continuation and the deferred review reap as present truth; the continuation Design Decision records the trade-off and no longer rejects reusing the review worker
- [x] A-010 R10: `harness-adapters.md`, `skills.md`, `glossary.md`, `README.md` and `docs/site/workflows.md` carry no stale fresh-reviewer or apply-only-continuation claim

### Behavioral Correctness

- [x] A-011 R1: the text states the reviewer is continued whatever rework action was chosen (no branch on rework type)
- [x] A-012 R4: the apply worker's existing continuation rules (naming, prompt content, fallback table, profile fixity, full-lane-only) are intact after the widening
- [x] A-013 R1: items 1, 2, 3, 5 of the per-cycle choreography and the cycle-count invariant blockquote are byte-identical to before

### Removal Verification

- [x] A-014 R4: "Review workers are never named and never continued" and "Never reuse a prior review worker's context" no longer appear in `src/kit/skills/`

### Scenario Coverage

- [x] A-015 R5: the native-arm case (no review record) is explicitly excluded from the deferred review reap, so an ungated `fab dispatch reap` cannot halt a passing run
- [x] A-016 R10: the intake's verification grep leaves only hits that are true as written

### Edge Cases & Error Handling

- [x] A-017 R4: every unreachable case (session restarted, no SendMessage capability, send error, worker never named, pane reaped or dead, non-pane record, delivery retry exhausted, mid-stage refusal) leads to a fresh dispatch for the review worker too
- [x] A-018 R5: the review pane is reaped at loop exhaustion and when the run stops for good, not only on pass.

- [x] A-025 R4: every review — initial, restarted from the persisted prompt, fresh fallback, or continued — reviews the current worktree (staged, unstaged and new files), and `_review.md` is the single owner of how that diff is computed
- [x] A-026 R4: on the pane-arm fallback the superseded pane is reaped (arm-gated) before a replacement is opened
- [x] A-027 R1: the fresh fallback reviewer inherits the replaced worker's review mode

- [x] A-028 R5: a fresh pane launch that would supersede an existing pane record for apply or review (fallback or resumed sequencer) reaps that record first, and the rule has one owner in `_preamble.md` § CLI-Adapter Dispatch step 3. T033 moves the sole check before either launch branch in the same section.
- [x] A-029 R9: no memory or spec passage tells the sequencer to reap after every `done` result regardless of stage

- [x] A-030 R5: the supersede rule applies before any fresh replacement of a deferred-reap stage, whichever adapter runs the replacement.
- [x] A-031 R3: a resumed run that finds review `done` replays Worker release before the review-pass boundary.
- [x] A-032 R9: `docs/memory/pipeline/change-lifecycle.md` and every other memory or spec file carry no claim that re-reviews are fresh workers

- [x] A-033 R5: a dispatch that reads `running` is cleared by the wait and recovery procedure before any replacement is dispatched, on every adapter, so two workers never run for one stage; the rule has one owner.
- [x] A-034 R4: `/fab-adopt` reconstructs its intake and plan from the same merge-base-to-worktree diff (including new files) that the reviewer uses
- [x] A-035 R4: `_review.md` defines which untracked files are part of the review, and excludes the change's own `fab/changes/{name}/` folder in `diff-only` mode
- [x] A-036 R4: `_preamble.md` again explains why the deferred reaps are arm-gated and why a resumed worker is not re-resolved

- [x] A-037 R5: one existing-record check, owned by `_preamble.md` § CLI-Adapter Dispatch, runs before every fresh stage launch on either branch and by every sequencer, and its table has a row for each state `fab dispatch status` can report, including `running` with `delivered: false`
- [x] A-038 R4: `/fab-adopt` Step 0 stops on an untracked file outside the expected write areas before reading it or creating the change

- [x] A-039 R5: the existing-record check never kills a pane on `delivered: false` alone, and does not launch a replacement for a self-managed stage that finished while it waited
- [x] A-040 R3: a deferred reap still due is taken by any sequencer that advances the change past review, including manual `/fab-continue` before hydrate
- [x] A-041 R4: review opens untracked files only inside the expected write areas and reports the others by path. **Review finding.** Opening an untracked symlink under `docs/` can read a file outside the expected areas. Git records the link text. Review and adoption should inspect that text without following the link (`src/kit/skills/_review.md:78`, `src/kit/skills/fab-adopt.md:80`). **Verified by the sequencer at override** (diff read; not seen by a review worker).

- [x] A-042 R4: review and adoption never open the target of an untracked symlink **Verified by the sequencer at override** (diff read; not seen by a review worker).
- [x] A-043 R5: stage progress is re-read before every launch the existing-record check permits **Verified by the sequencer at override** (diff read; not seen by a review worker).
- [x] A-044 R8: `_cli-fab-pane.md` describes `delivered` as the last recorded verification **Verified by the sequencer at override** (diff read; not seen by a review worker).

### Code Quality

- [x] A-019 Pattern consistency: new prose follows the structure and voice of the surrounding sections (item 4 mirrors item 3; the review rules sit beside the apply rules)
- [x] A-020 No unnecessary duplication: each rule has one owner (`_preamble.md` § Worker Continuation and § CLI-Adapter Dispatch step 3); `_pipeline.md`, `fab-continue.md`, `_review.md` and `_cli-fab-pane.md` point at it rather than restating it
- [x] A-021 Canonical source only: no edit under `.claude/skills/` or `.agents/skills/`
- [x] A-022 No fab-kit-only citations: no `src/kit/**` edit adds a `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*` citation
- [x] A-023 Sibling sweep done up front: the memory files and aggregate specs restating the changed behaviour are updated in this change.
- [x] A-024 Go guards pass: `go test ./...` passes in `src/go/fab-kit` and `src/go/fab` with no Go source change

## Notes

- **Review passed by manual override (2026-12-04, user decision).** Seven review rounds ran: an initial review, three auto-rework cycles, and three manual rework passes. Each round's findings were fixed and accepted by the next; every later round found a new, narrower resume or untracked-file edge case. The closing fixes (T042–T045) and the conflict resolution against `fab resolve --base-branch` (rebased onto main) were verified by the sequencer — both Go suites, both `fab docs-index --check` runs, and a read of the diff — not by a review worker.

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

None — this change adds new functionality without making existing code redundant.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Memory rewrites (`execution-skills.md`, `dispatch.md`) are apply tasks; hydrate then verifies them, records the summary and regenerates indexes | `code-quality.md` § Sibling Sweeps puts the memory file documenting a skill in the up-front sweep class, and recent plans in this repo carry "memory restatements as current truth" apply tasks | S:65 R:85 A:80 D:70 |
| 2 | Confident | The reap table gets the review rule as rows keyed on whether the dispatching sequencer runs the rework loop, rather than a single "review" row | Intake assumption 7: a manual `/fab-continue` review must still be reaped at done-read; two cases need two statements | S:70 R:85 A:80 D:75 |
| 3 | Certain | T001 is a read-only setup task with no file output | The plan doc binds the change and line refs must be re-verified before editing | S:85 R:95 A:90 D:90 |

3 assumptions (1 certain, 2 confident, 0 tentative).
