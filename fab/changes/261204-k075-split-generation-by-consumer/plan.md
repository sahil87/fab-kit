# Plan: Split `_generation.md` by consumer

**Change**: 261204-k075-split-generation-by-consumer
**Intake**: `intake.md`

## Requirements

### Skills: Procedure ownership

#### R1: Intake Generation Procedure is owned by `_intake.md`
The Intake Generation Procedure (generation-rule blockquote + steps 1–5) SHALL move verbatim from `src/kit/skills/_generation.md` into `src/kit/skills/_intake.md` as its own section, listed in `## Contents`. `_intake.md` Step 5 SHALL point at the in-file section. The `_intake.md` header note SHALL say only Step 8's `_srad.md` must be declared/loaded by consumers, and its frontmatter `description` SHALL mention the Intake Generation Procedure.

- **GIVEN** a `/fab-proceed` create-new subagent that reads only `.agents/skills/_intake/SKILL.md`
- **WHEN** it reaches Step 5
- **THEN** the procedure it must follow is in the file it already read

#### R2: `_generation.md` carries only the Plan Generation Procedure
`src/kit/skills/_generation.md` SHALL keep its file name and contain only the Plan Generation Procedure (text unchanged). Its frontmatter `description`, consumer table and `## Contents` SHALL list only Plan Generation and its consumers (`/fab-continue` apply entry, `/fab-ff`, `/fab-fff`).

- **GIVEN** `/fab-ff` loading `_generation` via `helpers:`
- **WHEN** it reads the file
- **THEN** it contains no intake or from-diff procedure

#### R3: Diff procedures are owned by `fab-adopt.md`
The Intake-from-Diff and Plan-from-Diff procedures SHALL move verbatim into `src/kit/skills/fab-adopt.md` (with `## Contents` updated). Steps 1+2 items 2 and 4 and the Purpose paragraph SHALL point at the in-file sections. Intake-from-Diff step 1's "as in the Intake Generation Procedure" cross-reference SHALL be repointed or made self-contained.

- **GIVEN** `/fab-adopt` reaching Steps 1+2
- **WHEN** it follows the Intake-from-Diff pointer
- **THEN** the procedure is in fab-adopt.md itself and no `_generation` load is needed

### Skills: Helper declarations

#### R4: `helpers:` declarations match the new owners
`fab-new.md` and `fab-draft.md` SHALL declare `helpers: [_srad, _intake]`; `fab-adopt.md` SHALL declare `helpers: [_srad, _review, _pipeline, _dispatch]`. `fab-ff`, `fab-fff` and `fab-incognito` declarations SHALL stay unchanged. The `_preamble.md` allow-list SHALL stay at its current 10 values.

- **GIVEN** the closed allow-list in `_preamble.md` § Skill Helper Declaration
- **WHEN** this change lands
- **THEN** the list is unchanged and no skill declares a value outside it

#### R5: `/fab-continue` in-body reads follow the owners
`fab-continue.md` SHALL read `_intake` (+ `_srad`) for intake-`active` regeneration and follow `_intake.md` § Intake Generation Procedure, and SHALL keep reading `_generation` (+ `_srad`) for the apply-entry Plan Generation sub-step. The header "Stage-conditional helpers" note SHALL say the same.

- **GIVEN** `/fab-continue` on a change at intake `active` with no `intake.md`
- **WHEN** it regenerates the intake
- **THEN** it reads `_intake` and `_srad`, not `_generation`

#### R6: Other skill pointers are retargeted
Every other `src/kit/skills/` reference that names `_generation.md` as the home of intake generation or the diff procedures (e.g. `internal-skill-optimize.md`, `fab-incognito.md` descriptions) SHALL be retargeted; references that remain true (Plan Generation in `_generation.md`) stay.

- **GIVEN** `git grep -n "_generation" -- src/kit`
- **WHEN** run after the change
- **THEN** no hit attributes intake generation or the diff procedures to `_generation.md`

### Docs: Specs and memory

#### R7: Specs and memory describe the new ownership
`docs/specs/skills.md` (helper mapping, partial skeletons, fab-continue/fab-adopt/fab-incognito flows) and the memory files `_shared/context-loading.md`, `pipeline/planning-skills.md`, `pipeline/execution-skills.md`, `memory-docs/templates.md`, `distribution/kit-architecture.md` SHALL state the new ownership as present truth. Aggregate specs (`glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) SHALL be swept and updated only where they state `_generation`'s contents or consumers. Memory edits beyond the spec sweep happen at hydrate.

- **GIVEN** a reader of `docs/specs/skills.md` § Skill Helpers
- **WHEN** they look up fab-new's helpers
- **THEN** it shows `[_srad, _intake]`

### Non-Goals

- Rewording procedure text (S1 owns `_generation*.md` prose) — moves are verbatim
- Renaming `_generation` — would strand stale deployed copies
- Any Go, template or migration change

### Design Decisions

#### Generation Procedures Live With Their Consumers
**Decision**: Intake Generation moves into `_intake.md`, the diff procedures into `fab-adopt.md`, and `_generation.md` keeps only Plan Generation; the closed `helpers:` allow-list stays at 10 entries.
**Why**: Each procedure has one natural owner, so every consumer loads only what it uses without growing the closed allow-list (the plan's selection rule). Also lets `/fab-proceed`'s `_intake`-only subagent reach the intake procedure.
**Rejected**: Three new helpers (adds two allow-list entries); point-of-use section reads of one file (no reliable load boundary — agents read whole files); renaming `_generation` (stale deployed copy, pointer churn).
*Introduced by*: 261204-k075-split-generation-by-consumer

## Tasks

### Phase 1: Skill files

- [x] T001 Move the Intake Generation Procedure into `src/kit/skills/_intake.md` (new section + Contents entry), repoint Step 5, update the header note and frontmatter description <!-- R1 -->
- [x] T002 Move Intake-from-Diff and Plan-from-Diff into `src/kit/skills/fab-adopt.md` (new section + Contents), repoint Purpose and Steps 1+2 items 2 and 4, make Intake-from-Diff step 1 self-contained; drop `_generation` from fab-adopt `helpers:` <!-- R3, R4 -->
- [x] T003 Reduce `src/kit/skills/_generation.md` to Plan Generation: remove moved sections, update frontmatter description, consumer table and Contents <!-- R2 -->
- [x] T004 [P] Update `helpers:` in `src/kit/skills/fab-new.md` and `src/kit/skills/fab-draft.md` to `[_srad, _intake]` <!-- R4 -->
- [x] T005 [P] Update `src/kit/skills/fab-continue.md` header note and intake-`active` row to read `_intake` for regeneration <!-- R5 -->
- [x] T006 Sweep `git grep _generation -- src/kit` and retarget stale pointers (`internal-skill-optimize.md`, `fab-incognito.md`, `_review.md` if needed) <!-- R6 -->

### Phase 2: Specs and memory sweep

- [x] T007 Update `docs/specs/skills.md` (helper mapping, `_generation`/`_intake` skeletons, fab-continue, fab-adopt, fab-incognito) and sweep `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md` <!-- R7 -->
- [x] T008 Update memory: `_shared/context-loading.md`, `pipeline/planning-skills.md`, `pipeline/execution-skills.md`, `memory-docs/templates.md`, `distribution/kit-architecture.md` <!-- R7 --> <!-- rework: planning-skills.md:77 parenthetical still sends Create-Intake Step 5 mechanics to _generation.md -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `_intake.md` contains the Intake Generation Procedure verbatim, listed in Contents; Step 5 points in-file
- [x] A-002 R2: `_generation.md` contains only the Plan Generation Procedure, with description/table/Contents matching
- [x] A-003 R3: `fab-adopt.md` contains both diff procedures verbatim and its pointers are in-file
- [x] A-004 R4: fab-new/fab-draft declare `[_srad, _intake]`; fab-adopt drops `_generation`; allow-list unchanged at 10
- [x] A-005 R5: fab-continue regenerates intake via `_intake` and generates plans via `_generation`
- [x] A-006 R6: no `src/kit` reference attributes intake generation or diff procedures to `_generation.md`
- [x] A-007 R7: specs and memory state the new ownership

### Behavioral Correctness

- [x] A-008 R1: procedure text is byte-identical apart from heading level and pointer retargets (no behaviour change)

### Edge Cases & Error Handling

- [x] A-009 R4: every consumer of a moved procedure still loads it (fab-new, fab-draft, fab-proceed subagent, fab-continue intake regeneration, fab-adopt)

### Code Quality

- [x] A-010 Pattern consistency: new sections follow the surrounding files' heading and Contents conventions
- [x] A-011 No unnecessary duplication: each procedure has exactly one owner; all other mentions point at it
- [x] A-012 Deployed content cites no fab-kit-only path (`src/go/*`, `docs/memory/*`, `docs/specs/*`, `docs/site/*`)
- [x] A-013 Canonical source only: no edits under `.agents/skills/` or `.claude/skills/`

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

None. Each procedure has one definition and a current caller.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Intake-from-Diff step 1 lists the three metadata fields inline instead of cross-referencing `_intake.md` | It already names them; a cross-skill pointer for three field names would force fab-adopt to load `_intake` | S:65 R:90 A:80 D:70 |
| 2 | Confident | Moved sections become `##`-level sections in their new files | Matches the `## Create-Intake Procedure` / Behavior section conventions there | S:70 R:95 A:85 D:75 |

2 assumptions (0 certain, 2 confident, 0 tentative).
