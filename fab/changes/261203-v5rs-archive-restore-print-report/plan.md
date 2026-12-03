# Plan: Archive and Restore Print Their Own Report

**Change**: 261203-v5rs-archive-restore-print-report
**Intake**: `intake.md`

## Requirements

### CLI: `fab change archive` / `fab change restore` report output

#### R1: `--report` selects a human report; YAML stays the default
`fab change archive` and `fab change restore` MUST each accept a boolean `--report` flag. Without the flag, stdout MUST be byte-identical to the pre-change YAML block. With the flag, stdout MUST carry the human report (R2/R3) and no YAML keys. The flag MUST NOT change behaviour, ordering, exit codes or filesystem effects. No TTY detection SHALL be added.

- **GIVEN** an archivable change `abcd`
- **WHEN** `fab change archive abcd` runs without `--report`
- **THEN** stdout contains `action: archive`, `name:`, `move: moved`, `index:`, `pointer:`, `backlog:` exactly as before
- **AND** when it runs with `--report`, stdout contains `Archive: {name}` and none of those `key: value` lines

#### R2: Archive report format
With `--report`, `fab change archive` MUST print: the header `Archive: {name}`, a blank line, then one line each for Moved, Index, Backlog and Pointer, in that order, using these strings:

| Result field | Line |
|---|---|
| `Move: moved` | `Moved:    ✓ fab/changes/archive/{yyyy}/{mm}/{name}/` |
| `Index: created` | `Index:    ✓ fab/changes/archive/index.md created` |
| `Index: updated` | `Index:    ✓ fab/changes/archive/index.md updated` |
| `Index: failed` | `Index:    ✗ index update failed — see stderr` |
| `Backlog: marked` | `Backlog:  ✓ [{id}] marked done` |
| `Backlog: already` | `Backlog:  — already done` |
| `Backlog: not_found` | `Backlog:  — no match` |
| `Pointer: cleared` | `Pointer:  ✓ .fab-status.yaml removed` |
| `Pointer: skipped` | `Pointer:  — skipped, not active` |

`{yyyy}/{mm}` comes from the folder's date prefix (the same bucket the move used); `{id}` is the folder's 4-char change ID. A field value outside the table MUST render as `{Label}` + padding + the raw value, never be dropped.

- **GIVEN** change `260310-abcd-my-change` is active and has no backlog entry
- **WHEN** `fab change archive abcd --report` succeeds
- **THEN** stdout is the header, a blank line, `Moved:    ✓ fab/changes/archive/2026/03/260310-abcd-my-change/`, `Index:    ✓ fab/changes/archive/index.md created`, `Backlog:  — no match`, `Pointer:  ✓ .fab-status.yaml removed`, a blank line, `Archive complete.`

#### R3: Restore report format
With `--report`, `fab change restore` MUST print: the header `Restore: {name}`, a blank line, then one line each for Moved, Index and Pointer, in that order:

| Result field | Line |
|---|---|
| `Move: restored` | `Moved:    ✓ fab/changes/{name}/` |
| `Move: already_in_changes` | `Moved:    ✓ already in changes` |
| `Index: removed` | `Index:    ✓ entry removed from archive/index.md` |
| `Index: not_found` | `Index:    — entry not found` |
| `Index: failed` | `Index:    ✗ entry removal failed — see stderr` |
| `Pointer: switched` | `Pointer:  ✓ .fab-status.yaml updated` |
| `Pointer: skipped` | `Pointer:  — not requested` |
| `Pointer: failed` | `Pointer:  ✗ activation failed — run /fab-switch {name} manually` |

The unrecognised-value rule of R2 applies.

- **GIVEN** an archived change `abcd`
- **WHEN** `fab change restore abcd --switch --report` succeeds
- **THEN** stdout carries `Restore: {name}`, `Moved:    ✓ fab/changes/{name}/`, `Index:    ✓ entry removed from archive/index.md`, `Pointer:  ✓ .fab-status.yaml updated`, and `Restore complete.`

#### R4: Closing line only on a nil-error return
The closing line (`Archive complete.` / `Restore complete.`, preceded by a blank line) MUST be printed only when the command returns no error. On the partial-failure paths (non-nil result alongside an error) the report MUST be printed without it and the command MUST still return the error.

- **GIVEN** the archive index path is unwritable
- **WHEN** `fab change archive abcd --report` runs
- **THEN** stdout carries `Index:    ✗ index update failed — see stderr` and does not contain `Archive complete.`
- **AND** the command returns a non-nil error

#### R5: Soft skip unchanged
Re-archiving an already-archived change MUST print `already archived: {change}` and exit 0 with or without `--report`.

- **GIVEN** change `abcd` is already archived
- **WHEN** `fab change archive abcd --report` runs
- **THEN** stdout is `already archived: abcd` and the command returns nil

### Kit: CLI reference and `/fab-archive` skill

#### R6: `_cli-fab.md` documents the flag
`src/kit/skills/_cli-fab.md` § fab change MUST show `[--report]` in both usages and describe the report contract (shape, closing line only on zero exit, soft-skip and exit codes identical in both modes, display-only) without restating the per-value line tables. Every existing statement about the soft skip, partial failure and `pointer` values MUST survive.

- **GIVEN** a reader of `_cli-fab.md` § fab change
- **WHEN** they look up `archive` or `restore`
- **THEN** they find `--report`, learn YAML is the default and the report is display-only

#### R7: `/fab-archive` passes the report through
`src/kit/skills/fab-archive.md` MUST call both commands with `--report`, print the command's stdout verbatim followed by the `Next:` line, and MUST NOT carry the two YAML-to-report tables. On a non-zero exit it shows any printed report plus stderr and prints no `Next:`. The dirty-tree disclosure MUST remain, as one sentence stating: both modes leave moved files and `fab/backlog.md` / `fab/changes/archive/index.md` edits uncommitted, nothing is committed by the skill, the caller commits. The hydrate guard, soft-skip handling, restore argument handling and the four "Script exits 1" error rows MUST remain.

- **GIVEN** `/fab-archive` on a hydrated change
- **WHEN** the skill runs Step 1
- **THEN** it runs `fab change archive <change> --report` and shows the output as printed, then `Next:`

### Docs: spec sweep

#### R8: `docs/specs/skills.md` matches
`docs/specs/skills.md` § `/fab-archive` MUST describe the skill as printing the command's `--report` output rather than formatting YAML. No other aggregate spec may still claim the skill formats or parses archive YAML.

- **GIVEN** `docs/specs/skills.md`
- **WHEN** grepped for "formats its YAML"
- **THEN** there is no match

### Non-Goals

- `fab batch archive` output — it never consumed the YAML
- The `backlog: not_found` value reported on a failed backlog mark — changing it would change the YAML contract
- Deleting `fab-archive.md`'s Key Properties table or mechanical-steps list — a later prose sweep owns that
- TTY detection, colour, `--json`
- Memory files — hydrate updates them

### Design Decisions

#### Human Report Is Opt-In via `--report`, Never TTY-Selected
**Decision**: `fab change archive`/`restore` print the human report only behind `--report`; YAML is the unconditional default.
**Why**: The consumer the report exists for (`/fab-archive`) runs through an agent's Bash tool, never a TTY, so it needs a flag regardless; one selector is less surface than two, and the machine format staying the default keeps every script and test untouched.
**Rejected**: Report by default on a TTY with YAML when piped — adds a format-by-TTY convention fab has nowhere else, plus a test seam, and still needs the flag for the skill.
*Introduced by*: 261203-v5rs-archive-restore-print-report

#### The Binary Owns the Archive/Restore Report Lines
**Decision**: The per-value report strings live in `internal/archive` (`FormatArchiveReport` / `FormatRestoreReport`); the skill and `_cli-fab.md` describe the report's shape only.
**Why**: The mapping is a deterministic string lookup over fields the binary already owns; keeping it in skill prose cost ~2.5 KB per run and needed a matching skill edit for every new field value.
**Rejected**: Moving the tables into `_cli-fab.md` — relocates the duplication instead of removing it.
*Introduced by*: 261203-v5rs-archive-restore-print-report

## Tasks

### Phase 2: Core Implementation

- [x] T001 Add `FormatArchiveReport` and `FormatRestoreReport` (with the unrecognised-value fallback and a `complete` switch for the closing line) to `src/go/fab/internal/archive/archive.go`, with table tests in `src/go/fab/internal/archive/archive_test.go` covering every row of R2/R3, the fallback and the closing line <!-- R2 -->
- [x] T002 Wire `--report` into `changeArchiveCmd` and `changeRestoreCmd` in `src/go/fab/cmd/fab/archive.go` (YAML default untouched; closing line only on the nil-error path; soft-skip line unchanged), with command tests in `src/go/fab/cmd/fab/change_exec_test.go` for archive, soft skip, index-failure and restore with/without `--switch`; run both packages' tests <!-- R1 --> <!-- rework: drop the redundant assertNoYAMLKeys helper (exact-output compares already cover it) -->

### Phase 4: Polish

- [x] T003 [P] Update `src/kit/skills/_cli-fab.md` § fab change: `[--report]` in both usages and the reworded output paragraph <!-- R6 -->
- [x] T004 [P] Rewrite `src/kit/skills/fab-archive.md`: `--report` in both commands, delete the two Step 2 tables, pass-through Output blocks, one-sentence dirty-tree disclosure, fix the stale Key Properties row, drop the two redundant restore error rows, update Contents <!-- R7 --> <!-- rework: dirty-tree sentence must not claim restore edits fab/backlog.md -->
- [x] T005 [P] Update `docs/specs/skills.md` § `/fab-archive` and grep the other aggregate specs for stale "formats YAML" claims <!-- R8 --> <!-- rework: spec flow line wrongly says every ✗ line means a non-zero exit -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: Both commands accept `--report`; `--help` lists it
- [x] A-002 R2: The archive report prints the header and the four lines with the exact strings of the R2 table
- [x] A-003 R3: The restore report prints the header and the three lines with the exact strings of the R3 table
- [x] A-004 R6: `_cli-fab.md` shows `[--report]` on both usages and states the report contract
- [x] A-005 R7: `fab-archive.md` calls both commands with `--report` and contains neither YAML-to-report table
- [x] A-006 R8: `docs/specs/skills.md` § `/fab-archive` describes the pass-through

### Behavioral Correctness

- [x] A-007 R1: Default (no-flag) stdout of both commands is unchanged — the pre-existing YAML tests pass unmodified
- [x] A-008 R7: The dirty-tree disclosure is a single sentence that still states uncommitted moves, backlog/index edits, no commit by the skill, caller commits

### Scenario Coverage

- [x] A-009 R2: A command-level test asserts the full-success archive report including `Archive complete.` and the absence of YAML keys
- [x] A-010 R3: Command-level tests cover `restore --report` and `restore --switch --report`

### Edge Cases & Error Handling

- [x] A-011 R4: With an unwritable index, `archive --report` prints the `✗` index line, omits `Archive complete.`, and returns an error (tested)
- [x] A-012 R5: `archive --report` on an already-archived change prints `already archived: …` and returns nil (tested)
- [x] A-013 R2: An unrecognised field value renders as the raw value (tested)

### Code Quality

- [x] A-014 Pattern consistency: The new formatters sit beside and mirror `FormatArchiveYAML`/`FormatRestoreYAML`; the flag wiring follows the file's existing cobra style
- [x] A-015 No unnecessary duplication: The date bucket and change ID reuse `parseDateBucket` and `resolve.ExtractID`
- [x] A-016 No magic strings: Repeated glyphs/labels are named or table-driven rather than scattered literals
- [x] A-017 CLI reference + tests: The Go change ships tests and the `_cli-fab.md` update in the same change
- [x] A-018 Canonical source only: No edit under `.claude/skills/` or `.agents/skills/`
- [x] A-019 No fab-kit-only citations: The edited `src/kit/skills/*.md` cite no `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*` path
- [x] A-020 Owner-or-pointer: The report line strings are stated in exactly one place (the binary); skill and CLI reference do not restate them

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None. Rework removed `assertNoYAMLKeys`, and the command tests still compare the full report.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The formatter takes a `complete bool` and emits the closing line itself, rather than the cmd layer appending it | Keeps the whole report shape in one function and one test; intake left the mechanics to apply | S:60 R:95 A:85 D:70 |
| 2 | Confident | The archive `Moved` path is derived in the formatter from the folder name via `parseDateBucket`; no new field on `ArchiveResult` | The bucket is a pure function of the name, already validated by the move; avoids touching the result struct that feeds the YAML | S:65 R:95 A:85 D:75 |
| 3 | Certain | Command output is written with `fmt.Println` to stdout as today, since the existing `execCapture` test helper captures `os.Stdout` | Matches the file's current pattern and the test fixture | S:80 R:95 A:95 D:90 |

3 assumptions (1 certain, 2 confident, 0 tentative).
