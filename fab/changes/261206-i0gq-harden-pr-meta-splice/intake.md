# Intake: Harden PR Meta Splice

**Change**: 261206-i0gq-harden-pr-meta-splice
**Created**: 2026-12-06

## Origin

> Implement backlog item `[i0gq]`: make `fab pr-sync` / `prmeta.Splice` robust against hand-written markers, Markdown fences, and line endings — delete `fenceMask`, accept only the marker layout `Render` emits, refuse (stdout notice, exit 0, no write) on any other marker layout or a fence-like legacy span, and preserve CRLF.

Conversational, then dispatched promptless via `/fab-proceed` (description synthesized from the conversation). Backlog item `[i0gq]` (`fab/backlog.md` line 59) was split out of `261205-1556-evidence-aware-pr-workflow` (PR #757) by the user after five review rounds. That change deliberately left `src/go/fab/internal/prmeta/prmeta.go` unchanged (its plan.md design decision "Evidence scan matches exact markers only"; memory `docs/memory/pipeline/execution-skills.md` § "PR Body Scans Use Exact Markers, Never Fence Parsing" records the split: "Fixing `prmeta.Splice`'s fence handling inside this change was also rejected; it is split into backlog `[i0gq]`").

Key conversation decisions (user approved the direction with "go ahead"):

- **No fence parsing at all** — delete `fenceMask`.
- **Accept exactly one marker layout** — the one `Render` emits — and refuse every other marker layout.
- **Legacy unmarked `## Meta`** is no longer adopted, and the marked block must sit at the top of the body. *(Scope decision, 2026-12-06: after three review-rework cycles kept finding layouts around legacy adoption and the content above the block, the user chose "require top-of-body, drop legacy adoption". This replaces the original "adopt when fence-free" direction.)*
- **Refuse = stdout notice, exit 0, no write.**
- **CRLF**: match with trailing `\r` stripped; emit the body's line ending.
- **Rejected**: fixing the heuristic fence parser (length-aware, indent-limited, asymmetric open/close). Tried across five review rounds in #757; each fix exposed a new breaking layout. Correct CommonMark fence handling is a full parser, and every gap means deleted user content.
- **Rejected**: keeping the protection only in skill prose. #757 added a Meta-sync guard only in `src/kit/skills/git-pr.md` Step 3d; the `_pipeline.md` PR Boundary Procedure calls `fab pr-sync` at apply-exit and hydrate without that guard. Fixing `Splice` in Go protects every caller.

## Why

**The problem.** `fab pr-sync` (`src/go/fab/cmd/fab/pr_sync.go`) reads the whole PR body via `gh pr view --json body`, splices a fresh `## Meta` block with `prmeta.Splice` (`src/go/fab/internal/prmeta/prmeta.go`, `Splice` ~line 156), and writes the whole body back with `gh pr edit --body-file -`. `Splice` today has three paths:

- (a) marker pair `<!-- fab pr-meta:start -->` … `<!-- fab pr-meta:end -->` → replace between (inclusive);
- (b) legacy bare `## Meta` (or a dangling start marker) → replace from that line to the next `## ` line or EOF;
- (c) no Meta → prepend.

To ignore markers/headings inside code examples it consults `fenceMask` (~line 256), a heuristic fence detector that disagrees with GitHub's CommonMark renderer. Misreads silently delete or duplicate human-written sections — now especially `## Evidence`, which #757 places right after Meta. The following were reproduced against the current code (throwaway test, since deleted):

1. **Four-backtick fence in the legacy Meta span containing a three-backtick line.** `fenceMask` ignores fence length → parity flips → span runs to EOF → `## Evidence` and everything after it deleted.
   Input (Go string literal) → output is only the rendered block:
   ~~~text
   "## Meta\nold\n\n````md\n```\n````\n\n## Evidence\nKEEP-ME\n"
   ~~~
2. **Closing fence followed by U+00A0.** `strings.TrimSpace` strips it, so fab treats the line as a closing fence (CommonMark does not: a closing fence may be followed only by spaces/tabs) → parity inverted.
   Input (Go string literal) → both `## Evidence` and `## Changes` deleted:
   ~~~text
   "## Meta\nold\n```\ncode\n``` \nstill code\n```\n\n## Evidence\nKEEP-ME\n\n## Changes\nKEEP-TOO\n"
   ~~~
3. **CRLF body.** `"## Meta\r" != "## Meta"` → legacy heading not recognized → a second Meta block is prepended and the old one kept (duplicate Meta), with LF lines mixed into a CRLF body. (Bodies edited in GitHub's web UI commonly come back CRLF.)
4. **Lone start marker plus bare `## Meta`.**
   - With a blank line between the marker and the heading, the span ends at the old heading → duplicate Meta.
   - With a lone start marker after the Meta section — `"## Meta\nold\n\n## Changes\nx\n\n<!-- fab pr-meta:start -->\n"` — the orphan marker survives → two start markers in the body.
5. **Start and end markers quoted inline (backticks) in separate places.** `fenceMask` knows only fenced blocks, not inline code → they pair as a real block → `## Evidence` between them deleted, the rendered block lands inside a broken inline code span, and the old Meta is kept.

None self-heal on a second sync (the damage is stable). Deletions are recoverable only through GitHub's PR-body edit history.

**Consequence of not fixing.** `fab pr-sync` runs unattended at every pipeline PR boundary (`src/kit/skills/_pipeline.md` § PR Boundary Procedure — apply-exit open step 4 ~line 99, review-pass/hydrate step 4 ~line 106) and at `/git-pr` Step 3d. Any of the layouts above silently destroys author content with no agent or human watching.

**Why this approach.** Exact-layout matching needs no parsing, so it cannot misjudge a layout: every failure mode becomes a skipped update ("Meta isn't refreshed, visibly") instead of deleted or duplicated content. This mirrors the rule #757 already adopted for its evidence block. The worst case moves from "silently deletes content" to "Meta block stays stale and the output says so".

## What Changes

### 1. `prmeta.Splice` — exact-layout matching, no fence parsing (`src/go/fab/internal/prmeta/prmeta.go`)

**Delete `fenceMask`** and every call to it (`findUnfenced`, the fenced-line skips in the heading scans, the dangling-start-marker absorption).

**Line model.** Split the body on `\n`; for matching, compare each line with one trailing `\r` stripped. Byte offsets / original lines are kept so every byte outside the replaced span is preserved exactly.

**Decision procedure** (in this order):

1. **Marker inventory.** Count every occurrence of the substring `<!-- fab pr-meta:start -->` and of `<!-- fab pr-meta:end -->` anywhere in the body (substring count, not line count — an inline-quoted marker inside backticks or prose counts).
2. **Markers present (either count ≥ 1)** → accept only the `Render` layout:
   - exactly one start occurrence and exactly one end occurrence;
   - each occurrence is a whole line (the line, `\r`-stripped, equals the marker exactly);
   - the start line comes before the end line;
   - the line immediately after the start line is exactly `## Meta` (`\r`-stripped).

   If all hold → replace from the start line through the end line inclusive with the rendered block. Anything else → **refuse** (duplicates, lone start, lone end, end before start, marker not on its own whole line, start not immediately followed by `## Meta`). No fence check is applied inside the marked span — it is fab-owned.
3. **Superseded by the 2026-12-06 scope decision.** A body with no markers but any Meta heading variant is now **refused**, never adopted, and the marked block must start the body with only blank lines before it. The original guarded-adoption rule below is kept for history.

   Original: **No markers, a bare `## Meta` line exists** (legacy pre-marker body) → adopt only when safe:
   - the span runs from the `## Meta` line through the line before the next line starting with `## ` (`\r`-stripped), or to EOF;
   - refuse if the span contains any fence-like line — a line whose left-trimmed (`\r`-stripped) text starts with ` ``` ` or `~~~`;
   - refuse if the body has more than one `## Meta` line (err toward refusing);
   - otherwise replace the span in place with the rendered block (same joining as today: `prefix + rendered + "\n\n" + rest`, using the body's line ending).
4. **No markers and no `## Meta`** → prepend as today (`rendered + EOL + EOL + body`; empty body → `rendered`).

Exact definition of "fence-like" and the uniqueness rule for `## Meta` are for apply to pin, erring toward refusing. A reasonable extension apply may adopt: treat a near-miss heading (a line that trims to `## Meta` but is not exactly `## Meta`, e.g. trailing spaces) as a refusal rather than letting it fall through to prepend (which would duplicate Meta).
<!-- assumed: near-miss `## Meta` headings refuse rather than prepend — follows the user's "err toward refusing" instruction; prepend would create a duplicate Meta -->

**Line endings (CRLF).** Determine the body's line ending (suggested: the first line terminator found in the body — `\r\n` → CRLF, otherwise LF; LF for a body with no terminator). When CRLF, convert the rendered block's `\n` to `\r\n` and use `\r\n` for the separators Splice inserts, so the body is not mixed. Every byte outside the replaced span stays as it was.
<!-- assumed: EOL detection by first line terminator — deterministic so idempotency holds; mixed-EOL bodies keep their other lines untouched -->

**Refusal signal.** `Splice`'s signature changes to signal refusal with a human-readable reason. Exact API shape is apply's call; candidates:

```go
// Option A: reason string, "" on success
func Splice(body, rendered string) (out string, refused string)

// Option B: sentinel error type carrying the reason
func Splice(body, rendered string) (string, error) // *RefusedError{Reason: "..."}
```

On refusal the returned body must be the unchanged input (or ignored by the caller) — never a partial splice.

**Suggested reason strings** (apply pins the final literals; each must be specific enough for a human to fix the body by hand):

- `duplicate pr-meta start marker` / `duplicate pr-meta end marker`
- `unpaired pr-meta start marker` / `unpaired pr-meta end marker`
- `pr-meta end marker precedes start marker`
- `pr-meta marker not on its own line`
- `pr-meta start marker not followed by ## Meta`
- `multiple ## Meta headings`
- `unmarked ## Meta section contains a code fence`

**Idempotency.** `Splice(Splice(b, r), r) == Splice(b, r)` on every accepted path (marked replace and prepend; legacy adoption was dropped on 2026-12-06), for both LF and CRLF bodies. The output of every accepted path is itself the accepted marked layout. A refused body stays refused (unchanged) on re-run.

Update the `Splice` doc comment and the `metaHeading` / marker-constant comments to the new contract (they currently describe fence-aware matching and dangling-marker absorption).

### 2. `fab pr-sync` — refused outcome (`src/go/fab/cmd/fab/pr_sync.go`)

- `syncPRBody` returns a third outcome (refused + reason) alongside applied / no-op. On refusal: **no write is called**.
- The cobra `RunE` prints a refusal notice on **stdout** and returns nil → **exit 0**. Exit 0 matters because `fab pr-sync` runs unattended at pipeline PR boundaries (`_pipeline.md` lines ~99 and ~106) and a refusal must not abort the run; the Meta block simply stays stale and the output says so.
- Suggested literal (apply pins it): `PR meta not refreshed — <reason>; body left unchanged`. Keep the `PR meta` prefix shared with the existing `PR meta refreshed` / `PR meta already current — no edit` outputs.
  <!-- assumed: refusal literal shape `PR meta not refreshed — <reason>; body left unchanged` — consistent with existing outputs; apply may adjust wording -->
- Update the command's `Long` help text (currently "splices the fresh block between the markers (adopting a pre-marker bare `## Meta` section in place)") to describe the accepted layouts and the refused outcome (stdout notice, exit 0, no edit).
- Existing non-zero exits are unchanged: no fab context, branch/change mismatch, detached HEAD, failed PR read, failed `gh pr edit`.

### 3. Tests (Constitution VII; code-review "Go changes ship tests")

`src/go/fab/internal/prmeta/prmeta_test.go`:

- **The five repro cases as regression fixtures** (inputs verbatim from § Why). New expected behavior:
  1. four-backtick legacy span → refused (fence-like line in the legacy span), body unchanged;
  2. U+00A0 closing fence → refused (fence-like line), body unchanged;
  3. CRLF legacy body (`"## Meta\r\nold\r\n\r\n## Evidence\r\nKEEP-ME\r\n"`-style) → originally adopted; refused since the 2026-12-06 scope decision. CRLF preservation is tested on the marked and prepend paths instead. Original expectation: adopted in place, exactly one Meta, output uses CRLF throughout (no bare `\n` line terminators), `## Evidence` preserved;
  4. lone start marker + bare `## Meta` (both sub-layouts) → refused, body unchanged;
  5. inline-quoted start and end markers in separate places → refused (marker not on its own line), body unchanged.
- **Refusal tests** for each refusal reason: duplicate start, duplicate end, lone start, lone end, end before start, start not followed by `## Meta`, marker not whole-line, multiple `## Meta` (no markers), fenced legacy span (``` and ~~~).
- **Happy paths still supported**: marked replace (prose byte-identical), prepend (legacy adopt dropped on 2026-12-06: unmarked `## Meta` bodies and content above the marked block now refuse), empty body.
- **CRLF**: marked replace on a CRLF body preserves CRLF and surrounding bytes; prepend on a CRLF body uses CRLF separators and a CRLF-converted block.
- **Idempotency** on every accepted path, LF and CRLF.
- **Existing fence-aware tests updated to the new spec (refuse rather than parse)** — not the implementation bent to old tests:
  - `fence-aware: a ## line inside a fence does not end the span` → now refused (fence in legacy span);
  - `fence-aware: a ## Meta inside a fence is not the section start` → now refused (multiple `## Meta` / fence);
  - `dangling start marker is absorbed, not doubled` → now refused (lone start marker);
  - `fence-aware paths stay idempotent` → replaced by refusal-is-stable / accepted-path idempotency;
  - `fence-aware: a fenced start-marker example does not pair with the real end marker` → now refused (duplicate start marker);
  - `fence-aware: a fenced end marker is not the span end` → now refused (duplicate end marker).

  This is a deliberate behavior change: a PR body that quotes the marker convention anywhere (fenced or inline) stops syncing, visibly, instead of being parsed.

`src/go/fab/cmd/fab/pr_sync_test.go` (`TestSyncPRBody`):

- refused body → refused outcome with reason, **write not called**, no error;
- existing no-op / applied / read-failure cases keep passing (the "stale body" case uses a stale marked block, since legacy adoption was dropped on 2026-12-06);
- a test of the stdout notice + exit 0 for the refused outcome (via the cobra command with stubbed `prBodyReader`/`prBodyWriter` if a fab-root fixture is practical, otherwise by testing the outcome→message mapping as a helper).

### 4. CLI reference (`src/kit/skills/_cli-fab-pr.md` § fab pr-sync)

Required by the constitution's CLI-reference rule. Rewrite paragraph 2 (currently: "A marked Meta block is replaced through its closing marker. An unmarked `## Meta` is replaced through the next `## ` heading or the end of the body. … on an unmarked body the end of that span can depend on fenced code …") to state:

- the single accepted marked layout (whole-line start marker immediately followed by `## Meta`, whole-line end marker, each exactly once, start before end) → replaced through the end marker;
- the legacy unmarked `## Meta` adoption rule (unique heading, span to next `## ` or EOF, refused if the span holds a fence-like line);
- prepend when neither exists;
- every other layout is refused: stdout notice (the literal), exit 0, no edit;
- CRLF bodies are matched and written back with CRLF.

Paragraph 3 gains the refused literal alongside `PR meta refreshed` / `PR meta already current — no edit`. Deployed kit content must restate rules, not cite `src/go/*` (Constitution V).

### 5. Sibling sweep — keep prose truthful

Known sites that describe the old fence-aware behavior or the `[i0gq]` gap:

- `src/kit/skills/git-pr.md` ~line 439: "This is conservative, because `fab pr-sync` judges the legacy span's end by fences." — now false; reword (the conservative region rule itself may stay). Step 3d's "If it exits non-zero, report the error and STOP. On a no-op, continue silently." should also say what to do on the refused outcome (exit 0, no edit) — suggested: print `  ⚠ meta   — skipped: <notice>` and continue. Whether to slim the Step 3d prose guard is optional and out of scope unless it becomes wrong.
  <!-- assumed: git-pr Step 3d surfaces a pr-sync refusal as a ⚠ meta line and continues — matches its existing ⚠ meta skip lines; small reversible prose edit -->
- `docs/memory/pipeline/execution-skills.md` ~line 91 (Meta guard bullet: "`fab pr-sync`'s own splice judges legacy span ends by fences, and its hardening is backlog `[i0gq]`") and ~line 676 (Design Decision "Rejected" line pointing at `[i0gq]`) — update at hydrate.
- `docs/memory/pipeline/schemas.md` § "`fab pr-sync` Subcommand and the Meta Splice Contract" (~lines 339–350): rewrite the three-shape contract (drop `fenceMask`, drop dangling-start absorption, add the refused outcome and CRLF), and add a Design Decision recording "Splice refuses rather than parses fences" with the rejected heuristic-parser alternative.
- `docs/specs/skills.md` ~line 1407 (git-pr 3d flow skeleton: "marker-delimited splice — refreshes a stale block, adopts a pre-marker bare ## Meta in place; no-op when current") — add the refused outcome if the skill flow changes.
- Grep again at apply for `fenceMask`, `fence-aware`, `dangling start marker`, `judges the legacy span`, `[i0gq]` across `docs/`, `src/kit/`, and `src/go/` comments.

### 6. PR evidence

CLI output changes → `just demo <name> --before` with a `docs/demos/<name>.demo` exercising the pr-sync refusal, **if feasible offline**. Known obstacles: the demo rig marks `gh` unavailable (`scripts/demo.sh` `UNAVAILABLE_CLIS=(claude codex rk wt gh tmux)`) and `fab pr-sync` also requires the checked-out branch to match the change folder. If not runnable in the rig, write `No evidence: <reason>` and cite the Go tests — ship decides.

### Out of scope

- Any CommonMark/fence parser (explicitly rejected).
- Evidence-block awareness inside `Splice` (the `git-pr.md` Step 3d guard keeps owning that; `prmeta` stays free of evidence concepts).
- Self-healing bodies already damaged by the old splice (duplicate Meta from the CRLF bug, orphan markers) — the new code refuses or leaves them untouched; a human fixes them by hand.
- Migration: none needed (no stored user data is restructured).

## Affected Memory

- `pipeline/schemas`: (modify) § "`fab pr-sync` Subcommand and the Meta Splice Contract" — new exact-layout splice contract (single accepted marker layout, top-of-body marked replace, no legacy adoption (refused), prepend, refused outcome with stdout notice + exit 0 + no write, CRLF preservation, idempotency); remove `fenceMask` and dangling-start-marker absorption; add a Design Decision "Meta splice refuses rather than parses fences".
- `pipeline/execution-skills`: (modify) the `/git-pr` Step 3d Meta-guard bullet and the "PR Body Scans Use Exact Markers, Never Fence Parsing" decision — drop the `[i0gq]` pointer and the "judges legacy span ends by fences" claim; record how Step 3d handles a pr-sync refusal.

## Impact

- **Go code**: `src/go/fab/internal/prmeta/prmeta.go` (`Splice` rewrite, `fenceMask` deleted, doc comments); `src/go/fab/cmd/fab/pr_sync.go` (`syncPRBody` third outcome, `RunE` refusal print, `Long` help text).
- **Go tests**: `src/go/fab/internal/prmeta/prmeta_test.go` (`TestSplice` rewrite/extension), `src/go/fab/cmd/fab/pr_sync_test.go` (`TestSyncPRBody` + refusal output).
- **Kit content**: `src/kit/skills/_cli-fab-pr.md` § fab pr-sync (required); `src/kit/skills/git-pr.md` Step 3d (~line 439 claim, refusal handling).
- **Callers affected (behavior only, no prose change needed unless wrong)**: `src/kit/skills/_pipeline.md` § PR Boundary Procedure (apply-exit and hydrate/review-pass `fab pr-sync`) — a refusal now exits 0 so the run continues.
- **Docs**: `docs/memory/pipeline/schemas.md`, `docs/memory/pipeline/execution-skills.md` (hydrate); `docs/specs/skills.md` git-pr 3d skeleton if the flow changes.
- **Backlog**: `[i0gq]` is marked done by `/fab-archive` (exact-ID match).
- **Compatibility**: PR bodies that quote the marker convention in examples, or that hold a fenced block inside a legacy unmarked Meta section, stop being synced (visible notice) — intended.

## Open Questions

- Final refusal stdout literal and reason strings (suggested above; apply pins them and the CLI reference records the literal).
- `Splice` API shape for the refusal signal (reason string vs. typed error) — apply's call.
- Whether the `just demo` rig can exercise `fab pr-sync` offline (it marks `gh` unavailable and pr-sync enforces branch↔change match) — ship decides between a demo and `No evidence:`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Delete `fenceMask`; no fence parsing of any kind in `Splice` | Discussed — user approved "go ahead"; heuristic parser rejected after five #757 review rounds | S:95 R:80 A:90 D:95 |
| 2 | Certain | Accept only the `Render` marker layout (whole-line start immediately followed by `## Meta`, whole-line end, each exactly once, start before end); every other marker layout refuses | Discussed — user-approved direction, stated verbatim in the backlog item and conversation | S:95 R:75 A:90 D:90 |
| 3 | Certain | Refusal = stdout notice, exit 0, no write | Discussed — exit 0 required so unattended `_pipeline.md` PR boundaries are not aborted | S:95 R:80 A:90 D:95 |
| 4 | Certain | Legacy unmarked `## Meta` is refused, never adopted, and the marked block must start the body (only blank lines before it) | User scope decision 2026-12-06 ("require top-of-body, drop legacy adoption"), replacing the original guarded-adoption direction | S:90 R:75 A:85 D:85 |
| 5 | Certain | No Meta and no markers → prepend as today | Discussed — unchanged behavior | S:90 R:90 A:95 D:95 |
| 6 | Certain | CRLF: match lines with trailing `\r` stripped; rendered block and inserted separators use the body's line ending | Discussed — fixes repro case 3 without mixing line endings | S:90 R:80 A:85 D:80 |
| 7 | Certain | Idempotency holds on every accepted path (LF and CRLF); refused bodies stay unchanged on re-run | Discussed + Constitution III | S:90 R:85 A:95 D:95 |
| 8 | Certain | Tests: five repro cases as regression fixtures, refusal tests, CRLF, idempotency, happy paths; fence-aware tests rewritten to the refuse spec; `syncPRBody` refusal (no write, exit 0) tested | Constitution VII + code-review "Go changes ship tests"; discussed | S:90 R:85 A:95 D:90 |
| 9 | Certain | Update `_cli-fab-pr.md` § fab pr-sync with the refused outcome, its literal, and the new replace-span description | Constitution CLI-reference rule (`_cli-fab-pr.md` owns `fab pr-sync`) | S:90 R:90 A:95 D:95 |
| 10 | Certain | No migration | No stored user data restructured | S:85 R:90 A:95 D:95 |
| 11 | Confident | Marker occurrences are counted as substrings anywhere in the body, so inline-quoted or prose-embedded markers make the layout refuse | Follows from "each marker exactly once" + "not on its own whole line → refuse"; fixes repro case 5 | S:80 R:75 A:80 D:70 |
| 12 | Confident | Existing tests asserting fenced-marker pairing / dangling-start absorption become refusal tests (deliberate behavior change) | Constitution VII — tests follow the new spec; user said update tests, not bend implementation | S:85 R:80 A:85 D:80 |
| 13 | Confident | `Splice` signature gains a refusal signal (reason string or typed error); `syncPRBody` gets a third (refused) outcome | Discussed — exact API shape left to apply | S:80 R:85 A:80 D:65 |
| 14 | Confident | More than one bare `## Meta` line with no markers → refuse | User: "whether `## Meta` must be unique … err toward refusing" | S:70 R:80 A:75 D:70 |
| 15 | Confident | "Fence-like" = a line whose left-trimmed, `\r`-stripped text starts with ` ``` ` or `~~~` | Given in the conversation; apply may tighten toward refusing | S:75 R:85 A:80 D:70 |
| 16 | Confident | No fence check inside an accepted marked span (fab-owned region) | Decided direction lists only marker-layout conditions for the marked path; content outside markers is byte-preserved | S:65 R:80 A:75 D:65 |
| 17 | Confident | Sibling sweep updates `git-pr.md` ~line 439, `execution-skills.md` Meta-guard + decision, `schemas.md` splice contract, `docs/specs/skills.md` git-pr 3d skeleton if flow changes | Discussed — "keep them truthful"; sites located by grep | S:80 R:85 A:85 D:80 |
| 18 | Confident | Evidence-block awareness stays out of `Splice`; self-healing of already-damaged bodies is out of scope | Discussed scope: protection comes from refusing, prmeta stays evidence-agnostic | S:65 R:80 A:70 D:65 |
| 19 | Confident | PR evidence: attempt `just demo … --before` only if the rig can run pr-sync offline (it marks `gh` unavailable); else `No evidence:` + Go tests | Discussed — "let ship decide"; rig constraint verified in `scripts/demo.sh` | S:75 R:90 A:75 D:70 |
| 20 | Tentative | Refusal literal `PR meta not refreshed — <reason>; body left unchanged` with specific per-cause reasons | Consistent with existing `PR meta …` outputs; wording left to apply | S:50 R:90 A:60 D:45 |
| 21 | Tentative | Body EOL chosen by the first line terminator found (`\r\n` → CRLF, else LF) | Deterministic, keeps idempotency; mixed-EOL policy not discussed | S:45 R:85 A:60 D:45 |
| 22 | Tentative | A near-miss heading (trims to `## Meta` but not exact) refuses instead of falling through to prepend | "Err toward refusing"; prepend would duplicate Meta; not explicitly discussed | S:40 R:85 A:60 D:45 |
| 23 | Tentative | A stray bare `## Meta` outside an accepted marker pair is ignored (marked path replaces the pair only) | Not discussed; refusing would block bodies with fenced Meta examples; no content is deleted either way | S:35 R:85 A:55 D:40 |
| 24 | Tentative | `git-pr.md` Step 3d prints `  ⚠ meta   — skipped: <notice>` and continues on a pr-sync refusal | Matches existing ⚠ meta skip lines; Step 3d currently only handles non-zero / no-op / edited | S:45 R:90 A:60 D:50 |

24 assumptions (10 certain, 9 confident, 5 tentative, 0 unresolved).
