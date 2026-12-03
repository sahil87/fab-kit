---
name: fab-archive
description: "Archive a completed change or restore an archived change — move to/from archive folder, update index, mark backlog items, clear pointer."
---

# /fab-archive [<change-name>] | restore <change-name> [--switch]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

## Contents

- Purpose
- Arguments
- Pre-flight
- Context Loading
- Behavior
- Output
- Key Properties
- Restore Mode

---

## Purpose

Archive a completed change after hydrate, or restore an archived change back to active. Archive mode delegates all mechanical operations (move, index, backlog, pointer) to `fab change archive`, restore mode to `fab change restore`; both commands print their own report (`--report`), which the skill shows as printed. Both modes are safe to re-run after interruption.

> **Dirty-tree disclosure**: neither mode commits — an archive leaves moved files plus `fab/backlog.md` and `fab/changes/archive/index.md` edits, a restore leaves moved files plus the index edit, all uncommitted in the working tree for the caller to commit (e.g., via `/git-pr`), so "safe to re-run" covers fab state, not git state.

---

## Arguments

### Archive Mode (default)

- **`<change-name>`** *(optional)* — target a specific change. Resolution per `_preamble.md` (Change-name override).

### Restore Mode

- **`restore`** — switches to restore mode.
- **`<change-name>`** *(required)* — name or substring of the archived change to restore.
- **`--switch`** *(optional)* — activate the restored change by creating the `.fab-status.yaml` symlink.

**Mode detection**: If the first positional argument is `restore`, use restore mode. Otherwise, use archive mode.

The sections below (Pre-flight through Key Properties) define **archive mode** — the default. Restore-specific behavior follows in **§ Restore Mode**.

---

## Pre-flight

1. Run `fab preflight [change-name]` per `_preamble.md`
2. **Hydrate Guard**: If `progress.hydrate` is not `done`, STOP: `Hydrate has not completed. Run /fab-continue to hydrate memory first.`

---

## Context Loading

None beyond preflight — `fab change archive` reads `intake.md` and `fab/backlog.md` itself.

---

## Behavior

### Step 1: Run Archive Command

Call `fab change archive` in a single invocation:

```bash
fab change archive <change> --report
```

Where `<change>` is the change ID or name from preflight. Pass no `--description` — the command derives it mechanically from the intake title (humanized-slug fallback).

The command handles everything mechanically:
- **Move**: `fab/changes/{name}/` → `fab/changes/archive/yyyy/mm/{name}/` (date-bucketed)
- **Dispatch state**: Delete `.fab-dispatch/{id}/` (the change's dispatch state dir, shared by both `fab dispatch` modes — headless and pane) — dispatch artifacts are transient comms, not history, so they are removed on archive (one of the two `fab dispatch` cleanup paths) and **not recreated on restore**. Best-effort: an absent dir is a no-op.
- **Index**: Create/update `fab/changes/archive/index.md` with entry + backfill
- **Backlog**: Mark the originating backlog item done (`- [ ]` → `- [x]`) by exact change-ID match, in place
- **Pointer**: Remove `.fab-status.yaml` symlink if this was the active change

If the command prints `already archived: ...` and exits 0, the change was already archived — report it as a soft skip.

### Step 2: Show the Report

Print the command's stdout verbatim — the report is the binary's; do not reformat or re-derive it — then the `Next:` line. On a non-zero exit, show whatever report was printed plus the stderr message, and STOP without a `Next:` line (a report with no closing `Archive complete.` line means the move happened but a later step failed; re-running soft-skips).

---

## Output

```
{stdout of fab change archive --report}

Next: {per state table — initialized}
```

---

## Key Properties

| Property | Archive | Restore |
|----------|---------|---------|
| Advances stage? | No — post-pipeline housekeeping | No — post-archive housekeeping |
| Idempotent? | Re-archive is a soft skip and re-attempts the idempotent backlog mark | Detects already-restored folders |
| Leaves uncommitted changes? | Yes — moved files + backlog/index edits | Yes — moved files + archive-index edits |
| Modifies `.status.yaml`? | No (may update `last_updated`) | No |
| Modifies `.fab-status.yaml`? | Conditionally removes it | Only with `--switch` |
| Modifies `docs/memory/`? | No | No |
| Uses `Edit`? | No — prints the command's report | No — prints the command's report |
| Requires hydrate done? | Yes | No |

---

## Restore Mode

Restore an archived change back to the active changes folder — the inverse of the archive operation. Delegates entirely to `fab change restore`. Preserves all artifacts and status as-is — no status reset, no artifact regeneration. The `.fab-dispatch/{id}/` state deleted at archive time is **not recreated** (dispatch artifacts are transient comms, not history) — re-dispatch a stage via `fab dispatch` (see `_cli-fab-pane.md` § fab dispatch for the per-mode entry verb) if needed. Arguments and mode detection are defined once in **§ Arguments** above (`<change-name>` is resolved by `fab change restore` via case-insensitive substring matching against `fab/changes/archive/`).

### Pre-flight (mode-specific — opposite of archive mode)

1. No standard preflight runs (no active change required), and the **hydrate guard is waived** — restore applies to any archived change regardless of state.
2. No context loading is required — `fab change restore` handles archive folder validation and all file operations internally.

### Behavior

#### Step 1: Resolve and Restore

Call `fab change restore` in a single invocation:

```bash
fab change restore <change-name> [--switch] --report
```

#### Step 2: Show the Report

Print the command's stdout verbatim, then the `Next:` line. On a non-zero exit, show whatever report was printed plus the stderr message and handle per § Error Handling (multiple-match, no-match, etc.) — no `Next:` line.

### Output

```
{stdout of fab change restore --report}

Next: {per state table — if --switch: restored change's state; otherwise: activation preamble + restored change's state}
```

### Error Handling

| Condition | Action |
|-----------|--------|
| Script exits 1: "No archive folder found" | Display error |
| Script exits 1: "No archived changes found" | Display error |
| Script exits 1: "No archive matches" | List available archives via `fab change archive-list` |
| Script exits 1: "Multiple archives match" | Parse matches from stderr, ask user to pick |
