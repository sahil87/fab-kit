# Plan: Retire the Word "Orchestrator" from fab

**Change**: 261203-9fmp-retire-orchestrator-wording
**Intake**: `intake.md`

## Requirements

### Wording: Term map

#### R1: The pipeline session is the "sequencer"
Where "orchestrator" names the agent session that sequences a change's stages (dispatches stage
workers, reads their results, owns every `fab status` transition), the text SHALL read "sequencer".
`/fab-continue`, `/fab-ff`, `/fab-fff` and `/fab-adopt` contexts all use this term.

- **GIVEN** a skill, spec, help text or Go comment that says "the orchestrator owns all transitions"
- **WHEN** the occurrence means the session that runs the pipeline
- **THEN** it reads "the sequencer owns all transitions"
- **AND** the `_preamble.md` phrase "the orchestrator (sequencer) owns" reads "the sequencer owns"

#### R2: `/fab-ff` and `/fab-fff` as a class are "drivers"
Where "orchestrator(s)" names `/fab-ff` and `/fab-fff` as a class of skill, the text SHALL read
"driver" / "driver skills". The `_preamble.md` heading becomes "## Subagent Dispatch (Driver Skills)"
with its Contents entry.

- **GIVEN** "Orchestrator skills (`/fab-ff`, `/fab-fff`, …)" or "an auto-rework-capable orchestrator"
- **WHEN** the occurrence is the class of skill
- **THEN** it reads "Driver skills (…)" / "an auto-rework-capable driver"

#### R3: `/fab-proceed` is an "entry skill" / "entry point"
`/fab-proceed` SHALL NOT be called an orchestrator or a driver. Its frontmatter `description:` and the
README / spec rows that quote it read "Context-aware entry point — detects state, …".

- **GIVEN** `src/kit/skills/fab-proceed.md` frontmatter
- **WHEN** a skill listing renders the description
- **THEN** it reads "Context-aware entry point — …"

#### R4: External callers are "callers"; coordinating code and skills use plain words
A tool outside fab that calls a fab command SHALL be "the caller". A Go function that coordinates
steps (Sync, Gather) SHALL be a "coordinator" in comments. A skill that coordinates other skills
(`/docs-reorg-memory`) SHALL be "the coordinating skill".

- **GIVEN** `fab skill` text "so an orchestrator is woken by a change"
- **WHEN** the reader is an external tool
- **THEN** it reads "so the caller is woken by a change"

#### R5: Headings and cross-references stay in step
A renamed heading's Contents entry and every pointer to it SHALL change in the same change; help text
quoted in `_cli-fab.md` / `_cli-fab-pane.md` SHALL match the Go help text; `docs/site/skill.md` and
its embedded copy `src/go/fab/cmd/fab/skill.md` SHALL stay byte-identical.

- **GIVEN** the heading "Recovery is orchestrator policy over these states" in `harness-adapters.md`
- **WHEN** it is renamed to "sequencer policy"
- **THEN** every in-document pointer to it carries the new name

### Wording: What stays

#### R6: Nothing machine-read is renamed; verbs and history stay
No command, flag, file, key, status value or the `{driver}` parameter SHALL change. "orchestrates" /
"orchestration" stay. Nothing under `fab/changes/` (other than this folder), `docs/memory/` (hydrate's
job), `docs/memory/**/log*.md`, `docs/specs/findings/`, `docs/findings/` or `src/kit/migrations/` is
edited. Quoted change names (`260325-kxw7-fab-proceed-orchestrator`) stay. An occurrence found to be
machine-read is left and reported.

- **GIVEN** `docs/specs/skills.md` line `→ Activated: 260325-kxw7-fab-proceed-orchestrator`
- **WHEN** the cleanup runs
- **THEN** that line is unchanged

### Wording: The role fact

#### R7: One sentence states that fab does not use gig's `orchestrator` role
`src/kit/skills/_cli-fab-pane.md` § fab dispatch resolve and `docs/specs/stage-models.md` (where the
roles are listed) SHALL each state: fab uses gig's `session`, `worker`, `review` and `quick` roles; it
does not use gig's `orchestrator` role, and the session that sequences a pipeline is an ordinary
`session`. `src/go/fab/internal/agent/gigroles.go` keeps its four constants.

- **GIVEN** a reader of the stage → role map
- **WHEN** they look for the role the pipeline session runs on
- **THEN** the sentence tells them it is an ordinary `session`

### Non-Goals

- No renaming of commands, flags, files, config keys, status values, or `{driver}`.
- No change to which gig role any stage or prefix step resolves.
- No edits to deployed skill copies (`.agents/skills/`, `.claude/skills/`).
- No fab-kit release; no history rewriting.

## Tasks

### Phase 1: Kit skills (canonical sources under `src/kit/skills/`)

- [x] T001 Reword `src/kit/skills/_preamble.md`: heading + Contents → "Driver Skills", sequencer/driver per site, drop "(sequencer)" parenthetical <!-- R1 R2 R5 -->
- [x] T002 [P] Reword `src/kit/skills/_pipeline.md` (9 lines: sequencer) <!-- R1 -->
- [x] T003 [P] Reword `src/kit/skills/fab-continue.md` (sequencer / driver / coordinating skill per site) <!-- R1 R2 R4 -->
- [x] T004 [P] Reword `src/kit/skills/_review.md` (sequencer / driver) <!-- R1 R2 -->
- [x] T005 [P] Reword `src/kit/skills/fab-fff.md`, `fab-issue.md`, `fab-adopt.md`, `git-pr-review.md`, `docs-hydrate-memory.md`, `_cli-fab.md` <!-- R1 R2 R4 -->
- [x] T006 [P] Reword `src/kit/skills/fab-proceed.md` frontmatter `description:` → "entry point" <!-- R3 -->
- [x] T007 Reword `src/kit/skills/_cli-fab-pane.md` (sequencer) and add the § fab dispatch resolve role sentence <!-- R1 R7 -->

### Phase 2: Go help text and comments (`src/go/`)

- [x] T008 Reword the five user-visible strings: `cmd/fab/dispatch_open.go`, `dispatch_ready.go`, `dispatch_deliver.go`, `pr_sync.go`, `internal/configref/configref.go` <!-- R1 R5 -->
- [x] T009 [P] Reword Go comments (sequencer; Sync/Gather → coordinator; `statusfile/golden_test.go` → callers; `memory_index.go` → coordinating skill), including `_test.go` files, and `cmd/fab/skill.md` via sync <!-- R1 R4 -->

### Phase 3: Docs

- [x] T010 Reword `docs/specs/harness-adapters.md` (39 uses, incl. the "Recovery is sequencer policy" heading and its pointers) <!-- R1 R5 -->
- [x] T011 [P] Reword `docs/specs/skills.md`, `glossary.md`, `architecture.md`, `overview.md`; keep quoted change names <!-- R1 R2 R3 R6 -->
- [x] T012 Reword `docs/specs/stage-models.md` and add the role sentence beside the role list <!-- R1 R2 R7 -->
- [x] T013 [P] Reword `docs/site/skill.md` and `README.md` (`/fab-proceed` row); run `scripts/sync-skill.sh` <!-- R3 R4 R5 -->

### Phase 4: Verify

- [x] T014 Run the intake § 5 grep and list every remaining line; confirm only § 3 sentence, quoted names and `findings/` remain <!-- R6 -->
- [x] T015 Run `just test` green; confirm no test expectation changed except reworded help/config text <!-- R5 R6 -->

## Execution Order

- T001–T007 and T010–T013 are independent files; T013's `scripts/sync-skill.sh` must follow the `docs/site/skill.md` edit.
- T014 and T015 run last.

## Acceptance

### Functional Completeness

- [x] A-001 R1: Every site where "orchestrator" meant the pipeline session reads "sequencer" in `src/kit/skills`, `src/go`, `docs/specs`
- [x] A-002 R2: `_preamble.md` reads "## Subagent Dispatch (Driver Skills)" with a matching Contents entry; the auto-rework-capable class reads "driver"
- [x] A-003 R3: `fab-proceed.md` `description:`, the README row and the specs rows read "entry point"
- [x] A-004 R4: external-reader and coordinator sites read "caller" / "coordinator" / "coordinating skill"
- [x] A-005 R7: the role sentence is present in `_cli-fab-pane.md` § fab dispatch resolve and in `stage-models.md`

### Behavioral Correctness

- [x] A-006 R5: help strings in the five Go files agree with the wording in `_cli-fab.md` / `_cli-fab-pane.md`; `docs/site/skill.md` equals `src/go/fab/cmd/fab/skill.md`
- [x] A-007 R5: no stale pointer to a renamed heading remains

### Removal Verification

- [x] A-008 R6: the intake § 5 grep returns only the § 3 sentences, quoted change names and `docs/specs/findings/`

### Scenario Coverage

- [x] A-009 R6: `260325-kxw7-fab-proceed-orchestrator` lines, "orchestration" and "orchestrates" are unchanged; `docs/memory/`, `src/kit/migrations/`, other change folders are untouched

### Edge Cases & Error Handling

- [x] A-010 R6: nothing machine-read was renamed; any machine-read occurrence found is listed in the apply result

### Code Quality

- [x] A-011 Pattern consistency: wording follows the term map by meaning, not blind replacement; articles ("an orchestrator" → "a sequencer") are correct
- [x] A-012 No unnecessary duplication: the role sentence is stated once per owner (skill, spec), not restated elsewhere
- [x] A-013 Editing deployed skills directly: no file under `.agents/skills/` or `.claude/skills/` changed
- [x] A-014 Changing a CLI command without updating the CLI reference + tests: help text changes are mirrored in `_cli-fab.md` / `_cli-fab-pane.md`, and `just test` is green

## Assumptions

| # | Grade | Decision | Rationale |
|---|-------|----------|-----------|
| 1 | Confident | `/docs-reorg-memory` (called "the orchestrator" in `docs-hydrate-memory.md`, `fab-continue.md`, `memory_index.go`) becomes "the coordinating skill" | It is neither the pipeline session, a driver, nor a caller; the intake's term map has no row for it, and "coordinating" echoes the coordinator row |
| 2 | Confident | `/fab-adopt` ("a thin orchestrator") becomes "a thin sequencing skill" | It sequences stages like a driver but is not a `{driver}` in `_pipeline.md`'s sense; the intake term map does not name it |
| 3 | Confident | `bracket orchestrators` in `architecture.md` becomes "bracket drivers" | The bracket is `/fab-ff` / `/fab-fff`, the `{driver}` class |
| 4 | Confident | "orchestrators" that parse `.status.yaml` (`statusfile/golden_test.go`) become "callers" | They are readers of the file, not the session that sequences |

4 assumptions (0 certain, 4 confident, 0 tentative, 0 unresolved).

## Notes

**Verification grep** (`grep -rIiE 'orchestrator' src/kit/skills src/go docs/specs docs/site README.md`), after apply:

- `src/kit/skills/_cli-fab-pane.md` and `docs/specs/stage-models.md`: the § 3 sentence ("it does not use gig's `orchestrator` role").
- `docs/specs/skills.md`: two lines quoting the change name `260325-kxw7-fab-proceed-orchestrator` (identifier, § 2).
- `docs/specs/findings/skills-review-2026-06-11.md`, `skills-review-2026-06-12.md`, `binary-review-2026-06-12.md`: dated findings, left alone (§ 2).
- Nothing else. Verb and activity forms ("orchestration", "orchestrates") remain by design.

**Machine-read occurrences found**: none. No occurrence was a key, compared value or test fixture of real output; the only test-file edits are comments.

**Left for a decision, not changed**: `_cli-fab-pane.md` and `stage-models.md` still say "gig's four shipped roles" in other sentences. With the new sentence naming gig's `orchestrator` role, "four shipped roles" now reads as fab's four; the intake scopes only the one sentence, so those were not touched.

**Tests**: `just test` green (fab and fab-kit modules). `docs/site/skill.md` and `src/go/fab/cmd/fab/skill.md` re-synced with `scripts/sync-skill.sh` and byte-identical.

## Deletion Candidates

- None — this wording-only change rewords prose, comments and help text; it made no file, function, branch or config key redundant.
