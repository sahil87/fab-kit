# Plan: Prose Sweep — Pipeline Core

**Change**: 261204-zkvf-prose-sweep-pipeline-core
**Intake**: `intake.md`

## Requirements

> Source of record for every item: the S1 Brief in `fab/plans/sahil/26-12-03-skill-optimization.md`
> (read § Decisions, § Rules for the operator and § S1 in full before editing). Baseline line refs
> in the Brief are stale — locate each item by content at HEAD. An item already resolved by an
> earlier merged step (P1, P2, C1, L1, L2, L3, B1, jtvt) is recorded as "already done" in
> `## Notes`, not re-edited.

### Skills: Sweep Invariants

#### R1: Behaviour-neutral prose sweep
The sweep SHALL change wording and placement only. Every rule (MUST/SHALL/never/always, command,
flag, ordering constraint, refusal, exit behaviour) present in an in-scope file before the change
MUST still be stated by exactly one owner after it, or be reachable through a pointer to its
owner. A sentence whose load-bearing status is uncertain MUST be kept and listed under
`## Notes` → "Kept (uncertain)" for the PR body (plan Rule 6).

- **GIVEN** a rule stated in `fab-continue.md` and also in `_pipeline.md`
- **WHEN** the sweep removes one copy
- **THEN** the remaining copy is in the owner file and the other file points at it by `{file} § {section}`
- **AND** the pointer's target section exists and states the claimed rule (no dangling pointer)

#### R2: Scope and edit locus
Edits SHALL be confined to `src/kit/skills/{_preamble,_dispatch,_pipeline,fab-continue,fab-ff,fab-fff,fab-proceed,fab-adopt,_review,_generation}.md`
and `src/kit/templates/memory.md`, plus sibling-sweep fixes in `docs/specs/` and `docs/memory/`
(R12). Files owned by S2/S3/S4 (`_intake.md`, `_srad.md`, `_cli-*.md`, `docs-*.md`, `git-*.md`,
`fab-new.md`, `fab-draft.md`, other `fab-*.md`) MUST NOT be edited. `.claude/skills/` and
`.agents/skills/` MUST NOT be edited.

- **GIVEN** a duplicate whose second copy lives in `docs-hydrate-memory.md`
- **WHEN** the sweep handles it
- **THEN** only the in-scope copy is touched; the out-of-scope copy is left for S4

#### R3: Portability and guard tests
No edit SHALL introduce a citation of `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*`
into `src/kit/**` (Constitution V), nor the string "fab agent" into `src/kit/skills`. Step numbers
in `git-pr.md` referenced from `_pipeline.md` § PR Boundary Procedure MUST remain valid.

- **GIVEN** the sweep is complete
- **WHEN** `go test ./src/go/fab-kit/cmd/fab/ ./src/go/fab/cmd/fab/` runs (kit portability, clifab doc, config retired, lifecycle collision tests)
- **THEN** all pass

#### R4: `/internal-skill-optimize` method applied
Each in-scope file SHALL be condensed per the rules in `src/kit/skills/internal-skill-optimize.md`
(including the O1 signals: same rule repeated within one file; Key Properties rows restating the
body; dangling pointers; unreachable version-skew fallbacks), applied inline in this change.
Before/after byte counts for every in-scope file SHALL be recorded in `## Notes`.

- **GIVEN** an in-scope file
- **WHEN** apply finishes
- **THEN** `## Notes` lists its before and after bytes and the main cuts

### Skills: Ownership Moves

#### R5: `templates/memory.md` owns the FKF writer rules
`src/kit/templates/memory.md` SHALL be the single owner of the FKF memory-writer rules: the
`description:` one-line ≤500-char change-id-free rule, the present-tense/no-narration body rules,
change-id-free headings, `type: memory` stamping on an edited legacy file, and re-checking
`description:` after a body edit. `fab-continue.md` Hydrate Behavior SHALL point at the template
for these rules instead of restating them (currently ~4 restatements around the "FKF frontmatter
(from template)" bullet and step 5). Step 5 (post-hydrate self-check) SHALL be shortened to scope
+ "strip transition narration per the template's body rules and confirm each touched
`description:` still routes", remaining self-sufficient. No `_memory-write.md` helper is created
(S4's job); `docs-hydrate-memory.md` is not edited.

- **GIVEN** a hydrate worker reading Hydrate Behavior
- **WHEN** it writes a memory file
- **THEN** it reads `$(fab kit-path)/templates/memory.md` and finds every writer rule there, stated once
- **AND** Hydrate Behavior names the ≤500-char/change-id-free rule at most once (as a pointer)

#### R6: `_review.md` owns pass/fail and triage tiers
`_review.md` SHALL be the owner of the review pass/fail rule and the triage tiers; any
"owned by the sequencer, restated here" framing in `_review.md` SHALL be removed, and restatements
in `_pipeline.md` and `fab-continue.md` (Review Behavior verdict area) SHALL become pointers at
`_review.md`. The base-branch/merge-base preparation SHALL run one code path (verify the current
single `fab resolve --base-branch` block; if no duplicate remains, record "already done").

- **GIVEN** a reader of `_pipeline.md` Step 2 / § Review Result Handling or `fab-continue.md` § Verdict
- **WHEN** they need the pass/fail rule
- **THEN** they find a pointer to `_review.md` § Findings & Verdict (or the actual owning section), not a restatement

#### R7: `change_type` carriage owned by the dispatch procedure
The statement that `change_type` is carried in the review prompt "because preflight does not emit
it" SHALL appear only in `_dispatch.md` § Stage Dispatch Procedure; other in-scope files
(`_review.md`, `fab-continue.md`, `_pipeline.md`) SHALL drop the reason clause or point there.

- **GIVEN** `grep -n "does not emit" src/kit/skills/{_review,fab-continue,_pipeline,_dispatch}.md`
- **WHEN** run after apply
- **THEN** only `_dispatch.md` matches

### Skills: Per-file Trims

#### R8: `fab-continue.md` dispatch posture stated once
The "post-intake stages are dispatched / the light lane is the exception / the block runs no
`fab status` transition and returns results only" posture SHALL be stated once, in Normal Flow
Step 1 (State-based dispatch); each Behavior blockquote keeps at most a one-clause pointer plus any
fact unique to it (e.g. manual review always dispatches a fresh worker; full-lane hydrate may run in
the continued apply worker). The "Path A" / "Paths B/C/D" labels SHALL be removed (replace with
"manual `/fab-continue`" / "the drivers' Auto-Rework Loop"). Step 4's status-command list SHALL
point at `_preamble.md` § Common fab Commands. The legacy `tasks`/`spec` reset error string SHALL
appear once, in the Error Handling table; Reset step 1 points at it.

- **GIVEN** `grep -c "Path A\|Paths B" src/kit/skills/fab-continue.md`
- **WHEN** run after apply
- **THEN** it returns 0
- **AND** the `"tasks"/"spec" stages were removed` string occurs exactly once in `fab-continue.md`

#### R9: `_preamble.md` trims
`_preamble.md` SHALL: reduce § Confidence Scoring to a short pointer (≈two lines plus the gate fact
if `_cli-fab.md` § fab score does not carry it — verify the target before cutting); shorten the
`config.yaml` bullet's knob list in § Context Loading; fix "Section 2 above" (Section 2 is below);
trim the "what the script validates internally" note and § 4 Source Code Loading where it
duplicates `fab-continue.md` Pattern Extraction (pointer); remove the `_naming`/`_cli-rk` "Not
allowed" line; remove § Naming Conventions → Worktree Directory (owned by `wt`); remove any
remaining history tail.

- **GIVEN** `_preamble.md` after apply
- **WHEN** a skill reads § Context Loading
- **THEN** every remaining cross-reference points at a section in the stated direction and exists

#### R10: `_pipeline.md` trims
`_pipeline.md` SHALL: reduce § Shared Error Handling to rows not already stated in-step (keep the
single "Intake not found" string); drop "v1 is skill-prose only…" from § Light Lane and the
"today's bracket verbatim" / "today's behavior verbatim" / "exactly as before" narration in Step 1
and Auto-Rework item 3; replace the § Stop restatement of `fab-continue`'s rework menu with a
pointer. The PR Boundary Procedure's references to `git-pr.md` step numbers stay intact.

- **GIVEN** `grep -n "verbatim\|exactly as before\|v1 is" src/kit/skills/_pipeline.md`
- **WHEN** run after apply
- **THEN** no narration hits remain (a "verbatim" that states a real rule — e.g. lease discipline applies unchanged — may stay if reworded or kept with a note)

#### R11: Driver and adopt/proceed/generation trims
`fab-ff.md` / `fab-fff.md` SHALL drop bracket recaps and "no new recovery rules"-style rows (keep
twin parity: `fab-ff` ↔ `fab-fff` sweep together). `fab-proceed.md` (baseline :106 tail, :135,
:188), `fab-adopt.md` (baseline :28-30, :99, :192) and `_generation.md` (rationale blockquotes)
SHALL drop restatement and rationale narration located by content at HEAD. Targets (guides, not
hard gates): `_pipeline` ~21.5 KB, `fab-continue` ~25.5 KB, `fab-proceed` ~15.5 KB, `fab-adopt`
~10.3 KB (pre-L2 figure), `_review` ~9.3 KB.

- **GIVEN** the target table
- **WHEN** a file misses its target
- **THEN** `## Notes` says why (e.g. content L2 moved into `fab-adopt.md`, or rules kept as uncertain)

### Docs: Sibling Sweep

#### R12: Aggregate specs and memory stay consistent
Before finishing apply, grep `docs/specs/{skills,glossary,architecture,harness-adapters,stage-models}.md`
and `docs/memory/` (excluding `log.md`, `log.seed.md`) for labels, section names or quoted
phrases this change removes or renames ("Path A", "Paths B/C/D", "Worktree Directory" section of
`_preamble`, § Confidence Scoring content, etc.) and fix any reference that would dangle. Specs
edits are limited to fixing dangling references (Constitution VI — no rewrite of design intent).
Memory content updates are hydrate's job, not apply's.

- **GIVEN** a spec that cites `fab-continue.md` "Path A"
- **WHEN** apply finishes
- **THEN** that citation is updated to the new wording

### Non-Goals

- Creating `_memory-write.md` or editing `docs-hydrate-memory.md` — S4.
- Editing `_intake.md`, `_srad.md`, `_cli-*`, git skills — S2/S3.
- Any Go change, CLI change, migration, or behaviour change.
- Editing `src/kit/reference/fkf.md` (CI-guarded byte copy of `docs/site/fkf.md`).

### Design Decisions

#### Template as FKF writer-rule owner
**Decision**: `src/kit/templates/memory.md` owns the FKF writer rules; Hydrate Behavior points at it.
**Why**: Every memory writer already reads the template before writing, so a pointer there costs no extra load; it removes four restatements from `fab-continue.md` (plan S1 Brief).
**Rejected**: Making `reference/fkf.md` the owner — 24.5 KB, CI-guarded copy, not read by writers each run; a new helper now — S4 owns `_memory-write.md`.
*Introduced by*: 261204-zkvf-prose-sweep-pipeline-core

## Tasks

### Phase 1: Setup

- [x] T001 Record before-byte counts (`wc -c`) for all 11 in-scope files into `## Notes`; read the plan doc § Decisions/§ Rules/§ S1 and `src/kit/skills/internal-skill-optimize.md` (condensing rules + signals) <!-- R4 -->

### Phase 2: Core Implementation

- [x] T002 `src/kit/templates/memory.md`: make it the complete owner of FKF writer rules — add the missing ones (stamp `type: memory` on an edited legacy file; re-check `description:` after any body edit) inside its guidance comments, stated once each <!-- R5 -->
- [x] T003 `src/kit/skills/fab-continue.md` Hydrate Behavior: replace the ≤500/change-id-free restatements and body-style rules with a pointer to the template; shorten step 5 self-check per R5 <!-- R5 -->
- [x] T004 `src/kit/skills/fab-continue.md` rest: state dispatch posture once in Normal Flow Step 1, drop Path A/B/C/D labels, Step 4 status list → pointer, legacy reset string once (error table), Review verdict restatement → pointer at `_review.md`, `change_type` reason clause dropped; then apply the optimize method to the whole file <!-- R8 -->
- [x] T005 `src/kit/skills/_review.md`: drop "restated here"/sequencer-owned framing so it reads as owner of pass/fail + triage tiers; verify single base-branch path; drop `change_type` "preflight does not emit" reason (pointer to `_dispatch.md`); apply optimize method <!-- R6 -->
- [x] T006 `src/kit/skills/_dispatch.md`: keep the sole `change_type` carriage statement; apply optimize method (no semantic change to Worker Continuation, CLI-Adapter Dispatch, reap table, readiness gate, obligations) <!-- R7 -->
- [x] T007 `src/kit/skills/_preamble.md`: R9 trims (Confidence Scoring pointer, config knob list, "Section 2 above", validates-internally note, §4 vs Pattern Extraction, Not-allowed line, Worktree Directory, history tail); apply optimize method <!-- R9 -->
- [x] T008 `src/kit/skills/_pipeline.md`: R10 trims (Shared Error Handling, Light Lane narration, "verbatim"/"exactly as before", rework-menu restatement → pointer, pass/fail restatement → pointer at `_review.md`); apply optimize method <!-- R10 -->
- [x] T009 [P] `src/kit/skills/fab-ff.md` + `src/kit/skills/fab-fff.md`: drop bracket recaps and redundant rows, keeping twin parity <!-- R11 -->
- [x] T010 [P] `src/kit/skills/fab-proceed.md`: Brief items (baseline :106 tail, :135, :188) located by content + optimize method <!-- R11 -->
- [x] T011 [P] `src/kit/skills/fab-adopt.md`: Brief items (baseline :28-30, :99, :192) located by content + optimize method <!-- R11 -->
- [x] T012 [P] `src/kit/skills/_generation.md`: drop rationale blockquotes/narration that remain post-L2; optimize method <!-- R11 -->

### Phase 3: Integration & Edge Cases

- [x] T013 Sibling sweep: grep removed labels/phrases across `src/kit/skills/`, `docs/specs/` (aggregate specs) and `docs/memory/` (excluding logs); fix dangling references; verify every new pointer's target section exists; grep `src/kit` for fab-kit-only path citations and "fab agent"; run `go test ./src/go/fab-kit/cmd/fab/ ./src/go/fab/cmd/fab/`; record after-bytes, "already done" items and "Kept (uncertain)" sentences in `## Notes` <!-- R1 R2 R3 R12 -->

## Execution Order

- T002 before T003 (the pointer target must carry the rules first)
- T005 and T006 before T004/T008 (owners settled before pointers are written)
- T013 last

## Acceptance

### Functional Completeness

- [x] A-001 R1: No rule from the in-scope files is lost — every removed sentence is either a duplicate whose owner still states it, narration/rationale with no operative content, or listed under "Kept (uncertain)"
  - Rework restored per-task test writing and its default strategy, the scope of hydrate cleanup, the prompt-supplied review format, and the rule for deriving context exceptions. The micro-change path keeps its local zero-prompt decision.
- [x] A-002 R2: `git diff --stat` touches only the in-scope skill files, `src/kit/templates/memory.md`, sibling-sweep fixes in `docs/`, and this change's folder
  - Compared the current snapshot with the merge base. It contains the 11 in-scope kit files, three memory reference updates, and this change folder.
- [x] A-003 R4: `## Notes` lists before/after bytes for all 11 in-scope files
  - Verified all 11 byte counts against the merge base and the current worktree. The totals are 182,901 bytes before and 128,311 after.
- [x] A-004 R5: `templates/memory.md` states every FKF writer rule; `fab-continue.md` Hydrate Behavior points at it and states the ≤500/change-id-free rule at most once
  - Hydrate step 4 reads the memory template. Step 5 applies its body rules to this run’s writes and checks each touched description before regenerating the index.
- [x] A-005 R6: `_review.md` has no "restated here"/sequencer-owner framing for pass/fail or triage; `_pipeline.md` and `fab-continue.md` point at it instead of restating
  - The worker and sequencer both use Findings & Verdict. The pipeline and manual Verdict sections point there.
- [x] A-006 R7: "does not emit" (change_type reason) appears only in `_dispatch.md` among in-scope files
  - The only matching reason clause is in _dispatch.md, Stage Dispatch Procedure item 5.
- [x] A-007 R8: `fab-continue.md` has no "Path A"/"Paths B/C/D"; the dispatch posture is stated once in Normal Flow Step 1; the legacy reset string appears once
  - Normal Flow Step 1 holds the block contract. The old path labels have zero matches and the reset error has one.
- [x] A-008 R9: `_preamble.md` Confidence Scoring is a pointer; "Section 2 above" is fixed; Worktree Directory and the Not-allowed line are gone
  - Confidence Scoring now points to the CLI reference for the gate. The Gate row in that reference supplies the threshold.
- [x] A-009 R10: `_pipeline.md` has no "v1 is skill-prose", "today's bracket verbatim", "exactly as before"; § Stop points at fab-continue's rework menu
  - The narration is gone, the intake-missing message appears once, and Stop points to the manual Verdict menu.
- [x] A-010 R11: `fab-ff.md`/`fab-fff.md` carry no bracket recap rows and stay in parity; fab-proceed/fab-adopt/_generation Brief items handled or recorded as already done
  - Both wrappers bind the same shared bracket with their own terminal stages. The per-file cuts and prior work are accounted for.

### Behavioral Correctness

- [x] A-011 R1: P1/P2 semantics (review continuation, hydrate in apply worker, deferred reaps, shared-pane rule, fallback rule) read identically in meaning after the sweep
  - Traced initial review, re-review, and hydrate through native and pane continuation, fresh fallback, shared-pane protection, and deferred reaps.
- [x] A-012 R3: `git-pr.md` step numbers cited from `_pipeline.md` § PR Boundary Procedure still exist
  - Verified git-pr Steps 0, 0b, 1, 2, 3a, 3a-bis, 3a-ter, 3b, and 3c against the boundary procedure.

### Scenario Coverage

- [x] A-013 R1: Every `§ X` pointer added by this change resolves to an existing section that states the claim
  - The new micro-change pointer selects only the criteria and tie-breaker in fab-new Step -1. The go-ahead stays local. Verified the scoring, caller-format, and verdict pointers against their targets.
- [x] A-014 R3: `go test ./src/go/fab-kit/cmd/fab/ ./src/go/fab/cmd/fab/` passes
  - Reran both specified Go packages with -count=1 using a temporary external go.work. Both passed.

### Edge Cases & Error Handling

- [x] A-015 R12: No spec or memory file (excluding logs) cites a label/section this change removed
  - The three updated memory files point to the current scoring section, wrapper bindings, and inline error paths. The retired references have been removed.
- [x] A-016 R3: No new `src/go/`, `docs/memory/`, `docs/specs/`, `docs/site/` citation in `src/kit/**`
  - Inspected added kit lines and ran the portability guards. The docs/memory/ reference in Hydrate Behavior identifies the host project's memory directory.

### Code Quality

- [x] A-017 Pattern consistency: edited prose follows the surrounding skill style (pointer form `{file} § {section}`, owner-or-pointer)
  - Hydrate step 5 refers to the body rules in the template identified in step 4. It retains the scope and timing of the self-check.
- [x] A-018 No unnecessary duplication: no rule is both stated and pointed at in the same file (code-quality.md § Anti-Patterns "Stating an owned rule AND pointing at its owner")
  - The memory template states the heading rule at line 35. The self-check at fab-continue.md:163 now refers to that template without repeating the rule.
- [x] A-019 Sibling sweeps: fab-ff ↔ fab-fff twins and aggregate specs swept per code-quality.md § Sibling Sweeps
  - Verified both wrapper bindings against the revised execution and planning memory. The sweep across the named aggregate specs and current memory found no remaining reference to the removed sections.

## Notes

| File under `src/kit/` | Before (bytes) | After (bytes) | Main changes |
|---|---:|---:|---|
| `skills/_preamble.md` | 20,903 | 14,313 | Shortened context, scoring, and output conventions. Removed worktree naming. |
| `skills/_dispatch.md` | 34,304 | 30,923 | Consolidated dispatch prompts, native fallback, and adapter references. |
| `skills/_pipeline.md` | 27,458 | 20,028 | Removed duplicate errors and lane narration. Linked verdict and manual recovery rules. |
| `skills/fab-continue.md` | 29,859 | 16,102 | Consolidated dispatch and reset instructions. Linked the memory template and review rules. |
| `skills/fab-ff.md` | 2,659 | 1,357 | Kept driver bindings and output header. Removed bracket recap. |
| `skills/fab-fff.md` | 4,703 | 2,525 | Kept Linear and ship behavior. Removed bracket recap and repeated recovery guidance. |
| `skills/fab-proceed.md` | 18,334 | 11,092 | Condensed relevance, prefix dispatch, and recovery. Kept output literals. |
| `skills/fab-adopt.md` | 18,679 | 11,029 | Condensed guards, stage descriptions, and both from-diff procedures. |
| `skills/_review.md` | 15,508 | 11,887 | Centralized the verdict and shortened initial, parsimony, and delta instructions. |
| `skills/_generation.md` | 6,988 | 5,292 | Removed rationale and retained generation formats and acceptance rules. |
| `templates/memory.md` | 3,506 | 3,763 | Added legacy stamping, description re-checking, and topic-level merge guidance. |
| **Total** | **182,901** | **128,311** | **29.8% reduction** |

`fab-adopt.md` is slightly above its pre-L2 target because it now owns both from-diff procedures.
`_review.md` is above the estimate because it retains the delta review rules, untracked-file checks,
and exact findings and bookkeeping contracts.

### Already done

- B1 consolidated the review base lookup into one `fab resolve --base-branch` call.
- C1 aligned both intake-missing messages and the adoption error's `{base_branch}` placeholder.
  The sweep retained one of each. C1 also removed the legacy `spec.md` ingestion and `CHK-NNN` note
  from Plan Generation, and allowed terminal Skill-tool delegation in the preamble.
- L1 extracted worker dispatch and self-managed ship/review-pr into `_dispatch.md`.
  L2 moved the two from-diff procedures into `fab-adopt.md`. L3 had already retargeted
  hydrate's docs-index reference and the pipeline's PR-sync reference to the owning partials.
- P1/P2 and jtvt had already introduced worker reuse, deferred reaps, hydrate pane handoff,
  and snapshot-based re-review. The sweep used those procedures as the baseline.

### Kept (uncertain)

- `_dispatch.md`: “It MAY also be run ahead of apply as a warm-up — same three steps, no special casing.”
  Kept because removing the option could change when a sequencer can clear startup walls.
- `_pipeline.md`: “If it leads to § Stop, stop before the status pair and leave the current apply state intact.”
  Kept the explicit timing and state guard for escalation.
- `fab-continue.md`: “{N} of {total} tasks incomplete.” Kept the user-facing error literal,
  which differs from the review worker's error.
- `_generation.md`: “Skills that wish to assert the counts explicitly MAY call
  `fab status set-acceptance <change> <field> <value>` (valid fields: `generated`, `task_count`,
  `acceptance_count`, `acceptance_completed`).” Kept the explicit metadata route alongside automatic recompute.

- `fab-adopt.md`: “Adopted change — code authored off-pipeline. Apply was skipped; this plan is
  reverse-engineered from the branch diff to feed hydrate.” Kept the plan header text because
  its verbatim-intent instruction may carry a stable output contract.

### Rework cycle 1

- Restored the per-task test-writing step, the fallback test strategy, this-run scope for hydrate
  cleanup, and the dispatch prompt's authority over the review format.
- Limited the micro-change pointer to the criteria and tie-breaker. Kept the conversational
  go-ahead local and pointed deactivation to `/fab-switch --none`.
- Restored the rule against enumerating context exceptions and left the numeric gate with the
  CLI reference. Retargeted memory references to the driver bindings and inline error paths.
- The wider audit also restored exact paths in generated tasks, the source sections for Code
  Quality checks, and the full diff-only untracked-file exclusion. The sequencer uses only the
  review verdict rule when it evaluates adjusted findings.

### Rework cycle 2

- Hydrate's self-check uses the memory template's body rules for cleanup of this run's writes and
  checks the routing of each touched description.

### Structural checks

All skills over 100 lines have a contents block. Nested references observed include
`_pipeline.md` → `_dispatch.md` → `_cli-fab-pane.md` for the CLI adapter,
and `fab-continue.md` → `_generation.md` → `_srad.md` for plan assumptions.
Apply loads the latter two helpers together when generating a plan. The depth check reports
these chains without restructuring them.

### Verification

- Both required Go packages passed uncached after cycle 2.
- Both required Go packages passed with `-count=1` after rework. The checkout has separate
  modules, so the root-level test used a temporary external `go.work`.
- `fab docs-index --check docs/memory` passed with advisory warnings. The sibling sweep fixed
  the retired path labels and stale section references in memory.
- Reviewed pointer destinations and the existing `git-pr.md` step targets. Scope, portability,
  frontmatter, protected literals, and `git diff --check` passed.

## Deletion Candidates

- None. The sweep consolidates prose. The review found no additional unused file, command, or procedure.


## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Edit only S1's in-scope files plus `templates/memory.md` and dangling-reference fixes in docs | Plan Rule 4/5; intake assumption 1 | S:95 R:85 A:90 D:95 |
| 2 | Confident | Specs edits limited to fixing dangling references; memory content left to hydrate | Constitution VI; pipeline stage split | S:75 R:85 A:80 D:75 |
| 3 | Confident | Guard tests are `go test ./src/go/fab-kit/cmd/fab/ ./src/go/fab/cmd/fab/` | Those packages hold kit_portability, clifab_doc, config_retired, lifecycle_collision tests | S:70 R:90 A:80 D:80 |
| 4 | Tentative | A "verbatim" in `_pipeline.md` that carries a real rule (e.g. PR boundary steps apply unchanged) may be reworded rather than deleted | The Brief targets narration, not rules | S:55 R:85 A:65 D:55 |

4 assumptions (1 certain, 2 confident, 1 tentative).
