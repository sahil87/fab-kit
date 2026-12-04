# Plan: Review Loop Convergence Limits

**Change**: 261204-jtvt-review-loop-convergence-limits
**Intake**: `intake.md`

## Requirements

### Review: Delta Re-Review

#### R1: Re-review pass in `_review.md`
`src/kit/skills/_review.md` SHALL define a review **pass** parameter, `pass: initial | re-review`, orthogonal to `mode` (`full` | `diff-only`). `pass: initial` (the default when omitted) SHALL be today's review unchanged. `pass: re-review` SHALL run the delta procedure:
1. **Prior-finding confirmation**: confirm each must-fix from the previous review is resolved at its cited location; an unresolved prior must-fix stays must-fix.
2. **Rework-diff review**: review only the rework diff (`git diff <prev-snap> <cur-snap>` plus `--name-only`) for regressions and new defects in new or changed code. A re-review MUST NOT raise new findings against code the rework diff did not touch.
3. **Objective checks**: run affected tests (scoped as today); in `full` mode re-mark only the `## Acceptance` items whose code or tests the rework diff touched, leaving others at their previous marks.
4. **Return** the complete findings set for the current state (unresolved prior findings plus new delta findings); the verdict rule is unchanged.

In `diff-only` mode a re-review applies steps 1, 2 and 4 to the holistic-diff focus areas.

- **GIVEN** a first review found must-fix X in `a.go` and rework changed only `a.go:10-30`
- **WHEN** the loop re-reviews with `pass: re-review`
- **THEN** the reviewer confirms X, reviews only the `a.go` hunk, and raises no new finding in untouched `b.go`

#### R2: Sequencer captures rework-diff snapshots
`src/kit/skills/_pipeline.md` SHALL have the sequencer capture a worktree tree snapshot each time it dispatches or continues a review (Step 2 and Auto-Rework Loop item 4), via a temporary index that never touches the real index or the stash stack:

```bash
tmp_index=$(mktemp)
GIT_INDEX_FILE="$tmp_index" git read-tree HEAD
GIT_INDEX_FILE="$tmp_index" git add -A
snap=$(GIT_INDEX_FILE="$tmp_index" git write-tree)
rm -f "$tmp_index"
```

Snapshot OIDs SHALL live only in the sequencer's context (no disk state, no `.status.yaml` field). The item-4 re-review prompt SHALL carry `pass: re-review`, the previous and current snapshot OIDs, and (for a fresh worker) the previous findings set.

- **GIVEN** a full-lane run whose initial review failed
- **WHEN** the rework finishes and item 4 runs
- **THEN** the re-review prompt names `pass: re-review`, `<prev-snap>` (taken at the initial review) and `<cur-snap>` (taken now)

#### R3: Worker Continuation Review bullet runs the delta procedure
`src/kit/skills/_preamble.md` § Worker Continuation's **Review** bullet SHALL replace "review the current state in full … return the complete findings set" with the `pass: re-review` procedure. The fresh-dispatch fallback for review SHALL carry the previous findings set and both snapshot OIDs so it runs the same delta procedure.

- **GIVEN** the `review-{id}` handle is unreachable after a resume
- **WHEN** the sequencer falls back to a fresh review dispatch
- **THEN** the fresh worker receives the prior findings and both snapshot OIDs and runs `pass: re-review`

#### R4: Manual review stays an initial pass
`src/kit/skills/fab-continue.md` Review Behavior SHALL state that a manual `/fab-continue` review always runs `pass: initial` (fresh full review); delta re-review is reserved for the drivers' Auto-Rework Loop.

- **GIVEN** a user re-runs `/fab-continue` review after manual rework
- **WHEN** the review dispatches
- **THEN** it runs a full initial-pass review

#### R5: `/fab-adopt` loop re-reviews are delta re-reviews
Re-reviews inside the Auto-Rework Loop as consumed by `/fab-adopt` SHALL run `pass: re-review` in `mode: diff-only`. `src/kit/skills/_pipeline.md` item 4 SHALL state it; `src/kit/skills/fab-adopt.md` SHALL point at it without restating the procedure.

- **GIVEN** an autonomous `/fab-adopt` run whose diff-only review failed
- **WHEN** the loop re-reviews
- **THEN** the review runs `mode: diff-only` with `pass: re-review`

### Review: Must-Fix Severity Floor

#### R6: Must-fix requires a basis from a closed list
`src/kit/skills/_review.md` § Findings & Verdict SHALL allow a finding to be must-fix only when it states a **basis** from exactly this list:

| Basis | Finding must carry |
|-------|--------------------|
| Requirement / acceptance violation | The `R#` or `A-###` ID, a quote of its text as written in `plan.md`, and how the code violates it |
| Failing test | The failing test name and command |
| Project rule | A rule in `fab/project/code-review.md` § Project-Specific Review Rules that declares itself must-fix, cited by name |
| Parsimony must-fix category | `zero-call-sites` or `duplicated-logic` (Parsimony Pass table) |
| Always-serious class | Data loss or corruption; a security exposure; a crash, hang, or broken state (e.g. an unusable terminal, an unintended process launch) on a path the change touches |

Every other finding SHALL be should-fix (reported, never blocking). Each must-fix string SHALL begin with `basis: {basis} — `. In `diff-only` mode (no plan) the requirement/acceptance basis is unavailable; the other four remain.

- **GIVEN** the reviewer finds that a FIFO at the settings path hangs the loader and no requirement covers non-regular files
- **WHEN** it classifies the finding
- **THEN** it is should-fix, unless it shows a hang on a path the change touches and cites the always-serious basis

#### R7: Sequencers downgrade a basis-less must-fix
Both review sequencers, `src/kit/skills/_pipeline.md` (Step 2 and every re-review in the loop) and `src/kit/skills/fab-continue.md` § Verdict, SHALL check each returned must-fix for a `basis:` prefix naming one of the R6 bases before taking the verdict, and SHALL move any that lacks one to should-fix. The verdict SHALL then be computed on the adjusted set (any must-fix → fail).

- **GIVEN** a review result with one must-fix lacking `basis:` and no other must-fix
- **WHEN** the sequencer reads it
- **THEN** it downgrades the finding to should-fix and treats the review as a pass

#### R8: Project severity definitions classify within the floor
`src/kit/skills/_review.md` SHALL state that the floor is kit-fixed: a project's `## Severity Definitions` classifies findings within it and cannot widen must-fix, and a project adds must-fix classes only through `## Project-Specific Review Rules`. `src/kit/scaffold/fab/project/code-review.md` and this repo's `fab/project/code-review.md` `## Severity Definitions` SHALL describe must-fix in floor terms.

- **GIVEN** a project's Severity Definitions say "style violations are must-fix"
- **WHEN** a reviewer finds a style violation with no project rule declaring it must-fix
- **THEN** the finding is should-fix

### Review: Deferred Findings and Scope

#### R9: Reviewer-owned `## Deferred Findings` section
The review worker SHALL record should-fix findings (including floor downgrades) and scope suggestions in a top-level `plan.md` section `## Deferred Findings`, placed immediately below `## Deletion Candidates` when present, otherwise below `## Notes`, otherwise at end of file. Entries SHALL be plain `- ` bullets with no checkboxes, formatted `- {should-fix|scope} — {file:line or path} — {description}`. A `pass: initial` review SHALL replace the section; a `pass: re-review` SHALL update it in place (add new entries, remove entries the rework resolved). The section SHALL be omitted when empty. Nice-to-have findings SHALL NOT be recorded. The heading SHALL be a stable contract documented in `src/kit/templates/plan.md`'s review-owned parser-contract comment beside `## Deletion Candidates`. The sequencer SHALL, after its R7 downgrade, append any downgraded finding the reviewer did not already record.

- **GIVEN** a full review with two should-fix findings and one nice-to-have
- **WHEN** it finishes
- **THEN** `plan.md` has `## Deferred Findings` with two un-checkboxed bullets and the nice-to-have appears only in the returned findings

#### R10: The reviewer suggests scope and never adds it
The review worker SHALL NOT add or edit items in `plan.md` `## Requirements`, `## Tasks` or `## Acceptance`; its plan writes are limited to acceptance checkmarks, `## Deletion Candidates` and `## Deferred Findings`. A finding whose fix needs a new requirement or acceptance item SHALL be returned as a **scope suggestion**: a should-fix entry prefixed `scope — ` (no new result-schema key). It cannot be must-fix except under the always-serious basis.

- **GIVEN** the reviewer notices a scenario no requirement covers
- **WHEN** it reports it
- **THEN** it returns a should-fix entry starting `scope — ` and leaves `## Requirements` untouched

#### R11: The sequencer decides scope, bounded by the intake
At Auto-Rework Loop item 2 of a rework cycle (never at review pass), the `_pipeline.md` sequencer SHALL decide each scope suggestion:
- **Accept**: add the requirement, tasks and acceptance items to `plan.md`, only when the intake's `## What Changes` already covers the behavior.
- **Defer**: otherwise leave it in `## Deferred Findings`.

Every accepted addition SHALL be counted and surfaced. The cycle line names the added IDs and the intake section that covers them (e.g. `Cycle 2: Revise plan — added R9, A-031 (intake § 3)`), the Stop summary includes them, and the pipeline's Review output reports the total added. Scope suggestions in a passing result stay deferred, so a pass never adds plan items and the run reaches hydrate unattended; an accepted suggestion's `scope — ` entry is removed from `## Deferred Findings`.

- **GIVEN** a scope suggestion that the intake's What Changes does not cover
- **WHEN** the sequencer triages it
- **THEN** it is deferred, and `plan.md` `## Requirements` is unchanged

#### R12: Escalation cannot force scope growth past the intake
The `_pipeline.md` decision heuristics SHALL let "Revise plan" and "Revise requirements" restructure or correct existing items freely and add items only under R11's Accept rule. The escalation rule SHALL keep its 2-consecutive-fix-code threshold. When the only remaining route would add scope the intake does not cover, the sequencer SHALL stop as at exhaustion (`fab status fail <change> review`, no reset, Worker release) with the per-cycle summary plus a line naming the scope question for the user. The Shared Error Handling "Review fails" row SHALL match. `src/kit/skills/fab-continue.md` manual triage text SHALL state that must-fix is always addressed and should-fix and scope entries remain in `## Deferred Findings` unless the user chooses otherwise.

- **GIVEN** two consecutive fix-code cycles failed on the same issue and fixing it needs a requirement outside the intake
- **WHEN** cycle 3 triage runs
- **THEN** the sequencer stops with `review: failed` and names the scope question instead of revising

### Non-Goals

- Stall early-stop (backlog candidate (d)): rejected by the user
- New `code-review.md` knobs: only `Max cycles` stays configurable
- Changes to the cycle-count invariant or the per-cycle `fail`/`reset`/`finish apply` choreography
- Go code, `.status.yaml` schema, migrations, or `idea` integration
- Editing `docs/specs/` design intent (human-curated, Constitution VI): now-false claims are flagged, not rewritten

### Design Decisions

#### Delta Re-Review After the First Full Review
**Decision**: The first review of a run is full; every Auto-Rework Loop re-review confirms the prior must-fix items and reviews only the rework diff between two temp-index tree snapshots.
**Why**: In gig 4z12 every fresh full re-review of a large diff found 3–5 new must-fix items, and about a third were in code the previous rework had just added, so the target moved each cycle.
**Rejected**: Full re-review of the current state (never converges on large diffs); a stall early-stop (treats the symptom and saves at most one cycle).
*Introduced by*: 261204-jtvt-review-loop-convergence-limits

#### Must-Fix Requires a Stated Basis
**Decision**: A must-fix must cite a quoted `R#`/`A-###`, a failing test, a project must-fix rule, a parsimony must-fix category, or an always-serious class. The sequencer downgrades any must-fix without a basis.
**Why**: Without a floor, edge-case inputs outside any stated scenario blocked changes. A floor enforced only by the reviewer is advisory.
**Rejected**: Reviewer discretion (the status quo); filing downgraded findings via `idea` (the user chose a `plan.md` section).
*Introduced by*: 261204-jtvt-review-loop-convergence-limits

#### The Reviewer Suggests Scope; the Sequencer Decides Within the Intake
**Decision**: The reviewer returns scope suggestions and never edits plan items. The sequencer accepts one only when the intake covers it and stops for the user otherwise.
**Why**: The forced "revise plan" escalation let review findings widen the plan (22 → 27 acceptance items in 4z12). The user placed scope decisions with the main agent.
**Rejected**: Forbidding all autonomous scope growth (blocks legitimate under-captured intake items).
*Introduced by*: 261204-jtvt-review-loop-convergence-limits

## Tasks

### Phase 1: Review procedure (`_review.md`)

- [x] T001 In `src/kit/skills/_review.md` § Review Mode, add the `pass: initial | re-review` parameter (orthogonal to `mode`); add a `### Re-Review Pass` subsection under § Review Agent Dispatch with the delta procedure (prior-finding confirmation, rework-diff review via `git diff <prev-snap> <cur-snap>`, scoped tests and acceptance re-marking, complete current-state findings) and its `diff-only` variant <!-- R1 -->
- [x] T002 In `src/kit/skills/_review.md` § Findings & Verdict, replace the must-fix definition with the closed basis table, the `basis: {basis} — ` prefix rule, the diff-only note, and the kit-fixed-floor statement relative to project `## Severity Definitions` / `## Project-Specific Review Rules`; keep the Parsimony table severities and point the deterministic pass/fail rule at the sequencer's downgrade <!-- R6 -->
- [x] T003 In `src/kit/skills/_review.md`, add the reviewer plan-write restriction, the `scope — ` suggestion kind, and the `## Deferred Findings` section contract (placement, bullet format, replace vs. update-in-place by pass, omit-when-empty, no nice-to-have) <!-- R9 -->

### Phase 2: Sequencers

- [x] T004 In `src/kit/skills/_pipeline.md` Step 2 and § Auto-Rework Loop item 4, add the temp-index snapshot capture at every review dispatch or continuation and the re-review prompt contents (`pass: re-review`, both OIDs, prior findings for a fresh worker), including the `/fab-adopt` `diff-only` case <!-- R2 -->
- [x] T005 In `src/kit/skills/_pipeline.md` Step 2 (before Pass/Fail) and item 5, add the basis-less must-fix downgrade and the append of any unrecorded downgrades to `## Deferred Findings` before the verdict is taken <!-- R7 -->
- [x] T006 In `src/kit/skills/_pipeline.md` § Auto-Rework Loop, rewrite item 2 triage and the decision heuristics for the scope Accept/Defer rule (intake-bounded, counted, surfaced); restate the escalation rule with the stop-for-user exit; update the Stop summary format and the Shared Error Handling "Review fails" row; add scope-at-pass handling to Step 2 Pass <!-- R11 -->
- [x] T007 In `src/kit/skills/_preamble.md` § Worker Continuation, rewrite the **Review** continuation bullet to the `pass: re-review` procedure and make the review fresh-fallback carry prior findings plus both snapshot OIDs; show a `basis:` prefix in the review result example under § Dispatch-Prompt Obligations <!-- R3 -->
- [x] T008 In `src/kit/skills/fab-continue.md` Review Behavior and § Verdict, state that manual review is always `pass: initial`, add the basis-less must-fix downgrade before Pass/Fail, and update the triage paragraph for `## Deferred Findings` and scope entries <!-- R4 -->
- [x] T009 [P] In `src/kit/skills/fab-adopt.md` Step 3, point loop re-reviews at `_pipeline.md` item 4's `pass: re-review` in `diff-only` mode (pointer only, no restated procedure) <!-- R5 -->

### Phase 3: Templates, scaffold, project config

- [x] T010 [P] In `src/kit/templates/plan.md`, extend the REVIEW-OWNED PARSER CONTRACT comment with `## Deferred Findings` (placement, no checkboxes, omit when empty) <!-- R9 -->
- [x] T011 [P] Update `## Severity Definitions` in `src/kit/scaffold/fab/project/code-review.md` and `fab/project/code-review.md` to describe must-fix in floor terms; update their `## Rework Budget` escalation line so it no longer promises a forced revise <!-- R8 -->

### Phase 4: Sweep and verification

- [x] T012 Sweep `src/kit/` for stale claims ("current state in full", "complete findings set", "Must-fix items are always addressed", "escalate to \"Revise plan\"", the old must-fix definition) and fix every kit occurrence; list now-false `docs/specs/` claims (`skills.md`, `glossary.md`, `user-flow.md`, `harness-adapters.md`) in `## Notes` without editing them; run `go test ./src/go/fab-kit/cmd/fab/...` (deployed-content citation guard) and confirm it passes <!-- R12 -->

## Execution Order

- T001–T003 before T004–T008 (sequencers reference the `_review.md` terms)
- T012 last

## Acceptance

### Functional Completeness

- [x] A-001 R1: `_review.md` defines `pass: initial | re-review`, orthogonal to `mode`, with the four-step delta procedure and the rule that a re-review raises no new findings in code the rework diff did not touch <!-- verified: _review.md § Review Mode pass table + § Re-Review Pass steps 1–4; "MUST NOT raise new findings against untouched code" -->
- [x] A-002 R2: `_pipeline.md` captures a temp-index tree snapshot at every review dispatch or continuation, using `GIT_INDEX_FILE`, `add -A` and `write-tree`, with no `git stash` and no persisted state <!-- verified: _pipeline.md § Review Snapshots; snippet exercised in a scratch repo under bash and zsh — includes untracked, excludes ignored, real index untouched, temp dir removed -->
- [x] A-003 R2: The item-4 re-review prompt carries `pass: re-review`, the previous and current snapshot OIDs, and the prior findings for a fresh worker <!-- verified: _pipeline.md item 4 (both arms and every fresh fallback) -->
- [x] A-004 R3: `_preamble.md` § Worker Continuation's Review bullet describes the delta procedure and no longer requires a full re-review of the current state <!-- verified: Review bullet points at item 4 + _review.md § Re-Review Pass; fallback paragraph carries findings + both OIDs -->
- [x] A-005 R4: `fab-continue.md` states that manual review always runs `pass: initial` <!-- verified: Review Behavior blockquote + `review` row -->
- [x] A-006 R5: `_pipeline.md` item 4 covers `/fab-adopt` (`diff-only` + `re-review`) and `fab-adopt.md` points at it without restating it <!-- verified: item 4 mode clause; fab-adopt.md Step 3 Fail bullet is a pointer -->
- [x] A-007 R6: `_review.md` lists exactly the five must-fix bases and requires the `basis: … — ` prefix, and everything else is should-fix <!-- verified: _review.md § Findings & Verdict basis table -->
- [x] A-008 R7: `_pipeline.md` and `fab-continue.md` § Verdict both downgrade a basis-less must-fix before computing the verdict <!-- verified: _pipeline.md § Review Result Handling step 2; fab-continue.md § Verdict points at it before Pass/Fail -->
- [x] A-009 R8: `_review.md`, the scaffold `code-review.md` and the project `code-review.md` describe the floor as kit-fixed, with project must-fix classes added only via Project-Specific Review Rules
- [x] A-010 R9: The `## Deferred Findings` contract (placement, bullet format, pass-dependent replace or update, omit-when-empty, no nice-to-have) is defined in `_review.md` and documented in `templates/plan.md`
- [x] A-011 R10: `_review.md` forbids reviewer edits to Requirements/Tasks/Acceptance items beyond checkmarks and defines the `scope — ` suggestion kind with no result-schema change
- [x] A-012 R11: `_pipeline.md` item 2 defines intake-bounded Accept/Defer (Step 2 Pass keeps suggestions deferred), with added IDs named in the cycle line, the Stop summary and the Review output <!-- verified: § Scope Decisions referenced from item 2 and Step 2 Pass; Stop template carries added IDs + total -->
- [x] A-013 R12: The escalation rule keeps the 2-fix-code threshold and stops for the user when the only route grows scope past the intake, and the Shared Error Handling row matches

### Behavioral Correctness

- [x] A-014 R3: No kit file still instructs a continued reviewer to "review the current state in full" <!-- verified: grep over src/kit returns no match -->
- [x] A-015 R12: No kit file still says the escalation must pick "Revise plan" or "Revise requirements" without the intake bound <!-- verified: grep over src/kit; scaffold escalation line removed -->

### Scenario Coverage

- [x] A-016 R7: Following the `_pipeline.md` text, a result whose only must-fix lacks `basis:` leads to a pass <!-- verified: Review Result Handling step 2 → step 3 (empty must_fix → pass) -->
- [x] A-017 R11: Following the `_pipeline.md` text, a scope suggestion the intake does not cover is deferred and leaves `## Requirements` unchanged

### Edge Cases & Error Handling

- [x] A-018 R6: The `diff-only` mode's basis list excludes the requirement/acceptance basis <!-- verified: basis table row "available only in `full` mode"; Review Result Handling checks labels "for the current mode" -->
- [x] A-019 R9: `## Deferred Findings` bullets carry no checkboxes, so `fab status refresh` task and acceptance counts are unchanged (the Go parser scans only `## Tasks`/`## Acceptance`, per `internal/artifact`) <!-- verified: src/go/fab/internal/artifact/artifact.go scanSectionItems stops at the next `## ` heading; internal/status LiveAcceptance uses the same bounded scan -->

### Code Quality

- [x] A-020 Pattern consistency: New skill prose follows the surrounding sections' structure and terminology (`pass`/`mode`, sequencer/worker)
- [x] A-021 No unnecessary duplication: Each rule has one owner (`_review.md` for the review procedure and floor, `_pipeline.md` for loop and sequencer behavior), and other files point at it
- [x] A-022 Owner-or-pointer: No kit file both restates and points at the same rule <!-- verified for src/kit/skills/*.md (the anti-pattern's stated scope); templates/plan.md's Deferred Findings comment pairs a pointer with the restatement R9/T010 mandate — see nice-to-have -->
- [x] A-023 Deployed content cites no fab-kit-only paths: the Go guard test passes and no `src/kit/**` edit cites `docs/specs/*`, `docs/memory/*`, `docs/site/*` or `src/go/*` <!-- verified: `go test -count=1 ./cmd/fab/... ./internal/...` in src/go/fab-kit passes; no added src/kit line names those paths -->
- [x] A-024 Canonical source only: No edits under `.agents/skills/` or `.claude/skills/` <!-- verified: diff vs merge base touches only src/kit, fab/project, and the change folder -->
- [x] A-025 Sibling sweep: Twin and aggregate occurrences of the changed claims in `src/kit/` are all updated <!-- verified: fab-ff/fab-fff twins, fab-adopt, fab-continue, _preamble, scaffold updated; no stale loop/must-fix claims elsewhere in src/kit -->

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

### Spec claims superseded by this change

- [skills.md § /fab-ff](../../../docs/specs/skills.md#fab-ff-fast-forward) and [§ /fab-fff](../../../docs/specs/skills.md#fab-fff-full-autonomous-pipeline) describe a full re-review and a fallback defined by the original target and mode. The replacement also needs the prior findings and both snapshot OIDs. The failure flow describes exhaustion as the stopping point without the intake-bound escalation exit.
- [skills.md § Review Behavior](../../../docs/specs/skills.md#review-behavior-via-fab-continue) describes must-fix categories and a verdict on the raw findings. The kit now requires a stated basis and computes the verdict after downgrading invalid entries.
- [glossary.md — Worker continuation](../../../docs/specs/glossary.md#core-concepts) describes a full review of the current worktree after continuation. The loop now reviews the rework delta on either adapter or on a fresh fallback.
- [user-flow.md § Change State Diagram](../../../docs/specs/user-flow.md#3-change-state-diagram) labels the review-to-hydrate transition as a pass with all checks complete. A review may pass with newly accepted scope still unchecked. The review can also stop for an intake scope decision instead of looping back to apply.
- [harness-adapters.md — Native worker continuation](../../../docs/specs/harness-adapters.md#1-native-agent-tool-adapter-in-harness) and the `2izi` amendment describe full worktree review on every attempt, including continuation and restart. A re-review uses the snapshot pair and prior findings even when it falls back to a fresh worker.
- [overview.md § The 6 Stages](../../../docs/specs/overview.md#the-6-stages) names review-rework exhaustion as the sole post-intake exception to unattended execution. An escalation that needs scope beyond the intake also requires a user decision.

`src/go/fab/internal/refresh/refresh.go` counts checkboxes only in `## Tasks` and `## Acceptance` through `internal/artifact`. The next top-level heading ends each scan, so plain `## Deferred Findings` bullets leave both counts unchanged.

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Re-review variant named `pass: initial \| re-review`, separate from `mode` | Intake Open Question recommendation; keeps `mode` about plan-conformance | S:70 R:85 A:75 D:65 |
| 2 | Confident | Floor re-check runs in both sequencers (`_pipeline.md` and `fab-continue.md` § Verdict) | Intake Open Question recommendation; the floor applies to every review | S:65 R:85 A:75 D:70 |
| 3 | Confident | Scope suggestions are should-fix entries prefixed `scope — `, not a new result-schema key | Avoids changing the review-result YAML that every adapter shares | S:55 R:85 A:70 D:60 |
| 4 | Confident | Must-fix strings carry a `basis: {basis} — ` prefix the sequencer can check mechanically | Makes R7's deterministic downgrade possible without parsing prose | S:60 R:85 A:75 D:65 |
| 5 | Confident | Scope is accepted only inside a rework cycle; suggestions in a passing result stay deferred | Revised after review: accepting at pass left unchecked items that blocked hydrate and ended the unattended run; deciding in rework lets apply build and re-review check the additions | S:70 R:80 A:80 D:70 |
| 6 | Confident | The sequencer appends downgraded findings the reviewer did not record to `## Deferred Findings` | The reviewer owns the section, but sequencer downgrades happen after it returns | S:55 R:85 A:70 D:65 |
| 7 | Confident | `docs/specs/` claims are flagged in Notes, not edited | Constitution VI: specs are human-curated | S:75 R:90 A:85 D:80 |
| 8 | Confident | Use an absent index path inside a temporary directory and clean it up on shell exit | Captures the intended tree with cleanup after a failed Git command and avoids opening a pre-created empty index | S:65 R:85 A:85 D:70 |
| 9 | Confident | Send the adjusted prior findings and the same snapshot pair on both continuation arms and their fallbacks. Recover a lost continued pane with a fresh delta prompt within the existing restart budget | The reviewer may have returned findings that the sequencer downgraded. A pane's launch prompt can describe an earlier pass | S:65 R:80 A:85 D:70 |
| 10 | Confident | Use the five table labels verbatim in the `basis:` prefix and include supporting evidence in the finding body | Exact labels make the sequencer check deterministic while allowing each basis to carry different evidence | S:70 R:90 A:80 D:65 |
| 11 | Confident | Check scope escalation before the cycle's status pair and make any accepted plan edits at item 2 | Preserves the terminal failed review state and the cycle-count invariant | S:80 R:75 A:85 D:70 |
| 12 | Confident | No extra hydrate entry guard | Removed after review together with accept-at-pass; hydrate's own precondition still applies | S:70 R:85 A:80 D:70 |
| 13 | Confident | Leave prior review bookkeeping out of the delta and apply the existing diff-only path safeguards to added paths before inspecting their hunks | The snapshots bracket both review bookkeeping and rework, and the re-review scope is the rework itself | S:75 R:80 A:80 D:65 |

13 assumptions (0 certain, 13 confident, 0 tentative).
