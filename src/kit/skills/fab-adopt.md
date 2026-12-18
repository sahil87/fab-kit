---
name: fab-adopt
description: "Adopt a completed off-pipeline change (a feature branch with an OPEN or not-yet-created PR, authored without fab) into the Fab pipeline — reconstruct intake + plan from the diff, run review/hydrate/ship for real, with apply marked skipped."
helpers: [_srad, _review, _pipeline, _dispatch]
---

# /fab-adopt [<slug>]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

---

## Contents

- Purpose
- Arguments
- Behavior
- Intake-from-Diff Procedure
- Plan-from-Diff Procedure
- Output
- Error Handling

---

## Purpose

Adopt an off-pipeline branch with an OPEN PR or no PR. Reconstruct intake and plan with apply marked skipped, then run diff-only review, hydrate, and ship.
---

## Arguments

- **`<slug>`** *(optional)* — the folder-name suffix for the reconstructed change. If omitted, derive it from the PR title (when a PR exists) or the branch name. Same slug semantics as `/fab-new`.

---

## Behavior

### Step 0 — Guards & diff base

Run these guards before any mutation and stop on failure.

See `_cli-fab.md` § fab resolve for the repository default query.

```bash
branch=$(git branch --show-current)
default_branch=$(fab resolve --default-branch)
gh pr view --json number,state,url,baseRefName 2>/dev/null || echo "NO_PR"
```

1. **Detached HEAD / default-branch guard**
   - `branch` empty (detached HEAD) → STOP: `Cannot ship from a detached HEAD — check out a branch first (run /git-branch).`
   - `branch` is the default branch (or literal `main`/`master`) → STOP: `Cannot adopt from the default branch ({default_branch}).`
2. **PR-state guard**: from `gh pr view`:
   - `state == MERGED` → STOP: `PR is already merged — that's retroactive backfill (scenario A), out of scope for /fab-adopt. Adopt operates on in-flight (open or not-yet-created) PRs.`
   - `OPEN` and `none` (no PR) both **proceed**. Capture `{pr_state}`, `{pr_url}`, `{pr_number}` for later steps.
3. **Collision guard**: if a fab change already maps to this branch (`fab resolve --folder "$(git branch --show-current)" --or-none` prints a folder name — anything but `(none)`), STOP: `Branch '{branch}' already maps to fab change '{name}' — it is already in the pipeline. Run /fab-continue (or /fab-fff) to advance it.`
4. **Resolve the diff base and capture the diff**: use the OPEN PR base when its ref exists and fall back to the default branch otherwise.
   ```bash
   base_branch="$default_branch"
   [ "{pr_state}" = "OPEN" ] && base_branch=$(gh pr view --json baseRefName -q .baseRefName 2>/dev/null)
   [ -n "$base_branch" ] || base_branch="$default_branch"
   git show-ref --verify --quiet "refs/remotes/origin/$base_branch" || base_branch="$default_branch"
   base_oid=$(git show-ref --verify --hash "refs/remotes/origin/$base_branch" 2>/dev/null) || {
     printf 'Base branch origin/%s not found locally — run git fetch origin, then re-run /fab-adopt.\n' "$base_branch" >&2
     exit 1
   }
   base=$(git merge-base HEAD "$base_oid") || {
     printf 'Cannot compute a merge base with refs/remotes/origin/%s.\n' "$base_branch" >&2
     exit 1
   }
   ```
   Use this `$base` with the three Git commands after merge-base resolution in `_review.md` § Review Agent Dispatch to capture the current worktree diff, the changed-file list, and the untracked files. Apply the expected-area guard in `git-pr.md` Step 3a item 1 to the listed paths before reading any untracked file's contents. If any untracked file falls outside the expected write areas, STOP before any mutation and list the files.

   ```
   Unexpected untracked file(s) outside the expected write areas ({areas}):
     {file list}
   Stage, remove, or .gitignore them, then re-run /fab-adopt.
   ```

   Once the guard passes, include the in-area untracked files as additions to the diff, which already includes staged additions. Follow `_review.md` § Review Agent Dispatch for the untracked symlink rule. If the combined changed-file list is **empty** → STOP: `No diff against {base_branch} — nothing to adopt.`

### Steps 1+2 — ONE main-session generation pass

Read the diff and PR body once in the main session. Use that context for both artifacts.

1. **Create + activate the change**: `fab change new --slug {slug}` against the current branch, then activate it. Reuse the existing branch (see `fab-new.md` Step 11 rows 1–2). Record the Step 0 base with `fab status set-base-branch {name} "$base_branch"`.
2. **Reconstruct `intake.md`** via the [Intake-from-Diff Procedure](#intake-from-diff-procedure), passing the diff, the changed-file list, and the PR body/title (or branch name). Apply SRAD and run `fab score`.
3. **Human-confirmation checkpoint**: present Origin, Why, What Changes, Affected Memory, and SRAD assumptions for user confirmation or correction. Run the following once confirmed.
   ```bash
   fab status advance {name} intake
   fab status finish {name} intake   # auto-activates apply
   ```
4. Write `plan.md` per § Plan-from-Diff Procedure.

### Step 2 (state) — apply → skipped, review → active

Use `{driver} = fab-adopt`:

```bash
fab status skip {name} apply             # apply → skipped; cascades review/hydrate/ship/review-pr → skipped
fab status reset {name} review {driver}  # review skipped → active; cascades hydrate/ship/review-pr back to pending
fab status set-summary {name} "adopted off-pipeline change; apply skipped"
```

### Step 3 — Review (dispatched, `mode: diff-only`)

Capture the baseline per `_pipeline.md` § Review Snapshots. Follow `_dispatch.md` § Stage Dispatch Procedure for `review`, targeting `/fab-continue` Review Behavior with `mode: diff-only` and `pass: initial`. Name the worker per `_dispatch.md` § Worker Continuation on the native arm. Follow `_pipeline.md` § Review Result Handling.

**Verdict**

- **Pass**: follow `_pipeline.md` § Scope Decisions for the passing result, run `fab status finish {name} review {driver}`, and follow that file's **Worker release** for review. Include scope additions in Review output.
- **Fail**: in autonomous runs, use `_pipeline.md` § Auto-Rework Loop, including the `diff-only` `pass: re-review` entry in item 4 and § Stop. In interactive runs, return the findings to the user without editing. This is the default for hand-authored code.

### Step 4 — Hydrate

Use the full-lane worker handoff and fallback from `_pipeline.md` Step 3. Adoption has an apply worker only if a rework cycle dispatched one. On success, run `fab status finish {name} hydrate {driver}`, then follow `_pipeline.md` § Worker release for apply. Continue to Step 5 for git and PR writes.

### Step 5 — Ship (refresh Meta on the existing PR)

Check `fab status progress-map {name} --json`. If `progress.hydrate` is not `done` or `skipped`, STOP and surface `fab status display-stage {name}` before shipping.

Dispatch `/git-pr {name}` per `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr). The worker owns commits, pushes, and the ship finish. It uses `git-pr.md` Step 3b-bis for PR evidence, Step 3c to create a PR when needed, and Step 3d to sync Meta and evidence on an existing PR. Complete the self-managed dispatch procedure — including **Reconcile ship status** with `{driver} = fab-adopt` — and proceed to Step 6 only once `progress.ship` is verified `done` (or `skipped`).

### Step 6 — Land at ship done

After ship, report completion in the format from § Output.

**Honest-state summary** the skill prints at the end:

```
Adopted {name}.

  intake    ✓ ran (reconstructed from the diff)
  apply     — skipped (code authored off-pipeline)
  review    ✓ ran (diff-only)
  hydrate   ✓ ran (docs/memory/ updated)
  ship      ✓ ran (## Meta synced onto the PR)
  review-pr · pending (run /git-pr-review manually if the PR needs triage)

Only apply is skipped; the automatic stages genuinely ran (just late, after the code was written) — review-pr stays pending for optional manual triage.
```

---

## Intake-from-Diff Procedure

Use the merge-base-to-worktree diff, changed-file list with eligible untracked contents, and PR body and title (or branch name) from Step 0.

1. Read the template from `$(fab kit-path)/templates/intake.md` and fill the metadata fields
   (`{CHANGE_NAME}`, `{YYMMDD-XXXX-slug}`, `{DATE}`).
2. Fill each section from the diff and PR context.
   - **Origin**: `adopted from {PR url or, if no PR, the branch name}` — state plainly that the
     code was authored off-pipeline and is being brought in via `/fab-adopt`.
   - **Why**: synthesise the problem/rationale from the PR body (its description, linked issues)
     and what the diff actually does. When the PR body is thin, infer conservatively from the diff
     and record the inference as a graded SRAD assumption.
   - **What Changes** describes the implementation by directory or domain.
   - **Affected Memory**: infer from which `docs/memory/` domains the changed paths map to (the
     same domain mapping the Memory File Lookup uses). This list feeds hydrate — be accurate.
   - **Impact**: derive from the changed paths (files touched, rough scale). Do not fabricate test
     coverage the diff does not contain.
3. Apply SRAD per `_srad.md` and append the `## Assumptions` section (every inference made while
   reading the diff is a graded row).
4. Write the completed intake to `fab/changes/{name}/intake.md`.

---

## Plan-from-Diff Procedure

1. Read the template from `$(fab kit-path)/templates/plan.md` and fill the metadata fields
   (`{CHANGE_NAME}`, `{YYMMDD-XXXX-slug}`, keep the `Intake` link).
2. Carry a header note immediately below the metadata, verbatim intent:
   `> Adopted change — code authored off-pipeline. Apply was skipped; this plan is reverse-engineered from the branch diff to feed hydrate.`
3. **`## Requirements`** — a **plain-language** restatement of the intake's What-Changes, grouped
   by change area for hydrate. Use plain prose and omit `R#` IDs, RFC 2119 keywords, and GIVEN/WHEN/THEN scenarios.
4. **`## Tasks`** — a single all-`[x]` stub, e.g.:
   `- [x] Adopted: implementation authored outside the pipeline (see {PR or branch}).`
   No `T{NNN}` IDs, no phases, no `[P]` markers, no `<!-- R# -->` traces.
5. **`## Acceptance`** — a single all-`[x]` stub, e.g.:
   `- [x] Adopted: code already authored and (where applicable) PR-reviewed; a diff-only review runs in this pipeline.`
   No `A-{NNN}` IDs, no `R#` references.
6. **`## Assumptions`** — present per the artifact rule (footer `0 assumptions.` when none; the
   diff-reading assumptions are recorded on the **intake**, not duplicated here).
7. Write the completed plan to `fab/changes/{name}/plan.md`.

---

## Output

```
/fab-adopt — adopting {branch} into the pipeline

--- Reconstruct ---
{intake reconstructed from diff; human-confirmation checkpoint}

--- State ---
apply → skipped, review → active

--- Review (diff-only) ---
{review output}

--- Hydrate ---
{hydrate output}

--- Ship ---
{git-pr output, incl. Meta sync}

{honest-state summary}

Next: /git-pr-review
```

---

## Error Handling

| Condition | Action |
|-----------|--------|
| `fab change new` failure | Surface stderr and STOP |
| Hydrate fails | Surface the sub-agent's failure and STOP (review remains done; re-runnable) |
| `/git-pr` fails | Surface its error and STOP (review/hydrate already done; re-runnable) |
