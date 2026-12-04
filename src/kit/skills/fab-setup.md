---
name: fab-setup
description: "Set up a new project, manage config/constitution, or apply version migrations. Safe to re-run."
---

# /fab-setup [subcommand]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

## Contents

- [Arguments](#arguments)
- [Context Loading](#context-loading)
- [Pre-flight Check](#pre-flight-check)
- [Bootstrap Behavior](#bootstrap-behavior)
- [Config Behavior](#config-behavior)
- [Constitution Behavior](#constitution-behavior)
- [Migrations Behavior](#migrations-behavior)
- [Applying a Migration](#applying-a-migration)
- [Migrations Output Format](#migrations-output-format)
- [Idempotency](#idempotency)
- [Next Steps Reference](#next-steps-reference)

---

## Arguments

| First argument | Remaining argument | Action |
|----------------|--------------------|--------|
| *(none)* | — | Proceed to **Bootstrap Behavior** |
| `config` | Optional `[section]`: `project`, `source_paths`, `checklist`, `context`, `code-quality`, or `code-review` | Proceed to **Config Behavior** and pass `[section]` |
| `constitution` | — | Proceed to **Constitution Behavior** |
| `migrations` | Optional `[file]` | Proceed to **Migrations Behavior** and pass `[file]` |
| `validate` | — | Output `Validation is built into /fab-setup config and /fab-setup constitution — each validates after every edit.` and STOP |
| *(anything else)* | — | Output `Unknown subcommand: {arg}. Valid: config, constitution, migrations. Run /fab-setup with no arguments for full setup.` and STOP |

---

## Context Loading

Setup uses project context only as specified here. It requires no active change and advances no stage.

- **Bare bootstrap**. Load the Always Load layer on re-runs when it exists. Skip it on first run.
- **Config**. Load only `fab/project/config.yaml` if it exists.
- **Constitution**. Load `fab/project/config.yaml` and any existing constitution.
- **Migrations**. Load `fab/project/config.yaml`. If missing, STOP with `fab/project/config.yaml not found. Run /fab-setup to create it.` Skip Change Context and leave version reading and range discovery to Migrations Step 1.

---

## Pre-flight Check

Before doing anything else, verify the kit is accessible:

1. Run `fab kit-path` and check that it exits 0
2. Check that `$(fab kit-path)/VERSION` file exists and is readable

**If either check fails, STOP immediately.** Output: `Kit not found. Run 'fab sync' or 'fab upgrade-repo' to populate the cache.` Do NOT create any files.

### Command Logging

After the pre-flight check passes, log the command invocation:

```bash
fab log command "fab-setup"
```

---

## Bootstrap Behavior

When invoked with no arguments, perform the full structural bootstrap. `/fab-setup` delegates directory/skeleton/deployment creation to `fab sync` (step 1c) while handling interactive config/constitution generation itself.

> **Ordering note**: `fab sync` runs immediately after the interactive config/constitution steps (1a/1b) because it requires a resolvable pinned version (`fab/.fab-version`, stamped by `fab init`). Its scaffolding operations are idempotent copy-if-absent / line-ensure merges.

### Phase 0: Prerequisite Check

Run `fab doctor` as the first step. If doctor exits non-zero, STOP immediately and surface the doctor output to the user. Do NOT create any project artifacts.

This gate applies only to the bare bootstrap flow. Subcommands (`config`, `constitution`, `migrations`) skip this check.

### Phase 1: Structural Bootstrap

Each step is **idempotent** — skip if the artifact already exists and is valid. On re-run, verify and repair rather than recreate.

#### 1a. `fab/project/config.yaml`

If the create-mode trigger holds (see [Config Create Mode](#config-create-mode)): execute **Config Behavior** (below) in create mode.
If exists with the required fields and not a placeholder generation: report "config.yaml already exists — skipping".

#### 1b. `fab/project/constitution.md`

If missing or raw template (contains `{Project Name}`): execute **Constitution Behavior** (below) in create mode.
If exists and not a raw template: report "constitution.md already exists — skipping".

#### 1c. `fab sync` — scaffold, directories, deployment, gitignore

Run `fab sync` and display its output. If it exits non-zero, STOP.

#### 1d. `fab/.kit-migration-version`

`fab sync` (1c) owns this file and reports it in its output.

### Bootstrap Output

```
Found kit v{VERSION}. Initializing project...
{config.yaml + constitution.md interactive creation}
Created: fab/project/config.yaml
Created: fab/project/constitution.md
{fab sync output}
fab/ initialized successfully.

Next: {per state table — initialized}
```

Re-run variant: report config/constitution as OK/repaired instead of `Created`, surface sync's idempotent report, and end with `fab/ structure verified.`

---

## Config Behavior

Create a new `fab/project/config.yaml` interactively or update specific sections. Preserves YAML comments via targeted string replacement. Validates after each edit.

> **Delegation**: `dispatch.mode` and the advanced `dispatch.*` knobs are owned by the `fab setup` interactive wizard — when the user wants to set those, point them at `fab setup` (the binary interviews with detected-capability filtering and writes via the surgical `fab config set` path) instead of hand-editing them here. Agent choice (which CLI, model and effort plays a role) is not a fab setting any more: it belongs to gig, so point the user at `gig preset`; the retired `agent.*` keys are ignored by fab. This skill's config flow covers the identity/structural fields below — a disjoint set.

### Config Arguments

- **`[section]`** *(optional)* — section to edit directly, skipping the menu. Valid values: `project`, `source_paths`, `checklist`, `context`, `code-quality`, `code-review`.

### Config Pre-flight

- **Update mode**: `fab/project/config.yaml` must exist. If missing (direct invocation): STOP with `fab/project/config.yaml not found. Run /fab-setup to create it.`
- **Create mode** (from bootstrap): the create-mode trigger holds (see [Config Create Mode](#config-create-mode)).

### Config Create Mode

Create mode applies when any condition holds:

- `fab/project/config.yaml` is missing.
- The file is a placeholder generation containing `My Project` (the placeholder name older fab-kit embedded stubs wrote — that stub path is retired, but files it generated persist).
- Either required field, `project.name` or `project.description`, is missing.

Before `fab sync`, `fab init` generates the file through `fab config init --project`; when the installed fab-go predates that subcommand, `fab init` fails with an error telling the user to upgrade fab-go.

| Field | Seeded by init | Your job |
|-------|----------------|----------|
| `project.name` | Repo folder name | Show as the default; accept or replace from the user's answer |
| `project.description` | No reliable mechanical seed | Ask the user and add it under `project:` |
| `source_paths` | Existing `src/` directory | Show as the default; accept or replace from the user's answer |
| `test_paths` | Conservative marker detection | Confirm/refine non-interactively with the checks below and report the result |

When the trigger holds:

1. Read the project's README, `package.json`, and other relevant root files.
2. Ask for project name, description, and source paths using seeded values as defaults. Confirm `fab init`'s seeded `test_paths` against current root markers. If a seed is missing or incomplete, use `**/*_test.go` for `go.mod`, `**/test_*.py` and `**/*_test.py` for `pytest.ini` / `pyproject.toml` / `setup.cfg`, and `**/src/test/**` for `pom.xml` / `build.gradle`. Union all applicable patterns with the matches below. Keep patterns anchored and never use bare `**/*test*`.

     | Detected marker | Ecosystem | `test_paths` |
     |---|---|---|
     | `package.json` with jest/vitest dep, or `*.spec.ts`/`*.test.ts`/`*.spec.js`/`*.test.js` present | JS/TS | `**/*.spec.ts`, `**/*.test.ts`, `**/*.spec.js`, `**/*.test.js` |
     | `*.csproj` referencing a test SDK | .NET | `**/*Tests.cs`, `**/*Test.cs` |

   Record the ecosystem and patterns, or `no convention detected`, for step 6. For Rust, note that inline `#[cfg(test)]` tests have no matching glob.
3. Refine the generated file with **targeted string replacement**, never a full rewrite: apply the table decisions while preserving every comment and the managed reference fence. If richer inspection improves a live `test_paths:`, replace its value; if only the fence advertises it, add a live key above the fence when a convention is found, otherwise leave it inherited.
   ```yaml
   test_paths:
     - "**/*_test.go"
   ```
   When no ecosystem was recognized (or the stack uses inline tests like Rust), leave `test_paths` unset (it stays advertised in the fence); the impact breakdown collapses to a single total. Do **not** hand-add or remove the managed reference fence — `fab config upgrade` (auto-run by `fab upgrade-repo`) owns it.
4. **Do NOT touch the pinned version**: the engine version lives in `fab/.fab-version` (stamped by `fab init`), NOT in `config.yaml` — there is no `fab_version:` key to preserve or stamp. Leave `fab/.fab-version` alone.
5. Validate the edited `config.yaml` (YAML parses; `project.name`/`project.description` present).
6. Output: `Updated fab/project/config.yaml`, then a **test_paths detection note**:
   - **Detected**: `Detected {ecosystem} — set test_paths to {patterns}. Edit fab/project/config.yaml if wrong.`
   - **Not detected**: `No test convention detected — test_paths left empty (impact breakdown will show a single total). Set it later if desired.`

### Config Update Mode — Menu Flow

When invoked without a section argument:

1. Display the section menu:

```
fab/project/config.yaml sections:
1. project            — name and description
2. source_paths       — implementation code directories
3. checklist          — extra plan-acceptance categories (config key remains `checklist.extra_categories`)
4. context.md         — free-form project context
5. code-quality.md    — coding standards for apply/review
6. code-review.md     — review policy for validation sub-agent
7. Done

Which section to update? (1-7)
```

2. Process selection -> **Edit Section Flow**
3. After editing: "Update another section? (1-7 or 'done')"
4. Loop until Done

When invoked with a section argument: validate against valid sections (error if invalid), go directly to **Edit Section Flow**, then offer to update another section.

### Config Edit Section Flow

1. **Display current value** of the section
2. **Accept new value** — inline for simple values, block for multi-line
3. **Apply via string replacement** — targeted match, NOT full YAML rewrite (preserves comments)
4. **Validate** — YAML parseable, required fields present (`project.name`, `project.description`)
5. Pass -> confirm: `Updated {section}.` Fail -> report error, offer revert.

If no changes made, output: `No changes made. config.yaml unchanged.`

### Config Output

Show `Updated fab/project/config.yaml` (create mode — the registry-generated file is populated in place), `{N} sections updated in fab/project/config.yaml` (update mode), or `No changes made` (no-op). In create mode, follow the update line with the **test_paths detection note** (per Config Create Mode step 6 — detected ecosystem + patterns, or "no test convention detected → left empty"). Next steps: `/fab-new` after create.

### Config Error Handling

| Condition | Action |
|-----------|--------|
| `fab/project/config.yaml` missing (update mode, direct invocation) | Abort with creation guidance |
| Invalid section argument | Output valid section names |
| YAML parse failure after edit | Report error, offer revert |
| Missing required field after edit | Report which field, offer revert |
| String replacement target not found | Warn about manual reformatting, fall back to section insert |

---

## Constitution Behavior

Create a new project constitution or amend an existing one with semantic versioning and structural preservation.

### Constitution Pre-flight

1. `fab/project/config.yaml` must exist. If missing (direct invocation): STOP with `fab/project/config.yaml not found. Run /fab-setup to create it.`
2. Read `fab/project/config.yaml` for project context
3. Check whether `fab/project/constitution.md` exists -> determines mode

### Constitution Create Mode

When `fab/project/constitution.md` does not exist:

1. Read project context from `fab/project/config.yaml` + README, existing docs, codebase structure
2. Read `$(fab kit-path)/scaffold/fab/project/constitution.md` as the starting skeleton
3. Generate principles based on the project's actual patterns, tech stack, and constraints — fill in the skeleton structure (replace `{Project Name}`, `{Principle Name}`, `{DATE}` placeholders; generate 3-7 principles with MUST/SHALL/SHOULD keywords)
4. Write the result to `fab/project/constitution.md`
5. Output: `Created fab/project/constitution.md (version 1.0.0) with {N} principles.`

### Constitution Update Mode

When `fab/project/constitution.md` already exists:

1. Read and display current content, read version from Governance
2. Present amendment menu:

```
Current constitution: version {X.Y.Z}, {N} principles

What would you like to change?
1. Add a new principle
2. Modify an existing principle
3. Remove a principle
4. Add or modify a constraint
5. Update governance metadata
6. Done — no changes
```

3. Process selection:
   - **Add**: Ask for name/description, insert at next Roman numeral. Bump: MINOR.
   - **Modify**: Show numbered list, accept new text. Ask: "(1) fundamental change or (2) wording clarification?" Bump: MAJOR or PATCH.
   - **Remove**: Show numbered list, re-number remaining. Bump: MAJOR.
   - **Add/modify constraint**: Show section, accept edits. Bump: MINOR (add) or PATCH (modify).
   - **Update governance**: Allow metadata edits. Bump: PATCH.
   - **Done**: Proceed to version bump.

4. After each action: "Any other changes? (yes/no)" — loop or proceed.

5. **Version bump**: Apply highest-severity bump across all amendments (MAJOR > MINOR > PATCH). Update Governance: increment version, set "Last Amended" to today.

6. **Structural preservation**: Verify heading hierarchy, sequential Roman numerals, Governance format. Re-number if needed.

7. Write updated file. If no changes: `No changes made. Constitution unchanged at version {X.Y.Z}.`

### Constitution Output

Show `Created fab/project/constitution.md (version 1.0.0) with {N} principles.` (create) or amendment summary with `Version: {old} -> {new}` (update). Next steps: `/fab-new`.

### Constitution Error Handling

| Condition | Action |
|-----------|--------|
| `fab/project/config.yaml` missing (direct invocation) | Abort with guidance |
| `fab/project/constitution.md` malformed (update mode) | Warn: "Structure appears non-standard. Proceeding with best-effort parsing." |
| Governance section missing version | Warn and start from 1.0.0 |
| Roman numeral parsing fails | Warn and proceed with sequential numbering from I |

---

## Migrations Behavior

Bring project files in sync with the installed kit. Migrations only write project files and leave the kit cache untouched. The binary owns discovery; this skill runs it once, branches on the result, and applies each returned markdown migration as an LLM agent.

When `[file]` is provided, read and apply that specific migration file directly, bypassing version range discovery.

### Migrations Step 1: Discover Migrations

Run `fab migrations-status --json` exactly once and parse `{local, engine, applicable:[{from,to,file}], gap_skips, overlaps}`. The binary owns version read/parse/compare plus scan/validate/sort; `applicable` is FROM-ascending, gap-skipped, and chained. On non-zero exit, surface its remediation stderr and STOP.

| Result | Branch |
|--------|--------|
| `overlaps` non-empty | STOP, report [Overlapping Ranges](#overlapping-ranges), and apply nothing |
| `applicable` non-empty | Surface `gap_skips`, then continue to Step 2 |
| Empty; `local == engine` | [Versions Already Equal](#versions-already-equal) |
| Empty; `local > engine` | [Local Version Ahead](#local-version-ahead) |
| Empty; `local < engine` | [No Migrations Apply](#no-migrations-apply); `fab upgrade-repo` already stamps the no-op case, so write no version here |

For empty lists, compare MAJOR, MINOR, then PATCH as integers: `2.10.0` > `2.9.7`; never compare lexicographically.

### Migrations Step 2: Apply Migrations (Loop)

Surface each `gap_skips` line, then apply each file in `applicable` IN ORDER:

1. For each `{from,to,file}` in `applicable`, apply it (see [Applying a Migration](#applying-a-migration)) — this reads the file at `$(fab kit-path)/migrations/{file}`, executes its Pre-check/Changes/Verification, and writes `to` to `fab/.kit-migration-version`.
2. Continue until every `applicable` entry is applied.

### Migrations Step 3: Finalize

- After applying the last `applicable` migration, `fab/.kit-migration-version` already holds that migration's `to` value (written per [Applying a Migration](#applying-a-migration)).
- Output completion summary

---

## Applying a Migration

For each migration file:

1. **Read** the migration file `$(fab kit-path)/migrations/{FROM}-to-{TO}.md`
2. **Execute Pre-check** section: verify each condition. If any fails -> STOP, report which pre-check failed, do NOT proceed
3. **Execute Changes** section: apply each change in order. Read referenced files, make modifications, write results
4. **Execute Verification** section: validate each condition. If any fails -> STOP, report which verification step failed
5. **Update version**: write `TO` to `fab/.kit-migration-version`

---

## Migrations Output Format

Canonical happy path (successful multi-step migration). The header scaffolding (`Local version:` / `Engine version:` / `Migrations found:`) and per-step block below are reused by the variants noted after it:

```
Local version:  {current}
Engine version: {target}
Migrations found: {N}

[1/{N}] Applying {FROM} -> {TO}...
{migration output}
-> fab/.kit-migration-version updated to {TO}

[2/{N}] Applying {FROM} -> {TO}...
{migration output}
-> fab/.kit-migration-version updated to {TO}

All migrations complete. fab/.kit-migration-version: {original} -> {final}
```

**Variants** (same header scaffolding unless noted; every literal below is exact):

- **Gap skip**: before the first `[1/{N}]` block (and after the header), insert: `No migration needed for {current} -> {FROM}, skipping.`
- **Versions already equal**: `Already up to date ({version}).`
- **Local version ahead**:
  `Local version (fab/.kit-migration-version) is ahead of engine version ($(fab kit-path)/VERSION): {local} > {engine}.`
  `This is unexpected — check your kit cache installation.`
- **No migrations apply**: header scaffolding (just `Local version:` / `Engine version:`, no `Migrations found:`) followed by `No migrations apply.` (`fab migrations-status` returned an empty `applicable` list. `fab upgrade-repo` silently stamps `fab/.kit-migration-version` to the engine version in this no-op case, so there is nothing for this subcommand to write.)
- **Overlapping ranges**: `Overlapping migration ranges detected: {file1} and {file2}. Fix the migrations directory.`
- **Mid-chain failure** (replaces the per-step block from the failing step onward):
  ```
  [{N}/{total}] Applying {FROM} -> {TO}...
  {partial output}
  FAIL: Migration failed at {Pre-check|Changes|Verification} step: {description}
  fab/.kit-migration-version remains at {current_version}.
  Fix the issue and re-run /fab-setup migrations to continue from {current_version}.
  ```

---

## Idempotency

All paths are safe to re-run. Structural artifacts are created once (skipped on re-run). Deployed skill copies are content-verified and repaired every run, with symlinks replaced by regular files. Config/constitution edits are no-ops when unchanged. Migrations apply only remaining steps.

---

## Next Steps Reference

Use `_preamble.md` § Next Steps Convention for command selection and order. Bootstrap and create flows use the initialized row. Migrations use the active change's row, or initialized when no change is active. When rendering the initialized row, add `<description>` to `/fab-new` and `<sources>` to `/docs-hydrate-memory`. Config and constitution updates require no further action after validation.
