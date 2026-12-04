# Plan: Prose Sweep — Docs, Code and Internal Skills (Plan Step S4)

**Change**: 261204-j0dm-docs-code-internal-prose-sweep
**Intake**: `intake.md`

## Requirements

Binding context for every requirement: the plan `fab/plans/sahil/26-12-03-skill-optimization.md`
(Decisions table, Rules 5–6, S4 Brief). This is a **prose-only** change: no skill behaviour, output
string, exit-code handling, or user-visible contract changes. A sentence of uncertain load-bearing
status is kept and listed in the PR-body notes (`## Notes` below collects them). Edit only
`src/kit/skills/`, `src/kit/templates/` and fab-kit docs — never `.claude/skills/` or `.agents/skills/`,
never `src/kit/reference/fkf.md`, no Go.

### Skills: Memory-write helper

#### R1: `_memory-write` helper owns the memory write discipline
A new partial `src/kit/skills/_memory-write.md` (~1.5 KB, frontmatter shaped like `_review.md`:
`user-invocable: false`, `disable-model-invocation: true`, `metadata.internal: true`) SHALL be the
single owner of four rules: (a) post-write self-check of this run's own writes, before regen;
(b) refuse-before-regen guard — `fab docs-index docs/memory --check` first, exit 2 → refuse and surface
the `/docs-reorg-memory` remediation pointer (exact string kept from today's copies); (c) regenerate
with `fab docs-index docs/memory`, never hand-edit generated `index.md`/`log.md`, never hand-merge a
conflict in them (resolve topic files, re-run, take output wholesale, FKF §5); (d) stub-before-index
for a new domain/sub-domain `index.md`. Exit tiers and the `manual`-block rule stay owned by
`_cli-fab-docs.md` § fab docs-index (pointer only).

- **GIVEN** any memory writer (hydrate-memory, distill-memory, reorg-memory, fab-continue hydrate)
- **WHEN** it needs the self-check, guard, regen or stub rule
- **THEN** it points at `_memory-write` instead of restating the rule
- **AND** each of the four rules is stated in full in exactly one deployed skill file

#### R2: `_memory-write` is wired as a helper
`_memory-write` SHALL be added to the closed `helpers:` allow-list in `_preamble.md` § Skill Helper
Declaration; `docs-hydrate-memory.md`, `docs-distill-memory.md` and `docs-reorg-memory.md` SHALL declare
`helpers: [_memory-write]`; `fab-continue.md` Hydrate Behavior SHALL read
`.agents/skills/_memory-write/SKILL.md` at point of use (no frontmatter `helpers:` added).

- **GIVEN** `/docs-distill-memory` is invoked
- **WHEN** the agent loads helpers after `_preamble`
- **THEN** it reads `.agents/skills/_memory-write/SKILL.md`
- **AND** a dispatched hydrate worker reads it from the in-body instruction in Hydrate Behavior

### Templates: FKF writer rules

#### R3: `templates/memory.md` owns the FKF writer rules
`src/kit/templates/memory.md` SHALL be the single owner of the FKF memory-file authoring rules
(`type: memory`; one-line ≤500-char change-id-free `description:`; re-check description after body
edits; stamp missing `type: memory` on edited legacy files; present-truth body, no transition
narration; no change-ids in headings; no operational TODOs; rationale in four-field Design Decisions,
changelog-bullet shape banned; no `## Changelog`; bundle-relative memory links).
`docs-hydrate-memory.md` § FKF authoring rules and `fab-continue.md` Hydrate step 4's restatements
SHALL become pointers to it. Non-FKF hydrate procedure (`fab status set-summary`, locate-and-rewrite
the topic section) stays in `fab-continue.md`.

- **GIVEN** a writer creating or updating a memory file
- **WHEN** it needs the authoring rules
- **THEN** it reads them from `$(fab kit-path)/templates/memory.md` and no other skill restates them

### Skills: docs-distill-memory

#### R4: distill loads less and states each rule once
`docs-distill-memory.md` SHALL limit its `reference/fkf.md` read to §3.2–§3.3; state the survey-mode
machine-surface read, aggregation and loop once each (Step 0 / Context Loading / Step 6 collapse);
state the exclusion set (`index.md`/`log.md` generated, `log.seed.md` read-only seed,
`_shared/removed-domains.md` tombstone exemption) once with pointers elsewhere; point at
`_memory-write` for guard/regen; delete `## Key Properties` (and its Contents entry) after folding any
body-absent fact into the body. Target ~21 KB (from 34,780 B).

- **GIVEN** a no-arg `/docs-distill-memory` run
- **WHEN** it loads context
- **THEN** it reads only §3.2–§3.3 of `$(fab kit-path)/reference/fkf.md`
- **AND** every behaviour formerly listed in Key Properties (backlog write target, no rationale
  fabrication, byte-identical-only auto-removal, no file moves, idempotency) is still stated in the body

### Skills: older-binary fallbacks

#### R5: Unreachable version-skew fallbacks are deleted
The older-binary fallback text SHALL be removed from `docs-reorg-memory.md` (Step 1 blockquote, Output
clause, Error Handling rows) and `docs-distill-memory.md` (survey paragraph, Error Handling rows), and
the "Older-binary version-skew fallback" paragraph about `fab memory-index` SHALL be removed from
`_cli-fab-docs.md`. Sampled-output handling (a current-binary behaviour) SHALL be kept. The Go
`fab memory-index` alias is untouched.

- **GIVEN** the deployed skills come from the pinned binary's own `kit/`
- **WHEN** a reader greps `src/kit/skills` for `Older-binary` / `older binary` / `version-skew fallback`
  in the docs-* skills and `_cli-fab-docs.md`
- **THEN** no match remains there
- **AND** the sampled-advisories / sampled-output instructions still exist

### Skills: docs-reorg-memory

#### R6: reorg-memory trimmed to its own contract
`docs-reorg-memory.md` SHALL: roughly halve the exit-2 loss-remediation path (Step 3 report block +
Step 5 apply block) without dropping any remediation action; replace Sub-Domain Addressing's
restatement of `_preamble.md` §3 with a pointer; state `split-file` rules once (Step 4) and point from
Step 5; remove the "open single-sourcing seam audit" fab-kit-internal aside; point at `_memory-write`
for regen/stub; delete `## Key Properties`, folding body-absent facts into Purpose. Target ~20 KB
(from 31,118 B).

- **GIVEN** `fab docs-index docs/memory --check` exits 2
- **WHEN** `/docs-reorg-memory` runs
- **THEN** it still reports the losses, relocates tombstone rows to `_shared/removed-domains.md`,
  dispatches `/docs-hydrate-memory` backfill for descriptions, and regenerates — with shorter prose

### Skills: docs-hydrate-memory

#### R7: hydrate-memory points instead of repeating
`docs-hydrate-memory.md` SHALL: replace generate mode's Steps 3.5–4 restatement with pointers to
ingest Steps 3.5–4; state backfill's "body-preserving" once; drop "`frontmatter.Field` semantics" (Go
internal) keeping the visible behaviour; drop the migration "Change 4" pointer; point § FKF authoring
rules at `templates/memory.md` and the guard/stub/self-check/regen rules at `_memory-write`. Target
~12.5 KB (from 21,206 B).

- **GIVEN** generate mode finishes writing files
- **WHEN** the agent reaches its self-check and regen steps
- **THEN** it follows the same `_memory-write` procedure ingest mode uses, reached by pointer

### Skills: code, specs and internal skills

#### R8: code-reorg and code-dedupe lose Key Properties and narration
`code-reorg.md` and `code-dedupe.md` SHALL delete `## Key Properties` (and Contents entries), keeping
any body-absent fact (notably the "no `Next:` line — ends with the report" opt-out) in the body;
`code-dedupe.md` SHALL drop "Verified 2026-07-28" and the "mirrors the `rk` discipline" narration.
Invocation logging behaviour settled by C1 item 29 is unchanged.

- **GIVEN** `/code-reorg` or `/code-dedupe` finishes its report
- **WHEN** a reader checks how output ends
- **THEN** the body still says no `Next:` line is emitted

#### R9: Remaining S4 skills are optimized without behaviour change
`docs-hydrate-specs.md`, `docs-reorg-specs.md`, `internal-consistency-check.md`,
`internal-retrospect.md` and `internal-skill-optimize.md` SHALL be trimmed per the
`/internal-skill-optimize` signals (repeated rule in one file, Key Properties rows restating the body,
dangling `§ X` pointers, unreachable fallbacks). The specs skills keep the `docs_index.roots`
configured/unconfigured branch; `internal-skill-optimize.md`'s signal set is unchanged.

- **GIVEN** one of these skills
- **WHEN** it is run after this change
- **THEN** it performs the same steps, prompts and outputs as before

### Docs: specs and memory sweep

#### R10: Specs reflect the new helper and ownership
`docs/specs/skills.md` SHALL list `_memory-write` in the allow-list (14 values) at § Skill Helpers and
the New-Skill checklist, add it to the helper mapping and partials description, update the S4 skill
sections that mention Key Properties, older-binary fallbacks, or a full fkf.md read, and make the
New-Skill checklist's Key Properties item optional (unique facts only). Aggregate specs
(`glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) are checked and updated
only where they name a moved rule's old owner.

- **GIVEN** a reader of `docs/specs/skills.md`
- **WHEN** they look up helper values
- **THEN** they find 14 values including `_memory-write`, matching `_preamble.md`

### Non-Goals

- Hydrating `docs/memory/` — the hydrate stage does that (Affected Memory list in the intake).
- Editing `src/kit/reference/fkf.md` or `docs/site/fkf.md` — CI-guarded byte copy.
- Any Go change, including removing the `fab memory-index` alias.
- S1/S2/S3 scope: other `fab-continue.md` sections, other `_cli-fab*.md` prose, intake/git skills.

### Design Decisions

#### Shared Helper for Memory Write Discipline
**Decision**: A closed-list helper `_memory-write` owns the self-check, refuse-before-regen guard,
regen/never-hand-merge and stub-before-index rules; memory skills declare it, fab-continue hydrate reads
it at point of use.
**Why**: Four consumers restated the same rules and drifted; a helper keeps one owner and adds ~1.5 KB
only to skills that write memory.
**Rejected**: Making `templates/memory.md` own these too — the template is the per-file shape, read on
file creation; the write discipline runs per run, including runs that create no file.
*Introduced by*: 261204-j0dm-docs-code-internal-prose-sweep

#### Template Owns FKF Authoring Rules
**Decision**: `templates/memory.md` is the owner of the FKF memory-file authoring rules; skills point at it.
**Why**: Every writer already reads the template; the rules sit next to the shape they govern.
**Rejected**: Moving them into `_memory-write` — would load them for reorg runs that author no body.
*Introduced by*: 261204-j0dm-docs-code-internal-prose-sweep

## Tasks

### Phase 1: Setup

- [x] T001 Record baseline byte sizes (`wc -c`) of every file this change edits into the scratch notes for the PR body; build a source binary (`go build -o <scratch>/fab ./src/go/fab/cmd/fab`) for any `--help` cross-check <!-- R4 -->
- [x] T002 Create `src/kit/skills/_memory-write.md` with the four rules (self-check, refuse-before-regen guard + exact remediation pointer string, regen/never-hand-merge, stub-before-index), pointing at `_cli-fab-docs.md` § fab docs-index for exit tiers and the manual block <!-- R1 --> <!-- rework: cycle 2: drop the reorg loss-matching carve-out from § Refuse before regeneration; state that /docs-reorg-memory (the remediator) is exempt and regenerates after user approval, as in baseline -->
- [x] T003 Add `_memory-write` to the allow-list in `src/kit/skills/_preamble.md` § Skill Helper Declaration <!-- R2 -->
- [x] T004 Make `src/kit/templates/memory.md` the complete owner of the FKF writer rules (add re-check-description-after-body-edit and stamp-missing-`type: memory` if absent) <!-- R3 -->

### Phase 2: Core Implementation

- [x] T005 `src/kit/skills/docs-hydrate-memory.md`: add `helpers: [_memory-write]`; Index Ownership guard/stub → pointer; § FKF authoring rules → pointer to template; ingest Step 3.5/4 → `_memory-write`; generate Steps 3.5–4 → pointers; backfill "body-preserving" once; drop `frontmatter.Field` and migration Change 4 wording; trim toward ~12.5 KB <!-- R7 --> <!-- rework: backfill restates the template-owned change-id strip rule (hydrate-memory.md:181) — point at templates/memory.md -->
- [x] T006 `src/kit/skills/docs-distill-memory.md`: add `helpers: [_memory-write]`; fkf.md read limited to §3.2–§3.3; collapse Step 0 / Context Loading / Step 6; exclusion set once; delete older-binary fallback paragraph and rows; Step 5 → `_memory-write`; fold unique Key Properties facts into body, delete Key Properties; trim toward ~21 KB <!-- R4 R5 -->
- [x] T007 `src/kit/skills/docs-reorg-memory.md`: add `helpers: [_memory-write]`; halve loss-remediation path; Sub-Domain Addressing → pointer to `_preamble.md` §3; split-file rules once; drop seam-audit aside; delete older-binary fallback (Step 1, Output, Error rows); regen/stub → `_memory-write`; Key Properties folded/deleted; trim toward ~20 KB <!-- R5 R6 --> <!-- rework: Step 5 item 4 applies the unconditional exit-2 refusal after approved moves/loss remediation; restore baseline approved regeneration for reviewed losses + expected move effects; fix stale "§7 blockquote above" locator (line ~185) --> <!-- rework: cycle 2: Step 5 item 4 + loss-remediation step 3 regenerate directly after approval (baseline), no guard -->
- [x] T008 `src/kit/skills/fab-continue.md` Hydrate Behavior only: in-body read of `_memory-write`; step 4 FKF bullets → template pointer (keep set-summary and locate-and-rewrite procedure); steps 5–6 self-check/regen/guard → `_memory-write` pointer (keep shape SHOULD guidance and step 8) <!-- R1 R2 R3 -->
- [x] T009 `src/kit/skills/_cli-fab-docs.md`: delete the "Older-binary version-skew fallback" paragraph; keep the memory-only-operations sentence <!-- R5 -->
- [x] T010 [P] `src/kit/skills/code-reorg.md`, `src/kit/skills/code-dedupe.md`: delete Key Properties (+ Contents), keep the no-`Next:` opt-out and any other unique fact in the body; drop dedupe's "Verified 2026-07-28" and "mirrors the `rk` discipline" narration <!-- R8 -->
- [x] T011 [P] `src/kit/skills/docs-hydrate-specs.md`, `src/kit/skills/docs-reorg-specs.md`, `src/kit/skills/internal-consistency-check.md`, `src/kit/skills/internal-retrospect.md`, `src/kit/skills/internal-skill-optimize.md`: apply the `/internal-skill-optimize` signals; keep behaviour <!-- R9 --> <!-- rework: internal-consistency-check.md frontmatter description lost its closing quote (YAML parse fails); docs-hydrate-specs.md Step 6 lost the exact-token-only constraint -->

### Phase 3: Integration & Edge Cases

- [x] T012 Sweep `src/kit/` for remaining restatements of the four `_memory-write` rules and the FKF writer rules (grep "self-check", "refuse-before-regen", "stub-before-index", "hand-merge", "500"); convert to pointers or confirm they are owner/pointer already; leave `git-pr.md`/`git-pr-review.md` never-hand-merge lines to S3 unless trivially a pointer <!-- R1 R3 -->
- [x] T013 Verify no dangling pointers: every `§` reference into the edited files still names an existing heading (grep for references to deleted sections such as "Key Properties", "Older-binary", "FKF authoring rules", "Sub-Domain Addressing") across `src/kit/`, `docs/specs/`, `fab/project/` <!-- R4 R6 R7 --> <!-- rework: docs/specs/overview.md:33 links #docs-hydrate-memory-sources, removed by the skills.md heading rename -->
- [x] T014 Run Go tests that parse skill prose: `cd src/go/fab && go test ./...` and `cd src/go/fab-kit && go test ./...`; fix any prose-assertion failures by restoring the asserted text <!-- R9 -->

### Phase 4: Polish

- [x] T015 `docs/specs/skills.md`: allow-list 14 values (§ Skill Helpers + New-Skill checklist item 3); helper mapping rows; `_memory-write` partial entry; make checklist item 5 Key Properties optional; update S4 skill sections (distill fkf.md read, reorg older-binary/Key Properties). Check `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md` for old-owner mentions <!-- R10 --> <!-- rework: skills.md:1197 distill Behavior lost the no-argument condition on the entry survey; skills.md:1168 reorg regen path must match the T007 fix --> <!-- rework: cycle 2: mirror the reorg exemption at skills.md ~1168 -->
- [x] T016 Record after-sizes vs targets and any kept-possibly-load-bearing sentences under `## Notes` of this plan for the PR body <!-- R4 R6 R7 -->

## Execution Order

- T002 blocks T005–T008 and T012 (pointers need the helper's headings).
- T004 blocks T005 and T008 (template pointer target).
- T013–T014 run after all Phase 2 edits.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `src/kit/skills/_memory-write.md` exists with partial frontmatter and states the self-check, refuse-before-regen guard (with the `/docs-reorg-memory` remediation pointer), regen/never-hand-merge, and stub-before-index rules, pointing at `_cli-fab-docs.md` for exit tiers
  Verified the four helper rules, the exact exit-2 message, and the exit-tier reference. Reorg follows its approved proposal. The helper no longer matches approvals by index path and description text.
- [x] A-002 R2: `_preamble.md` allow-list includes `_memory-write`; the three memory skills declare `helpers: [_memory-write]`; `fab-continue.md` Hydrate Behavior has an in-body read of `.agents/skills/_memory-write/SKILL.md`
  Verified the allow-list, all three frontmatter declarations, and the in-body hydrate read.
- [x] A-003 R3: `templates/memory.md` contains every FKF writer rule; `docs-hydrate-memory.md` and `fab-continue.md` point at it instead of restating
  Backfill Step 2 applies the template to reused index text. The curated-row preference and the template pointer are both present.
- [x] A-004 R4: `docs-distill-memory.md` reads only fkf.md §3.2–§3.3, states the exclusion set once, has no Key Properties section, and is ≤ ~23 KB
  Verified the targeted read, exclusions, retained output and 14,780-byte file against the merge base.
- [x] A-005 R6: `docs-reorg-memory.md` has no Key Properties, no seam-audit aside, a pointer for sub-domain addressing, split-file rules stated once, and is ≤ ~22 KB
  Verified the addressing pointer, Step 4 split rules, Step 5 references and 18,145-byte file after cycle 2.
- [x] A-006 R7: `docs-hydrate-memory.md` generate mode points at ingest's self-check/regen, says body-preserving once, and is ≤ ~14 KB
  Verified both generate-to-ingest pointers, the backfill scope statement and the 10,487-byte file after rework.
- [x] A-007 R8: `code-reorg.md` and `code-dedupe.md` have no Key Properties; dedupe has no "Verified 2026-07-28" or "mirrors the `rk` discipline"
  Verified removal of both tables, their Contents entries, and the two dated or comparative phrases.
- [x] A-008 R9: the five remaining S4 skills keep every step, prompt and output of the baseline
  All 14 edited skill frontmatters parsed. The consistency-check frontmatter matches the baseline byte for byte, and hydrate-specs Step 6 again accepts only its listed tokens and alias.
- [x] A-009 R10: `docs/specs/skills.md` lists 14 helper values incl. `_memory-write`, matching `_preamble.md`, and its S4 skill sections match the edited skills
  Both helper lists contain fourteen entries. The skills and templates specs describe reorg’s diagnosis, user approval and direct regeneration. The numbered distill procedure distinguishes named and no-argument runs.

### Behavioral Correctness

- [x] A-010 R1: every memory-writing path (hydrate-memory ingest/generate/backfill, distill Step 5, reorg Step 5, fab-continue hydrate) still runs the guard before regen and the self-check where it ran before
  **N/A for a second reorg check.** Verified at merge base `dae644e00` that reorg diagnoses losses in Step 1 and regenerates directly after explicit approval in Step 5. Hydrate and distill still use the shared guard. The self-check callers and backfill exemption match baseline.
- [x] A-011 R8: code-reorg/code-dedupe still state that they emit no `Next:` line
  Verified the explicit report ending in both code skills.

### Removal Verification

- [x] A-012 R5: no older-binary / version-skew fallback remains in `docs-reorg-memory.md`, `docs-distill-memory.md` or `_cli-fab-docs.md`; sampled-output handling remains
  Checked the three named files and both sampled-advisory paths.

### Scenario Coverage

- [x] A-013 R6: the exit-2 remediation flow in `docs-reorg-memory.md` still lists: report losses, relocate tombstone rows to `_shared/removed-domains.md`, backfill descriptions via `/docs-hydrate-memory`, regenerate
  Confirmed the baseline order of approval, tombstone relocation, deferred backfill and reorg-owned regeneration. In an isolated tree, the read-only diagnostic left the files intact and direct regeneration after backfill preserved both identically worded descriptions.

### Edge Cases & Error Handling

- [x] A-014 R4: every Error Handling row of the edited skills other than the deleted older-binary rows is preserved (wording may tighten, condition and action unchanged)
  Compared the error tables with the merge base and followed distill's exit-2 pointer back to the refusal and its output.
- [x] A-015 R1: no `§` pointer in `src/kit/`, `docs/specs/` or `fab/project/` targets a heading this change deleted or renamed
  The helper’s new pointer resolves to reorg’s Step 5 heading, and both regeneration paths point to the existing helper heading. The previously verified overview fragment and FKF-aware moves reference still resolve.

### Code Quality

- [x] A-016 Pattern consistency: `_memory-write.md` follows the frontmatter and header shape of existing partials
  Parsed the helper YAML and compared its flags, metadata and H1 with `_review.md`.
- [x] A-017 No unnecessary duplication: each of the four write rules and the FKF writer rules is stated in exactly one deployed file; others point (owner-or-pointer)
  Verified within T012’s S4 scope. The helper owns the guard and regeneration procedure. Reorg points to the regeneration section for approved work. The Git-skill copies remain deferred to S3.
- [x] A-018 Editing deployed skills directly: no file under `.claude/skills/` or `.agents/skills/` is modified
  The diff excludes both deployment targets. Their existing affected skill copies match the merge base byte-for-byte.
- [x] A-019 Citing fab-kit-only paths: no edited `src/kit/**` file cites `src/go/`, `docs/memory/`, `docs/specs/` or `docs/site/` paths (host convention paths excepted)
  Ran the whole-kit portability guard uncached and checked the edited path references.
- [x] A-020 Go tests in `src/go/fab` and `src/go/fab-kit` pass
  Ran `go test ./...` in `src/go/fab` and `src/go/fab-kit` against the cycle-2 worktree. Both suites passed.

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- PR-body notes (sizes before/after, kept possibly-load-bearing sentences) are appended here by apply.

### Apply measurements

| File | Before (bytes) | After (bytes) | Target |
|---|---:|---:|---:|
| `_cli-fab-docs.md` | 8,249 | 7,695 | — |
| `_memory-write.md` | New | 2,029 | ~1,500 B |
| `_preamble.md` | 20,903 | 20,920 | — |
| `code-dedupe.md` | 15,546 | 14,615 | — |
| `code-reorg.md` | 12,591 | 11,608 | — |
| `docs-distill-memory.md` | 34,780 | 14,780 | ~21,000 B |
| `docs-hydrate-memory.md` | 21,206 | 10,487 | ~12,500 B |
| `docs-hydrate-specs.md` | 4,690 | 4,077 | — |
| `docs-reorg-memory.md` | 31,118 | 18,145 | ~20,000 B |
| `docs-reorg-specs.md` | 4,654 | 4,060 | — |
| `fab-continue.md` | 29,859 | 24,453 | — |
| `internal-consistency-check.md` | 2,457 | 2,410 | — |
| `internal-retrospect.md` | 1,927 | 1,800 | — |
| `internal-skill-optimize.md` | 14,163 | 13,315 | — |
| `docs/specs/skills.md` | 127,682 | 118,905 | — |
| `docs/specs/templates.md` | 36,342 | 36,420 | — |
| `src/kit/templates/memory.md` | 3,506 | 3,714 | — |

### Contract details retained

- In distill, keep the end-of-run survey for an explicit domain, the advisory-sampling grep and merge, and the distinction between an exit-2 survey and an exit-2 regeneration refusal.
- In hydrate-memory, keep the no-files-missing output and the allowance for a direct no-op regeneration. Reorg-dispatched backfill defers regeneration and skips the body self-check.
- In reorg-memory, keep the separate loss-only regeneration and the existing per-migration apply procedure. The caller owns both paths and adds no regeneration for the backfill handoff. Keep separate confirmation for each staged deletion and the rollback escape for an unresolvable link.
- In code-reorg and code-dedupe, keep the explicit report ending without a pipeline `Next:` line.
- Leave the ship and review-PR conflict procedures to S3. The historical skills-review findings cite the headings and line numbers of the files reviewed at the time.

The reference-depth check found the memory writers’ `_memory-write.md` → `_cli-fab-docs.md` and `_memory-write.md` → `templates/memory.md` chains. The helper points to the owners of the exit tiers, manual block, and FKF authoring rules.

Both Go modules passed `go test ./...`. The glossary, architecture, harness adapters, and stage models required no owner updates.

Rework cycle 1 verified all 14 edited skill frontmatters, active Markdown fragments into the edited files, and both Go suites. An isolated CLI check reproduced the exit-2 tombstone from an approved topic move, distinguished an unrelated loss, and confirmed regeneration after approved remediation.

Rework cycle 2 restored the merge-base reorg flow. Reorg runs the loss diagnostic before approval and regenerates directly after approved remediation or migration. The shared guard remains in use for the other memory writers. Reorg owns the single regeneration after backfill and leaves the tree intact when the user declines remediation.

## Deletion Candidates

- None remaining in the rework. Backfill Step 2 now directs reused descriptions to the template.

## Deferred Findings

- scope — `src/kit/skills/git-pr.md:202`, `src/kit/skills/git-pr.md:236`, `src/kit/skills/git-pr-review.md:148` — S3 owns these remaining copies of the generated-index conflict procedure. Check A-017 across the two changes after integration and retain the Git-specific recovery steps.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Prose-only change: no behaviour, output string or exit handling changes | Plan Rule 6 | S:95 R:85 A:90 D:90 |
| 2 | Confident | Size targets are guides; acceptance uses ~2 KB headroom over each target | Plan gives "~" targets; correctness outranks byte goals | S:70 R:85 A:75 D:65 |
| 3 | Confident | `git-pr.md` / `git-pr-review.md` never-hand-merge lines belong to S3; this change does not edit them | S3 Brief names them explicitly | S:75 R:80 A:80 D:75 |
| 4 | Confident | Full lane: 16 tasks across 10+ files | Task count > 5 | S:90 R:85 A:90 D:85 |

4 assumptions (1 certain, 3 confident, 0 tentative).
