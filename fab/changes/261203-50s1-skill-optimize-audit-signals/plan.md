# Plan: Teach /internal-skill-optimize the Audit's Signals

**Change**: 261203-50s1-skill-optimize-audit-signals
**Intake**: `intake.md`

## Requirements

### Skill: Content Signals

#### R1: Four audit signals, each with a one-line test
The **Content signals** table in `src/kit/skills/internal-skill-optimize.md` MUST gain four rows:
in-file repetition, Key Properties restating the body, dangling pointer, and unreachable
version-skew fallback. Each row MUST state a one-line **Test** and the fix. The dangling-pointer
row MUST say the target is read (one section, when the file is not already loaded), MUST retarget
only when a loaded file is the real owner, and MUST otherwise report without writing the owner. The
Key Properties row MUST keep a row's unique fact by moving it into the body before the row is
deleted. The version-skew row MUST apply only to fallbacks for an older `fab`, and MUST say that
fallbacks for independently versioned tools stay. It MUST limit its premise to skills synced to
the current pin (those are never newer than their `fab`) and MUST name the two states in which skew
stays reachable: a `FAB_KIT_PATH` override serving a newer kit, and a pin moved back without
re-running `fab sync`. A fallback that serves only those states is still a hit, but every proposed
removal MUST be listed in the approval report of every mode (single, batch, named set) with the
file, the fallback and those states, before the approval question, and a fallback the user asks to
keep MUST stay in place.

- **GIVEN** a skill file that states one rule in its intro, a step and a Constraints bullet
- **WHEN** `/internal-skill-optimize` analyzes it
- **THEN** the in-file repetition signal reports the extra statements and the fix keeps one copy

- **GIVEN** a skill with a "fall back if `fab docs-index` is unavailable (older binary)" branch and an `rk skill` capability probe
- **WHEN** the version-skew signal is applied
- **THEN** the `fab` branch is a hit and the `rk` probe is not

- **GIVEN** a pointer `see _cli-fab.md § fab score` for a fact that section does not state, and no loaded file states it
- **WHEN** the dangling-pointer signal is applied in a consumer pass
- **THEN** the pointer is reported and no partial is written

### Skill: Cross-Skill Comparison

#### R2: Comparison available for a named set
The skill MUST accept one or more skill names. With two or more names it MUST run the single-skill
analysis on each named file and then the cross-skill comparison across the named set. The
comparison MUST be defined once in `## Execution` and run whenever a pass analyzed two or more
files (batch or a named set); its findings MUST stay report-only, and each reported cluster MUST
name its owner and the files that can point at it. A named partial MUST take part in
the comparison. A missing named file MUST stop the run with
`Skill not found: src/kit/skills/{skill-name}.md` before any analysis. A one-name run MUST say the
comparison did not run and that naming the peers runs it. A named set MUST report with the
consolidated table and ask the "apply all or select" question.

- **GIVEN** `/internal-skill-optimize fab-ff fab-fff`
- **WHEN** the run completes its analysis
- **THEN** each file has its own content and structural findings, and a duplicated-rule cluster between the two is reported, not applied

- **GIVEN** `/internal-skill-optimize fab-ff no-such-skill`
- **WHEN** pre-flight runs
- **THEN** the run stops with `Skill not found: src/kit/skills/no-such-skill.md`

### Skill: Pass Scoping

#### R3: The pass-scoping rule has one owner
The rule that content optimization treats `_*.md` partials as read-only unless a partial is named
explicitly, while structural checks always include partials, MUST be stated in exactly one place: a
`## Pass Scoping` section. Every other site MUST drop its restatement or carry only a
`§ Pass Scoping` pointer. The `## Contents` block MUST list the new section. No scoping behavior
changes.

- **GIVEN** the edited skill file
- **WHEN** a reader searches it for the partials rule
- **THEN** the full rule appears only under `## Pass Scoping`

### Spec

#### R4: `docs/specs/skills.md` matches the skill
The `/internal-skill-optimize` section of `docs/specs/skills.md` MUST describe the `[<skill-name>...]`
argument forms, the four new signals with their fixes, the named-set comparison, a Flow with
the named-set branch and the `[<skill-name>...]` signature, and a Tools line whose write scope
covers a content trim of a partial named alone or in a named set, and a TOC insertion on any
partial in any mode. It MUST describe the fallback-removal disclosure.

- **GIVEN** the updated spec section
- **WHEN** it is compared with the skill file
- **THEN** arguments, signals, behavior and flow agree

### Preservation

#### R5: Nothing else changes
Existing behavior MUST survive: every pre-existing signal row, the structural checks, the
report-only status of duplication and depth findings, the approval gate before any write, the
80-line rule, the Optimization Rules and the frontmatter. The skill file MUST NOT cite `src/go/*`,
`docs/memory/*`, `docs/specs/*` or `docs/site/*` (Constitution V). Deployed copies under
`.claude/skills/` and `.agents/skills/` MUST NOT be edited.

- **GIVEN** the diff of `src/kit/skills/internal-skill-optimize.md`
- **WHEN** it is read against the baseline
- **THEN** no pre-existing behavioral rule is missing and no fab-kit-only path is cited

### Non-Goals

- Running the skill over the corpus (plan steps S1–S4).
- Collapsing this skill's other in-file repetitions (S4), beyond what the Execution rewrite removes.
- Go, migrations, templates, other skill files.

### Design Decisions

#### Cross-Skill Comparison Takes a Named Set
**Decision**: The comparison runs for whatever set of files a pass analyzed: batch, or two or more names given on the command line.
**Why**: A sweep works on a named slice of files. Naming the slice costs only those files; a one-name run that read every skill to find twins would load several hundred KB per run.
**Rejected**: A `--compare <peer>` flag with read-only peers (a second argument shape for little gain); comparing a single named skill against the whole corpus (cost).
*Introduced by*: 261203-50s1-skill-optimize-audit-signals

#### Version-Skew Signal Covers Only the `fab` Binary
**Decision**: Only fallbacks for a `fab` older than the skill are proposed for removal; fallbacks for `rk`, `gig`, `wt`, `gh` and agent CLIs stay. Each proposed removal is disclosed in the approval report with the two states in which skew is still reachable (`FAB_KIT_PATH` override, pin moved back without `fab sync`), and the user can keep it.
**Why**: Skills synced to the current pin deploy from that binary's own kit tree, so they are never newer than their `fab`. Other tools are installed and upgraded on their own schedule. The two skew states are operator states, not the synced deployment a skill is written for, so they do not stop the signal from firing; disclosure keeps the decision with the user.
**Rejected**: Flagging every capability probe (would delete working fallbacks for external tools). Treating the `FAB_KIT_PATH` override or an un-synced pin downgrade as making every older-`fab` fallback reachable (the signal would then never fire, and plan step S4 of `fab/plans/sahil/26-12-03-skill-optimization.md` — a user decision — deletes these fallbacks; the override is an explicit content substitution, and the approval gate remains the place to keep a fallback for it).
*Introduced by*: 261203-50s1-skill-optimize-audit-signals

## Tasks

### Phase 2: Core Implementation

- [x] T001 Add the `## Pass Scoping` owner section to `src/kit/skills/internal-skill-optimize.md`, remove the restatements at the intro, Arguments, Pre-flight, both signal lead-ins, Execution and Constraints, and update `## Contents` <!-- R3 -->
- [x] T002 <!-- rework: limit the version-skew premise to skills synced to the pin; name both skew states --> Add the four signal rows (each with a **Test** and fix) to the Content signals table in `src/kit/skills/internal-skill-optimize.md` <!-- R1 -->
- [x] T003 <!-- rework: list proposed fallback removals in the single, batch and named-set approval reports --> Change Arguments to `[<skill-name>...]`, add the named-set mode and a single `### Cross-skill comparison` subsection to `## Execution` in `src/kit/skills/internal-skill-optimize.md`; point batch at it; add the one-name report note <!-- R2 -->

### Phase 4: Polish

- [x] T004 <!-- rework: Tools line must allow TOC insertion on unnamed partials; describe the disclosure --> Update the `/internal-skill-optimize` section of `docs/specs/skills.md` (heading, Arguments, Signals, Behavior, Flow) <!-- R4 -->
- [x] T005 Verify: `## Contents` matches the `##` headings, no fab-kit-only path is cited, the partials rule appears once, pre-existing rules survive; run `go test ./cmd/fab/...` in `src/go/fab-kit` and `src/go/fab` <!-- R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: The Content signals table has the four new rows, each with a one-line Test and a fix
- [x] A-002 R2: The skill accepts several names, and the cross-skill comparison is defined once and runs for batch and for a named set
- [x] A-003 R3: The pass-scoping rule is stated once, under `## Pass Scoping`, and `## Contents` lists that section
- [x] A-004 R4: The spec section describes the argument forms, the four signals, the named-set comparison and the new Flow branch

### Behavioral Correctness

- [x] A-005 R2: Batch mode's comparison behaves as before (non-partial skills compared, report-only)
- [x] A-006 R3: Scoping behavior is unchanged: partials read-only in consumer and batch passes, a named partial is a target, structural checks cover every file

### Scenario Coverage

- [x] A-007 R1: The version-skew row separates an older-`fab` fallback (hit) from an external-tool probe (kept), limits its premise to skills synced to the pin, and names both reachable skew states
- [x] A-016 R1: Single, batch and named-set approval reports list each proposed fallback removal before the approval question, and a fallback the user keeps is not removed
- [x] A-008 R1: The dangling-pointer row reports, and does not write, when the fix belongs in a file that is read-only in the pass

### Edge Cases & Error Handling

- [x] A-009 R2: A missing named file stops the run with the `Skill not found` message before analysis
- [x] A-010 R2: A one-name run states that the cross-skill comparison did not run
- [x] A-011 R1: A Key Properties row holding a unique fact is moved into the body, not dropped

### Code Quality

- [x] A-012 R5: No pre-existing signal, rule, constraint or approval gate was removed
- [x] A-013 Pattern consistency: New rows and sections follow the file's existing table and heading style
- [x] A-014 No unnecessary duplication: New rules are stated once (owner-or-pointer)
- [x] A-015 Canonical source only: only `src/kit/skills/` was edited, and it cites no fab-kit-only path

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | In a named set, the under-80-line "Already lean" content skip applies as it does in every mode | The Constraints bullet states it without a mode; nothing in the Brief changes it | S:60 R:90 A:75 D:70 |
| 2 | Confident | A named partial takes part in the cross-skill comparison | It is an analyzed file in that pass; the shared-rule clusters the audit found include partials | S:55 R:90 A:75 D:65 |
| 3 | Confident | Batch keeps its own numbered steps; only its comparison step becomes a pointer | Smallest edit that gives the comparison one owner | S:60 R:90 A:75 D:65 |

3 assumptions (0 certain, 3 confident, 0 tentative).
