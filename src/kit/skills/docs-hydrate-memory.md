---
name: docs-hydrate-memory
description: "Hydrate memory from external sources or generate from codebase analysis. Safe to re-run."
helpers: [_memory-write]
---

# /docs-hydrate-memory [sources...|folders...]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

## Contents

- Purpose
- Pre-flight Check
- Context Loading
- Arguments
- Ingest Mode Behavior
- Generate Mode Behavior
- Backfill Mode Behavior
- Output
- Idempotency
- Error Handling

---

## Purpose

- **Ingest** (URLs, Markdown files): Fetch sources and create or merge memory by topic.
- **Generate** (folders, no arguments): Scan code, confirm gaps with the user, and document selected gaps.
- **Backfill** (keyword or reorg dispatch): Add missing frontmatter to an existing memory tree.

### Index Ownership

Follow `_memory-write.md` § Stub before indexing and § Regenerate generated files. See its guard before any regeneration.

---

## Pre-flight Check

1. `docs/memory/` directory must exist
2. `docs/memory/index.md` must exist and be readable

**If either fails, STOP**: `docs/memory/ not found. Run /fab-setup first to create the memory directory.` Do NOT create these.

---

## Context Loading

Skip the always-load layer under `_preamble.md` § 1. Always Load. Read only the pre-flight files up front and load mode-specific inputs during execution. No project config, constitution, or active change is required.

---

## Arguments

- **`[sources...|folders...]`** *(optional)* — zero or more URLs, local `.md` paths, or folder paths.
- **`backfill`** *(keyword)* — routes to **Backfill mode** (see below). Also entered when `/docs-reorg-memory` dispatches this skill during index loss remediation.

### Argument Classification & Mode Routing

| Argument type | Detection | Mode |
|---|---|---|
| `backfill` keyword | First argument is the literal `backfill`, OR the invocation is a `/docs-reorg-memory` dispatch naming the operation | **Backfill** (re-scan existing tree for files missing `description:`) |
| No arguments | Empty list | **Generate** (scan from project root) |
| URL | `notion.so`, `notion.site`, `linear.app`, or `http(s)://` | **Ingest** |
| Markdown file | Path ends `.md` | **Ingest** |
| Folder | Resolves to existing directory | **Generate** |

Check backfill first. Reject extra positional arguments in backfill and mixed modes in other invocations (see § Error Handling). Abort on a missing folder with `Folder not found: {path}`.

---

## Ingest Mode Behavior

### Step 1: Fetch/Read Source Content

- **Notion URL**: Fetch via MCP tool/API. Extract title and body.
- **Linear URL**: Fetch via MCP tool/API. Extract title, description, details.
- **Local path**: Read directly. If directory, recursively read all `.md` files.

Report: `Fetched: {title or filename} ({source type})`

### Step 2: Analyze and Map to Domains

For each source: identify **domains** (logical topic areas) and **topics** within each. Map to target files: `docs/memory/{domain}/{topic}.md`.

### Step 3: Create or Merge Memory Files

For each topic, create its domain folder as needed and follow `_memory-write.md` § Stub before indexing for any missing domain or sub-domain index. For new topics, fill the template's skeleton. For existing topics, rewrite the affected section as current truth and preserve manual content.

### FKF authoring rules

Read and follow `$(fab kit-path)/templates/memory.md` when creating or updating topic files.

**Shape bounds (SHOULD guidance)** when placing topics into domains:
- Aim for **~5–12 topic files per folder**. Past ~12, `fab docs-index docs/memory` warns — consider a sub-domain.
- **Max depth 3**: `docs/memory/{domain}/{sub-domain}/{topic}.md`.
- Introduce a sub-domain **only reactively**, when a cohesive cluster of **≥8 files** exists. Never pre-build hierarchy.
- Reserved domains `_shared/` (cross-cutting) and `_unsorted/` (staging) are exempt from the width bound.

### Step 3.5: Post-Hydrate Self-Check (before regen)

Follow `_memory-write.md` § Post-write self-check.

### Step 4: Regenerate Indexes (`fab docs-index docs/memory`)

Follow `_memory-write.md` § Refuse before regeneration and § Regenerate generated files. See `_cli-fab-docs.md` § fab docs-index for advisory and blocking findings.

---

## Generate Mode Behavior

### Step 1: Codebase Scanning

Scan target scope (project root if no args, specified folders otherwise). Exclude `.git/`, `node_modules/`, `vendor/`, `__pycache__/`, `dist/`, `build/`.

Detect gaps in five categories:

1. **Modules**: Top-level source dirs without matching `docs/memory/` domains
2. **APIs**: Route definitions, endpoint handlers, CLI commands, exported interfaces not in memory
3. **Patterns**: Recurring structural patterns (3+ occurrences) without memory coverage
4. **Configuration**: Config files and env var references not documented
5. **Conventions**: File naming patterns, directory conventions (lowest priority)

Cross-reference against existing memory — exclude already-covered areas.

### Step 2: Gap Report & Interactive Scoping

**Zero gaps**: Output `No memory gaps found. docs/memory/ is up to date.` and stop.

**Gap report format** (grouped by category with priorities):

```
## Memory Gap Report

### Modules
1. [High] auth module — src/auth/
2. [Medium] utils — src/utils/

### APIs
3. [High] REST API endpoints — src/api/routes/
```

**4+ gaps**: Use AskUserQuestion with options: "All", "All High priority", "Select by number", "Select by category".

**1-3 gaps**: Confirm: `Found {N} undocumented area(s). Document all?`

### Step 3: Memory File Generation

For each selected gap, read all source files in scope and synthesize one memory
file per gap using ingest Step 3 and its FKF authoring rules. Derive RFC 2119
requirements from code, include Design Decisions where inferable, and strip the
template's guidance comments.

Mark ambiguous inferences with `[INFERRED]` inline near the relevant requirement.

Use ingest Step 3 for placement and shape bounds.

### Step 3.5: Post-Hydrate Self-Check (before regen)

Follow ingest Step 3.5.

### Step 4: Regenerate Indexes

Follow ingest Step 4.

---

## Backfill Mode Behavior

Run `/docs-hydrate-memory backfill` for `missing-description` advisories. During exit-2 remediation, `/docs-reorg-memory` dispatches it for `description` losses. First-run generation can proceed without backfill (see `_cli-fab-docs.md` § fab docs-index for seed import and sparse descriptions).

> **Scope**: Backfill is body-preserving: only edit leading frontmatter and prepare index stubs. Preserve bodies byte-for-byte, including any existing `## Changelog`. Skip the ingest/generate Step 3.5 self-check and body authoring rules. Leave tombstones, custom groupings, and file moves to reorg.

### Step 1: Re-scan `docs/memory/` (no caller manifest)

Walk the tree for topic files (non-`index.md` Markdown) with no frontmatter or no `description:` key. Both direct and dispatched runs scan independently; the caller names the operation.

### Step 2: Synthesize and write `description:` frontmatter

1. Read the file's own Overview, first section, or H1 to synthesize its routing description.
2. Prefer an existing curated index-row description that fits the file. Apply the template's description rules in item 3 to reused text.
3. Write only the leading frontmatter using the shape and description rules in `$(fab kit-path)/templates/memory.md`.
4. Skip files already carrying `description:`. Stamp `type: memory` only when backfilling a missing description.

### Step 3: Create missing index stubs (stub-before-index)

Apply `_memory-write.md` § Stub before indexing to domains and sub-domains with missing indexes. Supply missing index descriptions in frontmatter.

### Step 4: Caller-aware index regeneration

- **Reorg dispatch** (defer-regen signal): Leave regeneration to the caller, once at the end of its rebalance.
- **Direct user invocation**: Follow ingest Step 4.

---

## Output

Canonical format (ingest mode):

```
Hydrating memory from {N} source(s)...
Fetched: {title} ({source type})
Created: docs/memory/{domain}/{topic}.md
Updated: docs/memory/{domain}/index.md   (via fab docs-index docs/memory)
Updated: docs/memory/index.md            (via fab docs-index docs/memory)
Hydration complete — {N} files created, {M} updated.
```

Generate mode replaces "Hydrating" with "Scanning codebase for memory gaps..." and includes the gap report before generation output. Re-hydration shows "merged new content" for updated files. Zero gaps stops after the scan summary.

Backfill mode reports the re-scan and per-file frontmatter additions, e.g.:

```
Scanning docs/memory/ for files missing description: frontmatter...
Backfilled: docs/memory/{domain}/{topic}.md   (description: added; body unchanged)
Skipped:    docs/memory/{domain}/{other}.md   (already has description:)
Backfill complete — {N} files backfilled, {M} skipped, {S} index stubs created.
```

When dispatched by reorg, backfill appends `(index regen deferred to caller)`; when invoked directly, it appends the regenerated-index lines like the other modes.

---

## Idempotency

On re-run, merge affected topic sections without duplicating entries. Preserve manual edits and `[INFERRED]` markers during regeneration. Indexes are byte-stable without a content change. Backfill skips files already carrying `description:`.

---

## Error Handling

| Condition | Action |
|-----------|--------|
| `docs/memory/` or `docs/memory/index.md` missing | Abort with init guidance |
| Mixed-mode arguments | Reject with explanation |
| `backfill` keyword followed by extra arguments | Reject: "backfill takes no arguments — it re-scans docs/memory/ itself. Run /docs-hydrate-memory backfill with no further arguments." |
| Folder path doesn't exist | Abort: "Folder not found: {path}" |
| Source URL unreachable / content unreadable | Report error, continue with remaining |
| Domain/file already exists | Use/merge (don't recreate) |
| Backfill: file already has `description:` | Skip (idempotent) — never overwrite an existing description |
| Backfill: every topic file already has `description:` | Report `No files missing description: frontmatter — tree is already on the convention.` and stop (no regen when reorg-dispatched; a direct invocation may still run `fab docs-index docs/memory`, which is a no-op) |

---

Next: {per state table — initialized}
