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
- Key Properties

---

## Purpose

Bring a **completed-but-off-pipeline** change into the Fab pipeline. The trigger is mid-flight adoption (scenario B): a feature branch whose code was authored **without** fab, with an **OPEN PR or no PR yet** — typically after a reviewer points out "you skipped fab-kit and might have missed a few checks."

Of the six stages, exactly one — **apply** — cannot meaningfully re-run on an adopted change (the code already exists; there is nothing to generate). Every other stage *can* run for real, just *late*: intake reconstructed from the diff, review run on the diff before merge, hydrate writing memory before merge, ship refreshing the PR's Meta block. So `/fab-adopt` is **not** a parallel "fake pipeline" — it is the *real* pipeline entered late, with apply skipped. (`review-pr` is the manual PR-triage stage — it is never auto-entered, here or elsewhere; run `/git-pr-review` yourself if the PR needs triage.)

`/fab-adopt` is a thin sequencing skill: it reuses existing skills/procedures as sub-agents (the `/fab-proceed` / `/fab-ff` pattern) and introduces only what is genuinely new (the [Intake-from-Diff](#intake-from-diff-procedure) and [Plan-from-Diff](#plan-from-diff-procedure) procedures, and `_review.md`'s `diff-only` mode).

**Scope** — `/fab-adopt` covers scenario B only. A **MERGED** PR (scenario A — retroactive backfill of already-merged work) is explicitly out of scope and STOPs at Step 0.

---

## Arguments

- **`<slug>`** *(optional)* — the folder-name suffix for the reconstructed change. If omitted, derive it from the PR title (when a PR exists) or the branch name. Same slug semantics as `/fab-new`.

---

## Behavior

### Step 0 — Guards & diff base

Reuse `/git-pr`'s guard idioms verbatim. Run these checks **before any mutation**; STOP (no `fab change new`, no status mutation) on any failure.

See `_cli-fab.md` § fab resolve for the repository default query.

```bash
branch=$(git branch --show-current)
default_branch=$(fab resolve --default-branch)
gh pr view --json number,state,url,baseRefName 2>/dev/null || echo "NO_PR"
```

1. **Detached HEAD / default-branch guard** (reuse `/git-pr`'s guard idioms; the detached-HEAD message is verbatim, the default-branch message is adapted to the adopt context):
   - `branch` empty (detached HEAD) → STOP: `Cannot ship from a detached HEAD — check out a branch first (run /git-branch).`
   - `branch` is the default branch (or literal `main`/`master`) → STOP: `Cannot adopt from the default branch ({default_branch}).`
2. **PR-state guard**: from `gh pr view`:
   - `state == MERGED` → STOP: `PR is already merged — that's retroactive backfill (scenario A), out of scope for /fab-adopt. Adopt operates on in-flight (open or not-yet-created) PRs.`
   - `OPEN` and `none` (no PR) both **proceed**. Capture `{pr_state}`, `{pr_url}`, `{pr_number}` for later steps.
3. **Collision guard**: if a fab change already maps to this branch (`fab resolve --folder "$(git branch --show-current)" --or-none` prints a folder name — anything but `(none)`), STOP: `Branch '{branch}' already maps to fab change '{name}' — it is already in the pipeline. Run /fab-continue (or /fab-fff) to advance it.`
4. **Resolve the diff base and capture the diff**: the adopted PR's real base is authoritative when a PR exists — `baseRefName` from the `gh pr view` above when `{pr_state}` is `OPEN`, else `default_branch`; verify the ref exists and fail open to `default_branch` when it does not (a vanished stacked base):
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

These run in the **main session** (the same agent, NOT a dispatched sub-agent) reading the diff + PR body once — both artifacts merely *describe one fixed existing diff*, so a context boundary between them would only invite drift and waste.

1. **Create + activate the change**: `fab change new --slug {slug}` against the current branch, then activate it. The change branch already exists, so `/fab-new`'s Step 11 row 1 ("already active") or row 2 ("checked out") applies — do NOT recreate or rename the branch. Record the Step 0 base so every base-relative surface measures only this change's delta: `fab status set-base-branch {name} "$base_branch"`.
2. **Reconstruct `intake.md`** via the [Intake-from-Diff Procedure](#intake-from-diff-procedure), passing the diff, the changed-file list, and the PR body/title (or branch name). Apply SRAD and run `fab score`.
3. **Human-confirmation checkpoint**: present the reconstructed intent (Origin / Why / What Changes / Affected Memory) + the SRAD assumptions for the user to confirm or correct. This *is* the late deliberation the bypass skipped (it mirrors `/fab-new`'s interactive intake moment). On confirm:
   ```bash
   fab status advance {name} intake
   fab status finish {name} intake   # auto-activates apply
   ```
4. **Write a deliberately MINIMAL `plan.md`** via the [Plan-from-Diff Procedure](#plan-from-diff-procedure), from the *same* understanding (no re-read of the diff): plain-language `## Requirements` (the only part hydrate reads — concentrate effort here), an all-`[x]` `## Tasks` stub, an all-`[x]` `## Acceptance` stub, no R#/T#/A# scaffolding, plus the "Adopted change …" header note.

### Step 2 (state) — apply → skipped, review → active

Compose the honest state from **existing** transitions only — no Go change:

```bash
fab status skip {name} apply             # apply → skipped; cascades review/hydrate/ship/review-pr → skipped
fab status reset {name} review {driver}  # review skipped → active; cascades hydrate/ship/review-pr back to pending
fab status set-summary {name} "adopted off-pipeline change; apply skipped"
```

`{driver}` is `fab-adopt`. Net state: `apply: skipped`, `review: active`, `hydrate/ship/review-pr: pending`. (Verified transition composition: `skip` is `{pending,active}→skipped` with forward cascade; `reset` accepts `skipped→active` and cascades its downstream back to `pending`.)

### Step 3 — Review (dispatched, `mode: diff-only`)

Capture the baseline per `_pipeline.md` § Review Snapshots. Follow `_dispatch.md` § Stage Dispatch Procedure for `review`, targeting `/fab-continue` Review Behavior with `mode: diff-only` and `pass: initial`. Name the worker per `_dispatch.md` § Worker Continuation on the native arm. Apply `_pipeline.md` § Review Result Handling before taking the verdict here.

**Verdict**

- **Pass**: follow `_pipeline.md` § Scope Decisions for the passing result, run `fab status finish {name} review {driver}`, and follow that file's **Worker release** for review. Include scope additions in Review output.
- **Fail**: in autonomous runs, use `_pipeline.md` § Auto-Rework Loop, including the `diff-only` `pass: re-review` entry in item 4 and § Stop. In interactive runs, hand the findings back to the user (the default for adopted code — see Key Properties).

### Step 4 — Hydrate

Use the full-lane worker handoff and fallback from `_pipeline.md` Step 3. Adoption has an apply worker only if a rework cycle dispatched one. On success, run `fab status finish {name} hydrate {driver}`, then follow `_pipeline.md` § Worker release for apply. Continue to Step 5 for git and PR writes.

### Step 5 — Ship (refresh Meta on the existing PR)

Dispatch `/git-pr {name}` with the change folder name per `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr). Because the PR is OPEN (or `none`), `/git-pr` takes its existing-PR path (or creates the PR fresh when `pr_state == none`). Its **Step 3d Meta sync** delegates to `fab pr-sync`, which refreshes the open PR's `## Meta` block in place — splicing between the markers, or adopting a pre-marker bare `## Meta` section rather than duplicating it (idempotent — a no-op when the block is already current). `/git-pr` runs `finish ship` itself (best-effort). Complete the self-managed dispatch procedure before moving to Step 6.

### Step 6 — Land at ship done

After ship, the pipeline is complete (`review-pr` stays `pending` — manual triage only); render the closing line from § Output.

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

> **Adoption variant** (used by `/fab-adopt` only). Where the Intake Generation Procedure
> reconstructs a *forward* design from a conversation, this procedure reverse-engineers the
> intake from a **fixed existing branch diff** plus the PR body — the code already exists, so
> the artifact *describes* it rather than *plans* it. Both this procedure and the Plan-from-Diff
> Procedure run in **one main-session pass** by the same agent reading the diff once (no dispatched
> sub-agent, no re-read between the two artifacts — a context boundary would only invite drift).

**Inputs** (resolved by `/fab-adopt` Step 0, passed into this procedure): the diff from the
base-branch merge base to the current worktree, the changed-file list including untracked files
and their contents, and the PR body / title when a PR exists (else the branch name).

1. Read the template from `$(fab kit-path)/templates/intake.md` and fill the metadata fields
   (`{CHANGE_NAME}`, `{YYMMDD-XXXX-slug}`, `{DATE}`).
2. Fill each section **from the diff + PR body**, not from a design conversation:
   - **Origin**: `adopted from {PR url or, if no PR, the branch name}` — state plainly that the
     code was authored off-pipeline and is being brought in via `/fab-adopt`.
   - **Why**: synthesise the problem/rationale from the PR body (its description, linked issues)
     and what the diff actually does. When the PR body is thin, infer conservatively from the diff
     and record the inference as a graded SRAD assumption.
   - **What Changes**: synthesise per-area subsections from the changed files — group the diff by
     directory/domain and describe what each area changed. This is descriptive (what the code
     does), not prescriptive.
   - **Affected Memory**: infer from which `docs/memory/` domains the changed paths map to (the
     same domain mapping the Memory File Lookup uses). This list feeds hydrate — be accurate.
   - **Impact**: derive from the changed paths (files touched, rough scale). Do not fabricate test
     coverage the diff does not contain.
3. Apply SRAD per `_srad.md` and append the `## Assumptions` section (every inference made while
   reading the diff is a graded row). Run `fab score` on the result.
4. Write the completed intake to `fab/changes/{name}/intake.md`.

> **Human-confirmation checkpoint** (owned by `/fab-adopt`, noted here for context): the
> reconstructed intent + SRAD assumptions are presented for the user to confirm/correct before the
> pipeline advances. This is the late deliberation the bypass skipped. The checkpoint itself is
> defined in [Steps 1+2](#steps-12--one-main-session-generation-pass).

---

## Plan-from-Diff Procedure

> **Adoption variant** (used by `/fab-adopt` only). Apply was **skipped** for an adopted change —
> the code already exists and the apply↔review traceability loop never runs — so this plan is
> deliberately **minimal**. It exists for **one consumer**: hydrate, which reads `## Requirements`
> to write accurate memory. Effort concentrates entirely on plain-language requirements; the
> `## Tasks` / `## Acceptance` sections are all-`[x]` stubs that carry no traceability scaffolding.
> Runs in the same main-session pass as the Intake-from-Diff Procedure (no re-read of the diff).

1. Read the template from `$(fab kit-path)/templates/plan.md` and fill the metadata fields
   (`{CHANGE_NAME}`, `{YYMMDD-XXXX-slug}`, keep the `Intake` link).
2. Carry a header note immediately below the metadata, verbatim intent:
   `> Adopted change — code authored off-pipeline. Apply was skipped; this plan is reverse-engineered from the branch diff to feed hydrate.`
3. **`## Requirements`** — a **plain-language** restatement of the intake's What-Changes, grouped
   by change area. This is the only part hydrate reads, so it is the only part that needs care.
   Largely lifts the intake's What-Changes into plan form. **Do NOT** emit `R#` IDs, RFC-2119
   ceremony, or GIVEN/WHEN/THEN scenarios — plain prose per area is correct and sufficient.
4. **`## Tasks`** — a single all-`[x]` stub, e.g.:
   `- [x] Adopted: implementation authored outside the pipeline (see {PR or branch}).`
   No `T{NNN}` IDs, no phases, no `[P]` markers, no `<!-- R# -->` traces.
5. **`## Acceptance`** — a single all-`[x]` stub, e.g.:
   `- [x] Adopted: code already authored and (where applicable) PR-reviewed; a diff-only review runs in this pipeline.`
   No `A-{NNN}` IDs, no `R#` references.
6. **`## Assumptions`** — present per the artifact rule (footer `0 assumptions.` when none; the
   diff-reading assumptions are recorded on the **intake**, not duplicated here).
7. Write the completed plan to `fab/changes/{name}/plan.md`.

> **Parser-contract guarantee**: the only stable contract the pipeline parses is the three heading
> literals `## Requirements`, `## Tasks`, and `## Acceptance` (confirmed against
> `templates/plan.md`). The thin plan keeps all three headings, so every downstream reader
> (hydrate, `fab status refresh`'s counters) parses it without special-casing. The R#/T#/A# IDs and
> GIVEN/WHEN/THEN scenarios are presentational scaffolding the apply↔review loop needs — and that
> loop never runs for an adopted change, so omitting them is correct, not a gap.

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
| Detached HEAD | STOP: "Cannot ship from a detached HEAD — check out a branch first (run /git-branch)." |
| On default branch | STOP: "Cannot adopt from the default branch ({default_branch})." |
| PR already MERGED | STOP: scenario-A out-of-scope message (Step 0.2) |
| Branch already maps to a fab change | STOP: point at /fab-continue (already in the pipeline) |
| Selected base ref missing locally | STOP: "Base branch origin/{base_branch} not found locally — run git fetch origin, then re-run /fab-adopt." |
| Empty diff against the selected base | STOP: "No diff against {base_branch} — nothing to adopt." |
| `fab change new` failure | Surface stderr and STOP |
| Review fails (autonomous) | Follow `_pipeline.md` § Auto-Rework Loop, including § Stop |
| Review fails (interactive) | Hand findings back to the user (default for hand-authored code); do not auto-edit |
| Hydrate fails | Surface the sub-agent's failure and STOP (review remains done; re-runnable) |
| `/git-pr` fails | Surface its error and STOP (review/hydrate already done; re-runnable) |

---

## Key Properties

| Property | Value |
|----------|-------|
| Idempotent? | Partially — Step 0 guards STOP cleanly before any mutation; the collision guard makes a re-run after the change is created route to `/fab-continue` rather than re-create. The dispatched stages (review/hydrate/ship) are themselves resumable/idempotent, and the Step 5 Meta sync (`fab pr-sync`) no-ops when the block is already current |
| Advances stage? | Yes — reconstructs intake, marks apply `skipped`, then runs review → hydrate → ship via existing transitions |
| Modifies `.fab-status.yaml`? | Yes — activates the reconstructed change (Step 1) |
| Modifies git state? | Indirectly — Step 5's `/git-pr` commits/pushes the reconstructed `fab/` artifacts and syncs the PR body's Meta block; `/fab-adopt` makes no commit itself |
| Go change? | None — state composed from existing `skip`/`reset` transitions; Meta sync delegates to `fab pr-sync` |
