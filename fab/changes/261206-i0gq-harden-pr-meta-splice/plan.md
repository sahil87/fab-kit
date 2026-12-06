# Plan: Harden PR Meta Splice

**Change**: 261206-i0gq-harden-pr-meta-splice
**Intake**: `intake.md`

## Requirements

### prmeta: Exact-Layout Meta Splice

#### R1: No fence parsing
`prmeta.Splice` SHALL NOT parse Markdown fences. `fenceMask` and every call site (`findUnfenced`, fenced-line skips, dangling-start absorption) MUST be deleted.

- **GIVEN** the prmeta package after this change
- **WHEN** its source is searched for `fenceMask`
- **THEN** there are no matches

#### R2: Refusal signal
`Splice` SHALL have the signature `func Splice(body, rendered string) (out string, refused string)`. On an accepted path `refused` is `""` and `out` is the spliced body. On refusal `refused` is a non-empty reason (one of the literals in R4/R5) and `out` equals `body` unchanged — never a partial splice.

- **GIVEN** a body with an unsupported marker layout
- **WHEN** `Splice` runs
- **THEN** it returns the input body byte-for-byte and a non-empty reason

#### R3: Line model and line endings
`Splice` SHALL compare lines with one trailing `\r` stripped, and SHALL preserve every byte outside the replaced span. The body's line ending is set by its first line terminator (`\r\n` → CRLF, otherwise LF; LF when there is no terminator). For a CRLF body, the rendered block's `\n` become `\r\n`, and the separators `Splice` inserts use `\r\n`.

- **GIVEN** a CRLF body with a legacy `## Meta` section followed by `## Evidence`
- **WHEN** `Splice` runs
- **THEN** the section is replaced in place, `## Evidence` is kept, and the output has no bare `\n` line terminator

#### R4: Marked layout — accept exactly the Render layout
When the body contains at least one occurrence (substring, anywhere) of `<!-- fab pr-meta:start -->` or `<!-- fab pr-meta:end -->`, `Splice` SHALL replace from the start-marker line through the end of the end-marker text with the rendered block only when all of these hold:
- exactly one start occurrence and exactly one end occurrence
- each marker's line, `\r`-stripped, equals the marker exactly
- the start line comes before the end line
- the line after the start line is exactly `## Meta` once `\r`-stripped

Otherwise it MUST refuse, checking in this order with these reasons:
- `duplicate pr-meta start marker` / `duplicate pr-meta end marker` (count > 1)
- `unpaired pr-meta start marker` / `unpaired pr-meta end marker` (the other count is 0)
- `pr-meta marker not on its own line`
- `pr-meta end marker precedes start marker`
- `pr-meta start marker not followed by ## Meta`

There is no fence check inside an accepted marked span. Bare `## Meta` lines outside the pair are left untouched.

- **GIVEN** a stale marked block followed by prose
- **WHEN** `Splice` runs
- **THEN** only the marked span is replaced and the prose is byte-identical
- **GIVEN** a start marker and an end marker each quoted inline in backticks in separate places
- **WHEN** `Splice` runs
- **THEN** it refuses with `pr-meta marker not on its own line` and the body is unchanged

#### R5: Legacy unmarked `## Meta` — adopt only when safe
When the body contains no marker occurrence, `Splice` SHALL look at `## Meta` heading lines (`\r`-stripped, exactly `## Meta`). It MUST refuse on any of these, in order:
- `malformed ## Meta heading`: a line whose `strings.TrimSpace` is `## Meta` but which is not exactly `## Meta`
- `multiple ## Meta headings`: more than one exact `## Meta` line
- `unmarked ## Meta section has a code fence at or above it`: a fence-like line at or above the span's end, where fence-like means the line, left-trimmed of spaces and tabs and `\r`-stripped, starts with ```` ``` ```` or `~~~`

Otherwise the span runs from the `## Meta` line to just before the next line starting with `## ` (`\r`-stripped), or to the end of the body. `Splice` replaces that span in place:
- with a following section: `prefix + rendered + EOL + EOL + rest`
- as the last section: `prefix + rendered`

- **GIVEN** a legacy body whose `## Meta` span holds a four-backtick fence containing a three-backtick line, followed by `## Evidence`
- **WHEN** `Splice` runs
- **THEN** it refuses with the code-fence reason and `## Evidence` survives
- **GIVEN** a legacy body with a `## Meta` section and no fences
- **WHEN** `Splice` runs
- **THEN** the section is adopted in place and exactly one Meta block exists

#### R6: No Meta — prepend
When the body has no marker occurrence and no `## Meta` or malformed-`## Meta` line, `Splice` SHALL prepend: `rendered + EOL + EOL + body`, or just `rendered` for an empty body.

- **GIVEN** a body with only `## Summary`
- **WHEN** `Splice` runs
- **THEN** the rendered block comes first, followed by two line endings and the unchanged body

#### R7: Idempotency
On every accepted path (marked, legacy, prepend; LF and CRLF), `Splice(Splice(b, r), r)` SHALL equal `Splice(b, r)` with no refusal on the second pass. A refused body SHALL stay refused and unchanged on re-run.

- **GIVEN** any accepted body
- **WHEN** `Splice` runs twice
- **THEN** the second output is byte-identical to the first

### pr-sync: Refused Outcome

#### R8: pr-sync refuses without writing, exits 0
`syncPRBody` SHALL return one of three outcomes: applied, no-op, or refused with a reason. On refusal, `write` MUST NOT be called and no error is returned. The cobra `RunE` SHALL print `PR meta not refreshed — <reason>; body left unchanged` on stdout and return nil (exit 0). The existing outputs `PR meta refreshed` and `PR meta already current — no edit`, and the existing non-zero exits, stay unchanged. The `Long` help text SHALL describe the accepted layouts and the refused outcome.

- **GIVEN** a PR body with a duplicate start marker
- **WHEN** `fab pr-sync` runs
- **THEN** stdout is `PR meta not refreshed — duplicate pr-meta start marker; body left unchanged`, exit is 0, and no `gh pr edit` happens

### Kit prose: CLI reference and git-pr

#### R9: CLI reference documents the new contract
`src/kit/skills/_cli-fab-pr.md` § fab pr-sync SHALL state the following without citing `src/go/*` (Constitution V):
- the single accepted marked layout
- the guarded legacy adoption rule
- prepend
- that every other layout is refused (stdout literal, exit 0, no edit)
- CRLF preservation
- the refused literal alongside the existing two outputs

The claim that the span "can depend on fenced code" MUST be removed.

- **GIVEN** the CLI reference after this change
- **WHEN** a reader looks up pr-sync outcomes
- **THEN** all three stdout literals and the refusal rules are listed

#### R10: git-pr Step 3d handles refusal and drops the stale fence claim
`src/kit/skills/git-pr.md` Step 3d SHALL NOT claim that pr-sync judges the legacy span's end by fences. When pr-sync prints the refused notice (exit 0), Step 3d SHALL print `  ⚠ meta   — skipped: fab pr-sync refused (<reason>)` and continue. The `docs/specs/skills.md` git-pr 3d flow skeleton SHALL mention the refusal skip.

- **GIVEN** `fab pr-sync` prints `PR meta not refreshed — unpaired pr-meta start marker; body left unchanged`
- **WHEN** `/git-pr` Step 3d reads it
- **THEN** it prints the ⚠ meta skip line and continues to the evidence upsert

### Non-Goals

- Any CommonMark/fence parser — explicitly rejected
- Evidence awareness inside `Splice` — the git-pr Step 3d guard owns that
- Repairing bodies the old splice already damaged
- Migration — no stored user data is restructured

### Design Decisions

#### Meta splice refuses rather than parses fences
**Decision**: `prmeta.Splice` replaces only the exact marker layout `Render` emits, or a legacy `## Meta` section with no fence at or above its end. It prepends when there is no Meta. Every other layout is refused: the body is returned unchanged with a reason, and `fab pr-sync` prints a notice and exits 0.
**Why**: Every fence heuristic short of a full CommonMark parser misjudges some layout, such as fence length, Unicode whitespace or inline-quoted markers. Each misjudgment silently deleted or duplicated PR body content. Exact matching cannot misjudge, so the worst case becomes a visibly stale Meta block.
**Rejected**: A length-aware, indent-limited fence parser. Five review rounds in #757 each found a new layout that broke it.
*Introduced by*: 261206-i0gq-harden-pr-meta-splice

## Tasks

### Phase 2: Core Implementation

- [x] T001 Rewrite `prmeta.Splice` in `src/go/fab/internal/prmeta/prmeta.go`: delete `fenceMask`, use the new `(out, refused string)` signature, `\r`-stripped line matching, EOL detection and CRLF conversion, marked-layout acceptance and refusal reasons, guarded legacy adoption, prepend. Update the `Splice` doc comment and the marker / `metaHeading` comments. <!-- R1 R2 R3 R4 R5 R6 R7 -->
- [x] T002 Rewrite `TestSplice` in `src/go/fab/internal/prmeta/prmeta_test.go`:
  - the five intake repro cases as regression fixtures (case 3 adopted with CRLF throughout; the rest refused and unchanged)
  - one refusal test per reason
  - the existing happy paths kept
  - CRLF marked-replace and prepend
  - idempotency on every accepted path, LF and CRLF, plus refusal stability
  - the six fence-aware / dangling tests converted to refusal expectations <!-- R1 R2 R3 R4 R5 R6 R7 -->
- [x] T003 In `src/go/fab/cmd/fab/pr_sync.go`:
  - give `syncPRBody` a three-way outcome (applied / no-op / refused + reason), never calling write on refusal
  - add a small outcome→stdout message helper used by `RunE`
  - print the refused literal with exit 0
  - update the `Long` help text <!-- R8 -->
- [x] T004 Extend `TestSyncPRBody` in `src/go/fab/cmd/fab/pr_sync_test.go`: a refused body returns the refused outcome and reason, write is not called, and there is no error. Adapt the existing cases to the new return shape. Add a message-helper test covering all three literals. <!-- R8 -->

### Phase 4: Polish

- [x] T005 Rewrite `src/kit/skills/_cli-fab-pr.md` § fab pr-sync paragraphs 2–3 to the new contract and add the refused literal <!-- R9 -->
- [x] T006 In `src/kit/skills/git-pr.md` Step 3d:
  - reword the "judges the legacy span's end by fences" sentence (~line 439)
  - add refused-notice handling (`  ⚠ meta   — skipped: fab pr-sync refused (<reason>)`, continue)
  - mirror the skip in the `docs/specs/skills.md` git-pr 3d flow skeleton (~line 1407) <!-- R10 -->

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `fenceMask` and `findUnfenced` no longer exist anywhere in `src/go/`
- [ ] A-002 R2: `Splice` returns `(out, refused string)`; every refusal returns the input body byte-for-byte
- [ ] A-003 R4: A stale marked block in the Render layout is replaced through its end marker, and surrounding bytes are preserved
- [ ] A-004 R5: A fence-free legacy `## Meta` section is adopted in place (leading content, middle section, last section)
- [ ] A-005 R6: A body with no Meta gets the block prepended; an empty body yields just the block
- [ ] A-006 R8: `fab pr-sync` prints `PR meta not refreshed — <reason>; body left unchanged` on refusal, exits 0, and makes no write
- [ ] A-007 R9: The `_cli-fab-pr.md` § fab pr-sync section describes the accepted layouts, the refusal (literal, exit 0, no edit) and CRLF, with no fence-dependence claim
- [ ] A-008 R10: git-pr Step 3d handles the refused notice with the ⚠ meta skip line and no longer claims fence-based span judgment

### Behavioral Correctness

- [ ] A-009 R4: Repro case 5 (inline-quoted markers) refuses with `pr-meta marker not on its own line` instead of deleting `## Evidence`
- [ ] A-010 R4: Repro case 4 (lone start marker, both layouts) refuses with `unpaired pr-meta start marker` instead of duplicating Meta or markers
- [ ] A-011 R4: A body quoting a start-marker example in a fence plus a real marked block refuses (`duplicate pr-meta start marker`) instead of fence-aware pairing
- [ ] A-012 R5: Repro cases 1 and 2 (four-backtick fence, U+00A0 closing fence) refuse with the code-fence reason, and `## Evidence` / `## Changes` survive

### Scenario Coverage

- [ ] A-013 R3: Repro case 3 (CRLF legacy body) is adopted with exactly one Meta block, CRLF throughout, and `## Evidence` preserved; CRLF marked-replace and prepend are tested
- [ ] A-014 R7: Idempotency is tested on every accepted path for LF and CRLF, and refused bodies stay refused and unchanged on re-run
- [ ] A-015 R8: `TestSyncPRBody` covers the refused outcome with write not called, plus the existing no-op, applied and read-failure cases

### Edge Cases & Error Handling

- [ ] A-016 R4: Each marked-path refusal reason (duplicate start, duplicate end, unpaired start, unpaired end, not own line, end before start, start not followed by `## Meta`) has a test
- [ ] A-017 R5: Each legacy-path refusal reason (malformed heading, multiple headings, ```` ``` ```` fence, `~~~` fence, fence above the heading) has a test

### Code Quality

- [ ] A-018 Pattern consistency: New code follows the naming and structural patterns of `prmeta` and `cmd/fab` (runner seams, table-style subtests, doc comments)
- [ ] A-019 No unnecessary duplication: Line-ending and `\r`-strip handling lives in one helper; no duplicate marker scans
- [ ] A-020 Readability over cleverness: `Splice` is split into small helpers (marked path, legacy path) rather than one god function over 50 lines
- [ ] A-021 No magic strings: Refusal reasons and the refused stdout format are named constants
- [ ] A-022 CLI change ships CLI reference + tests: `_cli-fab-pr.md` and both Go test files are updated (Constitution Additional Constraints)
- [ ] A-023 Canonical source only: kit edits are in `src/kit/skills/`, never in `.agents/` or `.claude/`
- [ ] A-024 Deployed content cites no fab-kit-only paths: the `_cli-fab-pr.md` and `git-pr.md` edits restate rules and name no `src/go/*` or `docs/*` authority
- [ ] A-025 Tests conform to spec: the old fence-aware tests are rewritten to the refusal spec; the implementation is not bent to keep them (Constitution VII)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | `Splice` returns `(out string, refused string)` rather than a typed error | A refusal is not an error (exit 0); a reason string keeps call sites simple | S:70 R:85 A:80 D:60 |
| 2 | Confident | The legacy fence check covers lines at or above the span's end (prefix plus span), not just the span | A `## Meta` inside a fence opened above it would otherwise be "adopted" inside a code example; the extra refusal only affects rare legacy bodies | S:60 R:85 A:75 D:60 |
| 3 | Confident | Refusal reasons pinned to the R4/R5 literals; stdout literal `PR meta not refreshed — <reason>; body left unchanged` | Intake-suggested literals, consistent with the existing `PR meta …` outputs | S:75 R:90 A:80 D:70 |
| 4 | Confident | Marked-path check order: duplicate → unpaired → not own line → order → followed by `## Meta` | Gives the most specific actionable reason first; every branch refuses, so order only changes the message | S:65 R:90 A:80 D:65 |
| 5 | Confident | Near-miss heading = `strings.TrimSpace(line) == "## Meta"` but line ≠ `## Meta` → refuse | Intake assumption 22 (err toward refusing); prepending would duplicate Meta | S:60 R:85 A:75 D:60 |
| 6 | Confident | Six tasks gives the full lane; memory updates are left to hydrate | Natural split (impl/tests × 2 Go files + 2 prose tasks); hydrate owns `docs/memory` | S:80 R:90 A:85 D:75 |
| 7 | Confident | git-pr Step 3d refusal line `  ⚠ meta   — skipped: fab pr-sync refused (<reason>)` | Matches existing ⚠ meta skip lines (intake assumption 24) | S:60 R:90 A:75 D:60 |

7 assumptions (0 certain, 7 confident, 0 tentative).
