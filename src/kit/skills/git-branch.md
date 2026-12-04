---
name: git-branch
description: "Create or switch to the git branch matching the active (or specified) change. Unmatched explicit names fall back to a standalone branch with that literal name."
allowed-tools: Bash(git:*), Bash(fab:*), Bash(gh:*)
---

# /git-branch [change-name] [--base <branch>]

> Branch naming conventions are defined in `_preamble.md` § Naming Conventions.

## Contents

- Arguments
- Behavior
- Error Handling

Create or check out a git branch named `{change-name}` for the active or specified change. When an explicit argument doesn't match any change, falls back to creating a standalone branch with the literal name. Records the change's base branch in `.status.yaml` via `fab status set-base-branch` (Step 4).

---

## Arguments

- **`<change-name>`** *(optional)* — target a specific change. If omitted, uses the active change resolved via `.fab-status.yaml`. Supports full folder names, partial slug matches, or any substring (resolved via `fab change resolve`).
- **`--base <branch>`** *(optional)* — the base branch to record (a plain branch name, e.g. `main` or a stacked parent). When absent, use the repository default per Step 4's Record the base sub-step.

---

## Behavior

Branch selection requires no config or constitution. It leaves the active change pointer and pipeline stage as they are.

### Step 1: Check Git Repo

Verify inside a git repository:

```bash
git rev-parse --is-inside-work-tree >/dev/null 2>&1
```

If not in a git repo:

```
Not inside a git repository.
```

STOP.

### Step 2: Resolve Change Name

If `<change-name>` provided:

```bash
fab change resolve "<change-name>"
```

If not provided, resolve from `.fab-status.yaml`:

```bash
fab change resolve
```

If resolution fails:

- **If no argument was provided**: display `fab change resolve`'s stderr and STOP.
- **If an explicit argument was provided**, distinguish the two failure modes by stderr (both exit 1):
  - **Ambiguous multi-match** — stderr contains `Multiple changes match`: matches exist, the reference was just ambiguous. STOP with the candidate list from stderr — do NOT create any branch:

```
Ambiguous change reference '{argument}' — multiple changes match:
  {candidate list from stderr}
Re-run /git-branch with a more specific name. No branch created.
```

  - **True no-match** — stderr contains `No change matches` (or any other resolution failure): enter **standalone fallback** — use the raw argument as a literal branch name. Print:

```
No matching change found — using standalone branch '{name}'
```

Set `standalone = true` and proceed to Step 3.

### Step 3: Derive Branch Name

**If standalone**: use the raw argument as-is — no prefix, no transformation:

```
branch_name = {raw_argument}
```

**Otherwise** (change resolved): use the change name directly:

```
branch_name = {resolved_change_name}
```

### Step 4: Context-Dependent Action

<!-- Twin of fab-new.md Step 11. Sync cases, commands and reports. fab-new excludes fab/changes/{name}/ from {dirty_count} and probes the rename guard with fab resolve --folder … --or-none. git-branch uses fab change resolve … 2>/dev/null and alone supports --base. -->

Read the current branch, dirty count and target refs:

```bash
git branch --show-current
git status --porcelain | wc -l    # {dirty_count}
git rev-parse --verify "{branch_name}" >/dev/null 2>&1
git rev-parse --verify "origin/{branch_name}" >/dev/null 2>&1
```

If rows 1–4 do not match, check upstream:

```bash
upstream=$(git config "branch.$(git branch --show-current).remote" 2>/dev/null || true)
```

On a local-only branch, run the rename-guard probe:

```bash
fab change resolve "$(git branch --show-current)" 2>/dev/null
```

**Evaluate in order, first match wins:**

| # | Condition | Command | Report |
|---|-----------|---------|--------|
| 1 | Current branch equals `{branch_name}` | *(none)* | `Branch: {branch_name} (already active)` |
| 2 | Target exists locally | `git checkout "{branch_name}"` | `Branch: {branch_name} (checked out)` |
| 3 | Target exists only on the remote | `git checkout --track "origin/{branch_name}"` | `Branch: {branch_name} (checked out, tracking origin/{branch_name})` |
| 4 | On `main` or `master` | `git checkout -b "{branch_name}"` | `Branch: {branch_name} (created)` |
| 5 | Local-only branch and rename guard passes: the probe fails or resolves to this same change | `git branch -m "{branch_name}"` | `Branch: {branch_name} (renamed from {old_branch})` |
| 6 | Local-only branch that resolves to a different change, or a branch with upstream | `git checkout -b "{branch_name}"` | `Branch: {branch_name} (created, leaving {old_branch} intact)` |

Row 4 creates without prompting. In row 6 the new branch inherits the current HEAD, including any unpushed commits from the previous change.

> **Dirty-tree note** (non-blocking, never prompt or stash). If `{dirty_count}` > 0 and the command is `git checkout -b` or `git branch -m`, append ` — note: {dirty_count} uncommitted change(s) carried over from {old_branch}` to the report.

**Record the base** after the matched action and before reporting. Skip this for a standalone branch, which has no change status file. Keep an explicit `--base <branch>` verbatim (it can name an unpushed dependency). Otherwise use the repository default per `_cli-fab.md` § fab resolve:

```bash
base_branch="{--base argument if given}"
[ -n "$base_branch" ] || base_branch=$(fab resolve --default-branch)
```

Rows 3–6 (track, create, rename): always write.

```bash
fab status set-base-branch "{name}" "$base_branch"
```

Rows 1–2 (already active, local checkout): write only when absent, preserving a previously recorded base.

```bash
[ -n "$(fab status get-base-branch "{name}" 2>/dev/null)" ] || fab status set-base-branch "{name}" "$base_branch"
```

### Step 5: Report

```
Branch: {branch_name} (created|checked out|checked out, tracking origin/{branch_name}|renamed from {old_branch}|created, leaving {old_branch} intact|already active)[ — note: {dirty_count} uncommitted change(s) carried over from {old_branch}]
```

The trailing note appears only on the create/rename actions with a dirty tree (see Step 4's dirty-tree note).

---

## Error Handling

| Condition | Action |
|-----------|--------|
| Not in a git repo | Report and stop |
| Change name resolution fails (no argument) | Display `fab change resolve`'s error and stop |
| Resolution ambiguous (explicit argument, stderr `Multiple changes match`) | STOP with the candidate list — no branch created |
| Change name resolution fails (explicit argument, no match) | Standalone fallback — use literal argument as branch name |
| `git checkout` fails (e.g., uncommitted conflicts) | Report the git error. No fab state modified. |
