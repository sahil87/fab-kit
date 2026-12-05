# Plan: Evidence-Aware PR Workflow

**Change**: 261205-1556-evidence-aware-pr-workflow
**Intake**: `intake.md`

## Requirements

### git-pr: Evidence Step

#### R1: Step 3b-bis produces evidence on every PR-ending path
`src/kit/skills/git-pr.md` SHALL define a **Step 3b-bis: Produce Evidence** between Step 3b (Push) and Step 3c (Create PR). It SHALL run when 3c creates a PR, and on any OPEN PR (including the "already shipped" path) unless the body carries a fab block that is current for HEAD's code or carries author-written evidence. The step SHALL never commit, never author demo input files, and never prompt.

- **GIVEN** a branch with no PR and an observable change
- **WHEN** `/git-pr` runs
- **THEN** Step 3b-bis produces the evidence before Step 3c, and the creation body includes it
- **AND** on an OPEN PR whose fab evidence block is current for HEAD's code, the step leaves the block untouched

#### R2: Evidence decision ladder
Step 3b-bis SHALL compute `merge_base` against `$base_branch` (`refs/remotes/origin/$base_branch`, falling back to the local branch), inspect `git diff --name-only "$merge_base"..HEAD`, and take the first matching rung:
Rungs 3–5 SHALL resolve **per changed observable surface**: one covering demo never satisfies an uncovered surface. When no merge base or diff can be computed, the block SHALL carry only an incomplete-evidence line, and the step SHALL NOT classify the change. For an existing OPEN PR, the evidence base SHALL be the PR's `baseRefName`.

1. host mapping in `fab/project/context.md` / `fab/project/constitution.md` (may tighten, never loosen)
2. no observable effect → `No evidence:` + `Validation:`
3. unrecordable host surface → `No evidence:` naming the surface + `Validation:`
4. recipe present (`command -v just` and `just --show demo`) → run `just demo <name> --before "$merge_base"` per selected demo, paste the printed block verbatim, and collect the media its attach line names into `{MEDIA}` (never executing that line; see R7)
5. no recipe or no covering demo → hand-run on an isolated rig when feasible, else write an incomplete-evidence line

- **GIVEN** a host repo exposing `just demo` whose mapping names demo `status` for the changed surface
- **WHEN** Step 3b-bis runs
- **THEN** it runs `just demo status --before <merge-base SHA>` and pastes stdout's Markdown block verbatim
- **GIVEN** a docs-only diff
- **WHEN** Step 3b-bis runs
- **THEN** the block carries `No evidence: <reason>` and a `Validation:` line

#### R3: The standard's operative rules are restated, with no fab-kit-only citations
`git-pr.md` SHALL restate the operative pr-evidence rules itself: the definition of observable, Before and After labeling and same-scenario comparison, bug-fix and feature framing, medium choice, the isolated rig and no-secrets rule, attachments rather than commits, incomplete evidence, `No evidence:` as the single escape label, and the transcript shape. It SHALL name the standard in prose only. No deployed file SHALL cite `docs/memory/*`, `docs/specs/*`, `docs/demos/`, `scripts/demo.sh`, or any other fab-kit-only path.

- **GIVEN** the deployed `git-pr.md` in a host repo without fab-kit's docs
- **WHEN** an agent follows Step 3b-bis
- **THEN** every rule it needs is in the skill, and no pointer dangles

#### R4: Hand-run fallback is isolated and honest
The hand-run rung SHALL use a temporary `HOME`, fake executables for external CLIs, and a detached temporary worktree at `$merge_base` for Before (removed afterward). It SHALL run the same commands for Before and After and record each command, its stdout, a `[stderr]` section when present, and `[exit N]`. When the host has no recipe, it SHALL add a note that `just demo` is not yet available. A hand run is **feasible** when the host's `fab/project/context.md` names a build or run path, or the repo has an obvious one, and the behavior needs no external service the rig cannot fake. Otherwise it SHALL write an incomplete-evidence line naming the missing evidence.

- **GIVEN** a repo with no `just demo` and a CLI output change buildable with an obvious command
- **WHEN** Step 3b-bis runs
- **THEN** it produces Before and After transcripts by hand plus the not-yet-available note
- **GIVEN** a UI change the agent cannot capture
- **WHEN** Step 3b-bis runs
- **THEN** the block carries `**Incomplete evidence:** …` naming the missing After/Before, never a passing claim

#### R5: Marker-delimited evidence block, body order, and upsert
The evidence SHALL live in a block delimited by `<!-- fab evidence:start -->` and `<!-- fab evidence:end -->` with a `## Evidence` heading. In the creation body (3c) it follows `## Changes`, and the `✓ body` print gains an `evidence` token. On an existing OPEN PR, the step reads the body as described below:
Decisions SHALL be **marker-first**. A fab block counts before author evidence, on the initial body and again on the freshly re-read body at upsert. Scanning SHALL never reason about Markdown fences. Marker lines match exactly. More than one start or end marker, or an end marker before its start, makes the evidence markers ambiguous, and the step skips with a ⚠ print. Author-evidence signals count anywhere outside the fab block, including inside code blocks. Bodies SHALL be read losslessly with `gh pr view --json body --template '{{.body}}'`. The block SHALL record `<!-- fab evidence:head <head-sha> base <base-sha> -->`. It is current, and is skipped on both the initial and the re-read body, when `<base-sha>` equals the current merge base and `git diff --quiet <head-sha> HEAD -- . ':(exclude)fab/changes'` succeeds. Otherwise it is refreshed. The creation body SHALL be passed with `--body-file`. On an adopted PR with author evidence, only the evidence edit is skipped. **Meta-sync guard.** Before `fab pr-sync`, the step SHALL look for exactly one whole-line pr-meta start marker followed by exactly one whole-line end marker, without reasoning about fences. The **Meta region** is that pair's span when one exists. Otherwise it runs from the first `## Meta` line or lone start marker to the end of the body. When author evidence or any `<!-- fab evidence:` line lies inside the region, the sync SHALL be skipped with a ⚠ print. Otherwise the existing Meta sync runs. Fab evidence markers SHALL be ambiguous when either appears more than once, the end comes first, only one is present, or the fab block contains a pr-meta marker line. Ambiguity is checked on both the initial read and the 3d re-read, and an ambiguous body is never written by any writer, including the Meta sync. Step 3d SHALL re-read the body losslessly on entry and base its Meta decision on that read, and it SHALL re-read again before the evidence upsert.

When the merge base is unavailable, the head line SHALL record `base none`, and such a block is never current.
- With a current fab block, it writes nothing.
- With a stale fab block, it replaces the span between the markers, inclusive.
- With no markers but **author-provided evidence** present (a `## Evidence` heading, labeled `Before`/`After` sections, or a line starting `No evidence:`), it skips production and prints `existing (author-provided)`.
- Otherwise, it appends the block.

The step writes the body via `gh pr edit --body-file` from a scratch temp file, and every other byte stays intact.

- **GIVEN** an adopted PR whose author already wrote Before/After sections
- **WHEN** `/git-pr` ships it
- **THEN** no demo runs and no evidence edit is made, and the author's evidence survives byte-for-byte. The Meta sync either splices only a single marked block or is skipped by the guard on a legacy body

#### R6: Validation line reports only what ran
The `Validation:` line SHALL report only what actually ran. With `{has_fab}`, that is the recorded review outcome and the tests or commands recorded in `plan.md` `## Acceptance`. Without `{has_fab}`, it is the commands run this session. If nothing ran, it is `Validation: none recorded`.

- **GIVEN** a standalone `/git-pr` with no recorded validation
- **WHEN** a `No evidence:` block is written
- **THEN** it says `Validation: none recorded`

#### R7: Failure policy and print literals
Evidence production failures SHALL NOT stop the ship. They become incomplete-evidence lines plus a `⚠ evidence — incomplete: …` print. A failed `gh pr edit --body-file` on an existing PR SHALL STOP, as a 3d `fab pr-sync` failure does. A failed attach SHALL warn and continue. The skill SHALL define the print literals `✓ evidence — just demo …`, `✓ evidence — by hand (before + after)`, `✓ evidence — No evidence: <reason>`, `✓ evidence — existing (author-provided)`, `⚠ evidence — incomplete: <missing>`, and `✓ attach — <N> file(s)`. The `## Rules` section SHALL state this exception to fail-fast.
The step SHALL never execute a command line taken from recipe output. It SHALL collect `{MEDIA}` from the recipe's attach line (paths validated as regular image or video files under `.demo/`) and from hand captures. It SHALL upload them once, with literal `--attach` arguments, after the evidence block is in the body.

- **GIVEN** a merge base that fails to build
- **WHEN** the recipe reports Before was not produced
- **THEN** ship continues, and the body keeps the recipe's not-produced line

#### R8: Frontmatter
`git-pr.md`'s `allowed-tools` SHALL include `Bash(just:*)`, and its description SHALL mention Before/After evidence.

- **GIVEN** the skill frontmatter
- **WHEN** read
- **THEN** `allowed-tools` is `Bash(git:*), Bash(fab:*), Bash(gh:*), Bash(just:*)`

### Pipeline: PR Boundary Procedure

#### R9: Apply-exit open omits evidence and ship owns it
`src/kit/skills/_pipeline.md` § PR Boundary Procedure SHALL create the apply-exit draft PR per `git-pr.md` Step 3c **without** the evidence block and without running Step 3b-bis. Its Rules SHALL state that evidence is ship-time only, as a pointer to `git-pr.md` Step 3b-bis rather than a restatement. Review-pass and hydrate boundaries never run demos.

- **GIVEN** a `/fab-fff` run reaching apply exit
- **WHEN** the apply-exit open creates the draft PR
- **THEN** the body has Meta, Summary, and Changes but no evidence block, and `/git-pr` at ship adds it

### Sweep: Siblings, Specs

#### R10: Twin and sibling sweep
`fab-ff.md` and `fab-fff.md` SHALL stay pointer-only, with mirrored wording if either changes. `fab-adopt.md` Step 5, which enumerates `git-pr.md` Steps 3c and 3d, SHALL add Step 3b-bis. `_cli-fab-pr.md` and `fab-continue.md` pointers SHALL still resolve, and `_cli-fab-pr.md` § fab pr-sync SHALL note that the evidence block is maintained by `git-pr.md` Step 3b-bis.

- **GIVEN** the sweep class
- **WHEN** grepped for `Step 3c` / `Step 3d` pointers
- **THEN** each pointer resolves, and evidence is mentioned only as a pointer to Step 3b-bis

#### R11: Specs reflect the evidence step
`docs/specs/skills.md` SHALL update:
- The `/git-pr` section: Purpose, Behavior, Key properties, Example, Flow (a `3b-bis Evidence` node), and Tools (`just`).
- The `_pipeline` partial flow skeleton: the apply-exit open omits evidence.
- The `/fab-ff` and `/fab-fff` sections: mirrored wording that evidence lands at ship.

- **GIVEN** `docs/specs/skills.md`
- **WHEN** read after the change
- **THEN** the `/git-pr` Flow shows Step 3b-bis and the fab-ff/fab-fff sections agree

### Non-Goals

- No Go or CLI change. Hardening `fab pr-sync`/`prmeta.Splice` against hand-written markers, fences and CRLF was tried here (a former R12) and split into backlog item `[i0gq]` by the user's decision after five review rounds. This change leaves `prmeta.go` unchanged.
- No change to plan generation (`_generation.md`) to author demo inputs. The user rejected this at intake.
- No `src/kit/scaffold/` context.md evidence section. This is a follow-up.
- No migration. No user data is restructured.

### Design Decisions

#### Evidence produced at ship only
**Decision**: `/git-pr` Step 3b-bis produces evidence. The apply-exit open omits the block.
**Why**: The draft PR opens before review, so rework can change behavior after apply exit. Ship runs on the final code.
**Rejected**: Producing evidence at both apply exit and ship. That runs the demos twice, and the apply-exit copy can go stale.
*Introduced by*: 261205-1556-evidence-aware-pr-workflow

#### Agent-side evidence with a fab-owned marker block
**Decision**: The skill owns demo selection, recipe runs, and the hand-run fallback, and it writes a `<!-- fab evidence:start/end -->` block that it upserts with `gh pr edit --body-file`.
**Why**: Deciding whether a change is observable and choosing a demo need judgment. The recipe already renders the Markdown. The markers mirror `fab pr-meta`, so re-runs replace only fab's block.
**Rejected**: A `fab pr-evidence` Go command. Little of the work is deterministic, and it would add a CLI surface.
*Introduced by*: 261205-1556-evidence-aware-pr-workflow

#### Evidence scan matches exact markers only
**Decision**: `/git-pr` finds its evidence block by exactly one whole-line start/end marker pair and never reasons about Markdown fences. Duplicate, unpaired or misordered markers skip with a warning. Author-evidence labels count anywhere outside the block. The Meta guard skips `fab pr-sync` on any legacy (pairless) body that holds evidence.
**Why**: Fence heuristics kept misjudging some layout. Exact markers need no parsing, and every failure mode is a skipped update, never deleted or duplicated content.
**Rejected**: Fence-aware scanning, and fixing `prmeta.Splice`'s fence handling in this change. That fix is split into backlog `[i0gq]`.
*Introduced by*: 261205-1556-evidence-aware-pr-workflow

#### Uncovered observable change: hand-run, else name the gap
**Decision**: When no committed demo covers an observable change, `/git-pr` hand-runs Before and After on an isolated rig when feasible, and otherwise writes an incomplete-evidence line. It never authors demo inputs.
**Why**: This stays within the no-prompt contract and reports only evidence that was produced.
**Rejected**: Having apply author demo inputs, which widens scope into plan generation. Naming the gap only, which skips evidence an agent could produce.
*Introduced by*: 261205-1556-evidence-aware-pr-workflow

## Tasks

### Phase 2: Core Implementation

- [x] T001 Add `## Step 3b-bis: Produce Evidence` to `src/kit/skills/git-pr.md`: when-it-runs table, merge-base computation, decision ladder, recipe invocation and attach handling, hand-run rig and feasibility rule, restated operative rules and transcript shape, evidence block format, `No evidence:`/incomplete forms, validation-line source, failure policy, and print literals; update frontmatter `allowed-tools` + description, `## Contents` if needed, and `## Rules` fail-fast exception <!-- R1 R2 R3 R4 R6 R7 R8 --> <!-- rework: cycle 1 — attach-line injection, empty merge base, marker-first/fenced/lossless upsert, per-surface coverage, media upload once, HEAD-keyed staleness, PR baseRefName, disposable After worktree; cycle 2 — base in freshness line, separate diff-failure message; cycle 3 — author-evidence row defers to the Meta guard, `base none` head line -->
- [x] T002 Wire Step 3b-bis into `src/kit/skills/git-pr.md` Step 3 ("already shipped" path), Step 3c (body order + `✓ body` evidence token + attach after create), and Step 3d (upsert via markers / author-evidence skip / append, `gh pr edit --body-file`, STOP on write failure) <!-- R1 R5 R7 --> <!-- rework: cycle 1 — --body-file at create, marker-first re-read in 3d, single media upload after the block lands; cycle 2 — freshness re-check on re-read, legacy-Meta guard, single upload owner on --fill; cycle 3 (revise requirements) — Meta guard on the exact pr-sync replace span incl. dangling start marker and fab evidence markers; final (user: option 1) — Go reverted and split to [i0gq], fence-free Meta guard (pairless legacy body + evidence → skip), ambiguous evidence markers incl. unpaired → skip; scope re-review 6 — guard covers evidence inside a marked Meta block (Meta region); scope re-review 7 — evidence block holding a pr-meta marker is ambiguous (no split on stale replace); scope re-review 8 — ambiguous evidence markers also block the Meta sync; scope re-review 9 — fresh read at 3d entry, distinct ambiguity warning -->

### Phase 3: Integration & Edge Cases

- [x] T003 Update `src/kit/skills/_pipeline.md` § PR Boundary Procedure: apply-exit open step 3 omits the evidence block and Step 3b-bis; add the ship-time-only Rules bullet pointing at `git-pr.md` Step 3b-bis <!-- R9 -->
- [x] T004 Sweep siblings: `src/kit/skills/fab-adopt.md` Step 5 adds Step 3b-bis; `src/kit/skills/_cli-fab-pr.md` § fab pr-sync notes the evidence block is maintained by `git-pr.md` Step 3b-bis; verify `fab-ff.md`, `fab-fff.md`, `fab-continue.md` stay truthful pointers (mirror any wording change across the twins) <!-- R10 --> <!-- rework: cycle 3 — `_cli-fab-pr.md` § fab pr-sync now owns the exact replace-span definition (fences, dangling start marker); git-pr's Meta guard points at it; final — pr-sync text restored to main's behavior plus the at-risk note, git-pr guard no longer computes the span -->

### Phase 4: Polish

- [x] T005 Update `docs/specs/skills.md`: `/git-pr` section (Purpose, Behavior, Key properties, Example, Flow `3b-bis Evidence` node, Tools `just`), `_pipeline` partial flow skeleton (apply-exit open omits evidence), and mirrored `/fab-ff` / `/fab-fff` wording that evidence lands at ship <!-- R11 --> <!-- rework: cycle 1 — Flow skip wording, adopt ship lines; cycle 2 — behavior item 5 attach wording; cycle 3 — Key properties freshness wording, 3d Meta guard in Flow; final — ambiguous-marker skip and fence-free guard in Flow/Behavior -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `git-pr.md` has Step 3b-bis between 3b and 3c with the run/skip conditions for create, OPEN+pushed, already-shipped, and author-provided paths
  - The initial lookup checks marker counts and ordering before author evidence. It recognizes both author signals and a current Fab block after the list example from the previous review.
- [x] A-002 R2: The decision ladder lists the five rungs in order, with the explicit `just demo <name> --before "$merge_base"` invocation and verbatim paste
  - The explicit merge-base argument and verbatim recipe block are specified. The Bash snippet distinguished a valid base, a missing ref, and a forced diff failure. The latter two follow separate incomplete-evidence paths.
- [x] A-003 R3: The operative rules are restated in `git-pr.md`, the standard is named in prose only, and no `src/kit/**` file cites a fab-kit-only path (the Go guard test passes)
  - Each changed surface now takes its own recipe, hand-run, uncapturable, or incomplete path. Both Go portability tests passed.
- [x] A-004 R4: The hand-run rung defines the isolated rig, the merge-base worktree, the transcript shape, the not-yet-available note, and the feasibility rule
  - Before and After use separate disposable worktrees at the merge base and HEAD. The temporary HOME, transcript fields, cleanup, feasibility rule, and availability note are present.
- [x] A-005 R5: The evidence block markers, body order, and upsert rules (replace / author-skip / append via `--body-file`) are specified
  - In the mock GitHub walkthrough, an author edited the body during the demo so Evidence enclosed Meta and its Before/After notes. Step 3d’s entry read detected the ambiguity, the later evidence read dropped pending media, and the author’s body survived byte-for-byte with zero writes. An overlap introduced only before the later read also suppressed the evidence edit. With disjoint blocks, stale evidence refreshed once and current evidence required no edit.
- [x] A-006 R6: The Validation line source rules, including `none recorded`, are specified
  - Step 3b-bis selects recorded Fab review and acceptance commands, session commands for standalone use, or `Validation: none recorded`.
- [x] A-007 R7: The failure policy and all six print literals are specified, and `## Rules` states the exception
  - Step 3b-bis distinguishes missing-base and diff failures. A current block on the final read drops pending media, and Step 3d is the sole upload owner after `--fill`.
- [x] A-008 R8: `allowed-tools` includes `Bash(just:*)` and the description mentions evidence
  - The frontmatter names Before/After evidence and includes `Bash(just:*)`.
- [x] A-009 R9: The `_pipeline.md` apply-exit open omits evidence, and the Rules bullet points at Step 3b-bis
  - Apply-exit step 3 skips 3b-bis. Review and hydrate sync only Meta, and the boundary Rules point to the ship step.
- [x] A-010 R10: fab-adopt Step 5 names Step 3b-bis, `_cli-fab-pr.md` pr-sync notes the evidence block, and the twins stay consistent pointers
  - The adopt and pr-sync references resolve. Both fast-forward drivers delegate the boundary and ship behavior.
- [x] A-011 R11: `docs/specs/skills.md` `/git-pr`, `_pipeline` skeleton, and `/fab-ff`/`/fab-fff` sections reflect the change consistently
  - The /git-pr Flow and Step 3d both use a fresh lossless read for the Meta decision and a separate read before evidence replacement. Duplicate evidence markers below Meta and author notes inside Meta select distinct skip warnings.


### Scenario Coverage

- [x] A-012 R5: A walk-through of an adopted PR with author-written Before/After shows no demo run and no evidence edit. The Meta sync preserves the author's evidence byte-for-byte
  - Before/After notes placed immediately above the closing marker of real `fab pr-meta` output selected the author-evidence skip and the Meta warning. The mock writer received zero edits and the body stayed byte-identical. With the same notes below a stale Meta block, the sync refreshed Meta and kept the notes byte-for-byte.
- [x] A-013 R7: A walk-through of a base-build failure shows ship continuing, with the recipe's not-produced text preserved
  - `TestDemoBeforeBuildFailure` passed. Its recipe fixture exits 0, names the missing Before and prints After. Step 3b-bis retains that text and continues.

### Edge Cases & Error Handling

- [x] A-014 R2: The already-shipped path with a fab block present does no re-run (idempotent), and with no block it produces and appends one
  - The marker-first walkthrough recognizes a current Fab block after the list item on both reads. A body with neither markers nor author evidence selects production and append.
- [x] A-015 R7: A body-write failure STOPs with ship left active, and an attach failure warns and continues
  - Step 3d stops on a failed body edit before Step 4b can finish ship. A failed upload warns and continues.

### Code Quality

- [x] A-016 Pattern consistency: The new step follows git-pr's step-suffix naming (`3a-bis`), its print-literal style, and fenced bash blocks
  - The 3b-bis heading, outcome literals, and fenced Bash examples follow the surrounding patterns.
- [x] A-017 No unnecessary duplication: The evidence rules are stated once (in `git-pr.md`), and the other kit files point at Step 3b-bis
  - The evidence procedure has one deployed owner in `git-pr.md`.
- [x] A-018 Owner-or-pointer: No deployed file both restates the evidence rules and points at their owner
  - The boundary, adopt, and CLI reference describe their own actions and point to the evidence owner.
- [x] A-019 Sibling sweep: fab-ff ↔ fab-fff, `_pipeline`/`_cli-fab-pr`, `skills.md`, and the pipeline memory files are swept with no stale claims (grep for `meta + summary + changes`, `Step 3c`)
  - The CLI reference again lists the two outcomes of the base implementation. The /git-pr spec and deployed skill both warn and skip ambiguous evidence markers. The twin drivers still delegate to the shared boundary procedure, and apply-exit creation omits evidence.
- [x] A-020 Deployed citations: No `src/kit/**` file cites `docs/memory`, `docs/specs`, `docs/demos`, or `scripts/demo.sh` (Constitution V)
  - `go -C src/go/fab-kit test -count=1 ./cmd/fab -run '^(TestKitContentCitesNoRepoLocalPaths|TestKitPortabilityMatcher)$'` passed. A separate search found no `docs/demos/` or `scripts/demo.sh` citations in `src/kit/`.

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Hand-run feasibility = host-named or obvious build/run path and no unfakeable external service | Intake row 14; concrete enough for an autonomous agent, tunable later | S:60 R:85 A:70 D:60 |
| 2 | Confident | Upsert appends the block at body end when no markers or author evidence exist | Keeps Meta/Summary/Changes bytes intact; the creation path places it after Changes, so appending matches | S:65 R:90 A:80 D:70 |
| 3 | Confident | Verification (Go guard test, grep for fab-kit paths) lives in Acceptance, not as a task | No Go change; review runs the guard | S:70 R:90 A:85 D:75 |

3 assumptions (0 certain, 3 confident, 0 tentative).
