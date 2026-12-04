---
type: memory
description: "Standalone memory hydration by ingest, codebase generation, or frontmatter-only backfill. Covers argument routing, the shared write helper, the memory template, and index maintenance."
---
# Hydrate

**Domain**: memory-docs

## Overview

`/docs-hydrate-memory [sources...|folders...|backfill]` is a standalone skill that operates in three modes: **ingest mode** (fetching URLs or reading `.md` files into `docs/memory/`), **generate mode** (scanning the codebase for undocumented areas and producing structured memory files), and **backfill mode** (re-scanning an existing tree to add missing `description:` frontmatter). Mode is determined automatically by argument type — ingest/generate by argument type, backfill by the explicit `backfill` keyword or a `/docs-reorg-memory` dispatch. It requires `docs/memory/` to exist (created by `/fab-setup`). See [hydrate-generate](/memory-docs/hydrate-generate.md) for full generate mode requirements. The skill file carries an explicit `## Context Loading` override section (d9rs) (it skips the always-load layer — the skill-file override the `_preamble.md` §1 derivation rule keys on; see [_shared/context-loading](/_shared/context-loading.md)) and declares `helpers: [_memory-write]` for the write procedure.

> **Distinct from pipeline hydrate**: This file documents the standalone `/docs-hydrate-memory` skill. The `/fab-continue` pipeline hydrate stage (which advances a change from `review: done` to `hydrate: done` and updates `docs/memory/` from the requirements in the change's plan) is documented in [execution-skills](/pipeline/execution-skills.md) under "Hydrate Behavior (via `/fab-continue`)". The pipeline hydrate stage reads `## Deletion Candidates` from `plan.md` informationally (per execution-skills Hydrate Behavior Step 3) — see that file for the authoritative behavior.

## Requirements

### Standalone Hydrate Skill

The system provides `/docs-hydrate-memory [sources...|folders...]` as an independent skill containing hydration and generation logic. It is defined in `$(fab kit-path)/skills/docs-hydrate-memory.md` and is auto-discovered by `fab sync`'s kit-skills-dir enumeration (no manifest registration).

### Argument-Driven Mode Selection

The skill determines its operating mode from argument type:

| Argument type | Detection rule | Mode |
|---|---|---|
| `backfill` keyword | First argument is the literal `backfill`, OR the invocation is a `/docs-reorg-memory` dispatch naming the operation | Backfill (re-scan existing tree for files missing `description:`) |
| No arguments | Argument list is empty | Generate (scan from project root) |
| URL | Matches `notion.so`, `notion.site`, `linear.app`, or `http(s)://` | Ingest |
| Markdown file | Path ends with `.md` | Ingest |
| Folder | Path resolves to an existing directory | Generate |

Backfill is checked first — it is reached only by the explicit `backfill` keyword or a reorg dispatch, so it never collides with bare ingest/generate routing. Mixed-mode invocations (e.g., a URL and a folder) SHALL be rejected with an error.

### Ingest Mode Behavior

Ingest fetches each source and maps topics to domains. Step 3 creates new files or rewrites existing topic sections in place following `$(fab kit-path)/templates/memory.md`. For a new domain or sub-domain, follow `_memory-write.md` § Stub before indexing. Steps 3.5 and 4 use the helper's post-write self-check, guard, and regeneration procedure once after all sources are processed.

### Generate Mode Behavior

Generate scans the codebase, presents an interactive gap report, and generates memory files for selected gaps. It uses ingest Step 3 for placement and authoring, and directly points to ingest Steps 3.5 and 4 for the self-check and regeneration. See [hydrate-generate](/memory-docs/hydrate-generate.md).

### Backfill Mode Behavior

Backfill adds missing `description:` frontmatter to existing topic files. A user can invoke `/docs-hydrate-memory backfill` to address `missing-description` advisories. `/docs-reorg-memory` dispatches backfill for the description portion of exit-2 loss remediation. First-run seed import can carry existing descriptions without backfill. See [docs-index](/memory-docs/docs-index.md) § Manual Block.

- **Scope**: backfill preserves the body byte-for-byte, including any existing `## Changelog`. It edits leading frontmatter and prepares index stubs. It skips ingest Step 3.5 and leaves structural remediation to reorg.
- **Independent scan**: both invocation forms walk the tree without a caller manifest. A topic qualifies when it has no frontmatter or lacks a `description:` key.
- **Synthesis**: use the file's Overview, first section, or H1. Prefer a fitting description from an existing curated index row, and apply the description rules in `$(fab kit-path)/templates/memory.md` to the chosen text. Skip any file carrying a `description:` key and stamp `type: memory` only when adding a missing description.
- **Index stubs**: follow `_memory-write.md` § Stub before indexing for missing indexes and supply any missing index descriptions in frontmatter.
- **Caller-aware regeneration**: direct backfill follows ingest Step 4. A reorg dispatch defers regeneration to reorg.

> For the detection, approval, and remediation sequence in `/docs-reorg-memory`, see [templates](/memory-docs/templates.md) § Memory Tree Shape.

### Refuse-Before-Regen Guard

Every direct invocation that regenerates follows `_memory-write.md` § Refuse before regeneration. Exit 2 routes to approved reorg remediation. The CLI owns exit tiers, including independent blocking source findings and non-blocking advisories. See the [index safety contract](/memory-docs/docs-index.md#safety-contract-generalized-per-root).

### Prerequisite

`/docs-hydrate-memory` requires `docs/memory/` to exist. If missing, it aborts with: "docs/memory/ not found. Run /fab-setup first to create the memory directory."

### Idempotent Hydration (merge as current truth)

Re-running with the same sources preserves manually added content and rewrites the same affected topic sections without duplicating entries. Follow the authoring rules in `$(fab kit-path)/templates/memory.md`.

### Index Ownership Model (defined once)

`_memory-write.md` owns stub creation and generated-file regeneration, including conflict recovery. Descriptions remain curated frontmatter. See [docs-index](/memory-docs/docs-index.md) § Manual Block for the hand-managed region in primary landings.

### Index Maintenance

Each hydration invocation that owns regeneration updates the navigable indexes **mechanically** via `fab docs-index docs/memory` — the skill never hand-edits index rows:
- **Top-level** (`docs/memory/index.md`): domains-only — `| Domain | Description |`. There is no inlined per-file "Memory Files" column (tciy); per-domain descriptions come from each domain `index.md`'s `description:` frontmatter (round-tripped by the generator).
- **Domain-level** (`docs/memory/{domain}/index.md`): file rows — `| File | Description |`. Each row's Description is read from the topic file's `description:` frontmatter; the index carries no dates (content-only, branch-independent) (ugde). Recency-at-a-glance lives in the per-folder `log.md`, which consumes the batched `git log` pass (see Per-folder `log.md` below).
- **Sub-domain-level** (`docs/memory/{domain}/{sub-domain}/index.md`): same file-row contract as a domain index, generated for every sub-domain directory holding ≥1 non-index `.md` (sx7a); the skill's tier descriptions name all three tiers (d9rs).
- **Per-folder `log.md`** (bmzo): the same `fab docs-index docs/memory` call also (re)generates each folder's C-lite change log. The index tiers are a pure function of folder contents + frontmatter (content-only, no git dates) (ugde); the `log.md` files regenerate **append-only** under the **freeze-on-write** model (tayp), and `log.md` is the sole consumer of the batched `git log` pass for its dates — the existing `log.md` is authoritative and write-once, so regeneration reads it back and appends only new `(file-base, change-id)` entries rather than re-projecting live git from scratch (and a new unattributable commit is frozen, not re-projected). This keeps a hydration run from churning unrelated `log.md` entries on a history rewrite. See [templates](/memory-docs/templates.md) § Generated `log.md` and [pipeline/schemas.md](/pipeline/schemas.md) § Freeze-on-Write `log.md` Generation for the full contract.
- The command is the single writer of all index levels **and `log.md` files** — both are byte-stable / idempotent, so re-running produces no diff and any post-merge conflict auto-resolves by re-running `fab docs-index docs/memory`.
- Memory writers MUST author the `description:` frontmatter on every new/modified topic file so the regenerated index has content.
- Formats follow `docs/specs/templates.md`

## Design Decisions

### Extract Hydration from Init into Standalone Skill
**Decision**: Move Phase 2 verbatim from `fab-init.md` into `fab-hydrate.md`, then remove it from init.
**Why**: Preserves tested hydration logic; single source of truth. Clean separation — init = structure, hydrate = content.
**Rejected**: Rewriting hydration from scratch in the new skill — risks introducing bugs and inconsistencies.
*Introduced by*: 260207-q7m3-separate-hydrate-smart-context

### Hydrate Requires docs/memory/ to Exist
**Decision**: `/docs-hydrate-memory` checks for `docs/memory/` and aborts if missing, directing user to run `/fab-setup` first.
**Why**: Keeps the dependency clear — init creates structure, hydrate populates it.
**Rejected**: Auto-creating `docs/memory/` in hydrate — would blur the separation of concerns.
*Introduced by*: 260207-q7m3-separate-hydrate-smart-context

### Memory Index Maintenance is a Mechanical `fab docs-index docs/memory` Call
**Decision**: The hydrate skill regenerates `docs/memory/` indexes by invoking the deterministic `fab docs-index docs/memory` Go subcommand, not by hand-editing index rows in skill instructions.
**Why**: Hand-maintained per-row index cells (`description`, and formerly a `Last Updated` date) were the dominant merge-conflict and drift source — they get rewritten on nearly every memory edit. A generated, byte-stable index removes the hand-edit entirely, so two branches can never produce conflicting hand-edits to the same row, and any residual textual conflict auto-resolves by re-running the command. The render is a pure function of folder contents + `description:` frontmatter (content-only (ugde) — a `git log` projection is HEAD/branch-relative and so not idempotent, so there is no date column), mirroring the established `internal/prmeta` Render/Gather pattern.
**Rejected**: Markdown skill instructions for index updates (the prior approach) — they silently drift (the old root roster listed 18 files when 20+ existed; the former hand-stamped dates were already wrong). A bespoke bash table-parser was also rejected earlier as brittle; the deterministic Go helper is admitted by the constitution (cf. `prmeta`/`impact`/`score`) and is fully unit-testable.
*Introduced by*: 260207-q7m3-separate-hydrate-smart-context (original inline-instruction design); *Updated by*: 260607-tciy-memory-tree-shape-rebalance (mechanical `fab docs-index docs/memory`)

### Backfill Is Strictly Body-Preserving — Changelog Stripping Lives Elsewhere
**Decision**: Backfill only prepends/edits leading FKF frontmatter; it preserves the body, including any `## Changelog` section.
**Why**: The frontmatter pass can supply routing descriptions while preserving the topic and any history in it.
**Rejected**: Stripping changelogs during backfill risks losing history that has no seed.
*Introduced by*: 260614-8fr5
