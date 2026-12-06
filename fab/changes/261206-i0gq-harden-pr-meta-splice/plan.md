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
`Splice` SHALL have the signature `func Splice(body, rendered string) (out string, refused string)`. On an accepted path `refused` is `""` and `out` is the spliced body. On refusal `refused` is a non-empty reason (one of the literals in R3, R4, R5 or R7) and `out` equals `body` unchanged — never a partial splice.

- **GIVEN** a body with an unsupported marker layout
- **WHEN** `Splice` runs
- **THEN** it returns the input body byte-for-byte and a non-empty reason

#### R3: Line model and line endings
`Splice` SHALL compare lines with one trailing `\r` stripped, and SHALL preserve every byte outside the replaced span. The body's line ending is set by its first line terminator (`\r\n` → CRLF, otherwise LF; LF when there is no terminator). For a CRLF body, the rendered block's `\n` become `\r\n`, and the separators `Splice` inserts use `\r\n`.

Because CommonMark treats a bare carriage return as a line ending, `Splice` SHALL refuse with `body contains a bare carriage return` when the body holds a `\r` not followed by `\n`. A rendered block with a bare `\r` fails R7's validation. These checks run before any other body check.
<!-- rework: cycle 3 — `\r## Evidence\rKEEP` appended to an allowed **Pipeline line hid a section from line matching; bare CRs now refuse -->

- **GIVEN** a CRLF body that starts with a stale marked block, followed by `## Evidence`
- **WHEN** `Splice` runs
- **THEN** the block is replaced in place, `## Evidence` is kept, and the output has no bare `\n` line terminator

#### R4: Marked layout — accept exactly the Render layout, at the top of the body
A line is **Meta-shaped** when, `\r`-stripped, it is empty or whitespace-only, or begins at column 0 with `|`, `<sub>`, `**Pipeline`, `**Impact` or `**Issues`. These are the line shapes `Render` emits, plus `**Impact` for blocks written by older fab versions. A line is a **Meta heading variant** when its `strings.Fields` are `##`, `Meta`, then zero or more fields made only of `#`. Examples are `## Meta`, `##  Meta`, `##\tMeta`, ` ## Meta` and `## Meta ##`. A Setext pair also counts: a line whose `strings.TrimSpace` is `Meta`, followed by a line that, trimmed of spaces and tabs, is made only of `-` or only of `=`.

When the body contains at least one occurrence (substring, anywhere) of `<!-- fab pr-meta:start -->` or `<!-- fab pr-meta:end -->`, `Splice` SHALL replace from the start-marker line through the end of the end-marker text with the rendered block only when all of these hold:
- exactly one start occurrence and exactly one end occurrence
- each marker's line, `\r`-stripped, equals the marker exactly
- the start line comes before the end line
- the line after the start line is exactly `## Meta` once `\r`-stripped
- every line strictly between that `## Meta` line and the end-marker line is Meta-shaped
- every line above the start-marker line is empty or whitespace-only, so the block starts the body
- no line after the end marker is a Meta heading variant

Otherwise it MUST refuse, checking in this order with these reasons:
- `duplicate pr-meta start marker` / `duplicate pr-meta end marker` (count > 1)
- `unpaired pr-meta start marker` / `unpaired pr-meta end marker` (the other count is 0)
- `pr-meta marker not on its own line`
- `pr-meta end marker precedes start marker`
- `pr-meta start marker not followed by ## Meta`
- `pr-meta block contains non-Meta content`
- `content above pr-meta block`
- `multiple ## Meta headings`

Fab always writes the block at the top of the body: `/git-pr` puts it first at creation, and the prepend path puts it first. The top-of-body rule therefore refuses no fab-created body. Because nothing may sit above the block, no fence, HTML block, list or prose can enclose it. That rules out quoted examples structurally, without recognizing any enclosing syntax.
<!-- rework: scope decision 2026-12-06 (user: "require top-of-body, drop legacy adoption") — after review exhausted 3 cycles on prefix-context and legacy-identification layouts -->
<!-- rework: cycle 1 — marker lines quoted in two separately fenced examples paired and deleted the ## Evidence between them; added the span-content check -->
<!-- rework: cycle 2 — a whole marker pair inside one fenced example was replaced; the span check became the Meta-shaped allow-list -->
<!-- rework: cycle 3 — a pair inside `<pre>`, including one after prose on the same line, was overwritten; the scope decision replaced context-detection with the top-of-body rule -->

- **GIVEN** a body that starts with a stale marked block, followed by prose
- **WHEN** `Splice` runs
- **THEN** only the marked span is replaced and the prose is byte-identical
- **GIVEN** a start marker and an end marker each quoted inline in backticks in separate places
- **WHEN** `Splice` runs
- **THEN** it refuses with `pr-meta marker not on its own line` and the body is unchanged
- **GIVEN** a fenced example holding the start marker and `## Meta`, then an author `## Evidence` section, then a second fenced example holding the end marker
- **WHEN** `Splice` runs
- **THEN** it refuses and `## Evidence` survives
- **GIVEN** a complete marker pair (even a genuine Render output) after any non-blank line, such as a fence opener, `<pre>`, `Previous release output: <pre>` or `# PR title`
- **WHEN** `Splice` runs (LF or CRLF)
- **THEN** it refuses with `content above pr-meta block` and the body is unchanged

#### R5: Unmarked `## Meta` — refused, never adopted
When the body contains no marker occurrence but some line is a Meta heading variant (R4's definition), `Splice` SHALL refuse with `unmarked ## Meta section`. It never adopts, replaces or duplicates an unmarked section, whatever its content. Pre-marker PR bodies stop syncing, and the notice tells the reader why.
<!-- rework: scope decision 2026-12-06 (user: "require top-of-body, drop legacy adoption") — after review exhausted 3 cycles on prefix-context and legacy-identification layouts -->

- **GIVEN** an unmarked `## Meta` section, whether fab-shaped, hand-written or fence-holding, followed by `## Evidence` (LF or CRLF)
- **WHEN** `Splice` runs
- **THEN** it refuses with `unmarked ## Meta section` and the body is unchanged
- **GIVEN** a body whose only Meta heading is `##  Meta`, `##\tMeta`, `## Meta ##` or a Setext `Meta` / `----`
- **WHEN** `Splice` runs
- **THEN** it refuses with `unmarked ## Meta section` rather than prepending a second Meta block

#### R6: No Meta — prepend
When the body has no marker occurrence and no Meta heading variant (R4's definition), `Splice` SHALL prepend: `rendered + EOL + EOL + body`, or just `rendered` for an empty body.

- **GIVEN** a body with only `## Summary`
- **WHEN** `Splice` runs
- **THEN** the rendered block comes first, followed by two line endings and the unchanged body

#### R7: Idempotency
On every accepted path (marked and prepend; LF and CRLF), `Splice(Splice(b, r), r)` SHALL equal `Splice(b, r)` with no refusal on the second pass. A refused body SHALL stay refused and unchanged on re-run. To guarantee this, `Splice` SHALL first validate `rendered` itself against the R4 marked-layout checks as a standalone body. If it fails, `Splice` refuses with `rendered Meta block is not a valid pr-meta block` before looking at the body. An example is a rendered caption that quotes a marker substring from a `true_impact_exclude` path.
<!-- rework: cycle 1 — a rendered value containing a marker substring passed the first splice and made every later sync refuse; rendered is now validated up front -->

- **GIVEN** any accepted body
- **WHEN** `Splice` runs twice
- **THEN** the second output is byte-identical to the first
- **GIVEN** a rendered block whose caption contains `<!-- fab pr-meta:start -->`
- **WHEN** `Splice` runs on a plain body
- **THEN** it refuses with `rendered Meta block is not a valid pr-meta block` on the first call, and nothing is written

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
- the top-of-body rule and the refusal of unmarked `## Meta` sections (no legacy adoption)
- prepend
- that every other layout is refused (stdout literal, exit 0, no edit)
- CRLF preservation
- the refused literal alongside the existing two outputs

The claim that the span "can depend on fenced code" MUST be removed.

- **GIVEN** the CLI reference after this change
- **WHEN** a reader looks up pr-sync outcomes
- **THEN** all three stdout literals and the refusal rules are listed

#### R10: git-pr Step 3d handles refusal and drops the stale fence claim
`src/kit/skills/git-pr.md` Step 3d SHALL NOT claim that pr-sync judges the legacy span's end by fences. When pr-sync prints the refused notice (exit 0), Step 3d SHALL print `  ⚠ meta   — skipped: fab pr-sync refused (<reason>)` and continue. The `docs/specs/skills.md` git-pr 3d flow skeleton SHALL mention the refusal skip and SHALL NOT claim that pr-sync adopts a pre-marker bare `## Meta`. Any Step 3d prose that describes pr-sync replacing an unmarked section SHALL be reworded to match R5.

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
**Decision**: `prmeta.Splice` replaces only the exact marker layout `Render` emits, and only when it starts the body with Meta-shaped lines inside. It prepends when there is no Meta heading at all. It never adopts an unmarked `## Meta` section. Every other layout is refused: the body is returned unchanged with a reason, and `fab pr-sync` prints a notice and exits 0.
**Why**: Every fence heuristic short of a full CommonMark parser misjudges some layout, such as fence length, Unicode whitespace or inline-quoted markers. Each misjudgment silently deleted or duplicated PR body content. Exact matching cannot misjudge, so the worst case becomes a visibly stale Meta block.
**Rejected**: A length-aware, indent-limited fence parser. Five review rounds in #757 each found a new layout that broke it. Also rejected: recognizing enclosing contexts above the block, such as fences and HTML openers, and identifying legacy sections by fab's table header. Three rework cycles each found a layout that slipped past them. The user chose "require top-of-body, drop legacy adoption" on 2026-12-06.
*Introduced by*: 261206-i0gq-harden-pr-meta-splice

## Tasks

### Phase 2: Core Implementation

- [x] T001 Rewrite `prmeta.Splice` in `src/go/fab/internal/prmeta/prmeta.go`: delete `fenceMask`, use the new `(out, refused string)` signature, `\r`-stripped line matching, EOL detection and CRLF conversion, marked-layout acceptance and refusal reasons, guarded legacy adoption, prepend. Update the `Splice` doc comment and the marker / `metaHeading` comments. <!-- R1 R2 R3 R4 R5 R6 R7 --> <!-- rework: cycle 1 — R4 span-content check (fence/heading-like → refuse), R5 heading-like-in-span refusal + Fields-based malformed heading, R7 up-front validation of rendered --> <!-- rework: cycle 2 — Meta-shaped allow-list for marked span and legacy span (replaces heading-like checks), fence-above-start and second-Meta-heading refusals on the marked path, Meta heading variant via Fields incl. closing hashes --> <!-- rework: cycle 3 — bare-CR refusal (body and rendered), context-opening (`<`-prefixed or fence) lines above the block refuse on both paths, legacy positive identification by the fab table header, Setext Meta heading variant --> <!-- rework: scope decision 2026-12-06 — top-of-body rule (`content above pr-meta block`), unmarked Meta heading variant → `unmarked ## Meta section`, delete legacy adoption, fab-table-header detection and the fence-like/context-opening helpers; update doc comments -->
- [x] T002 Rewrite `TestSplice` in `src/go/fab/internal/prmeta/prmeta_test.go`:
  - the five intake repro cases as regression fixtures (case 3 adopted with CRLF throughout; the rest refused and unchanged)
  - one refusal test per reason
  - the existing happy paths kept
  - CRLF marked-replace and prepend
  - idempotency on every accepted path, LF and CRLF, plus refusal stability
  - the six fence-aware / dangling tests converted to refusal expectations <!-- R1 R2 R3 R4 R5 R6 R7 --> <!-- rework: cycle 1 — add the review's three repros (two fenced marker examples with ## Evidence between; CRLF legacy + indented and tab-separated ## Evidence; rendered caption with a marker substring, as a two-call sequence) plus `##  Meta` interior spacing, and tests for each new reason --> <!-- rework: cycle 2 — add the review repros (whole pair in one fence + real unmarked Meta, LF/CRLF; Setext Evidence in legacy span, LF/CRLF; `## Meta ##`), a test that a fully featured Render (issues, impact, excludes) passes the rendered validation, and tests per new reason --> <!-- rework: cycle 3 — add the review repros (hand-written `| Reviewer | Decision |` legacy table; complete pair, and a real Render, inside `<pre>`; `\r## Evidence\rKEEP` on a Pipeline line; Setext `Meta`/`----` with a genuine block) in LF and CRLF, and tests per new or renamed reason --> <!-- rework: scope decision 2026-12-06 — convert legacy-adoption fixtures (incl. intake repro 3 and the review repros for legacy layouts) to `unmarked ## Meta section` refusals; add prefix fixtures (`# PR title`, `<pre>`, `Previous release output: <pre>`, fence opener, blank lines accepted); keep CRLF marked-replace/prepend and idempotency -->
- [x] T003 In `src/go/fab/cmd/fab/pr_sync.go`:
  - give `syncPRBody` a three-way outcome (applied / no-op / refused + reason), never calling write on refusal
  - add a small outcome→stdout message helper used by `RunE`
  - print the refused literal with exit 0
  - update the `Long` help text <!-- R8 --> <!-- rework: scope decision 2026-12-06 — `Long` help: no legacy adoption, top-of-body rule -->
- [x] T004 Extend `TestSyncPRBody` in `src/go/fab/cmd/fab/pr_sync_test.go`: a refused body returns the refused outcome and reason, write is not called, and there is no error. Adapt the existing cases to the new return shape. Add a message-helper test covering all three literals. <!-- R8 -->

### Phase 4: Polish
 <!-- rework: scope decision 2026-12-06 — the "stale body" case uses a stale marked block at top; add an unmarked-Meta refusal case -->
- [x] T005 Rewrite `src/kit/skills/_cli-fab-pr.md` § fab pr-sync paragraphs 2–3 to the new contract and add the refused literal <!-- R9 --> <!-- rework: cycle 1 — describe the new marked-span, legacy heading-like and rendered-validation refusals --> <!-- rework: cycle 2 — describe the Meta-shaped allow-list, fence-above and second-heading refusals in the CLI reference --> <!-- rework: cycle 3 — document the bare-CR, HTML-context, positive-identification and Setext rules --> <!-- rework: scope decision 2026-12-06 — document the top-of-body rule and the `unmarked ## Meta section` refusal; remove the adoption, HTML-context and table-header text -->
- [x] T006 In `src/kit/skills/git-pr.md` Step 3d:
  - reword the "judges the legacy span's end by fences" sentence (~line 439)
  - add refused-notice handling (`  ⚠ meta   — skipped: fab pr-sync refused (<reason>)`, continue)
  - mirror the skip in the `docs/specs/skills.md` git-pr 3d flow skeleton (~line 1407) <!-- R10 --> <!-- rework: scope decision 2026-12-06 — reword git-pr Step 3d prose that implies pr-sync adopts/replaces an unmarked section; drop "adopts a pre-marker bare ## Meta in place" from the docs/specs/skills.md 3d skeleton -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `fenceMask` and `findUnfenced` no longer exist anywhere in `src/go/`
- [x] A-002 R2: `Splice` returns `(out, refused string)`; every refusal returns the input body byte-for-byte
- [x] A-003 R4: A stale marked block in the Render layout is replaced through its end marker, and surrounding bytes are preserved
- [x] A-004 R5: Every body with no markers but a Meta heading variant is refused with `unmarked ## Meta section` and left unchanged, including fab-shaped legacy sections
- [x] A-005 R6: A body with no Meta gets the block prepended; an empty body yields just the block
- [x] A-006 R8: `fab pr-sync` prints `PR meta not refreshed — <reason>; body left unchanged` on refusal, exits 0, and makes no write
- [x] A-007 R9: The `_cli-fab-pr.md` § fab pr-sync section describes the marked layout, the top-of-body rule, the unmarked-Meta refusal (no adoption), prepend, every refusal (literal, exit 0, no edit) and CRLF, with no fence-dependence, adoption or HTML-context claims
- [x] A-008 R10: git-pr Step 3d handles the refused notice with the ⚠ meta skip line, makes no fence-based or adoption claim, and the docs/specs/skills.md 3d skeleton no longer says pr-sync adopts a bare `## Meta`

### Behavioral Correctness

- [x] A-009 R4: Repro case 5 (inline-quoted markers) refuses with `pr-meta marker not on its own line` instead of deleting `## Evidence`
- [x] A-010 R4: Repro case 4 (lone start marker, both layouts) refuses with `unpaired pr-meta start marker` instead of duplicating Meta or markers
- [x] A-011 R4: A body quoting a start-marker example in a fence plus a real marked block refuses (`duplicate pr-meta start marker`) instead of fence-aware pairing
- [x] A-012 R5: Repro cases 1 and 2 (four-backtick fence, U+00A0 closing fence in an unmarked Meta) refuse with `unmarked ## Meta section`, and `## Evidence` / `## Changes` survive

### Scenario Coverage

- [x] A-013 R3: CRLF is preserved on marked replace and prepend (no bare `\n` terminators); repro case 3 (CRLF unmarked Meta) refuses unchanged instead of duplicating Meta
- [x] A-014 R7: Idempotency is tested on the marked and prepend paths for LF and CRLF, and refused bodies stay refused and unchanged on re-run
- [x] A-015 R8: `TestSyncPRBody` covers the refused outcome with write not called, plus the existing no-op, applied and read-failure cases

### Edge Cases & Error Handling

- [x] A-016 R4: Each marked-path refusal reason (duplicate start, duplicate end, unpaired start, unpaired end, not own line, end before start, start not followed by `## Meta`, non-Meta content, content above, multiple Meta headings) has a test
- [x] A-017 R5: The unmarked-Meta refusal is tested for an exact `## Meta`, each malformed variant, and a fab-shaped legacy section
- [x] A-026 R4: Start marker + `## Meta` in one fenced example and the end marker in a second, with an author `## Evidence` between, is refused and `## Evidence` survives
- [x] A-027 R5: An unmarked Meta followed by `  ## Evidence`, `##\tEvidence` or a Setext `Evidence`/`--------` heading (LF and CRLF) is refused and the evidence survives
- [x] A-028 R7: A rendered block containing an extra marker substring is refused on the first call with `rendered Meta block is not a valid pr-meta block`, so no body is ever written that a later sync would refuse
- [x] A-030 R4: A single fenced example holding a complete marker pair is refused with `content above pr-meta block` (LF and CRLF) and is unchanged
- [x] A-031 R7: A fully featured `Render` output (issues, impact table, excludes caption) passes the rendered-block validation, so every Render line shape is in the Meta-shaped allow-list
- [x] A-032 R5: Hand-written unmarked `## Meta` tables (`| Reviewer | Decision |`, or a table with a `| ID | Type | KEEP |` row) are refused and unchanged (LF and CRLF)
- [x] A-033 R4: A complete marker pair, including a genuine Render output, after `<pre>`, after `Previous release output: <pre>`, or after any other non-blank line, is refused with `content above pr-meta block` and unchanged (LF and CRLF); blank lines above the block are accepted
- [x] A-034 R3: A body with a bare carriage return (for example `\r## Evidence\rKEEP` on a Pipeline line) is refused and unchanged; a rendered block with a bare `\r` fails validation
- [x] A-029 R5: A body whose only Meta heading is `##  Meta`, `##\tMeta`, `## Meta ##` or a Setext `Meta`/`----` is refused instead of getting a second Meta block prepended

### Removal Verification

- [x] A-035 R5: Legacy adoption code, fab-table-header detection and the fence-like/context-opening helpers are gone from `prmeta.go`, with no dead code or unused reason constants left

### Code Quality

- [x] A-018 Pattern consistency: New code follows the naming and structural patterns of `prmeta` and `cmd/fab` (runner seams, table-style subtests, doc comments)
- [x] A-019 No unnecessary duplication: Line-ending and `\r`-strip handling lives in one helper; no duplicate marker scans
- [x] A-020 Readability over cleverness: `Splice` is split into small helpers (marked path, legacy path) rather than one god function over 50 lines
- [x] A-021 No magic strings: Refusal reasons and the refused stdout format are named constants
- [x] A-022 CLI change ships CLI reference + tests: `_cli-fab-pr.md` and both Go test files are updated (Constitution Additional Constraints)
- [x] A-023 Canonical source only: kit edits are in `src/kit/skills/`, never in `.agents/` or `.claude/`
- [x] A-024 Deployed content cites no fab-kit-only paths: the `_cli-fab-pr.md` and `git-pr.md` edits restate rules and name no `src/go/*` or `docs/*` authority
- [x] A-025 Tests conform to spec: the old fence-aware tests are rewritten to the refusal spec; the implementation is not bent to keep them (Constitution VII)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

None — this change already deleted `fenceMask`, the legacy adoption path and the fence/context-opening helpers; every remaining splice helper and refusal constant has a caller.


## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | `Splice` returns `(out string, refused string)` rather than a typed error | A refusal is not an error (exit 0); a reason string keeps call sites simple | S:70 R:85 A:80 D:60 |
| 2 | Confident | No legacy-span fence check remains: the 2026-12-06 scope decision removed legacy adoption, and the top-of-body rule replaced every check on the content above the block | Superseded original assumption (legacy fence check over prefix plus span); kept as a row so the numbering stays stable | S:80 R:85 A:85 D:80 |
| 3 | Confident | Refusal reasons pinned to the R4/R5 literals; stdout literal `PR meta not refreshed — <reason>; body left unchanged` | Intake-suggested literals, consistent with the existing `PR meta …` outputs | S:75 R:90 A:80 D:70 |
| 4 | Confident | Marked-path check order: duplicate → unpaired → not own line → order → followed by `## Meta` | Gives the most specific actionable reason first; every branch refuses, so order only changes the message | S:65 R:90 A:80 D:65 |
| 5 | Confident | Near-miss heading = `strings.TrimSpace(line) == "## Meta"` but line ≠ `## Meta` → refuse | Intake assumption 22 (err toward refusing); prepending would duplicate Meta | S:60 R:85 A:75 D:60 |
| 6 | Confident | Six tasks gives the full lane; memory updates are left to hydrate | Natural split (impl/tests × 2 Go files + 2 prose tasks); hydrate owns `docs/memory` | S:80 R:90 A:85 D:75 |
| 7 | Confident | git-pr Step 3d refusal line `  ⚠ meta   — skipped: fab pr-sync refused (<reason>)` | Matches existing ⚠ meta skip lines (intake assumption 24) | S:60 R:90 A:75 D:60 |
| 8 | Confident | The standalone rendered span occupies the entire rendered string. Any CRLF in a valid rendered span follows the destination body's line-ending rule. | Render emits a complete block. Matching its full span and selecting the destination line ending keeps replacement byte-identical on repeated calls. | S:75 R:85 A:85 D:80 |

8 assumptions (0 certain, 8 confident, 0 tentative).
