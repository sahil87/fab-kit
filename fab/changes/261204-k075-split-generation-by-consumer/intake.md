# Intake: Split `_generation.md` by consumer

**Change**: 261204-k075-split-generation-by-consumer
**Created**: 2026-12-04

## Origin

> Execute step L2 (Split `_generation.md` by consumer) of the plan at fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole plan first (Decisions and Rules bind you), then implement only the L2 Brief.
>
> After /fab-new creates the change, run `fab status set-base-branch <new-change> 261204-1tz5-dispatch-helper-extraction`.

One-shot invocation. The plan lives in the main checkout at `/home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md` (not present in this worktree). This change stacks on L1 (`261204-1tz5-dispatch-helper-extraction`, which created `_dispatch.md`); its base branch is set to that branch.

**The L2 Brief, verbatim:**

> Sections today: Intake Generation ~1.5 KB, Plan Generation ~6.9 KB, from-diff procedures ~5.3 KB. fab-new/fab-draft need only intake; fab-ff/fab-fff and fab-continue apply entry need only plan; fab-adopt needs only from-diff. Split into three helpers (or point-of-use section reads — pick whichever keeps the closed `helpers:` list smallest and say why). Update the allow-list, declarations, `fab-incognito`'s catalogue, and `docs/specs/skills.md`.

**Binding plan Decisions/Rules that apply here:**

- *Owner-or-pointer holds* — every moved rule keeps exactly one owner; everything else points at it.
- *Deployed content cites no fab-kit-only path* (`src/go/*`, `docs/memory/*`, `docs/specs/*`, `docs/site/*`) in `src/kit/**`.
- Rule 5 — edit `src/kit/skills/` only, never `.claude/skills/` or `.agents/skills/`; sweep the skill's memory file and the aggregate specs (`skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) up front.
- Rule 6 — L* steps are prose/load-structure only and must not change behaviour. A sentence of uncertain load-bearing status is kept and noted in the PR body.
- Plan Open Decision for L2: "Three helpers vs point-of-use section reads for `_generation`" — delegated to this step by the Brief's selection rule.

## Why

`_generation.md` (14,490 bytes in `src/kit/skills/`) bundles four procedures for three disjoint consumer groups, and every consumer loads the whole file:

| Section | ~Size | Consumers |
|---|---|---|
| Intake Generation Procedure | ~1.5 KB | `/fab-new`, `/fab-draft` (both via `_intake.md` Step 5), `/fab-proceed`'s promptless `_intake` dispatch, `/fab-continue` intake-`active` regeneration row |
| Plan Generation Procedure | ~6.9 KB | `/fab-ff`, `/fab-fff` (inline co-gen in `_pipeline.md` Step 1, plus driver-level rework editing `plan.md`), `/fab-continue` apply entry |
| Intake-from-Diff + Plan-from-Diff | ~5.3 KB | `/fab-adopt` only |

So `/fab-new` and `/fab-draft` pay ~13 KB for 1.5 KB of use; `/fab-ff`/`/fab-fff` and every apply worker that generates a plan pay ~7.5 KB of intake and adoption text they never use; `/fab-adopt` pays ~8.5 KB of forward-generation text. This is part of the plan's load-structure work (problem 2: "every skill loads text it never uses"). Without the split, those bytes are paid on every intake and every plan generation.

There is also a latent gap the split fixes: `/fab-proceed`'s create-new subagent is told to read only `.agents/skills/_intake/SKILL.md`, but `_intake.md` Step 5 says "Follow the Intake Generation Procedure (`_generation.md`)" — the subagent is never told to load `_generation`. Putting the procedure in `_intake.md` makes it reachable from the file the subagent already reads.

## What Changes

### Chosen shape: fold into the owners, keep the allow-list unchanged

The Brief offers three helpers (allow-list grows 10 → 12) or point-of-use section reads of one file (allow-list stays at 10, but "read only § X" of a single file is not a reliable load boundary — agents read whole files, and line-offset reads drift). This change picks a third shape that keeps the closed `helpers:` allow-list **smallest — unchanged at 10 entries, no additions** — while giving each consumer a separately-loaded file:

1. **Intake Generation Procedure → `src/kit/skills/_intake.md`.** `_intake.md` Step 5 is the procedure's only entry point for fab-new/fab-draft/fab-proceed, so `_intake` becomes its owner. Add it as a new section (e.g. `## Intake Generation Procedure` after the Create-Intake Procedure, listed in `## Contents`), and change Step 5 to point at that in-file section instead of `_generation.md`. The procedure text (generation-rule blockquote + steps 1–5) moves verbatim.
2. **Plan Generation Procedure stays in `src/kit/skills/_generation.md`** — the file keeps its name (no rename: renaming would strand a stale `.agents/skills/_generation/` deployment in user repos and churn every pointer), but now contains only Plan Generation. Update its frontmatter `description`, the consumer table at the top, and `## Contents` accordingly.
3. **Intake-from-Diff and Plan-from-Diff → `src/kit/skills/fab-adopt.md`.** fab-adopt is the sole consumer; a helper with one consumer is just a section of that skill. Move both procedures (verbatim, including the human-confirmation-checkpoint note and the parser-contract guarantee) into fab-adopt.md (e.g. a `## Reconstruction Procedures` section after Behavior, with `## Contents` updated), and repoint Steps 1+2 items 2 and 4 and the Purpose paragraph ("…procedures in `_generation.md`…") at the in-file sections. Intake-from-Diff step 1 says "fill the metadata fields … as in the Intake Generation Procedure" — repoint that to `_intake.md` § Intake Generation Procedure, or inline the three field names (`{CHANGE_NAME}`, `{YYMMDD-XXXX-slug}`, `{DATE}`), which it already lists, and drop the cross-reference.

### Declaration changes (`helpers:` frontmatter)

| Skill | Before | After |
|---|---|---|
| `fab-new` | `[_generation, _srad, _intake]` | `[_srad, _intake]` |
| `fab-draft` | `[_generation, _srad, _intake]` | `[_srad, _intake]` |
| `fab-ff` | `[_generation, _review, _srad, _pipeline, _dispatch]` | unchanged (needs Plan Generation for inline co-gen and rework) |
| `fab-fff` | `[_generation, _review, _srad, _pipeline, _dispatch]` | unchanged |
| `fab-adopt` | `[_srad, _generation, _review, _pipeline, _dispatch]` | `[_srad, _review, _pipeline, _dispatch]` |
| `fab-continue` | none (in-body reads) | none — in-body reads adjusted (below) |
| `fab-incognito` | `[_pipeline, _intake, _srad, _generation, _review, _dispatch]` | unchanged (`_intake` + `_generation` still together cover intake and plan generation; the from-diff procedures are fab-adopt's own mechanics, visible through the skill catalog) |

The `_preamble.md` § Skill Helper Declaration allow-list stays at 10 values, unchanged. Its example (`helpers: [_generation, _review, _srad, _pipeline, _dispatch]` for fab-ff) stays valid.

### `fab-continue.md` in-body reads

- Header blockquote "Stage-conditional helpers" (~line 10): today "Read `_generation` and `_srad` only when intake regeneration or the apply entry's Plan Generation sub-step runs." → intake regeneration reads `_intake` + `_srad`; Plan Generation reads `_generation` + `_srad`.
- Dispatch-table row `intake` / `active` (~line 73): "read `.agents/skills/_srad/SKILL.md` and `.agents/skills/_generation/SKILL.md` first, then follow the Intake Generation Procedure" → read `_srad` and `_intake`, then follow `_intake.md` § Intake Generation Procedure.
- Apply entry (~lines 93, 126) keeps reading `_generation` + `_srad` for Plan Generation — unchanged.

### Other skill-text touch points (`src/kit/skills/`)

- `_intake.md` header blockquote (~line 22): "Steps 5 and 8 reference `_generation.md` and `_srad.md`; consumers declare/load those helpers." → Step 5's procedure is in-file; only Step 8's `_srad.md` must be declared/loaded by consumers. Update the frontmatter `description` to mention the Intake Generation Procedure.
- `fab-incognito.md` Context Loading item 2 and the output block's "Process helpers loaded" list: wording stays valid if the frontmatter list is unchanged; re-check that any description of what `_generation` contains ("artifact generation") is still accurate.
- `internal-skill-optimize.md` ~line 60 (redundant re-explanation signal: "…generation procedures in `_generation.md`…"): retarget to name the new owners (intake generation in `_intake.md`, plan generation in `_generation.md`).
- `_review.md` ~line 14 ("the same pattern as `_generation.md` for artifact generation procedures") — still true; leave or lightly adjust.
- `_pipeline.md` ~line 139 ("per `_generation.md`'s Plan Generation Procedure") — still true; unchanged.

### Specs and memory sweep (up front, per rule 5)

- `docs/specs/skills.md`: § Skill Helpers current-mapping table (fab-new/fab-draft/fab-adopt rows; fab-adopt's annotation "reuses the diff-generation procedures"), § Partial Flow Skeletons `_generation` block (now Plan Generation only), the `_intake` skeleton's Step 5 line (`→ _generation.md § Intake Generation` → in-file), fab-continue flow lines ~522–523 (intake regeneration reads `_intake` + `_srad`), fab-adopt section if it names `_generation`, fab-incognito section ~line 1101 if wording changes.
- Aggregate specs `glossary.md`, `architecture.md` (~line 419 partials list — file still exists, likely unchanged), `harness-adapters.md`, `stage-models.md`: check and update only where they state `_generation`'s contents or consumers.
- `docs/memory/_shared/context-loading.md`: helper mapping rows (~lines 45–51) and the helper-purpose table row `artifact mechanics | _generation | … | fab-new, fab-draft, fab-continue, fab-ff, fab-fff, fab-adopt` (~line 60).
- `docs/memory/pipeline/planning-skills.md`: § shared `_generation` description (~lines 17–20), the fab-continue intake-`active` row (~line 146), Design Decision "Artifact generation logic lives in a single shared `_generation.md` partial" (~line 348) — rewrite to present truth (intake generation owned by `_intake`, plan generation by `_generation`, diff procedures by fab-adopt) with this change's rationale, not appended history.
- `docs/memory/pipeline/execution-skills.md`: fab-adopt section (~lines 296–300) if it says the diff procedures live in `_generation.md`; ~line 95/138 Plan Generation reads (unchanged).
- `docs/memory/memory-docs/templates.md` ~line 110 (duplicate helper-purpose table row) and ~line 28.
- `docs/memory/distribution/kit-architecture.md` ~lines 29 and 329 (`_generation.md` purpose lines).

## Affected Memory

- `_shared/context-loading`: (modify) helper mapping for fab-new/fab-draft/fab-adopt; `_generation` purpose row narrowed to plan generation; intake generation owned by `_intake`
- `pipeline/planning-skills`: (modify) where the Intake Generation Procedure lives; fab-continue intake regeneration reads `_intake`; rewrite the single-`_generation`-partial Design Decision
- `pipeline/execution-skills`: (modify) fab-adopt's diff-reconstruction procedures now live in fab-adopt itself
- `memory-docs/templates`: (modify) helper-purpose table row for `_generation`
- `distribution/kit-architecture`: (modify) `_generation.md` purpose description

## Impact

- **Skill files** (`src/kit/skills/`): `_generation.md` (shrinks to Plan Generation, ~8 KB), `_intake.md` (+~1.5 KB), `fab-adopt.md` (+~5.3 KB), `fab-new.md`, `fab-draft.md` (frontmatter), `fab-continue.md` (in-body reads), `fab-incognito.md` (verify), `internal-skill-optimize.md` (pointer).
- **Specs**: `docs/specs/skills.md` primarily.
- **Memory**: five files listed above.
- **No Go change**, no template change, no migration (no file added, removed or renamed; `fab sync` redeploys existing names).
- **Load effect** (to measure and report in the PR): fab-new/fab-draft drop ~13 KB; fab-ff/fab-fff and plan-generating apply workers drop ~7 KB; fab-adopt drops ~3 KB net (loses intake+plan generation, gains its own diff procedures inline).
- **Behaviour**: none — prose relocation only (rule 6). Every procedure moves verbatim.

## Open Questions

- None blocking. Whether fab-adopt's auto-rework "revise plan/requirements" actions relied on `_generation`'s Plan Generation conventions was considered: an adopted plan is the thin from-diff shape (no R#/T#/A# scaffolding), and the Brief states fab-adopt needs only from-diff, so dropping `_generation` from fab-adopt follows the Brief.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is L2 only; base branch is `261204-1tz5-dispatch-helper-extraction` | Stated explicitly by the user | S:95 R:90 A:95 D:95 |
| 2 | Confident | Fold Intake Generation into `_intake.md`, keep Plan Generation in `_generation.md`, move from-diff procedures into `fab-adopt.md` — allow-list stays at 10 with zero additions | Brief's selection rule is "keep the closed helpers list smallest"; this shape adds nothing (three helpers adds 2; section reads add 0 but give no real load boundary). Each moved section has a single natural owner | S:70 R:75 A:70 D:55 |
| 3 | Confident | Keep the `_generation` name rather than renaming to e.g. `_plan` | Rename would leave a stale deployed `.agents/skills/_generation/` in user repos and churn every pointer; rule 6 favours minimal movement | S:60 R:80 A:75 D:70 |
| 4 | Confident | fab-adopt drops `_generation` from `helpers:` | Brief: "fab-adopt needs only from-diff"; its plan is the thin from-diff shape | S:75 R:80 A:65 D:70 |
| 5 | Confident | fab-ff/fab-fff keep `_generation` unconditional | They co-generate `plan.md` inline and edit it during rework (memory: "driver-level rework edits plan.md sections directly") | S:80 R:85 A:85 D:85 |
| 6 | Confident | fab-continue's intake-`active` regeneration row reads `_intake` (+ `_srad`) instead of `_generation` | Follows the procedure to its new owner; rare backward-compat path, so loading the larger `_intake` there is acceptable | S:65 R:85 A:75 D:70 |
| 7 | Confident | Procedures move verbatim; no rewording beyond pointer retargets | Rule 6 (prose-only L* steps must not change behaviour); S1 owns rewording of `_generation*.md` rationale blockquotes | S:85 R:85 A:85 D:85 |
| 8 | Confident | fab-incognito's helper list stays as is | `_intake` + `_generation` still together carry intake and plan generation; diff procedures are discoverable via the skill catalog | S:60 R:90 A:70 D:65 |

8 assumptions (1 certain, 7 confident, 0 tentative, 0 unresolved).
