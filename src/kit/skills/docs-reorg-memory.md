---
name: docs-reorg-memory
description: "Analyze memory files for themes and suggest reorganization. Read-only unless user approves changes. Also the memory rebalancer — diagnoses folder shape and splits/merges/flattens domains, rewriting links, on approval."
helpers: [_memory-write]
---

# /docs-reorg-memory

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

## Contents

- Purpose
- Pre-flight
- Context Loading
- Behavior
- Output
- Error Handling

---

## Purpose

Rebalance `docs/memory/`: identify themes, diagnose folder and file size, detect duplicate coverage, and triage staging. Propose splits, merges, flattening, and moves. Apply only with explicit user approval, advancing no stage. Balanced, converted trees need no changes.

> **FKF-aware moves.** Follow the bundle-relative link convention in `$(fab kit-path)/templates/memory.md`. Rewrite the path after the initial slash when a target changes location. Preserve moved topic files' frontmatter verbatim.

### Ideal Shape Bounds

| Dimension | Bound | Meaning |
|-----------|-------|---------|
| Folder width | **~12 topic files (soft upper)** | Over this, propose splitting the folder into cohesive sub-domains |
| Sub-domain worth | **≥8 cohesive files** | A sub-domain earns its own `index.md` only once a real cluster this size exists — don't pre-build hierarchy |
| Folder floor | **~5 files (soft lower)** | Trivially-small sibling folders are split candidates for *merging*, not keeping |
| Tree depth | **≤3 path segments** under `docs/memory/` (`{domain}/{sub-domain}/{topic}.md`) — equivalently, **folder depth ≤2** | Deeper than this, propose flattening |

Bounds are **soft SHOULD guidance**, not hard gates — a folder at 13 files is fine if the files don't cluster. Split *reactively* when a genuine cluster emerges, never prophylactically.

### Reserved Domains (exempt from bounds)

`docs/memory/_shared/` (cross-cutting concerns that map to no single domain) and `docs/memory/_unsorted/` (staging area for not-yet-placed notes) are **exempt** from the width/depth bounds. Never propose splitting, merging, or flattening them.

### Sub-Domain Addressing (External)

See `_preamble.md` § Memory File Lookup for flat and sub-domain addressing.

---

## Pre-flight

1. `docs/memory/index.md` must exist and be readable
2. `docs/memory/` must contain at least one domain directory with `.md` files besides `index.md`

If either fails, STOP with appropriate message.

---

## Context Loading

Skip the always-load layer under `_preamble.md` § 1. Always Load. Load the memory indexes and topic files in Step 1. No active change, config, or constitution is required.

---

## Behavior

### Step 1: Read All Memory Files

Read `docs/memory/index.md` and every domain directory (recursing into sub-domain folders). For each memory file: extract `##`/`###` headings, brief section summaries, and approximate line count. For each folder, record its **topic-file count** (excluding `index.md`) and its **depth** in folder levels relative to `docs/memory/` (a domain is depth 1, a sub-domain depth 2). Exclude `_shared/` and `_unsorted/` from shape measurement.

**Loss detection and advisories.** Run once, including on first adoption:

```sh
fab docs-index docs/memory --check --json
```

Use `_cli-fab-docs.md` § fab docs-index for exit tiers and first-run adoption. On exit 2, record each `losses[]` category (`description`, `tombstone`, `grouping`), source `path`, and `detail` for Step 3. When there is no destructive loss, omit that report. Use `warnings[]`'s `file-size` (`count` = lines, `bytes` = size; over ~400 lines or ~15KB) for Shape Report file rows and `unsorted-nonempty` for staging triage. On sampled advisories, use the full read for file sizes and list `_unsorted/` directly. Losses remain complete. Retain the JSON for § Completion chain → `/docs-distill-memory`.

### Step 2: Identify Themes (up to 10)

Analyze content for recurring topics, conceptual clusters, cross-cutting concerns. For each theme: name (2-4 words), description, source locations, cohesion (concentrated / scattered).

```
## Themes Found

| # | Theme | Description | Current Location(s) | Cohesion |
|---|-------|-------------|---------------------|----------|
```

### Step 3: Diagnose Current Structure

Brief assessment (5-7 bullets max): what works well, pain points (files too large, topics split across files, domain boundaries unclear, duplicated content), missing connections.

Then emit an explicit **Shape Report** flagging every folder that violates the Ideal Shape Bounds **and every over-size topic file** (the file-split candidates):

```
## Shape Report

| Folder | Files | Depth | Status | Suggested action |
|--------|-------|-------|--------|------------------|
| fab-workflow | 20 | 1 | ⚠ over width (~12) | split into sub-domains |
| <domain>/<sub> | 3 | 2 | ⚠ under floor (~5) | merge into sibling |

### Over-size files (split candidates)

| File | Lines | Size | Status | Suggested action |
|------|-------|------|--------|------------------|
| pipeline/test-suite-reference.md | 2757 | 96KB | ⚠ over size — 5 topic clusters | split-file into 5 topic files |
| runtime/big-but-cohesive.md | 612 | 22KB | ⚠ over size — long but cohesive; no split proposed | leave (report only) |
```

Statuses: `✓ ok`, `⚠ over width`, `⚠ over depth`, `⚠ under floor`, or `— exempt` for reserved domains. Use Step 1's folder-depth measurement and § Ideal Shape Bounds.

**File rows.** Evaluate over-size files under § `split-file` (file-granularity split).
Report a long cohesive file without proposing a split. If every folder and file
is within bounds, skip to "structure is fine".

**Loss remediation report (exit 2).** List losses by category. Show each tombstone’s source index and target for confirmation, especially unstruck rows. Propose the Step 5 remediation.

```
## Loss remediation (fab docs-index --check exit 2)

- 12 indexed descriptions would render as — on regen (topic files lack `description:` frontmatter)
- 6 tombstone rows reference removed folders (will be dropped by fab docs-index docs/memory)
- Grouped layout (Apps / Packages / Cross-cutting) will flatten to a domains-only table

Proposed remediation (on approval):
  1. Relocate tombstone rows → docs/memory/_shared/removed-domains.md
  2. Backfill description: frontmatter (12 files, via docs-hydrate-memory)
  3. Rebalance + regenerate indexes (fab docs-index docs/memory)
```

**Duplicate-coverage detection.** Alongside theme identification (Step 2), flag the **same topic covered in 2+ files**. Signals: near-identical filenames or `description:` frontmatter (e.g. `mock-infrastructure.md` vs `msw-mock-infrastructure.md`), the **same filename in two domains** (e.g. `right-panel-sections.md` under two domains), and heavy heading overlap between two files. Emit a `## Duplicate Coverage` table (omit entirely when no duplication is found):

```
## Duplicate Coverage

| Topic | Files | Evidence | Proposed canonical home |
|-------|-------|----------|-------------------------|
| Mock infrastructure | mock-infrastructure.md, msw-mock-infrastructure.md | near-identical filenames + 6 shared headings | mock-infrastructure.md (merge-file) |
| Right-panel sections | app-a/right-panel-sections.md, app-b/right-panel-sections.md | same filename, two domains; partial overlap | move-section (partial) |
```

Remediation rides the Migration Map: a **`merge-file`** row (move B's unique sections into canonical file A via the `move-section` machinery, rewrite all inbound links to A, delete the emptied B — parallel to `merge-domain` at file granularity, with the Link Impact note + the no-dangling-link guard), or plain **`move-section`** rows for partial overlap.

**`_unsorted/` staging triage.** Use Step 1 to propose an action for every staged topic file. Omit the block if staging is empty or absent.

```
## _unsorted/ Triage — staging should trend to empty

| File | Proposal | Rationale |
|------|----------|-----------|
| session-notes-infra-505.md | delete | session notes for shipped change infra-505; superseded, recorded in log/git |
| new-feature-note.md | move → runtime | belongs to the runtime domain |
```

Per-file proposal is **`move`** to a named domain (the existing `move` kind — the **default**) or **`delete`** for stale ephemera whose content is superseded or recorded elsewhere (e.g. session notes for a shipped change). **Every `delete` requires explicit per-file confirmation** (Step 5); git recoverability bounds the risk. `move` proposals ride the existing `move` Migration Map kind.

### Step 4: Propose Reorganization

```
## Proposed Structure

| Domain | File | Description | Change |
|--------|------|-------------|--------|

## Migration Map

| # | Item | From | To | Kind | Rationale |
|---|------|------|----|------|-----------|
```

`Kind` is one of: `move-section` (relocate a `##`/`###` block between files), `split-domain` (fan out an over-width folder into sub-domains), `merge-domain` (fold an under-floor folder into a sibling), `flatten` (reduce depth > 3), `move` (relocate a single file between domains/sub-domains without a split/merge/flatten), `split-file` (see below), or `merge-file` (fold a duplicate-coverage file's unique sections into a canonical sibling and delete the emptied file, per Step 3).

#### `split-file` (file-granularity split)

A `split-file` row fans one over-size, multi-topic file into **≥2 topic files in the same domain/sub-domain** (parallel to `split-domain` at file granularity), proposed only for a file whose heading clusters show ≥2 genuine topics (Shape Report file rows). Rules:

- **Body content moves verbatim** — each cluster's `##`/`###` blocks move byte-for-byte to their new file. Restyling prose to present-truth remains **`/docs-distill-memory`'s** job, preserving the skills' division of labor (reorg moves structure; distill rewrites prose).
- **New files use the template frontmatter** specified in Step 5.
- **The original path is kept for the dominant topic** when one exists (the largest / titular cluster stays at the original filename), else the emptied original is removed.
- **New files target ~300 lines** — detection flags at 400 lines / 15KB; authoring aims at ~300 (the existing "keep files under ~300 lines" constraint).
- **Width chaining** — a split that pushes the folder past the ~12 width bound MAY chain into the existing `split-domain` flow **in the same proposal**.
- **Link Impact** (below) extends to `split-file`: an **anchored** inbound link (`#heading`) follows the file its heading moved to; an **un-anchored** inbound link retargets to the **dominant-topic file**. Ambiguity (no dominant topic AND un-anchored inbound links) → the existing **abort escape** (roll back that migration, regenerate, continue).

For any `split-domain` / `merge-domain` / `flatten` / `move` / `split-file` / `merge-file` row (any move-bearing migration), the proposal MUST also list, in a **Link Impact** note, **every bundle-relative link that would break** when files move (dominant case: links *to* a moved file, whose path-after-`/` changes — per the §7 blockquote above; for `split-file`, per the anchored-vs-un-anchored rule above). Each entry pairs the current link with its rewrite, so the user sees the full blast radius before approving:

```
## Link Impact
{N} bundle-relative links point at files whose bundle path changes. They are rewritten on apply:
- in `execution-skills.md`: `](/pipeline/runtime-agents.md)` → `](/pipeline/runtime/runtime-agents.md)`
- in `clarify.md`: `](/pipeline/runtime-agents.md#gc)` → `](/pipeline/runtime/runtime-agents.md#gc)` (anchor preserved)
```

A link from a moved file to a sibling that did NOT move needs no rewrite (the §7 payoff — see the FKF-aware-moves blockquote above). If a move-bearing migration breaks zero links, state "Link Impact: none" explicitly so approval is informed.

Prefer fewer files and existing domain names. Aim for ~300 lines per file and follow § Ideal Shape Bounds and § Reserved Domains (exempt from bounds). Say when the structure is fine. Show the proposed folder layout; leave index previews to regeneration in Step 5.

### Step 5: User Confirmation & Apply

Options: **Apply all**, **Cherry-pick** (select specific migrations), **Skip** (keep analysis only).

#### Loss remediation (when Step 1 reports exit 2)

Run remediation only on explicit approval. If declined, report the losses and stop without writing, dispatching backfill, or regenerating. On approval:

1. Relocate confirmed tombstone rows verbatim, including body citations, to `docs/memory/_shared/removed-domains.md`. On creation, write its leading routing `description:` per `$(fab kit-path)/templates/memory.md`, then H1 and the rows. Merge by row identity if the ledger exists. Leave it byte-stable when there are no new rows.
2. Dispatch `/docs-hydrate-memory` as a general-purpose sub-agent with the standard project context (`_preamble.md` § Subagent Dispatch (core)). Request backfill of the tree with the reorg defer-regen signal. Pass the operation only, without a file manifest.
3. After backfill, apply any approved structural migrations below and let their normal apply handle regeneration. For loss remediation without migrations, run only apply item 4, once.

For each approved migration:

1. **Move files or sections.** Use `git mv` semantics when available and preserve moved frontmatter. Follow § `split-file` (file-granularity split) for splits. For `merge-file`, move B's unique sections to A, delete empty B, and retarget all its inbound links to A.
2. **Rewrite links** from the Link Impact note. Preserve `#anchor` and leave unchanged targets alone. For split links, follow § `split-file` (file-granularity split).
3. **Prepare frontmatter.** Apply `$(fab kit-path)/templates/memory.md` frontmatter rules to new topic files; copy or synthesize the description from the source. For new domain or sub-domain indexes, follow `_memory-write.md` § Stub before indexing.
4. **Regenerate indexes and logs.** Follow `_memory-write.md` § Refuse before regeneration and § Regenerate generated files.
5. **Verify (no-dangling-link guard).** Confirm all headings and bundle-relative link targets survived. Report any dangling `](/…)` link and its file. Do not finalize until the link is rewritten. **Abort escape**: for an absent or ambiguous target, roll back that migration’s moves and link edits, follow item 4, report the rollback, and continue.

**Staging apply.** Use the normal migration flow for approved `_unsorted/` moves. Confirm each proposed deletion separately before removing the file.

Present a change summary after all approved migrations are finalized.

---

## Output

```
Scanned {D} domains, {N} memory files ({L} total lines).

{Themes table}
{Shape Report — incl. over-size file rows (split candidates)}
{Loss remediation report — only when Step 1 reports exit 2}
{Duplicate Coverage table — only when the same topic is covered in 2+ files}
{_unsorted/ Triage — only when _unsorted/ is non-empty}
{Diagnosis}
{Proposal — incl. Link Impact for any move-bearing migration}

Apply this reorganization? (apply all / cherry-pick / skip)
```

After apply: `Reorganization complete: {M} sections moved, {F} files moved, {SF} files split, {MF} files merged, {S} files modified, {C} files/sub-domains created, {L2} links rewritten, {D2} domains split/merged, {UT} _unsorted/ files triaged ({UD} deleted). Indexes regenerated via fab docs-index docs/memory; no dangling links.`

When loss remediation ran, also report: `Loss remediation: {T} tombstone rows relocated to _shared/removed-domains.md, {B} files backfilled with description: frontmatter (via docs-hydrate-memory sub-agent).` When the user declined remediation: `Losses reported; tree left intact (no files mutated).`

If no changes needed: `Current structure is well-organized — no reorganization needed.` (and the Shape Report shows all folders within bounds).

### Completion chain → `/docs-distill-memory`

After the completion output above, emit a `Next:` line pointing at `/docs-distill-memory`: the composition order is *structure first (reorg), prose second (distill)*.

**Reuse the Step 1 call — no second survey.** Use its `malformed[]` and
`warnings[]` snapshot and aggregate the four distillation finding kinds exactly
per `docs-distill-memory.md` § Step 0: Survey mode (no-arg only). Counts are best-effort
because approved migrations can change the tree before completion; distill
re-surveys at entry.

Then emit, when N ≥ 1 flagged files across M domains (listed **first**, before the other options):

```
Next: /docs-distill-memory (N files flagged across M domains), or /fab-new
```

When N = 0 (nothing flagged), omit the count-bearing pointer and emit the normal completion `Next:` (e.g. `Next: /fab-new`).

When Step 1 receives sampled advisories, omit unavailable counts and emit a
plain `Next: /docs-distill-memory, or /fab-new`; never fabricate counts.

---

## Error Handling

| Condition | Action |
|-----------|--------|
| `docs/memory/index.md` missing | Abort: "Run /fab-setup first." |
| No memory domains or files besides indexes | Abort: "Nothing to reorganize." |
| File write/move fails during apply | Report error, roll back that migration, continue |
| Content verification fails | Warn, show missing heading, ask to proceed |
| `split-file` with no dominant topic AND un-anchored inbound links (ambiguous retarget) | Take the abort escape (Step 5 Verify item): roll back that migration, regenerate indexes, continue with the rest |
| `_unsorted/` triage `delete` proposal | Apply **only after explicit per-file confirmation**; never batch-delete staged files. `move` proposals ride the normal per-migration apply |
| Broken bundle-relative link remains after a move | **Hard block** — report the dangling `](/…)` link; do not finalize that migration until it is rewritten. If it cannot be rewritten, take the abort escape defined in Step 5's Verify item (apply item 5): roll back that migration, regenerate indexes, continue with the rest |
