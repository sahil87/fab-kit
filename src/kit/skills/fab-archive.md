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
- Restore Mode

---

## Purpose

Archive a completed change after hydrate, or restore an archived change to the active changes folder. Both modes are safe to re-run after interruption and leave pipeline progress and memory untouched.

> **Dirty-tree disclosure**. Archive leaves moved files, backlog and index edits uncommitted, and restore leaves moved files and index edits uncommitted for the caller to commit.

---

## Arguments

### Archive Mode (default)

- **`<change-name>`** *(optional)* — target a specific change. Resolution per `_preamble.md` (Change-name override).

### Restore Mode

- **`restore`** — switches to restore mode.
- **`<change-name>`** *(required)* — name or substring of the archived change to restore.
- **`--switch`** *(optional)* — activate the restored change by creating the `.fab-status.yaml` symlink.

**Mode detection**: If the first positional argument is `restore`, use restore mode. Otherwise, use archive mode.

Archive mode is the default. See **§ Restore Mode** for the restore procedure.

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

The command owns the move, index, exact-ID backlog mark, and removal of the active pointer if it points to the archived change. It also cleans up the transient `.fab-dispatch/{id}/` state for either dispatch mode on a best-effort basis. Preflight may refresh `.status.yaml`, including `last_updated`.

If the command prints `already archived: ...` and exits 0, report it as a soft skip. The command retries the backlog mark on re-archive.

### Step 2: Show the Report

Display stdout verbatim, then the `Next:` line. On a non-zero exit, show any partial report and stderr, then STOP without a `Next:` line. A partial report without `Archive complete.` means the move succeeded and a later step failed. A re-run soft-skips the move.

---

## Output

```
{stdout of fab change archive --report}

Next: {per state table — initialized}
```

---

## Restore Mode

Restore an archived change back to the active changes folder — the inverse of the archive operation. Delegates entirely to `fab change restore`. Detects already-restored folders and preserves all artifacts and status as-is — no status reset, no artifact regeneration. The `.fab-dispatch/{id}/` state deleted at archive time is **not recreated** (dispatch artifacts are transient comms, not history) — re-dispatch a stage via `fab dispatch` (see `_cli-fab-pane.md` § fab dispatch for the per-mode entry verb) if needed. Arguments and mode detection are defined once in **§ Arguments** above (`<change-name>` is resolved by `fab change restore` via case-insensitive substring matching against `fab/changes/archive/`).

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
