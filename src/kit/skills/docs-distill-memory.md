---
name: docs-distill-memory
description: "Rewrite existing memory files to the FKF present-truth style — strip transition narration and superseded-state prose, cap descriptions, relocate rationale into Design Decisions. Optional <domain>: named forces a full read of that one domain; omitted surveys all domains and loops every flagged one sequentially. One domain per approval unit (per-domain gate retained); read-only until you approve."
helpers: [_memory-write]
---

# /docs-distill-memory [<domain>]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

## Contents

- Purpose
- Arguments
- Pre-flight
- Context Loading
- Behavior
- Output
- Error Handling

---

## Purpose

Rewrite memory topic files in place to FKF present truth, one domain per explicit approval. The skill advances no stage and moves no files. For structural changes or cross-file duplicate coverage, use `/docs-reorg-memory`.

### What a rewrite does (FKF §3.2 / §3.3)

The normative source is `$(fab kit-path)/reference/fkf.md` §3.2–§3.3.

| Class | Detect | Action |
|-------|--------|--------|
| 1–2 | Transition narration or superseded-state prose | Remove intent-free history already recorded in `log.md`, git, or archived changes; relocate durable intent per the guard below. |
| 3 | `description:` over the cap or carrying a change ID | Apply the memory template's description rules and preserve useful displaced detail in the body. |
| 4 | Rationale woven into narration | Relocate it into `## Design Decisions`; never delete it. |
| 5 | Allowed trailing `(change-id)` or `*Introduced by*` provenance | Preserve it. |
| 6 | Change ID in a heading | Strip the token, preserving useful provenance as a trailing citation. Full dated IDs always match; bare four-character IDs match only when registry-plausible. |
| 7 | Byte-identical duplicate heading/block | Remove the later copy. Flag near-duplicates for manual review; never auto-merge them. |
| 8 | Changelog-shaped bullet inside `## Design Decisions` | Convert durable content to the available four-field decision shape, without inventing rationale; remove only pure recorded history. |
| 9 | Operational TODO or next-step checklist | Relocate it to `fab/backlog.md`; never delete it. |

### Rationale-preservation guard (the critical constraint)

Preserve durable intent, including deliberate-behavior defenses and rejected alternatives, in present-tense `## Design Decisions` (**Why** / **Rejected**). Drop intent-free narration only if its content is already in the folder log, git history, or archived changes. When unsure, relocate the text as rationale.

### Generated files & the tombstone exemption

Exclude generated `index.md` and `log.md` at every tier, the curated read-only seed `log.seed.md`, and the tombstone ledger `docs/memory/_shared/removed-domains.md` (FKF §3.3). Indexes are read for navigation only. Follow `_memory-write.md` § Regenerate generated files.

---

## Arguments

- **`<domain>`** *(optional)* — one case-insensitive substring of a domain folder name. Reject multiple arguments, ambiguous matches, and unknown names per § Error Handling.
- **Named** — read that domain in full (Steps 1–5).
- **Omitted** — survey (Step 0), then process the worklist (Step 6).

---

## Pre-flight

Require a readable `docs/memory/index.md`. For each resolved target, require a domain folder with at least one topic file under the exclusions in § Generated files & the tombstone exemption. Stop on failure with the corresponding § Error Handling message.

---

## Context Loading

Skip the always-load layer under `_preamble.md` § 1. Always Load. No active change, config, or constitution is required. Read only §3.2–§3.3 of `$(fab kit-path)/reference/fkf.md` to cite the deployed rules. Read the indexes and topic files at the steps below.

---

## Behavior

### Step 0: Survey mode (no-arg only)

With no argument, run `fab docs-index docs/memory --check --json` once. Use its JSON on all check exit tiers (see `_cli-fab-docs.md` § fab docs-index). This survey ranks candidates without a full read. For each domain, count files with these findings:

| Array | Kinds |
|-------|-------|
| `malformed[]` | `description-change-id` (registry-gated), `description-over-cap` (>1000 runes) |
| `warnings[]` | `description-length` (501–1000), `narration-density` (≥5 markers) |

Apply § Generated files & the tombstone exemption to finding paths, deduplicate by path, and roll sub-domain files up to their first folder under `docs/memory/`. A missing `type: memory` does not affect ranking.

**Sampled-output fallback.** When the report is sampled (see `_cli-fab-docs.md` § fab docs-index), scan all domains and sub-domains read-only under the same exclusions. Check for descriptions longer than 500 characters or carrying change IDs (for example `— xu0k` or `(d9rs)`), and grep bodies for narration (for example `renamed`, `supersed`, `was` followed by a backtick, `superseding the historical`, `inverts`). Merge the heuristic findings with the complete `malformed[]` findings. An omitted advisory does not establish an empty domain, and normal sampling needs no upgrade recommendation.

Report counts in root index-table order with the heuristic caveat in § Output. Announce the ordered worklist of domains with ≥1 flagged file. If it is empty, emit the all-clean branch and stop. The caveat is required because unflagged domains can still contain superseded prose.

### Step 1: Read the domain (read-only)

Read the root index, the target domain and sub-domain indexes, and every topic file in the target domain recursively, applying § Generated files & the tombstone exemption. Classify candidates using § What a rewrite does (FKF §3.2 / §3.3) and § Rationale-preservation guard (the critical constraint). Use Step 0's narration examples as starting points for the full read.

### Step 2: Per-file proposed-rewrite report

Emit a per-file report so the user sees the full blast radius before approving — the `/docs-reorg-memory` propose-then-apply idiom. For each file with proposed changes:

```
## Proposed rewrites — {domain}

### docs/memory/{domain}/{file}.md
- description: 5,912 → 418 chars (change-ids stripped: 260703-gvxd, +12 bare); displaced detail → body ## Overview
- remove transition narration: 3 lines (recorded in log.md — safe)
    - "renamed operator4 → operator in 260703-gvxd, superseding the historical …"
- strip change-id heading suffixes: 2 headings (kept as trailing citations where provenance matters)
    - "### Dispatch States (xu0k)" → "### Dispatch States"
- dedupe byte-identical blocks: 1 (near-duplicates flagged: 1 — see below, NOT auto-merged)
- rewrite DD changelog bullets: 1 — "- **260703-gvxd — retired the poll shim**" → four-field Design Decision entry
- RELOCATE TODOs → fab/backlog.md: 1 — "TODO: delete the stale gh secret" (relocated, never deleted)
- RELOCATE to Design Decisions (Why): 1 block — the Copilot poll-predicate "do not simplify" note (recorded nowhere else — intent preserved)
- keep: trailing (change-id) citations ×7, *Introduced by* ×2
- ⚠ near-duplicate flagged for manual review (NOT auto-merged): the two "## Retry policy" sections differ by one sentence

### docs/memory/{domain}/{other}.md
- no changes — already present-truth
```

Show enough of each proposed edit (before/after snippets for the non-obvious ones, especially every **relocation** — both the Design-Decisions relocations and every TODO → `fab/backlog.md` relocation) that the user can judge it. State per file whether any content is deleted vs. relocated, and name where deleted content is already recorded. **Every near-duplicate (class 7) is flagged for manual review, never listed as an auto-removal** — content judgment stays with the human gate.

If the domain is already present-truth, report **"no rewrites proposed — {domain} is already distilled"** and stop (idempotency, a fab-kit design principle).

### Step 3: User confirmation

Options: **Apply all**, **Cherry-pick** (select specific files), **Skip** (keep analysis only). Mutate nothing until the user approves. If the user declines, report the analysis and stop — no file changed.

### Step 4: Apply approved rewrites

For each approved file, apply the accepted changes under `$(fab kit-path)/templates/memory.md`:

1. Rewrite narration and superseded statements per the rationale-preservation guard. Preserve existing trailing citations and `*Introduced by*` fields verbatim. Add `*Introduced by*: {change-name}` for relocated rationale when known.
2. Strip change-ID heading suffixes and retain useful provenance as trailing body citations.
3. Remove only later byte-identical blocks. Leave near-duplicates for manual review.
4. Convert changelog-shaped Design Decisions bullets carrying durable intent to the template's decision entry. Move provenance to `*Introduced by*` or a trailing citation. If Why or Rejected cannot be derived, keep only the available fields (Decision and *Introduced by*). Never fabricate rationale. Remove pure history under the rationale-preservation guard.
5. Relocate operational TODOs from approved files to `fab/backlog.md`, the only write outside `docs/memory/`. Create the file with `# Backlog` if absent and append under `## Open` (create it if absent):

   ```markdown
   - [ ] [{fresh-4char-id}] {YYYY-MM-DD}: {TODO text} (relocated from docs/memory/{domain}/{file}.md by /docs-distill-memory)
   ```

   Use today's date and a fresh lowercase alphanumeric ID distinct from registered changes and backlog IDs. Keep TODOs in any file the user did not approve.
6. Fix descriptions per the template and move useful displaced detail to the relevant body section without duplicating it. Apply the template's type and link rules even when a description already conforms.

### Step 5: Regenerate indexes (refuse-before-regen guard)

Follow `_memory-write.md` § Refuse before regeneration and § Regenerate generated files. Byte-stable regeneration makes a no-op re-run produce no index diff. Heed shape advisories and use any remaining description-length advisories as a signal to trim further. See `_cli-fab-docs.md` § fab docs-index for blocking findings.

### Step 6: All-domains loop (no-arg only)

Run Steps 1–5 for each domain on the initial Step 0 worklist in the main session, without re-surveying or dispatching domains. Prompt separately for each domain. Continue after a skip or a no-change result. Keep skipped and partially distilled domains in the terminal summary. On an exit-2 guard refusal, preserve applied rewrites and defer regeneration; continue or report all remaining domains if the domain outcome stops the loop. Once the worklist is exhausted, emit the terminal summary and dynamic `Next:` from § Output.

---

## Output

**Survey report (no-arg only, Step 0)** — emit the flagged or all-clean branch from this combined template; `# … branch` labels organize the template and are never emitted:

```
# Flagged branch
Surveying docs/memory/ — heuristic scan across {N} domains (read-only)...

  _shared        2 files flagged
  distribution   3 files flagged
  memory-docs    —
  pipeline       —
  runtime        1 file flagged

Survey is heuristic; run /docs-distill-memory <domain> to force a full read of a single domain.

Looping 3 flagged domains in index order: _shared → distribution → runtime.
Distilling _shared (1 of 3) → reading its topic files in full...

# All-clean branch
Surveying docs/memory/ — heuristic scan across {N} domains (read-only)...

All domains distilled (survey heuristic) — no candidate domains flagged.
Survey is heuristic; run /docs-distill-memory <domain> to force a full read of a specific domain.
```

**Domain, terminal, and next output** — emit only the applicable lines/branch; `# …` labels are not output, and an explicit `<domain>` starts at the domain block:

```
Distilling docs/memory/{domain}/ ({i} of {M}) — reading {N} topic files (read-only)...

{per-file proposed-rewrite report}

Apply these rewrites? (apply all / cherry-pick / skip)

# Applied outcome
{domain} distilled — {F} files rewritten, {D} narration lines removed, {H} change-id heading suffixes stripped, {B} byte-identical blocks deduped ({N} near-duplicates flagged), {DD} DD changelog bullets rewritten, {T} TODOs relocated → fab/backlog.md, {R} rationale blocks relocated to Design Decisions, {C} descriptions capped/de-id'd. Indexes regenerated via fab docs-index docs/memory; no generated file hand-edited.

# No-change / skipped outcomes
No rewrites proposed — {domain} is already distilled (present-truth).
Analysis reported; {domain} left intact (no files mutated).

# Terminal summary — one
All domains distilled — {M} domains processed ({F} files rewritten total). No candidates remain (survey heuristic).
Distillation loop complete — {P} of {M} domains distilled; {S} skipped/remaining: _shared (2 files flagged), runtime (1 file flagged).

# Dynamic Next — one
Next: all domains distilled (survey heuristic) — /docs-reorg-memory or /fab-new
Next: skipped/remaining — /docs-distill-memory _shared (2 files flagged), /docs-distill-memory runtime (1 file flagged); or /docs-reorg-memory, /fab-new
```

No-change and skipped outcomes continue the loop; skipped or partially cherry-picked domains remain in the terminal summary. For an exit-2 refusal, follow Steps 5–6.

The dynamic `Next:` reflects the initial survey minus fully distilled domains. For explicit-`<domain>` mode, survey at completion. List remaining domains in `docs/memory/index.md` order with flagged-file counts for targeted follow-up.

---

## Error Handling

| Condition | Action |
|-----------|--------|
| `docs/memory/index.md` missing | Abort: "docs/memory/ not found. Run /fab-setup first." |
| No `<domain>` argument | *(not an error — runs survey mode + the all-domains loop, Behavior Steps 0 and 6)* |
| Domain folder missing / no topic files (explicit `<domain>`) | Abort: "Domain '{domain}' not found (or has no topic files). Available: {list domain folders}." |
| Ambiguous domain (matches >1 folder) | Abort: "'{domain}' matches {N} domains: {list}. Name one." |
| Multiple domains passed | Abort: "One domain per named run — run /docs-distill-memory with no argument to loop every flagged domain (each still approved on its own), or name a single domain." |
| `fab docs-index docs/memory --check` exit 2 (destructive loss) | Follow Step 5 for regeneration; Step 0 still surveys. |

---

Next: {surveyed skipped/remaining domains, e.g. skipped/remaining — /docs-distill-memory runtime (1 file flagged); or /docs-reorg-memory, /fab-new}
