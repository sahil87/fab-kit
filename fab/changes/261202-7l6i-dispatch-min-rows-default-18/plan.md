# Plan: Dispatch min_rows Default 18

**Change**: 261202-7l6i-dispatch-min-rows-default-18
**Intake**: `intake.md`

## Requirements

### Dispatch: Geometry-Floor Default

#### R1: The built-in `dispatch.min_rows` default is 18
`src/go/fab/defaults.yaml` — the single value source — MUST ship `dispatch.min_rows: 18`. `mode: native`, `column_width: 45`, `min_cols: 50`, and `reap_done: true` MUST stay unchanged. No Go file SHALL gain a literal copy of the value.

- **GIVEN** a project and system config with no `dispatch.min_rows` override
- **WHEN** a stage worker is stacked under a 39-row sibling pane (priced at 39 / 2 = 19 rows)
- **THEN** the floor verdict passes (19 ≥ 18) and the worker opens as a split, not a manually-sized window
- **AND** a stack under a 35-row sibling (17 rows) still demotes with `… too short for a stacked split (17 rows < 18): opening worker in its own window`

#### R2: Zero logic change
The pricing formulas (`plannedWorkerSize`), the verdict (`SplitBelowFloor`), `splitPlacement`, `splitArgs`, `OpenManualWindow`, and the `ManualWindowCols`/`ManualWindowRows` constants MUST stay byte-for-byte identical. No config key is added and no migration ships.

- **GIVEN** the change's full diff
- **WHEN** `src/go/fab/internal/dispatch/pane_mode.go`, `src/go/fab/internal/pane/create.go`, and `src/go/fab/cmd/fab/dispatch_start.go` are inspected
- **THEN** none of them appears in the diff

#### R3: Drift guards assert the new value
`TestDefaultsFileDispatchBlockIsPinned` MUST pin `min_rows 18`. The `knownGeneratedSystemParagraphDigests` catalog in `configupgrade.go` MUST gain exactly one appended digest for the new dispatch advert paragraph, with the previous "Current …" comment demoted to historical wording and no digest removed. `go test ./...` under `src/go/fab` MUST pass.

- **GIVEN** `defaults.yaml` at `min_rows: 18`
- **WHEN** `go test ./...` runs under `src/go/fab`
- **THEN** every package passes, including `TestGeneratedSystemParagraphCatalogIncludesCurrentRenderer` and `TestConfigDispatchDefaultsMatchDefaultsFile`

### Docs: Sibling Class

#### R4: Every restatement of the default reads 18
Every in-class restatement of the old value MUST read 18: the `configref.go` `dispatch.min_rows` Description prose, the `dispatch_open_test.go` doc comment, the kit skill sources (`src/kit/skills/_preamble.md`, `src/kit/skills/_cli-fab-pane.md`), the specs (`architecture.md`, `config.md`, `glossary.md`, `harness-adapters.md`), and the memory files (`runtime/dispatch.md`, `_shared/configuration.md`). Examples whose arithmetic is unaffected (the `100x16 … (45 cols < 50)` warning, the 80x24 `wantWarning`) MUST stay unchanged. Explicit-argument `SplitBelowFloor` test cases in `dispatch_test.go` are out of class and MUST stay untouched.

- **GIVEN** the finished apply
- **WHEN** the sweep grep (R4 patterns, widened to bare and backticked spellings) is re-run repo-wide excluding `.git`, `.agents`, `.claude`, `fab/changes`, and `docs/**/archive`
- **THEN** the only remaining hits are out-of-class (SRAD `80/50/20` / `composite < 20` prose, `dispatch_test.go` explicit arguments, historical digest comments)

#### R5: The project fence shows the new default
The commented dispatch advert in `fab/project/config.yaml`'s fab-reference fence MUST read `#   min_rows: 18`, and that MUST be the file's only changed line (the fence header version is owned by release commits).

- **GIVEN** the finished apply
- **WHEN** `git diff fab/project/config.yaml` is read
- **THEN** it is exactly the one commented value line

### Non-Goals

- A separator-row correction in the stacking price (a 36-row sibling yields 17- and 18-row panes while pricing 18) — formulas are out of scope
- Verifying agent-TUI usability at 17–18 rows — recorded in the intake as an open, unverified point
- Regenerating any user's system config fence, or a release/version bump

### Design Decisions

#### Stacked-Review Height Budget Sets the Row Floor
**Decision**: The default row floor is 18, so a stacked worker splits whenever its sibling pane is at least 36 rows tall.
**Why**: The apply pane is held open through review as the rework resume target, so the review worker always stacks under it and needs a worker column of at least 2 × `min_rows`. At 20 that was 40 rows, which demoted review to its own window on ordinary desktop terminals (observed: a 39-row pane, 19 < 20).
**Rejected**: Keeping 20 and relying on a per-machine `dispatch.min_rows` override or a taller window (leaves the documented pane behaviour broken by default); 19 (passes the observed case with no margin).
*Introduced by*: 261202-7l6i-dispatch-min-rows-default-18

## Tasks

### Phase 1: Setup

- [x] T001 Edit `src/go/fab/defaults.yaml` (`min_rows: 20` → `18`); update the pin in `src/go/fab/internal/config/defaults_test.go` (`d.MinRows != 20` → `!= 18`, message `min_rows 20` → `min_rows 18`) and the doc comment in `src/go/fab/cmd/fab/dispatch_open_test.go` (`below the 50x20 floor` → `50x18`; `wantWarning` unchanged) <!-- R1, R3 -->

### Phase 2: Core Implementation

- [x] T002 Go prose and catalog: `src/go/fab/internal/configref/configref.go` (`dispatch.min_rows` Description `Default 20.` → `Default 18.`); in `src/go/fab/internal/configupgrade/configupgrade.go` demote the `Current dispatch advert … (260909-tdij)` comment to historical wording and append the new digest reported by `go test ./internal/configupgrade -run TestGeneratedSystemParagraphCatalogIncludesCurrentRenderer` under a `Current dispatch advert with the min_rows 18 default (261202-7l6i)` comment; never remove a digest <!-- R3, R4 -->
- [x] T003 [P] Kit skill sources and project fence: `src/kit/skills/_preamble.md` (`` defaults `50`/`20` `` → `` `50`/`18` ``), `src/kit/skills/_cli-fab-pane.md` (`defaults 50/20` → `50/18`); `fab/project/config.yaml` fence line `#   min_rows: 20` → `#   min_rows: 18` (that one line only) <!-- R4, R5 -->
- [x] T004 [P] Specs: `docs/specs/architecture.md` (`defaults 50/20` → `50/18`; YAML block `min_rows: 20` → `18`), `docs/specs/config.md` (both enumerations of the five dispatch defaults), `docs/specs/glossary.md` (`` defaults `50`/`20` `` → `` `50`/`18` ``), `docs/specs/harness-adapters.md` (`defaults 50/20` → `50/18`) <!-- R4 -->
- [x] T005 [P] Memory restatements as current truth: `docs/memory/runtime/dispatch.md` (`50 cols × 20 rows` → `18 rows`; scenario GIVEN `floor 50x20` → `50x18`; the `100x16` example unchanged), `docs/memory/_shared/configuration.md` (the `fab config explain --json` default list, the `min_cols`/`min_rows` bullet, and the value lists in the two dispatch-defaults Design Decisions entries) <!-- R4 -->

## Execution Order

- T001 blocks T002 (the new digest only exists once `defaults.yaml` carries 18)
- After T005: run `go test ./...` under `src/go/fab` and re-run the R4 sweep grep

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `defaults.yaml` ships `min_rows: 18`; `mode`, `column_width`, `min_cols`, `reap_done` are unchanged
- [ ] A-002 R3: `go test ./...` under `src/go/fab` passes; the pin test asserts 18; the digest catalog has one new entry and no removals
- [ ] A-003 R5: `git diff fab/project/config.yaml` is exactly the one commented value line

### Behavioral Correctness

- [ ] A-004 R2: `pane_mode.go`, `create.go`, and `dispatch_start.go` are absent from the diff
- [ ] A-005 R4: every in-class restatement reads 18 across Go prose, kit skill sources, specs, and memory

### Scenario Coverage

- [ ] A-006 R1: the floor arithmetic stated in docs is true under integer division (39 / 2 = 19 passes at 18; 35 / 2 = 17 demotes)
- [ ] A-007 R4: the unchanged examples still hold — `100x16` fails both dimensions at 18 with width named; the 80x24 test case demotes on width

### Edge Cases & Error Handling

- [ ] A-008 R3: the project/system `min_rows` literals in `config_test.go` (25, 30) differ from the new default, so the cascade tests still prove layer precedence
- [ ] A-009 R4: `dispatch_test.go`'s explicit-argument `SplitBelowFloor` cases are untouched

### Code Quality

- [ ] A-010 Pattern consistency: the digest append and comment demotion follow the existing catalog pattern
- [ ] A-011 No unnecessary duplication: no new Go literal for the default is introduced; the value flows from `defaults.yaml` through the init-injected symbol
- [ ] A-012 Canonical source only: no edits under `.agents/skills/` or `.claude/skills/`
- [ ] A-013 Sibling sweep: the R4 grep was re-run before finishing apply and its residue is out-of-class only
- [ ] A-014 Deployed content cites no fab-kit-only paths: the two kit skill edits are value substitutions that add no `docs/` or `src/go/` citation

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Memory value restatements are swept during apply (T005); hydrate adds the summary line and regenerates indexes | code-quality.md § Sibling Sweeps puts the memory file in the class; the 260909-tdij precedent did the same | S:85 R:90 A:90 D:85 |
| 2 | Certain | The project fence is hand-edited to the one line the renderer would emit, rather than regenerated | A regenerate from a local build would also rewrite the fence header version, which release commits own; the intake allows the identical hand edit | S:80 R:95 A:90 D:85 |
| 3 | Confident | The stacked-review rationale is recorded as one Design Decisions entry in `docs/memory/runtime/dispatch.md` at hydrate | The intake marks it optional; the 2 × `min_rows` consequence is non-obvious and is the reason for the value | S:65 R:95 A:80 D:70 |

3 assumptions (2 certain, 1 confident, 0 tentative).
