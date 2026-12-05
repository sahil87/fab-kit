# Plan: Keep Dispatch Workers Alive on Pipeline Stop

**Change**: 261205-9q10-keep-workers-alive-on-stop
**Intake**: `intake.md`

## Requirements

### Pipeline: Worker Release Timing

#### R1: Release only at success milestones
The sequencer (`/fab-ff`, `/fab-fff`, `/fab-adopt`) SHALL release the review worker only after `finish review` (review passes) and the apply worker only after `finish hydrate`. Release SHALL NOT happen at any other point in the run.

- **GIVEN** a `/fab-fff` run whose review passes on cycle 2
- **WHEN** the sequencer runs `fab status finish <change> review`
- **THEN** it releases the review worker before the review-pass PR boundary
- **AND** it releases the apply worker only after `fab status finish <change> hydrate`

#### R2: Any stop keeps both workers alive
On rework exhaustion, on an escalation that needs scope beyond the intake, and on any other final stop after apply or review has been dispatched, the sequencer SHALL leave both workers alive. That means it SHALL NOT run `fab dispatch reap` for a pane worker, and it SHALL keep a native worker's named handle (not retire it). A same-session continuation the user authorizes, or a human, can then reuse them.

- **GIVEN** a full-lane pane run where review fails for the `{max_cycles}`-th time
- **WHEN** the sequencer follows § Stop
- **THEN** it runs `fab status fail <change> review` and reports the stop
- **AND** it does not reap the apply or review pane, and both stay at their prompts

- **GIVEN** a native run that stops on a scope escalation
- **WHEN** the user then asks the same session for one more cycle
- **THEN** the sequencer can still continue `apply-{id}` and `review-{id}` via SendMessage

#### R3: Stop report names the kept workers
The § Stop summary SHOULD name each worker left alive, using the pane ID for pane workers and the handle name for native workers, so the user knows they exist and can reuse or close them.

- **GIVEN** a stop with apply pane `%100` and review pane `%109` alive
- **WHEN** the sequencer prints the stop summary
- **THEN** the summary includes a line like `Workers kept: apply %100, review %109`

#### R4: Still-due reaps are taken by existing paths
No new reaper SHALL be introduced. A kept worker's deferred reap stays due and is taken by the existing paths:
- review pass, including manual `/fab-continue`'s pass, takes the review reap
- `finish hydrate` takes the apply reap; manual `/fab-continue` takes a still-due apply reap before launching hydrate fresh
- the existing-record check reaps a terminal record before any fresh launch for that stage

The shared-pane rule (never reap the apply record while hydrate occupies the pane) SHALL remain in force. When hydrate reuses the apply pane, its reap SHALL wait until `finish hydrate` succeeds. A hydrate result with `status: failure` (which still reads dispatch-state `done`) is a stop and SHALL reap nothing. On replay, the shared pane is reaped only when hydrate progress is `done`.

- **GIVEN** hydrate running in the reused apply pane returns a result with `status: failure`
- **WHEN** the sequencer reads the `done` result
- **THEN** it reaps neither the hydrate nor the apply record, and the shared pane stays alive

- **GIVEN** a stopped run with the review pane still alive
- **WHEN** the user later runs manual `/fab-continue` and its review passes
- **THEN** that pass takes the still-due review reap per the existing rule

#### R5: Reap-timing docs match
Every restatement of apply and auto-rework review reap timing outside the canonical skills SHALL drop the stop, exhaustion and escalation triggers. This covers `docs/specs/harness-adapters.md` and the memory files updated at hydrate.

- **GIVEN** the change is applied
- **WHEN** grepping `src/` and `docs/` for `stops for good`, `escalates for good`, `loop exhausts` and `release both`
- **THEN** no occurrence describes releasing or reaping a worker on a stop

### Non-Goals

- Cross-session continuation of live pane workers by manual `/fab-continue` or a resumed sequencer. The Scope guard at `_dispatch.md` § Worker Continuation stays as it is.
- Making `fab change archive` / `fab dispatch clean` kill leftover panes.
- Any Go change to `fab dispatch reap` or `DecideReap`.

### Design Decisions

#### Release workers only on success milestones
**Decision**: Apply and review workers are released only when review passes (review) and hydrate finishes (apply). Every stop leaves them alive.
**Why**: A stopped run is when the user most likely wants one more cycle. Live workers hold multi-cycle context, and fresh pane launches are fragile (startup deaths, update-prompt parks). Existing success-path reaps and the existing-record check already clean up later, so no new cleanup machinery is needed.
**Rejected**: Releasing on exhaustion or final stop (the prior rule). It threw away context exactly when a retry was likely. Keeping only the review worker alive was also rejected, because apply suffers the same loss.
*Introduced by*: 261205-9q10-keep-workers-alive-on-stop

## Tasks

### Phase 2: Core Implementation

- [x] T001 Update `src/kit/skills/_pipeline.md`: invert the Behavior final-stop rule (≈ line 83) so a final stop leaves workers alive per **Worker release**. Rewrite **Worker release** (≈ line 195) to drop "On exhaustion or a final stop, release both before returning" and state that no stop releases a worker, with still-due reaps taken by later success milestones or the existing-record check <!-- R1 -->
- [x] T002 Update `src/kit/skills/_pipeline.md` § Stop (≈ line 218): replace "Follow **Worker release**" with leaving both workers alive, and add a `Workers kept:` line to the stop summary block <!-- R2 -->
- [x] T003 Update `src/kit/skills/_dispatch.md` § CLI-Adapter Dispatch step 3: apply row → "Defer until **hydrate is done**", auto-rework review row → "Defer until **review passes**". Add a sentence that a stop takes no deferred reap and leaves the pane alive, and adjust the Shared pane paragraph's "or a stop" clause only if needed <!-- R4 -->
- [x] T004 [P] Update `docs/specs/harness-adapters.md` (≈ lines 369–373): drop "or the run stops for good" from apply and "the loop exhausts, or the run stops for good" from auto-rework review reap timing, and note that a stop leaves the panes alive <!-- R5 -->

### Phase 3: Integration & Edge Cases

- [x] T006 Update `src/kit/skills/_dispatch.md` step 3: add a reap-timing row deferring a hydrate reap in a pane reused from apply until `finish hydrate` succeeds; rewrite the Shared pane paragraph so a `status: failure` hydrate result reaps nothing and replay reaps only on hydrate `done`; mirror the rule in `docs/specs/harness-adapters.md` <!-- R4 --> <!-- rework: review cycle 1 must-fix — a failed hydrate closed the shared apply pane -->
- [x] T007 Name `/fab-ff`, `/fab-fff`, and `/fab-adopt` in either mode on the auto-rework review row of the `src/kit/skills/_dispatch.md` reap-timing table <!-- R2 --> <!-- rework: review cycle 1 should-fix -->
- [x] T005 Sibling sweep: grep `src/` and `docs/` (excluding logs and `fab/changes/`) for `stops for good`, `escalates for good`, `loop exhausts`, `release both`, `releases the workers` and `final stop`. Fix every remaining canonical-source or spec occurrence, and verify `src/kit/skills/fab-adopt.md` Worker release references need no change. Memory files are left to hydrate <!-- R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `_pipeline.md` **Worker release** names only `finish review` (review) and `finish hydrate` (apply) as release points
- [x] A-002 R2: `_pipeline.md` final-stop rule and § Stop both say the workers stay alive (no reap, native handles kept) on exhaustion, scope escalation, or any final stop
- [x] A-003 R3: § Stop summary block includes a `Workers kept:` line naming pane IDs or native handle names
- [x] A-004 R4: `_dispatch.md` reap-timing table defers apply until hydrate is done and auto-rework review until review passes, with no stop, exhaustion or escalation triggers
- [x] A-005 R5: `docs/specs/harness-adapters.md` reap-timing paragraph matches the new timing

### Behavioral Correctness

- [x] A-006 R2: No skill text instructs the sequencer to run `fab dispatch reap` or retire a native handle as part of a stop
- [x] A-007 R4: The existing downstream reaps (manual `/fab-continue` review pass, hydrate done, existing-record check) are unchanged and still cover a kept worker; the shared-pane rule stays intact

### Edge Cases & Error Handling

- [x] A-008 R4: A stop with hydrate running in the shared apply pane still never reaps the apply record
- [x] A-014 R4: A hydrate result with `status: failure` in a pane reused from apply reaps nothing; the shared pane is reaped through the hydrate record only after `finish hydrate` succeeds (including on replay)
- [x] A-015 R2: The `_dispatch.md` auto-rework review row names `/fab-adopt` in either mode, so an interactive adopt review failure defers the reap

### Code Quality

- [x] A-009 Pattern consistency: Edits follow the surrounding terse imperative skill-prose style and existing section structure
- [x] A-010 No unnecessary duplication: The rule is owned in `_pipeline.md` **Worker release** and `_dispatch.md` step 3 timing; other sites point at it rather than restating (owner-or-pointer)
- [x] A-011 Canonical source only: Kit edits land in `src/kit/skills/`, not in `.agents/skills/` or `.claude/skills/`
- [x] A-012 Deployed content cites no fab-kit-only paths: No `docs/specs/*`, `docs/memory/*` or `src/go/*` citations are added to `src/kit/**`
- [x] A-013 Sibling sweep: No stale stop-release wording remains in `src/` or `docs/specs/` (memory updated at hydrate)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

None. The change revises release timing and leaves the existing cleanup paths in use.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Stop summary line format `Workers kept: apply %100, review %109` (native: handle names) | Intake #5 left the format to the plan; mirrors the xnz4 agent's report | S:60 R:90 A:75 D:70 |
| 2 | Certain | Memory files (execution-skills, dispatch) are updated at hydrate, not apply | Pipeline convention: hydrate owns docs/memory writes | S:85 R:90 A:95 D:90 |
| 3 | Confident | Keep the Shared pane paragraph's stop clause unless it becomes misleading | Still true under the new rule; minimal edit | S:65 R:90 A:80 D:75 |

3 assumptions (1 certain, 2 confident, 0 tentative).
