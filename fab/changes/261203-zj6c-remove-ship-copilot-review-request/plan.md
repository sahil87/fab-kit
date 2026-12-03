# Plan: Remove the Ship-Time Copilot Review Request

**Change**: 261203-zj6c-remove-ship-copilot-review-request
**Intake**: `intake.md`

## Requirements

### Shipping: `/git-pr` requests no review

#### R1: `/git-pr` issues no review request
`src/kit/skills/git-pr.md` MUST NOT contain any instruction that requests a PR review. Step 4b-bis
(Request Copilot Review), the Rules bullet that describes it, and the 4b-bis clause of the Key
Properties "Idempotent?" row SHALL be deleted. No config key, flag or other replacement SHALL be
added.

- **GIVEN** a change with an OPEN draft PR and the ship stage active
- **WHEN** an agent follows `/git-pr` Step 4
- **THEN** it records the PR URL (4a), finishes the ship stage (4b), and commits and pushes the status update (4c)
- **AND** it runs no `gh pr edit --add-reviewer`, no `requested_reviewers` probe, and prints neither `✓ review — requested copilot-pull-request-reviewer` nor `! copilot review request skipped (…)`

#### R2: Step identifiers are unchanged
Every remaining `git-pr.md` step heading SHALL keep its identifier (0, 0a, 0b, 1, 2, 3a, 3a-bis,
3a-ter, 3b, 3c, 3d, 4a, 4b, 4c, 5). No other file under `src/kit/` SHALL reference Step 4b-bis.

- **GIVEN** `_pipeline.md` § PR Boundary Procedure points into `git-pr.md` by step number
- **WHEN** the edit is complete
- **THEN** `### Step 4b: Finish Ship Stage` is followed directly by `### Step 4c: Commit and Push Status Update`
- **AND** `git grep -n -i -E '4b-bis|add-reviewer|copilot' -- src/kit/skills/git-pr.md` prints nothing

### Memory: present truth

#### R3: Memory states that fab issues no review request
`docs/memory/pipeline/execution-skills.md` SHALL describe the shipped behaviour: no fab skill
requests a PR review. The "Copilot review request at ship" paragraph and the Design Decision
"Ship-Time Copilot Request Replaces the Repository-Setup Premise" SHALL be deleted. The Design
Decision "`/git-pr-review` Never Requests a Review, Even Manually" SHALL be rewritten as "fab Issues
No Review Request", with the removal's reason in **Why** and the fire-and-forget ship-time request
in **Rejected**, and without the claim that a ship-time request recovers the review-feedback share.
Every sentence that cites Step 4b-bis or the deleted decision SHALL be corrected. Inbound references
to the retitled heading SHALL be retargeted.

- **GIVEN** a reader consulting `execution-skills.md` to learn what `/git-pr` does at ship
- **WHEN** they read **PR shipping**, **PR review handling**, **Single-agent dispatch** and the Design Decisions
- **THEN** nothing says fab requests a review, and `grep -n '4b-bis\|Ship-Time Copilot' docs/memory/pipeline/execution-skills.md` prints nothing
- **AND** `docs/memory/_shared/configuration.md` points at "§ fab Issues No Review Request"

#### R4: Unrelated and historical mentions are untouched
`src/kit/skills/git-pr-review.md` SHALL stay byte-identical. Generated `log.md` / `log.seed.md`,
`src/kit/migrations/`, `docs/findings/`, `docs/specs/findings/`, `fab/changes/`, and Copilot
mentions that do not describe the ship-time request (instrumented-harness lists, the poll-predicate
example, glossary/overview's example reviewer, the "Generic Review Skill Replaces Copilot-Specific
Fix" decision) SHALL NOT be edited.

- **GIVEN** the finished change
- **WHEN** `git diff --stat main...HEAD` is read
- **THEN** the only non-`fab/changes/` files changed are `src/kit/skills/git-pr.md`, `docs/memory/pipeline/execution-skills.md`, `docs/memory/_shared/configuration.md`, and any `docs/memory/**/index.md` / `log.md` that `fab docs-index` regenerates

### Non-Goals

- `/git-pr-review` — it already never requests a review
- Migrations and Go changes — the feature lived only in skill prose and wrote no user data
- Rewording any other `git-pr.md` step, or fixing other stale wording on the touched memory lines (later plan steps S3 and C1)

### Design Decisions

#### fab Issues No Review Request
**Decision**: No fab skill requests a PR review. `/git-pr` ships a draft PR and stops; `/git-pr-review` only triages reviews that already exist.
**Why**: fab should not decide when or by whom a PR is reviewed (user decision, 2026-12-03). A request anywhere in the pipeline couples fab to one reviewer identity and one trigger point in every repository that adopts it.
**Rejected**: A fire-and-forget Copilot request at ship (no poll and no gate, but still fab choosing the reviewer and the moment); a config knob or opt-in flag (keeps fab in the business of requesting reviews).
*Introduced by*: 261007-4p4z-retire-review-pr-stage

### Deprecated Requirements

#### Ship-time Copilot review request (`/git-pr` Step 4b-bis)
**Reason**: User decision 2026-12-03 — fab issues no automated review request at all.
**Migration**: N/A. A repository that wants an automatic review configures it in GitHub (for example a `copilot_code_review` ruleset rule) or requests one by hand.

## Tasks

### Phase 1: Core Implementation

- [x] T001 Delete the whole `### Step 4b-bis: Request Copilot Review` section from `src/kit/skills/git-pr.md` (heading through "This step is a request only — …" and one trailing blank line) so Step 4b is followed directly by Step 4c <!-- R1 -->
- [x] T002 In `src/kit/skills/git-pr.md`, delete the Rules bullet "The Copilot review request (Step 4b-bis) is best-effort — never blocks shipping" and remove the `4b-bis (probe skips an already-requested/reviewed Copilot), ` clause from the Key Properties "Idempotent?" row (insert "and " before `4a/4c`) <!-- R1 -->

### Phase 2: Memory Sweep

- [x] T003 Rewrite `docs/memory/pipeline/execution-skills.md` per intake § What Changes 3: **PR review handling** sentence; **PR shipping** sub-step list (four → three, drop 4b-bis); delete the **Copilot review request at ship** paragraph; **Single-agent dispatch** clause; replace the Design Decision "`/git-pr-review` Never Requests a Review, Even Manually" with "fab Issues No Review Request"; delete the Design Decision "Ship-Time Copilot Request Replaces the Repository-Setup Premise"; fix the **Reviewer Diversity** Decision field and its trailer <!-- R3 --> <!-- rework: review cycle 1 — the PR review handling sentence restated the project-wide rule; reduced to a pointer at the Design Decision (A-013) -->
- [x] T004 Retarget the cross-reference in `docs/memory/_shared/configuration.md` (the "no automated-reviewer toggle" sentence) from "§ `/git-pr-review` Never Requests a Review" to "§ fab Issues No Review Request" <!-- R3 -->

### Phase 3: Verification

- [x] T005 Sweep and verify: `git grep -n -i -E '4b-bis|add-reviewer|copilot' -- src/kit docs/specs docs/memory` (excluding `log.md`, `log.seed.md`, `src/kit/migrations`, `docs/specs/findings`) and audit every remaining hit against R4; confirm `git-pr.md` step headings are otherwise unchanged; confirm `git-pr-review.md` has no diff; run the kit-content guard tests (`go test ./...` in `src/go/fab-kit` and `src/go/fab`); run `fab docs-index docs/memory --check` <!-- R2 R4 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `src/kit/skills/git-pr.md` has no Step 4b-bis section, no Rules bullet about a review request, and no 4b-bis clause in Key Properties
- [x] A-002 R2: The step headings of `git-pr.md` are exactly the pre-change set minus `Step 4b-bis`, in the same order
- [x] A-003 R3: `execution-skills.md` carries the "fab Issues No Review Request" Design Decision in the four-field shape, with the user-decision reason in **Why** and the ship-time request in **Rejected**
- [x] A-004 R4: `git-pr-review.md` is byte-identical to `main`

### Behavioral Correctness

- [x] A-005 R1: An agent following `git-pr.md` Step 4 has no instruction to add a reviewer, probe requested reviewers, or print a review-request line
- [x] A-006 R3: **PR shipping** lists three Step 4 sub-steps (4a, 4b, 4c); the 42% review-feedback share appears only as an accepted cost, never as something a ship-time request recovers

### Removal Verification

- [x] A-007 R1: `git grep -n -i -E '4b-bis|add-reviewer|copilot' -- src/kit/skills/git-pr.md` prints nothing
- [x] A-008 R3: `grep -n '4b-bis\|Ship-Time Copilot' docs/memory/pipeline/execution-skills.md` prints nothing, and no remaining sentence in `docs/memory` (outside generated logs) says fab requests a review at ship

### Scenario Coverage

- [x] A-009 R2: No file under `src/kit/` references Step 4b-bis; `_pipeline.md`'s pointers into `git-pr.md` (Steps 0, 0b, 1, 2, 3a, 3a-bis, 3a-ter, 3b, 3c) still resolve
- [x] A-010 R4: Every remaining `copilot` hit in `src/kit`, `docs/specs` and `docs/memory` (outside the excluded historical paths) is either unrelated to the ship-time request or the rewritten decision's own **Rejected** entry

### Edge Cases & Error Handling

- [x] A-011 R3: `docs/memory/_shared/configuration.md` names the retitled heading; no reference to the old heading text "`/git-pr-review` Never Requests a Review" or to the deleted decision remains in `docs/memory` outside generated logs

### Code Quality

- [x] A-012 Pattern consistency: The rewritten Design Decision follows the four-field shape of its neighbours, and memory body text states present truth with no transition narration
- [x] A-013 No unnecessary duplication: The "no review request" rule is stated once in the Design Decision; other passages point at it
- [x] A-014 Canonical source only: No file under `.claude/skills/` or `.agents/skills/` is edited
- [x] A-015 Owner-or-pointer: `git-pr.md` gains no restatement of a rule owned elsewhere; no deployed file cites a fab-kit-only path
- [x] A-016 Sibling sweep: The memory file documenting `/git-pr` and the aggregate specs (`skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) were checked for the removed claim

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None. The request, its idempotence probes, and its status messages were all confined to the deleted shipping step.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Memory edits run as apply tasks (T003, T004), not deferred to hydrate | The plan's Rule 5 and `code-quality.md` § Sibling Sweeps put the memory file in the up-front sweep class; hydrate then validates and regenerates indexes | S:75 R:90 A:80 D:70 |
| 2 | Confident | New provenance is citation-only (`*Updated by*: 261203-zj6c-…`), and the or8g parentheticals that assert the removed behaviour are trimmed to bare citations on the two entries this change rewrites | Deviates from intake row for line 463 ("existing trailer text stays"): left as written it would still say post-ship review "comes from `/git-pr`'s ship-time Copilot request". FKF §3.3 makes body provenance citation-only | S:60 R:90 A:80 D:65 |
| 3 | Confident | The **Rejected** entry omits "shipped briefly, then removed" from the intake's draft text | Transition narration; the hydrate self-check strips it. The dated what-changed goes to `log.md` via the change summary | S:65 R:95 A:85 D:75 |
| 4 | Certain | 5 tasks → light lane | `_pipeline.md` lane fork, threshold 5 | S:95 R:95 A:95 D:95 |

4 assumptions (1 certain, 3 confident, 0 tentative).
