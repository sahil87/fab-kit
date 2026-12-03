# Intake: Teach /internal-skill-optimize the Audit's Signals

**Change**: 261203-50s1-skill-optimize-audit-signals
**Created**: 2026-12-03

## Origin

> Execute step O1 (Teach `/internal-skill-optimize` the signals this audit used) of the plan at
> /home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole
> plan first (Decisions and Rules bind you), then implement only the O1 Brief.

One-shot `/fab-new`, no prior conversation. The source is step **O1** of the skill-optimization
plan (`fab/plans/sahil/26-12-03-skill-optimization.md`, written 2026-12-03 after an audit of all 39
files in `src/kit/skills/`). The plan's O1 Brief, verbatim:

> Add four signals to `src/kit/skills/internal-skill-optimize.md`, each with a one-line test:
> the same rule repeated within one file; Key Properties tables whose rows restate the body; dangling
> pointers (a "§ X" target that does not say what is claimed); unreachable version-skew fallbacks
> (deployed skills are never newer than the pinned binary). Also make the cross-skill comparison
> available outside batch mode. State its own "content pass skips partials" rule once (it is
> repeated ~6 times). Non-goal: running it over the corpus (S* do that).

Plan facts that bind this change:

- O1 depends on nothing and may run in parallel with anything. S1–S4 (the prose sweeps) depend on
  it: each sweep runs `/internal-skill-optimize` on its slice of files, so the skill must already
  know these signals.
- Plan Rule 5: edit `src/kit/skills/`, never `.claude/skills/` or `.agents/skills/`; sweep the
  skill's memory file and the aggregate specs up front.
- Plan Decision "Owner-or-pointer holds": every rule keeps exactly one owner; everything else
  points at it.
- Plan Decision "Deployed content cites no fab-kit-only path" (Constitution V): no `src/go/*`,
  `docs/memory/*`, `docs/specs/*`, `docs/site/*` citation in `src/kit/**`.
- Merge mode is `cherry-pick-ladder`: a PR is created; the user merges after review.

## Why

1. **Problem.** The 2026-12-03 audit found four kinds of prose defect across the skill corpus that
   `/internal-skill-optimize` cannot see today, because its content signals only look for
   re-explanation of partial-defined concepts, narration, and verbose examples:
   - one rule stated several times inside one file (`fab-continue.md` states "post-intake stages
     are dispatched" at eight places; `_cli-fab-pane.md` states the restart-alias guard five times);
   - `## Key Properties` tables whose rows repeat the body (22 files carry one);
   - pointers whose target section does not say what the pointer claims (`_preamble.md` sends
     readers to `_cli-fab.md` § fab score for the seven change-type names, which that section does
     not list);
   - fallbacks for a `fab` binary older than the skill (`docs-reorg-memory.md`,
     `docs-distill-memory.md` "Older-binary fallback"), which can never run.

   Two further gaps are in the skill itself: the cross-skill (twin) comparison exists only in
   batch mode, so a sweep over a named slice of files cannot ask for it; and the skill states its
   own "content pass skips partials" rule about six times, which is the very defect the first new
   signal reports.
2. **Consequence of not doing it.** S1–S4 would have to carry these checks as ad-hoc instructions
   in each sweep's brief, and the next time the corpus drifts nothing would report it.
3. **Why this approach.** The signals belong in the one skill whose job is finding prose bloat, so
   later runs repeat the audit without the audit's authors. Each signal gets a one-line test so the
   check is mechanical, not a matter of taste.

## What Changes

All skill edits are to `src/kit/skills/internal-skill-optimize.md` (118 lines at baseline). One
spec section changes with it.

### 1. Four new content signals

Add four rows to the **Content signals** table in `## Analysis (per skill)`. Each row carries its
test inline. Proposed wording (the plan generator may tighten it, but each row keeps a one-line
test and the stated fix):

| Signal | What to look for |
|--------|-----------------|
| **In-file repetition** | The same rule stated more than once in the file (intro, a step, a Rules or Constraints list, an error row). **Test**: search the file for the rule's key phrase; a second full statement is a hit. Keep the copy in the section that owns the rule or at its point of use; delete the others, leaving at most an in-file `§` pointer. |
| **Key Properties restating the body** | A `## Key Properties` (or similar summary) table whose rows repeat what the body says. **Test**: for each row, find the body sentence that states the same fact; a row that has one is a restatement. Delete restating rows. A row with no body counterpart holds a unique fact: move that fact into the body first. Drop the table when no rows remain. |
| **Dangling pointer** | A `see {file} § {X}` pointer whose target does not carry the claim. **Test**: open the target section; it must exist and state what the pointer says it states. Retarget the pointer when a loaded file is the real owner; otherwise report it. Never write the owner file under this signal. |
| **Unreachable version-skew fallback** | A branch for a `fab` binary older than the skill ("older binary", "if `fab {cmd}` is unavailable", "predates the flag"). Deployed skills come from the pinned binary's own kit tree, so a skill is never newer than its `fab`. **Test**: does the guarded command or flag ship in the same kit as this file? If yes, the branch cannot run: delete it. Fallbacks for independently versioned tools (`rk`, `gig`, `wt`, `gh`, agent CLIs) are reachable and stay. |

Details the implementation must preserve:

- **Dangling pointer, reading the target.** Partials are already loaded at pre-flight. A pointer
  into a file that is not loaded (a non-partial skill such as `fab-clarify.md` § Auto Mode, or a
  `$(fab kit-path)/…` asset) is checked by reading that one section. In a consumer pass a partial
  is read-only, so a pointer whose fix is "add the sentence to the partial" is reported, not
  applied. This matches how the existing **Sibling duplication** signal is report-only.
- **Key Properties, unique rows.** `_preamble.md` § Next Steps Convention lets a skill's
  "Output or Key Properties section" define a different ending, so a row such as
  "Outputs `Next:`?" can be the only place a skill declares its ending. That is a unique fact; it
  is folded into the body (the Output section), never dropped. Optimization Rule 1 ("Never remove
  functionality") already forbids dropping it; the signal text says how to keep it.
- **Version skew, direction.** A deployed skill can be *older* than the binary (before `fab sync`
  runs after an upgrade) but never *newer*. Only branches that guard against an older `fab` are
  unreachable. The `rk skill` capability probe in `_preamble.md` and the codex probe in
  `_cli-agents.md` guard independently versioned tools and are legitimate; the signal must not
  flag them.
- The new text must not cite `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*`
  (Constitution V). The version-skew reason is restated in the skill, not pointed at.

### 2. Cross-skill comparison outside batch mode

Today the comparison of analyzed skills with one another (twins such as `fab-ff` ↔ `fab-fff`) is
step 4 of **Batch mode** only. Single-skill mode compares the target with the loaded partials
(the **Sibling duplication** signal) and nothing else.

Change:

- **Arguments** accepts one or more names: `/internal-skill-optimize [<skill-name>...]`.
  - no name: batch mode (unchanged);
  - one name: single-skill mode (unchanged);
  - two or more names: each named file gets the single-skill analysis, then the cross-skill
    comparison runs across the named set. Example: `/internal-skill-optimize fab-ff fab-fff`.
- Each name resolves to `src/kit/skills/{skill-name}.md`; a missing file stops the run with the
  existing `Skill not found: src/kit/skills/{skill-name}.md` message before any analysis.
- The comparison is defined **once**, in its own subsection of `## Execution`, and runs whenever a
  pass analyzed two or more files (batch, or a named set). Batch step 4 becomes a pointer to it.
- The compared set is "the files analyzed in this pass": in batch, the non-partial skills; in a
  named set, every named file, including a partial named explicitly (so
  `/internal-skill-optimize _preamble _pipeline fab-continue` reports a rule the three share).
- Findings stay **report-only**, as today: the skill reports duplicated-rule clusters with the
  owner/consumer pair and never moves content between files.
- A named set reports with the batch-style consolidated table and asks the batch-style approval
  question ("Apply all optimizations, or select specific skills?").
- A one-name run says in its report that the cross-skill comparison did not run and that naming
  the peers runs it.

### 3. State the pass-scoping rule once

The rule "content optimization treats `_*.md` partials as read-only unless a partial is named
explicitly; structural checks always include partials" is stated at baseline lines 12–13 (intro
bullets), 28–29 (Arguments), 35 (Pre-flight step 1), 44 (Content signals lead-in), 58 (Structural
signals lead-in), 87 (Single step 2), 95 (Batch step 2) and 116 (Constraints).

Change: one owner section, `## Pass Scoping`, placed after `## Contents`, holding the rule as a
table:

| Pass | Targets | `_*.md` partials |
|------|---------|------------------|
| Content optimization (the bloat-signal trim) | The named skill(s); with no argument, every non-partial skill | Read-only reference context, never trimmed as a side effect. A partial is a target only when named explicitly |
| Structural checks (TOC, reference depth) | Every skill file | Included. These checks only add a `## Contents` block or report a depth finding; they never trim prose |

Every other site drops its restatement or keeps a bare `(§ Pass Scoping)` pointer. What each site
keeps:

- Arguments: name resolution and "naming a partial requests a dedicated pass" (one clause).
- Pre-flight step 1: derive the partial set by globbing `src/kit/skills/_*.md`, never from a
  hardcoded list; anything a partial fully defines needs no re-explanation in a skill.
- Signal-table lead-ins: one short line each, no scoping prose.
- Execution steps: which checks run, without re-arguing who they apply to.
- Constraints: the "do not trim a partial as a side effect" bullet goes; the bullets that state
  other rules stay.

The `## Contents` block is updated in the same edit (the skill's own Optimization Rule 9).

### 4. Spec

`docs/specs/skills.md` § `/internal-skill-optimize [<skill-name>]` (about lines 1546–1574) is the
only non-historical document that describes this skill. Update:

- heading and **Arguments** to `[<skill-name>...]` with the three forms;
- **Signals** to list the four new content signals with their fixes;
- **Behavior** to say the cross-skill comparison runs for a named set as well as batch;
- **Flow** to show the named-set branch.

No link in the repo targets that heading's anchor (checked with `git grep`).

### Non-goals

- Running the skill over the corpus (S1–S4 do that).
- Any other plan step.
- Collapsing the skill's other in-file repetitions (the "report-only" rule, the 80-line rule):
  S4 lists `internal-skill-optimize.md` in its sweep. A copy that the Execution rewrite removes as
  a side effect is fine; hunting for the rest is not part of O1.
- Changing the frontmatter `description`.
- Go, migrations, templates, or any other skill file.

## Affected Memory

None. No file under `docs/memory/` documents `/internal-skill-optimize` (the only hits are
generated `log.md` entries); its documented surface is `docs/specs/skills.md`. Hydrate should
confirm this and write nothing unless it finds a memory file that states one of the facts changed
here.

## Impact

- **Kit content**: `src/kit/skills/internal-skill-optimize.md` only. Prose and one new section; a
  new argument form. Deployed copies under `.claude/skills/` and `.agents/skills/` are not edited.
- **Specs**: `docs/specs/skills.md`, one section.
- **Unaffected references**: `src/kit/skills/internal-retrospect.md:39`
  (`Run /internal-skill-optimize {skill-file}`) stays correct. `docs/specs/findings/*`,
  `fab/backlog.md` and `fab/plans/*` mention the skill historically and are not edited.
- **Go**: none. For safety run the tests that scan `src/kit/skills/`:
  `go test ./cmd/fab/...` in `src/go/fab-kit` and in `src/go/fab`.
- **Downstream**: S1–S4 of the plan use the new signals and the named-set form.
- **Risk**: low. The skill is interactive and asks before every write; the new signals add
  findings, and two of them (dangling pointer when the owner must change, cross-skill clusters) are
  report-only.

## Open Questions

None.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the O1 Brief only: no corpus run, no other plan step | The Brief and the user's prompt both say so | S:95 R:90 A:95 D:95 |
| 2 | Certain | Edit `src/kit/skills/internal-skill-optimize.md`; never the deployed copies | Constitution, `code-quality.md`, plan Rule 5 | S:95 R:95 A:100 D:100 |
| 3 | Certain | The four signals are rows of the existing Content signals table, each with an inline one-line test | Brief asks for "four signals … each with a one-line test"; the table is where content signals live | S:85 R:90 A:80 D:75 |
| 4 | Confident | "Outside batch mode" means the skill accepts two or more names and compares across that set; a one-name run has no peers and says so | The Brief does not say how. Reading every skill on a one-name run would cost several hundred KB per run, against the plan's goal; an explicit set matches how S1–S4 sweep a named slice. Alternative rejected: a `--compare <peer>` flag (peers read-only) adds a second argument shape for little gain | S:45 R:85 A:60 D:50 |
| 5 | Confident | The version-skew signal covers only fallbacks for an older `fab`; fallbacks for independently versioned tools (`rk`, `gig`, `wt`, `gh`, agent CLIs) stay | The Brief's reason (skills ship in the pinned binary's kit) holds only for `fab`; `_preamble.md` and `_cli-agents.md` carry legitimate external-tool probes | S:55 R:85 A:85 D:80 |
| 6 | Confident | Dangling-pointer fix is retarget-or-report; the signal never writes the owner file | Matches the report-only posture of Sibling duplication and the "do not move content between skills" constraint | S:50 R:85 A:75 D:65 |
| 7 | Confident | Key Properties fix: delete restating rows, fold unique rows into the body, drop an empty table | Plan step S3 prescribes exactly this for its slice | S:70 R:80 A:80 D:75 |
| 8 | Confident | The pass-scoping rule's single owner is a new `## Pass Scoping` section holding a table; other sites drop the restatement | Brief says "state once"; a section is the owner shape other skills use and can be pointed at | S:70 R:90 A:80 D:65 |
| 9 | Confident | No memory file changes; `docs/specs/skills.md` is updated | Repo grep finds no memory file describing this skill; plan Rule 5 requires the aggregate-spec sweep | S:60 R:90 A:80 D:75 |
| 10 | Confident | Other in-file repetitions in this skill are left to plan step S4 | Brief names only the partials rule; S4 lists this file | S:60 R:90 A:70 D:60 |
| 11 | Confident | Frontmatter `description` is unchanged | The skill is still "condense + structural checks"; the description is in every skill listing and S3 treats listing bytes as a cost | S:60 R:95 A:75 D:70 |
| 12 | Confident | Change type is `feat` | New signals and a new argument form add capability to a skill | S:65 R:95 A:80 D:70 |

12 assumptions (3 certain, 9 confident, 0 tentative, 0 unresolved).
