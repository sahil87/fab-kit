# Intake: Prose Sweep — Pipeline Core

**Change**: 261204-zkvf-prose-sweep-pipeline-core
**Created**: 2026-12-04

## Origin

> Execute step S1 (Prose sweep: pipeline core) of the plan at
> /home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole
> plan first (Decisions and Rules bind you), then implement only the S1 Brief.

One-shot `/fab-new` spawned by the operator executing the skill-optimization plan. The plan lives
in this repo at `fab/plans/sahil/26-12-03-skill-optimization.md` — **the apply agent MUST read it in
full** (§ Decisions, § Rules for the operator, § S1 Brief, and the L1/L2/L3/S4 Briefs for context
on what earlier/sibling steps already moved). Dependencies of S1 are merged: L2 (#737, `_generation`
split), O1 (#721, `/internal-skill-optimize` signals). Also merged since the plan's baseline
(`a6baa207`): P1/P2 (review/apply continuation, #728), C1 (#731), L1 (#736, `_dispatch.md`),
L3 (#738, `_cli-fab*` split), B1 (`fab resolve --base-branch`, already used in `_review.md`),
jtvt (#734). **All baseline line refs in the Brief are stale** — re-locate each item at HEAD; some
items were already resolved by those steps and need no edit (report them as "already done").

## Why

1. **Problem**: the pipeline-core skill files restate the same rules in several places (e.g. the
   "≤500 chars, change-id-free" description rule four times in `fab-continue.md`; "post-intake stages
   are dispatched / light lane is the exception / block runs no `fab status`" ~8 times;
   `change_type` "carried because preflight does not emit it" four times), carry dead labels
   ("Path A", "Paths B/C/D"), history/rationale narration ("v1 is skill-prose only", "today's
   bracket verbatim", "exactly as before"), and recaps of other files' content. Every byte is loaded
   by every pipeline driver and dispatched worker.
2. **Consequence if not fixed**: duplicated rules drift apart (the drift mechanism the plan exists
   to remove — owner-or-pointer, `fab/project/code-quality.md` § Anti-Patterns), and load cost stays
   high.
3. **Approach**: a behaviour-neutral prose sweep (plan Rule 6) — the load-structure steps (L1–L3)
   already landed, so this is the "prose second" pass on the pipeline-core slice. Each rule keeps
   exactly one owner; everything else points at it.

## What Changes

All edits in `src/kit/skills/` (and `src/kit/templates/memory.md`) — never `.claude/skills/` or
`.agents/skills/` (plan Rule 5). Prose-only: **no behaviour change**. A sentence whose load-bearing
status is uncertain is KEPT and listed in the PR body (plan Rule 6). No `src/go/*`, `docs/memory/*`,
`docs/specs/*`, `docs/site/*` citation may be introduced into `src/kit/**` (Constitution V).

### Files in scope

`_preamble.md`, `_dispatch.md`, `_pipeline.md`, `fab-continue.md`, `fab-ff.md`, `fab-fff.md`,
`fab-proceed.md`, `fab-adopt.md`, `_review.md`, `_generation.md` (post-L2 there is a single
`_generation.md`, Plan Generation only; the from-diff procedures moved into `fab-adopt.md`, intake
generation into `_intake.md` — `_intake.md` is S3's, out of scope here).

Current sizes (bytes, HEAD `ad3d886d`): `_preamble` 20,903 · `_dispatch` 34,304 · `_pipeline`
27,458 · `fab-continue` 29,859 · `fab-ff` 2,659 · `fab-fff` 4,703 · `fab-proceed` 18,334 ·
`fab-adopt` 18,679 · `_review` 15,508 · `_generation` 6,988.

### Step A — run the `/internal-skill-optimize` method on each file

Apply the condensing method and the O1 signals from `src/kit/skills/internal-skill-optimize.md`
(same rule repeated within one file; Key Properties rows restating the body; dangling pointers;
unreachable version-skew fallbacks) to each in-scope file. Run it as the method inside this change
(read the skill and apply its rules), not as a separate approval-gated session. Partials are
in scope here (they are named in the Brief), even though the skill's own content pass skips
partials by default.

### Step B — the Brief's specific items (re-verify each at HEAD)

**`fab-continue.md` Hydrate Behavior** (~line 195–215 at HEAD):
- The "≤500 chars, change-id-free" `description:` rule appears ~4 times (line 208 alone states it
  three times; step 5 at line 213 again). Make `src/kit/templates/memory.md` the **owner of the FKF
  writer rules** (writers already read it — Hydrate Behavior step "FKF frontmatter (from template)"
  reads it) and point at it. `templates/memory.md` already carries the cap, the change-id ban, the
  present-tense/no-narration body style, no change-ids in headings, no TODOs, rationale → DDs;
  add to it only what is missing for it to be the owner (e.g. "stamp `type: memory` on an edited
  legacy file", "re-check `description:` after any body edit").
- Step 5 (post-hydrate self-check) duplicates `docs-hydrate-memory.md:129`. S4 will create the
  shared `_memory-write.md` helper that owns the self-check; S1 must not create that helper. For
  now, shorten step 5 to the minimum (scope + "strip transition narration per the template's body
  rules, confirm `description:` still routes") and keep it working stand-alone; S4 retargets it.
  `docs-hydrate-memory.md` is S4's file — do not edit it.

**`fab-continue.md` — dispatch posture stated ~8 times** (HEAD lines ~33, 60, 75, 93, 115, 149,
169, 175, 195): "post-intake stages are dispatched / the light lane is the exception / the block
runs no `fab status` and returns results only". State it **once** in Normal Flow Step 1 (line ~60);
each Behavior blockquote keeps at most a one-clause pointer. Keep the facts that are unique to one
spot (e.g. line 169's "a manual `/fab-continue` review always dispatches a fresh worker", line 195's
"in the full lane the block may run in the continued apply worker").
- Drop the dead "Path A" / "Paths B/C/D" labels (lines ~75, 175, 181) — say "manual `/fab-continue`"
  and "the drivers' Auto-Rework Loop".
- Step 4's status-command list repeats `_preamble.md` § Common fab Commands — point instead.
- The legacy `tasks`/`spec` reset error string appears twice (line ~224 Reset step 1 and the Error
  Handling row ~245); keep the error-table copy, step 1 points at it.

**`_review.md`**:
- Default-branch chain run twice (empty vs vanished base): at HEAD line ~62–76 already uses
  `fab resolve --base-branch` once (B1 landed) — verify and report as done if no duplicate remains.
- Drop any "owned by the sequencer, restated here" framing: `_review.md` is the **owner** of the
  pass/fail rule and the triage tiers. Make `_pipeline.md` (~Step 2 / Auto-Rework Loop, baseline
  :179) and `fab-continue.md` (~Review Behavior verdict, baseline :194) point at `_review.md`
  instead of restating.

**`change_type` "carried because preflight does not emit it"** — appears in `_dispatch.md:275`,
`_review.md:87` (and possibly `fab-continue.md`, `_pipeline.md`). The dispatch procedure
(`_dispatch.md`) owns it; others point or drop the reason clause.

**`_preamble.md`**:
- Confidence Scoring section → two-line pointer at `_cli-fab.md` § fab score (keep the flat 3.0
  gate fact discoverable; check what `_cli-fab.md` § fab score actually says before cutting —
  dangling-pointer signal).
- Context Loading: the `config.yaml` bullet's config-knob list (dispatch.mode/column_width/
  min_cols/min_rows/reap_done/stage_hooks) → short; line ~61 "Section 2 above" (it is below) — fix;
  baseline :78-82 (the "what the script validates internally" note) and §4 Source Code Loading,
  which duplicates fab-continue's Pattern Extraction — trim to pointer.
- Skill Helper Declaration: drop the `_naming`/`_cli-rk` "Not allowed" line (~120).
- Naming Conventions: drop § Worktree Directory (owned by `wt`).
- Any remaining history tail (baseline :219 — re-locate; may be gone after L1).

**`_pipeline.md`**:
- § Shared Error Handling (~269) restates the steps — reduce to rows not covered in-step. The
  two "Intake not found" strings (line 75 and 276) are already identical (C1) — keep one.
- § Light Lane (~155): drop "v1 is skill-prose only…", and in Step 1 (~145) / item 3 (~206) drop
  "today's bracket verbatim", "today's behavior verbatim", "exactly as before".
- ~245 restates fab-continue's rework menu (fix code / revise plan / revise requirements) — point.

**`fab-ff.md` / `fab-fff.md`**: bracket recaps and "no new recovery rules" rows (baseline
`fab-ff.md:34-38`, `fab-fff.md:44-48, 97-102`). `fab-ff.md` is already short (2.6 KB) — verify
what remains.

**`fab-proceed.md`** baseline :106 tail, :135, :188; **`fab-adopt.md`** baseline :28-30, :99, :192;
**`_generation.md`** rationale blockquotes (baseline :56-62, 150-155, 181-184, 190-195, 215-220 —
post-L2 many moved; the from-diff ones now live in `fab-adopt.md`). Re-locate by content.

### Targets (bytes, from the Brief)

`_pipeline` ~21.5 KB · `fab-continue` ~25.5 KB · `fab-proceed` ~15.5 KB · `fab-adopt` ~10.3 KB
(note: the baseline figure predates L2 moving the from-diff procedures into `fab-adopt.md`; report
the delta honestly rather than forcing the number) · `_review` ~9.3 KB. Report before/after bytes
for every in-scope file in the PR body.

### Binding constraints from the plan's Decisions

- Owner-or-pointer: every moved/trimmed rule keeps exactly one owner.
- Keep `git-pr.md` step numbers (pointers from `_pipeline.md` § PR Boundary Procedure into
  `git-pr.md` Steps 3a-bis/3a-ter/3b must stay valid).
- Review worker continuation / hydrate-in-apply-worker semantics (P1/P2) must survive the sweep
  verbatim in meaning; continuation is an optimization, never correctness.
- `config_retired_test.go` fails if "fab agent" appears anywhere in `src/kit/skills`; the
  `_cli-fab.md` router sentence is parsed by Go tests (not in scope, do not touch).

## Affected Memory

- `memory-docs/templates`: (modify) record that `templates/memory.md` owns the FKF writer rules
  (description cap, change-id ban, body style, `type: memory` stamping) and that writers point at
  it — only if the template's content changes
- `pipeline/execution-skills`: (modify) only if it quotes prose this change removes (e.g. "Path A"
  labels or a restated rule whose owner moved); no behaviour change to record

## Impact

- `src/kit/skills/` pipeline-core files listed above; `src/kit/templates/memory.md`.
- No Go change, no CLI change, no migration (deployed skills sync via `fab sync`; prose only).
- Specs sweep (plan Rule 5): grep `docs/specs/skills.md`, `glossary.md`, `architecture.md`,
  `harness-adapters.md`, `stage-models.md` for quoted phrases/labels this change removes ("Path A",
  "Paths B/C/D", section names) and fix any that would dangle.
- Run the repo's skill/doc tests (`just test` or the Go tests touching `src/kit/skills`, e.g.
  `config_retired_test.go`, `clifab_doc_test.go`) and `fab docs-index --check` if memory is touched.

## Open Questions

- None blocking. Per-sentence load-bearing doubts are resolved by keeping the sentence and listing
  it in the PR body (plan Rule 6).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is exactly the S1 Brief's file list; S2/S3/S4 files (`_intake.md`, `_srad.md`, `_cli-*`, `docs-*`, `git-*`) are not edited | Plan Rule 4 and the user's "implement only the S1 Brief" | S:95 R:85 A:90 D:95 |
| 2 | Certain | Prose-only: no behaviour change; uncertain sentences are kept and listed in the PR body | Plan Rule 6 | S:95 R:80 A:90 D:95 |
| 3 | Certain | Edit `src/kit/skills/` (+ `src/kit/templates/memory.md`), never `.claude/` or `.agents/` | Plan Rule 5 | S:95 R:90 A:95 D:95 |
| 4 | Confident | `templates/memory.md` becomes the FKF writer-rule owner; `fab-continue` Hydrate Behavior points at it; S1 does NOT create `_memory-write.md` (S4 does) | Brief: "Make templates/memory.md the owner … see S4 for the shared self-check" | S:80 R:80 A:80 D:75 |
| 5 | Confident | Baseline line refs are stale; items already resolved by P1/P2/C1/L1/L2/L3/B1 are reported "already done" rather than re-edited | Plan header: re-verify against HEAD; git log shows those steps merged; `_review.md` already uses `fab resolve --base-branch` | S:85 R:85 A:85 D:80 |
| 6 | Confident | Run the `/internal-skill-optimize` method inline within this change (partials included), not as a separate approval-gated skill session | Brief lists partials explicitly; the change is the approval unit | S:70 R:80 A:75 D:70 |
| 7 | Tentative | Byte targets are guides; the `fab-adopt` ~10.3 KB target predates L2 moving from-diff procedures into it, so a higher result is acceptable if reported | Target computed at baseline; L2 changed the file's content after | S:60 R:85 A:70 D:60 |
| 8 | Confident | Memory impact limited to `memory-docs/templates` (and `pipeline/execution-skills` only if it quotes removed prose) | Prose-only sweep; ownership move of FKF writer rules is the one documented fact | S:70 R:85 A:75 D:70 |

8 assumptions (3 certain, 4 confident, 1 tentative, 0 unresolved).
