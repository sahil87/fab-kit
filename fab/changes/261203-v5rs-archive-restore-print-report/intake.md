# Intake: Archive and Restore Print Their Own Report

**Change**: 261203-v5rs-archive-restore-print-report
**Created**: 2026-12-03

## Origin

One-shot `/fab-new`, no prior conversation. Raw input:

> Execute step B3 (`fab change archive`/`restore` print their own report) of the plan at /home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole plan first (Decisions and Rules bind you), then implement only the B3 Brief.

The plan is `fab/plans/sahil/26-12-03-skill-optimization.md` (in this repo). Its B3 Brief, verbatim:

> `fab change archive`/`restore` print YAML today (`archive.go`), and `fab-archive.md` carries ~2.5 KB of YAML-to-report tables. Add a human report (default for TTY or behind `--report`; decide in apply and keep the YAML for scripts). Keep the dirty-tree disclosure in the skill, compressed to one sentence.

The plan's step table lists B3 as size S, no dependencies, no user gate. Its Open decisions table carries one B3 question: "Human report by default on a TTY, or only behind `--report`". The Brief delegates that to the implementing agent; this intake decides it (see What Changes § 1 and Assumption 3) so the plan is deterministic.

Plan-level rules that bind this change:

- Rule 5: edit `src/kit/skills/`, never `.claude/skills/` or `.agents/skills/`. A step that changes a skill's behaviour sweeps its memory file and the aggregate specs (`skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) up front.
- Rule 7: a Go change ships tests and updates the owning CLI reference (`_cli-fab.md`) in the same change.
- Decision "Owner-or-pointer holds": every rule moved or trimmed keeps exactly one owner.
- Decision "Deployed content cites no fab-kit-only path": no `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*` citation in `src/kit/**`.
- Decision "fab runs no mutating git operation": unaffected (archive/restore run no git today and must not start).
- "B* steps … each one deletes the prose it replaces, so if an S* step is in flight on the same file, the later of the two rebases." S3 later sweeps `fab-archive.md` (deletes Key Properties tables, keeping the "Leaves uncommitted changes?" fact folded into the body). B3 does not pre-empt S3.

## Why

1. **The problem.** `fab change archive` and `fab change restore` print a five- or six-key YAML block. The only thing `/fab-archive` does with it is translate each `key: value` into a fixed report line, using two lookup tables in `src/kit/skills/fab-archive.md` (Archive Step 2: 9 rows; Restore Step 2: 8 rows) plus two Output blocks that restate the same lines with their alternatives. That is about 2.5 KB of an 8.75 KB skill, loaded on every `/fab-archive` run, describing a pure string mapping that an LLM then performs by hand.
2. **The consequence of leaving it.** Every run pays the tokens, and the mapping can drift: the binary gained `index: failed` and `pointer: failed` over time and each needed a matching skill-table edit in a separate file. A model can also mis-render a line (wrong glyph, wrong path bucket), and nothing checks it.
3. **Why this approach.** The mapping is deterministic, so it belongs in the binary that already owns the fields. The skill then passes the report through and keeps only what needs judgment: the hydrate guard, the dirty-tree disclosure, restore's ambiguous-match handling, and the `Next:` line. The YAML stays the default so every existing script, test and the `fab batch archive` loop are untouched.

## What Changes

### 1. Go: `--report` flag on `fab change archive` and `fab change restore`

Files: `src/go/fab/cmd/fab/archive.go`, `src/go/fab/internal/archive/archive.go`.

**Decision (the plan's open B3 question): the human report is printed only behind `--report`. YAML stays the default on every stdout, TTY or not.** No TTY detection is added. Reasons:

- The consumer this step exists for, `/fab-archive`, runs the command through an agent's Bash tool, whose stdout is never a TTY. A TTY default would give the skill nothing; it would need the flag anyway. Two selectors for one outcome is more surface than one.
- `fab` has no command whose stdout *format* switches on TTY today (`isStdinTTY` in `batch_archive.go` gates a confirmation prompt on stdin, a different concern). Introducing format-by-TTY would be a new convention with a new test seam.
- The toolkit principle "stdout is data … Machine formats MUST be stable" (`shll standards principles` №2) is satisfied most simply when the machine format is the unconditional default and the human format is an explicit opt-in.

New signatures:

```
fab change archive <change> [--description "..."] [--report]
fab change restore <change> [--switch] [--report]
```

Flag help text: `--report` — "Print a human-readable report instead of YAML".

**Default output (no flag) is byte-identical to today.** `FormatArchiveYAML` / `FormatRestoreYAML` and the `ArchiveResult` / `RestoreResult` field values do not change.

**Report format** — add `FormatArchiveReport` and `FormatRestoreReport` beside the YAML formatters in `internal/archive`. The line strings are taken verbatim from the skill tables being deleted, so what the user sees does not change.

Archive, full success:

```
Archive: 260115-a7k2-add-oauth

Moved:    ✓ fab/changes/archive/2026/01/260115-a7k2-add-oauth/
Index:    ✓ fab/changes/archive/index.md updated
Backlog:  ✓ [a7k2] marked done
Pointer:  ✓ .fab-status.yaml removed

Archive complete.
```

| Result field | Report line |
|---|---|
| `Move: moved` | `Moved:    ✓ fab/changes/archive/{yyyy}/{mm}/{name}/` (bucket from the existing `parseDateBucket`) |
| `Index: created` | `Index:    ✓ fab/changes/archive/index.md created` |
| `Index: updated` | `Index:    ✓ fab/changes/archive/index.md updated` |
| `Index: failed` | `Index:    ✗ index update failed — see stderr` |
| `Backlog: marked` | `Backlog:  ✓ [{id}] marked done` (`{id}` = `resolve.ExtractID(name)`) |
| `Backlog: already` | `Backlog:  — already done` |
| `Backlog: not_found` | `Backlog:  — no match` |
| `Pointer: cleared` | `Pointer:  ✓ .fab-status.yaml removed` |
| `Pointer: skipped` | `Pointer:  — skipped, not active` |

Restore, full success with `--switch`:

```
Restore: 260115-a7k2-add-oauth

Moved:    ✓ fab/changes/260115-a7k2-add-oauth/
Index:    ✓ entry removed from archive/index.md
Pointer:  ✓ .fab-status.yaml updated

Restore complete.
```

| Result field | Report line |
|---|---|
| `Move: restored` | `Moved:    ✓ fab/changes/{name}/` |
| `Move: already_in_changes` | `Moved:    ✓ already in changes` |
| `Index: removed` | `Index:    ✓ entry removed from archive/index.md` |
| `Index: not_found` | `Index:    — entry not found` |
| `Index: failed` | `Index:    ✗ entry removal failed — see stderr` |
| `Pointer: switched` | `Pointer:  ✓ .fab-status.yaml updated` |
| `Pointer: skipped` | `Pointer:  — not requested` |
| `Pointer: failed` | `Pointer:  ✗ activation failed — run /fab-switch {name} manually` |

Rules common to both reports:

- Structure: header line (`Archive: {name}` / `Restore: {name}`), blank line, the status lines in the order shown (label padded so the glyph column aligns at 10 characters), blank line, closing line.
- **Closing line only on full success.** `Archive complete.` / `Restore complete.` is printed only when the command is about to return a nil error. On the existing partial-failure paths (move done, index or backlog step failed: non-nil result alongside an error) the report is printed without the closing line, and the command exits non-zero with the error on stderr exactly as today. `restore --switch` with `Pointer: failed` still returns nil today, so it keeps its closing line; exit semantics are not changed here.
- An unrecognised field value renders as `{Label}:  {raw value}` rather than being dropped, so a status added later can never vanish from the report.
- **Soft skip is unchanged in both modes**: `already archived: {change}` on stdout, exit 0, with or without `--report`.
- `--report` changes rendering only. It adds no behaviour, no prompt, no extra filesystem access beyond what the result already carries.
- The report is display-only. Its wording is not a parse contract; scripts parse the YAML.

Known wart, deliberately not fixed here: when the backlog mark fails, `backlog.MarkDone` returns `not_found` with the error, so both the YAML and the report read "no match" while stderr carries the real failure and the exit is non-zero. Changing that value would change the YAML contract; out of scope.

### 2. Go tests

- `src/go/fab/internal/archive/archive_test.go`: table tests for `FormatArchiveReport` and `FormatRestoreReport` covering every row of the two tables above, the unrecognised-value fallback, and the closing line's presence/absence. Keep `TestFormatArchiveYAML` / `TestFormatRestoreYAML` as the pin that the YAML did not move.
- `src/go/fab/cmd/fab/change_exec_test.go` (uses the existing `execCapture` helper and `setupChangeRepo` fixture): `archive --report` prints the header, the four lines and `Archive complete.` and no YAML keys; `archive --report` on an already-archived change still prints `already archived: abcd`; `archive --report` with an unwritable index (the existing directory-at-`index.md` fixture) prints `Index:    ✗ …`, omits the closing line, and returns an error; `restore --report` and `restore --switch --report` print the restore lines. The existing `TestChangeArchiveCmd_EmitsStructuredYAML` and the restore YAML test stay unchanged and must still pass (default output is byte-identical).
- Run the affected packages (`./src/go/fab/internal/archive/...`, `./src/go/fab/cmd/fab/...`) per `fab/project/code-quality.md` § Test Strategy. If a help-dump or flag-inventory test pins the command tree, update it for the new flag.

### 3. `src/kit/skills/_cli-fab.md` § fab change

- Subcommand table: `archive` usage becomes `archive <change> [--description "..."] [--report]`; `restore` becomes `restore <change> [--switch] [--report]`.
- The paragraph under the table (baseline line 107, "`archive` and `restore` output structured YAML to stdout — skills parse it for user-facing reports…"): reword so YAML is "the default, for scripts", and add the `--report` contract in a few sentences: what it prints (header, one `✓`/`—`/`✗` line per step: Moved, Index, Backlog (archive only), Pointer), that the closing `Archive complete.` / `Restore complete.` line appears only on a zero exit, that the soft-skip line and all exit codes are identical in both modes, and that the report is display-only (parse the YAML, never the report). Do not copy the two line tables into `_cli-fab.md`; the binary is their owner. Keep every existing sentence about the soft skip, partial failure and `pointer: {switched|failed|skipped}` (the plan's S2 "Do not cut" list names the archive soft-skip line).

### 4. `src/kit/skills/fab-archive.md`

- **Purpose**: the skill no longer "formats the YAML output into a user-facing report"; it runs the command with `--report` and shows the report as printed.
- **Dirty-tree disclosure**: compress the blockquote to one sentence that keeps all three facts — both modes move tracked files and edit `fab/backlog.md` / `fab/changes/archive/index.md`; nothing is committed; the caller commits (e.g. via `/git-pr`). Suggested: "Neither mode commits: every archive or restore leaves moved files and `fab/backlog.md` / `fab/changes/archive/index.md` edits uncommitted in the working tree for the caller to commit (e.g. via `/git-pr`), so "safe to re-run" covers fab state, not git state."
- **Archive Step 1**: command becomes `fab change archive <change> --report`. Keep "pass no `--description`", the mechanical-steps list, and the `already archived: …` soft-skip sentence.
- **Archive Step 2 (Format Report)**: delete the 9-row table. Replace with: print the command's stdout verbatim, then the `Next:` line. On a non-zero exit, show the report that was printed (if any) and the stderr message, and stop; do not print `Next:`.
- **Output** (archive): replace the annotated block with a short one: the command's report, then `Next: {per state table — initialized}`.
- **Key Properties**: fix the row "Uses `Edit`? | No — formats command YAML | No — formats command YAML" to say the skill prints the command's report. Leave the rest of the table for S3.
- **Restore Step 1**: command becomes `fab change restore <change-name> [--switch] --report`. **Restore Step 2**: delete the 8-row table; same pass-through rule. **Restore Output**: the command's report, then the existing `Next:` rule (with `--switch`: the restored change's state; otherwise the activation preamble plus that state).
- **Restore Error Handling**: keep the four "Script exits 1" rows. Delete the two rows that only say the script reports `already_in_changes` / `not_found` (the report shows them).
- Update the `## Contents` list if a heading is removed or renamed.
- Size target: roughly 8.75 KB → about 6 KB.

### 5. Specs and memory sweep (plan rule 5)

- `docs/specs/skills.md` § `/fab-archive`: "formats its YAML output into the report" → the skill passes `--report` and prints the command's own report; the Flow block's last line "Format report (index/pointer results; failed = op done, exit non-zero)" → "Print the command's report …".
- Grep `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`, `user-flow.md`, `overview.md` for claims that the skill formats or parses archive YAML; a pre-intake grep found none beyond `skills.md`, but re-check at apply.
- Memory: see Affected Memory.

### Non-goals

- `fab batch archive` output (its own per-change lines and footer; it never used the YAML).
- Any change to archive/restore behaviour, ordering, exit codes, the YAML keys or values, or the soft-skip line.
- TTY detection, colour, `--json`.
- Deleting `fab-archive.md`'s Key Properties table or the mechanical-steps list (S3's sweep).
- A migration: no user data changes shape.
- Editing `.claude/skills/` or `.agents/skills/` (deployed copies; this repo's are pinned to 2.32.2 and pick the change up only after a release).

## Affected Memory

- `pipeline/execution-skills`: (modify) the `/fab-archive` section — the skill passes `--report` and prints the binary's report instead of formatting YAML; "rendered by the skill as `Pointer: ✗ activation failed …`" becomes rendered by the binary; `index: failed` "in the YAML result" stays true and gains the report form; the dirty-tree paragraph's reference to the Key Properties row stays accurate.
- `pipeline/change-lifecycle`: (modify) "Archive CLI exit semantics" paragraph — add the `--report` flag and state that partial failure prints the report (YAML or `--report` form) then exits non-zero.

## Impact

- **Go**: `src/go/fab/cmd/fab/archive.go` (flag wiring, closing-line rule), `src/go/fab/internal/archive/archive.go` (two formatters). Tests in `internal/archive/archive_test.go` and `cmd/fab/change_exec_test.go`.
- **Kit (deployed)**: `src/kit/skills/fab-archive.md`, `src/kit/skills/_cli-fab.md`.
- **Docs**: `docs/specs/skills.md`, `docs/memory/pipeline/execution-skills.md`, `docs/memory/pipeline/change-lifecycle.md` (plus the generated memory index/log via `fab docs-index` at hydrate).
- **CLI surface**: one new boolean flag on two subcommands; help output gains one line each. `help-dump` picks it up by walking the command tree. No README change (the README lists `/fab-archive`, not the flag).
- **Compatibility**: default output unchanged, so any external script parsing the YAML keeps working. Deployed skills always come from the pinned binary's own `kit/`, so a skill that passes `--report` never meets a binary without it.
- **Later steps**: S3 sweeps `fab-archive.md` after this lands (or rebases if it lands first).

## Open Questions

None blocking. The plan's one open B3 question (TTY default vs `--report`) is decided above as `--report` only; the PR body should state the decision and its reasons so the user can overrule it in review.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | YAML remains the default output of both commands, byte-identical | Brief says "keep the YAML for scripts"; existing cmd tests pin the keys | S:95 R:90 A:95 D:95 |
| 2 | Certain | Go change ships tests and updates `_cli-fab.md` in the same change | Plan rule 7 and the constitution's CLI constraint | S:95 R:90 A:100 D:100 |
| 3 | Confident | Human report only behind `--report`; no TTY-default | Plan leaves it open ("decide in apply"). The skill's Bash stdout is never a TTY so it needs the flag regardless; fab has no format-by-TTY precedent. Cheap to revisit | S:60 R:85 A:70 D:65 |
| 4 | Certain | Report line strings are copied verbatim from the skill's two tables | Keeps user-visible output unchanged; the tables are the current contract | S:70 R:90 A:85 D:80 |
| 5 | Confident | The binary prints the closing `Archive complete.` / `Restore complete.` line, only on a nil-error return; the skill adds only `Next:` | Makes the skill a pure pass-through and avoids "complete" after a partial failure; the state-table `Next:` is skill territory | S:55 R:90 A:75 D:65 |
| 6 | Confident | The two line tables are not restated in `_cli-fab.md`; it describes the report's shape and marks it display-only | Owner-or-pointer; S2's rule drops what the binary already prints, and `_cli-fab.md` is the file the plan is shrinking | S:60 R:90 A:80 D:70 |
| 7 | Certain | Soft-skip line, exit codes and the `backlog: not_found`-on-mark-failure value are untouched | Brief asks for a report, not behaviour change; S2 lists the soft-skip line under "Do not cut" | S:70 R:85 A:85 D:80 |
| 8 | Confident | B3 fixes only the stale "formats command YAML" Key Properties row and leaves the rest of that table and the mechanical-steps list to S3 | Plan assigns Key Properties deletion to S3; B* steps delete only the prose they replace | S:65 R:95 A:80 D:70 |
| 9 | Certain | `fab batch archive` is out of scope | It prints its own lines and never consumed the YAML; Brief names only `change archive`/`restore` | S:75 R:90 A:85 D:85 |
| 10 | Certain | Memory to update: `pipeline/execution-skills` and `pipeline/change-lifecycle`; spec: `docs/specs/skills.md` | Found by grepping docs for archive/restore YAML claims; plan rule 5 requires the sweep | S:70 R:90 A:85 D:80 |

10 assumptions (6 certain, 4 confident, 0 tentative, 0 unresolved).
