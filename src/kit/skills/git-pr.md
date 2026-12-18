---
name: git-pr
description: "Autonomously commit, push, and create or finalize a draft GitHub PR with Before/After evidence — no prompts, no questions."
allowed-tools: Bash(git:*), Bash(fab:*), Bash(gh:*), Bash(just:*)
---

# /git-pr [<change>] [<type>]

> Branch naming conventions are defined in `_preamble.md` § Naming Conventions.

Autonomously ship local changes to a GitHub PR without prompting, asking questions, or presenting options.

**Arguments** (both optional, in any order — classified by value): an argument matching one of the 7 valid PR types (case-insensitive) is the `<type>` argument (Step 0b); any other argument is the `<change>` argument — an explicit change to target instead of the active one (Step 0). Callers SHOULD pass the change **folder name** (or a distinctive substring), not a bare 4-char id: an id that happens to spell a type word (`feat`, `docs`, `test`) would be classified as a type.

---

## Contents

- Behavior
- Rules
- PR Type Reference

---

## Behavior

### Step 0: Resolve Change Context

Resolve the change **once**. Reuse these four variables throughout the skill.

1. Resolve the change (`fab change resolve` accepts a 4-char ID, folder substring, or full folder name — see `_cli-fab.md` § fab change):
   - **Explicit `<change>`** (see Arguments) → run `fab change resolve <change> 2>/dev/null` (transient override). **Succeeds** → `{has_fab} = true`, `{name}` = resolved change name. **Fails** → STOP with `Cannot resolve change '<change>'.`.
   - **No `<change>` argument** → run `fab change resolve 2>/dev/null` (the active change). **Succeeds** → `{has_fab} = true`, `{name}` = resolved change name. **Fails** → `{has_fab} = false`; every step gated on `{has_fab}` is skipped silently.
2. `{has_intake}` — whether `fab/changes/{name}/intake.md` exists *(only when `{has_fab}`)*.
3. `{change_type}` — the `change_type` value from `fab/changes/{name}/.status.yaml` *(only when `{has_fab}`; may be null)*.
4. **Branch-matches-change guard** *(only when `{has_fab}`)* — run `git branch --show-current` and apply Step 2's detached-HEAD guard to that result before Step 0a. The current branch MUST equal or contain `{name}`. On mismatch, STOP before making any changes and leave the current branch checked out:

   ```
   Branch '{current_branch}' does not match change '{name}'.
   Run /git-branch to switch to the change's branch, /fab-switch to change the active change,
   or pass the intended change explicitly: /git-pr <change>.
   ```

### Step 0a: Start Ship Stage

If `{has_fab}` is false, skip entirely.

Otherwise inspect current stage progress via `fab status progress-map {name} --json`. Initialize `{ship_blocked_by} = ""` and resolve `progress.ship` (first match wins):

1. `progress.ship` is `done` or `skipped` — already finished; no-op (`{ship_state}` stays `done`/`skipped`).
2. `progress.ship` is `active` — already active (the normal state after `fab status finish <change> hydrate` auto-activates `ship`); no-op (`{ship_state} = active`).
3. `progress.ship` is `pending` AND an earlier stage (`intake`, `apply`, `review`, `hydrate`) is `active`, `ready`, or `failed` (e.g., standalone manual WIP `/git-pr` mid-pipeline) — do NOT run `fab status start`; set `{ship_blocked_by} = "{stage}:{state}"`, keep `{ship_state} = pending`, and print:

   ```
     ⚠ status — stage '{stage}' is still {state}; ship stage will not be started or finished
   ```

4. `progress.ship` is `pending` AND no earlier stage is `active`, `ready`, or `failed` — run:

   ```bash
   fab status start {name} ship git-pr
   ```

   If it exits non-zero, report stderr and STOP. On success, `{ship_state} = active`.

### Step 0b: Resolve PR Type

Determine the PR type before gathering state. The type controls the PR title prefix and body template.

**Valid types**: `feat`, `fix`, `refactor`, `docs`, `test`, `ci`, `chore`

Evaluate this ladder in order; first match wins:

| Rung | Source | Condition | Result |
|------|--------|-----------|--------|
| 1 | Explicit argument | Argument is a valid type, case-insensitive; non-types are Step 0's `<change>` | Normalize to lowercase |
| 2 | `.status.yaml` | `{has_fab}` and `{change_type}` is a valid non-null type | Use `{change_type}` |
| 3 | `fab/changes/{name}/intake.md` | `{has_fab}` and `{has_intake}` | Run `fab status refresh {name}`, then re-read `change_type` and re-evaluate rung 2. If it resolves, record the source as `intake`. Otherwise continue to rung 4 |
| 4 | First non-empty of `git diff --name-only HEAD`, `git diff --name-only --cached`, `git diff --name-only @{u}..HEAD` (when upstream exists) | Fallback over uncommitted, staged, or unpushed paths | Empty → `chore`; all CI → `ci`; all docs/non-code Markdown → `docs`; all tests → `test`; otherwise `chore` |

Store the resolved `type` (always lowercase) and the resolution source (`explicit`, `status`, `intake`, `diff`) for use in Step 3c.

If resolution is ambiguous, default to `chore`.

### Step 1: Gather State

Run these commands to understand the current situation:

```bash
git branch --show-current
git status --porcelain
git log --oneline -5
git log --oneline @{u}..HEAD 2>/dev/null || echo "NO_UPSTREAM"
gh pr view --json number,state,url 2>/dev/null || echo "NO_PR"
default_branch=$(fab resolve --default-branch)
```

If `{has_fab}` (Step 0), read issues via `fab status get-issues {name}` and capture the output (one ID per line, may be empty).

When `{has_fab}`, resolve the PR's target branch with `base_branch=$(fab resolve --base-branch "{name}")`. Otherwise set `base_branch="$default_branch"`.

See `_cli-fab.md` § fab resolve for the branch queries.

Determine:
- **branch** — current branch name; **empty** = detached HEAD (handled by the Step 2 guard before any commit or push)
- **has_uncommitted** — `git status --porcelain` has output
- **has_unpushed** — commits ahead of upstream, or no upstream at all
- **pr_state** — `state` from `gh pr view` (`OPEN`, `CLOSED`, `MERGED`), or `none` when no PR exists
- **number** / **url** — from `gh pr view` (unset when no PR exists)
- **default_branch** — the current Git worktree's default branch used by the Step 2 guard (always non-empty)
- **base_branch** — the PR target used for rebase and PR creation (always non-empty)
- **issues** — issue IDs from `fab status get-issues` (space-joined), or empty

### Step 2: Branch Guard

**Detached-HEAD guard** (checked first): if `branch` from Step 1 is **empty** (detached HEAD — `git symbolic-ref -q HEAD` exits 1), STOP immediately, before any commit or push:

```
Cannot ship from a detached HEAD — check out a branch first (run /git-branch).
```

**Default-branch guard**. STOP immediately if the current branch is `{default_branch}`, literal `main`, or literal `master`.

If `{has_fab}` (Step 0), enhance the message:

```
Cannot create PR from the default branch ({default_branch}).
Tip: run /git-branch to switch to the change's branch first.
```

If `{has_fab}` is false:

```
Cannot create PR from the default branch ({default_branch}).
```

Do NOT run any git operations.

### Step 3: Execute Pipeline

Branch on `pr_state` (Step 1) before doing anything else:

**If the branch's PR is MERGED** (`pr_state` = `MERGED`): STOP immediately — do NOT commit or push:

```
PR #{number} for this branch is already merged — {url}
New work needs a new change/branch. Run /fab-new to start one (or /git-branch <name> for a standalone branch).
```

**If the branch's PR is CLOSED** (`pr_state` = `CLOSED`): proceed. Step 3c creates a fresh PR.

If the MERGED STOP did not fire, run each step in order, skipping steps that aren't needed.

**If nothing to do** (no uncommitted changes, no unpushed commits, an **OPEN** PR exists, AND either `{has_fab}` is false OR `{ship_state}` is already `done`/`skipped`):
```
/git-pr — already shipped

  ✓ pr — {existing PR URL}

Nothing to do.
```
Before stopping, run **Step 3b-bis** and **Step 3d**, then run **Steps 4a–4c** (record PR URL, finish `ship` if still `active`, and commit/push status updates if dirty). Then STOP.

*(When `{has_fab}` is true and `{ship_state}` is `active` — the normal `/fab-fff` entry after the hydrate boundary already committed and pushed an OPEN draft PR — do NOT take the short-circuit above; continue to the normal path below so evidence, Meta sync, and ship completion run.)*

**Otherwise**, print the header and execute:

```
/git-pr — shipping to PR
```

#### 3a. Commit (if has_uncommitted)

1. **Expected-area guard for untracked files** (evaluated FIRST, before anything is staged — the STOP path must leave no staged index): list untracked files (`git status --porcelain` lines starting `??`) and derive the expected write areas — each `source_paths` entry from `fab/project/config.yaml`, plus `docs/` and `fab/` (when `config.yaml` is absent, `docs/` and `fab/` only). If any untracked file falls **outside** the expected areas → STOP with the list (nothing staged, nothing committed):

   ```
   Unexpected untracked file(s) outside the expected write areas ({areas}):
     {file list}
   Stage, remove, or .gitignore them, then re-run /git-pr.
   ```
2. Stage tracked changes: `git add -u` (NOT `git add -A` — an autonomous run must never sweep unrelated untracked files into a pushed commit)
3. Stage the untracked files **inside** the expected areas (enumerated by the guard in step 1): `git add <file> ...`
4. Read `git log --oneline -5` for commit message style
5. Read `git diff --stat HEAD` for change scope
6. Generate a concise commit message matching the repo's existing style
   - Subject line only (unless changes warrant a body)
   - Do NOT include "Co-Authored-By" lines
7. Commit: `git commit -m "<message>"`
8. If commit fails → report error and STOP

Print: `  ✓ commit — "<commit subject>"`

#### 3a-bis. Refresh Memory Indexes (if {has_fab} AND 3a just committed)

The hydrate boundary (`_pipeline.md` § PR Boundary Procedure) is the primary refresh site. If `{has_fab}` and 3a committed on this invocation, run this byte-stable ship backstop and commit any index/log drift separately (never `--amend`):

```bash
fab docs-index docs/memory
if ! git diff --quiet -- docs/memory; then
  git add docs/memory
  git commit -m "docs: refresh memory indexes"
fi
```

If regeneration or the follow-up commit fails, report the error and STOP. The 3a commit stays intact. Recover a stale log by re-running `fab docs-index docs/memory`.

> **Never hand-merge generated `docs/memory/**/index.md` or `docs/memory/**/log.md` files** — follow `.agents/skills/_memory-write/SKILL.md` § Regenerate generated files.

Print (ONLY when a follow-up commit was actually made): `  ✓ commit — "docs: refresh memory indexes"`

#### 3a-ter. Rebase onto Base (if has_unpushed or just committed)

Run on every path that reaches 3b, including a standalone ship. Use `$base_branch` from Step 1.

```bash
lease_oid=$(git rev-parse -q --verify '@{u}' 2>/dev/null || true)
git fetch origin
if [ -n "$lease_oid" ] && [ "$(git rev-parse '@{u}')" != "$lease_oid" ]; then
  : # the PR branch moved on the remote since this checkout last fetched → STOP (see step 2)
fi
if git show-ref --verify --quiet "refs/remotes/origin/$base_branch"; then
  git rebase "refs/remotes/origin/$base_branch"
else
  echo "  ⚠ rebase — origin/$base_branch not found after fetch; pushing without rebase"
fi
```

1. Capture the upstream tip `{lease_oid}` **before** `git fetch origin` (empty when there is no upstream). If fetch fails, report the git error and STOP.
2. **Remote-branch divergence guard** — if `{lease_oid}` is non-empty and `git rev-parse '@{u}'` now differs, STOP before rebasing:

   ```
   origin/{branch} moved since this checkout last fetched ({lease_oid}…→ {new tip}…).
   Integrate it first (git pull --rebase), then re-run /git-pr.
   ```

3. If `refs/remotes/origin/$base_branch` does not resolve → print the one-line warning above and continue to 3b without rebasing.
4. Otherwise `git rebase "refs/remotes/origin/$base_branch"` to rebase onto the PR target from Step 1.
5. **On conflict**, classify each conflicting file:
   - **Generated `docs/memory/**/index.md` or `log.md`** → apply 3a-bis's never-hand-merge rule, then `git add` the regenerated files and run `git rebase --continue`.
   - **Any other file whose resolution is clear from this change's own intent** (the plan and the diff you just shipped) → resolve it, `git add`, `git rebase --continue`.
   - **Any other file whose resolution is not clear** → `git rebase --abort`, then STOP with the ship stage left `active` and nothing pushed:

     ```
     Rebase onto origin/{base_branch} conflicts in:
       {conflicting file list}
     Resolve on the branch (git rebase origin/{base_branch}), then re-run /git-pr.
     ```

6. Record whether a rebase ran (`{rebased}`) and keep `{lease_oid}` — 3b's push form depends on both.

Print (only when a rebase ran and moved HEAD): `  ✓ rebase — onto origin/<base_branch>`

#### 3b. Push (if has_unpushed or just committed)

1. Check if upstream exists: `git rev-parse --abbrev-ref @{u} 2>/dev/null`
2. If no upstream: `git push -u origin $(git branch --show-current)`
3. If upstream exists and 3a-ter rebased (`{rebased}`): `git push --force-with-lease="$(git branch --show-current):$lease_oid"`. Use the explicit `--force-with-lease=<branch>:<oid>` form with 3a-ter's saved OID. The bare flag is forbidden because fetch updates the remote-tracking ref used by the implicit lease.
4. If upstream exists and no rebase ran: `git push`
5. If push fails → report the git error output and STOP

Print: `  ✓ push   — origin/<branch>`

#### 3b-bis. Produce Evidence

Every PR body carries labeled **Before**/**After** evidence or a `No evidence: <reason>` line, per the shll toolkit's pr-evidence standard (`shll standards pr-evidence` when shll is installed). This step owns that obligation and restates its rules below. It never prompts, never commits, and never authors demo inputs. It produces `{EVIDENCE}` (the block below) and `{MEDIA}` (a validated list of image and video files to upload, possibly empty). 3c and 3d put the block in the body and then upload `{MEDIA}` once.

**Reading the body of an existing PR.** Read the body losslessly with `gh pr view --json body --template '{{.body}}'`. Do not use `-q .body`, because it appends a newline. Never reason about Markdown fences while scanning; match marker lines exactly, ignoring surrounding whitespace.

- The **fab block** runs from the body's only `<!-- fab evidence:start -->` line through the body's only `<!-- fab evidence:end -->` line after it.
- The markers are **ambiguous** when either marker appears more than once, when the end comes first, or when only one of the two is present. They are also ambiguous when the fab block contains a `<!-- fab pr-meta:start -->` or `<!-- fab pr-meta:end -->` line, because replacing the block would then split the Meta block. Skip evidence production and the upsert. Print `  ⚠ evidence — skipped: ambiguous fab evidence markers; keep one start/end pair`.
- **Author evidence** is evidence anywhere outside the fab block, including inside code blocks: a `## Evidence` heading, a heading labeled `Before` or `After`, or a line starting `No evidence:`. A quoted example therefore counts as author evidence. That is safe, because it only means fab adds no block of its own.

**When it runs** (marker-first; first match wins):

| Body state (OPEN PR) or path | Action |
|------------------------------|--------|
| 3c will create a PR (`pr_state` is `none` or `CLOSED`) | Produce |
| The body's fab markers are ambiguous | Skip, with the `⚠ evidence — skipped` print |
| The body has a **current** fab block | Skip silently, so a re-run changes nothing |
| The body has a fab block that is not current | Produce, then replace the block in 3d |
| No fab block, but the body has author evidence | Skip evidence production and the evidence upsert. Print `  ✓ evidence — existing (author-provided)`. The author's evidence stays byte-for-byte intact, because 3d's Meta guard skips any sync whose Meta region holds it |
| No fab block and no author evidence | Produce, then append the block in 3d |

A fab block is **current** when two things hold. First, its `<!-- fab evidence:head <head-sha> base <base-sha> -->` line names, as `<base-sha>`, the `merge_base` computed below. Second, `git diff --quiet "<head-sha>" HEAD -- . ':(exclude)fab/changes'` succeeds, meaning nothing outside change bookkeeping moved since the block was produced. A missing head line, an unknown or rewritten SHA, or a retargeted base makes the block stale. Because staleness is keyed to the code and the base, the next run refreshes a block left stale by a failed write, and Step 4c's status commit causes no refresh.

**Diff under consideration**: the merge base with the PR's target through HEAD. The target is `{evidence_base}`: when an OPEN PR exists, its `baseRefName` (`gh pr view --json baseRefName --template '{{.baseRefName}}'`); otherwise `$base_branch` from Step 1.

```bash
merge_base=$(git merge-base HEAD "refs/remotes/origin/$evidence_base" 2>/dev/null) \
  || merge_base=$(git merge-base HEAD "$evidence_base" 2>/dev/null) \
  || merge_base=""
[ -n "$merge_base" ] && git diff --name-only "$merge_base"..HEAD
```

If `merge_base` is empty or the diff fails, do not classify the change. Instead, `{EVIDENCE}` is the block holding only one of these lines, followed by the `⚠` print:

- `**Incomplete evidence:** Before and After were not produced — no merge base with {evidence_base}.`
- `**Incomplete evidence:** Before and After were not produced — the diff against {evidence_base} failed.`

Then continue to 3c or 3d.

**Observable** means anything a user, an agent, or a calling program can see: stdout, stderr, exit codes, help output, files a command writes, what a UI renders, and how an interaction behaves.

**Decision ladder.**

1. **Host rules.** When `fab/project/context.md` or `fab/project/constitution.md` maps changed surfaces to evidence, names surfaces it cannot capture, or adds requirements, apply them below. Host rules may tighten these rules, never loosen them.
2. **List the observable surfaces the diff changes.** These include a CLI command's output, a screen, an interaction, and a file a command writes. When there are none (documentation, a pure refactor, a test-only change, or a surface the host maps to no evidence), `{EVIDENCE}` holds `No evidence: <reason>` and a `Validation:` line. Stop here.
3. **Resolve each surface separately.** The first match wins for that surface:
   1. **Uncapturable.** The host names the surface as one it cannot capture. Write `No evidence: <reason naming the surface>`, followed by a `Validation:` line saying how the behavior was verified instead.
   2. **Recipe.** The repo has the recipe (`command -v just >/dev/null && just --show demo >/dev/null 2>&1`), and a committed demo input exercises this surface. Choose demos from the host mapping. Without one, choose committed demo inputs whose names or commands exercise the surface; `just --show demo` shows where the recipe reads them. Run each selected demo once, even when it covers several surfaces:

      ```bash
      just demo "<name>" --before "$merge_base"
      ```

      Passing the merge-base SHA makes a stacked change compare against its own target. Paste the Markdown block the recipe prints on stdout **verbatim**, including any line reporting a pass that could not run. If the recipe exits non-zero, keep whatever block it printed and add an incomplete-evidence line naming the missing pass. Never execute a command line taken from the report. Its trailing attach line (`gh pr edit --attach …`, outside any fence) only names files. Add each named path to `{MEDIA}` when it resolves to a regular file inside the repository's `.demo/` directory (the standard's gitignored output directory) and has an image or video extension. Drop any other path and add an incomplete-evidence line naming it.
   3. **By hand.** Use this when no recipe or committed demo covers the surface and a hand run is feasible. It is feasible when `fab/project/context.md` names a build or run path, or the repo has an obvious one, and the behavior needs no external service that a fake executable cannot stand in for.
      - **Isolated rig.** Use a temporary `HOME` in a scratch directory, private ports and sockets, and fake executables for any external CLIs the behavior calls. Never use the author's real config, state, daemons, servers, or sessions.
      - **Disposable checkouts.** Before runs in a detached worktree at the merge base (`git worktree add --detach "$tmp_before" "$merge_base"`). After runs in a detached worktree at HEAD (`git worktree add --detach "$tmp_after" HEAD`), so a command that writes relative to its directory never touches the author's checkout. Both run the same commands with the same inputs, rig setup, terminal or viewport size, and data. Remove both worktrees afterward.
      - **Captures.** Save screenshots and recordings in the scratch directory, reference them in the block as `![<alt>](<file name>)`, and add them to `{MEDIA}`.
      - When the repo has no `demo` recipe, add the line `` `just demo` is not yet available in this repo; evidence was produced by hand. ``
   4. **Otherwise**, including a failed hand run, add an incomplete-evidence line that names the surface and the missing pass.

**Evidence rules** (all rungs):

- Label sections **Before** (the merge-base build, with its short SHA) and **After** (the PR head). For a bug fix, Before shows the reproduction and After shows the fix. For a feature, Before shows the prior behavior or its absence, and After shows the new behavior.
- Choose the medium by behavior: a fenced text transcript for stdout, stderr, exit codes, and help; a screenshot for a static visual change; a short recording for behavior over time. Every CLI output change gets a transcript, and a screenshot of terminal text never replaces one.
- Upload images and video as attachments; never commit them. Paste transcripts as text.
- Evidence MUST NOT contain credentials, tokens, or other secrets.
- Report only evidence actually produced. A scenario that did not run is never described as passing. `No evidence:` is the only escape label, and it never covers a run that should have been possible but did not complete; that is incomplete evidence. Name a missing tool as missing instead of installing it.

**Transcript shape** (hand runs). Each command shows `$ <command>`, its stdout, a `[stderr]` section when stderr is present, and `[exit N]`. The fence uses more backticks than the longest backtick run inside it.

````markdown
### Before (`a1b2c3d`, merge base)

```console
$ tool frobnicate --dry-run
error: unknown command "frobnicate"
[exit 2]
```

### After (PR head `e4f5a6b`)

```console
$ tool frobnicate --dry-run
would frobnicate 3 items
[stderr]
warning: 1 item skipped (locked)
[exit 0]
```
````

**The evidence block** (`{EVIDENCE}`):

```markdown
<!-- fab evidence:start -->
<!-- fab evidence:head {full HEAD sha} base {full merge_base sha} -->
## Evidence

{recipe block(s) | hand-run Before/After sections | No evidence line(s)}
{incomplete-evidence line(s), if any}
<!-- fab evidence:end -->
```

- **No evidence form**: `No evidence: <reason>`, a blank line, then `Validation: <what ran>`.
- **Incomplete-evidence line**: `**Incomplete evidence:** <what> was not produced — <reason>.`
- **Head line without a merge base**: when `merge_base` is empty, write `<!-- fab evidence:head {full HEAD sha} base none -->`. A block whose base is `none` is never current, so a later run retries it.
- **`Validation:` source**: report only what actually ran. With `{has_fab}`, that is the review outcome from `fab/changes/{name}/.status.yaml` and the tests or commands recorded in `plan.md` `## Acceptance`. Without `{has_fab}`, it is the commands run in this session. If nothing ran, write `Validation: none recorded`.

**Uploading `{MEDIA}`** (3c and 3d, after the block is in the body). When `{MEDIA}` is non-empty, run one `gh pr edit` with a literal, quoted `--attach "<path>"` argument per file. `gh` rewrites matching references in the body to the uploaded assets. On success, print `  ✓ attach — <N> file(s)`. On a non-zero exit, print `  ⚠ attach — upload failed: <gh stderr>` and continue; `gh` keeps the uploads that succeeded.

**Failure policy**: evidence never blocks the ship. A failed or infeasible run becomes an incomplete-evidence line, and a failed upload is a warning. Only the evidence body write in 3d can STOP.

When the step produces evidence or finds author evidence, print exactly one evidence line:

- `  ✓ evidence — just demo <name>[, <name>…] (before + after)`
- `  ✓ evidence — by hand (before + after)`
- `  ✓ evidence — No evidence: <reason>`
- `  ✓ evidence — existing (author-provided)`
- `  ✓ evidence — existing (current)` (3d only, when a concurrent run already published current evidence)
- `  ⚠ evidence — skipped: ambiguous fab evidence markers; keep one start/end pair`
- `  ⚠ evidence — incomplete: <missing>`

When evidence mixes rungs, print the `⚠` line if any part is incomplete. Otherwise, print the line for the rung that produced the most surfaces.

#### 3c. Create PR (if no OPEN PR exists — `pr_state` is `none` or `CLOSED`)

1. Verify `gh` is available: `command -v gh`
   - If missing → print `gh CLI not found — cannot create PR` and STOP

2. **Derive PR title**: Compute `{pr_title}` where:
   - If `{has_fab}` AND `{has_intake}` (Step 0): `{title}` = first `# ` heading from `fab/changes/{name}/intake.md`, stripping `Intake: ` prefix if present
   - Otherwise: `{title}` = commit message subject line from `git log -1 --format=%s`

   If `issues` (from Step 1) is non-empty: `{pr_title}` = `{type}: {issues} {title}` (e.g., `feat: DEV-123 DEV-456 Add OAuth support`), where `{issues}` is space-joined.
   If `issues` is empty: `{pr_title}` = `{type}: {title}`.

3. **Generate PR body**: the `## Meta` block is rendered mechanically by `fab pr-meta`; `## Summary` and `## Changes` stay agent-generated (they require prose synthesis from the intake).

   **Render the `## Meta` block** only when `{has_fab}`. `fab pr-meta` owns the complete ordered block and its impact/provenance semantics (see `_cli-fab-pr.md` § fab pr-meta); pass Step 0 `{name}`, Step 0b `{type}`, and Step 1 `{issues}`:

   ```bash
   META=$(fab pr-meta "{name}" --type {type} --issues "{issues}" 2>/dev/null) || META=""
   ```

   - If exit 0 and `META` is non-empty: use `$META` verbatim, including its `<!-- fab pr-meta:start -->` / `<!-- fab pr-meta:end -->` markers.
   - If exit non-zero or `META` is empty: omit the `## Meta` block.

   **Assemble the body** in this exact order:

   ```
   {META}

   ## Summary

   {summary_text}

   ## Changes

   {changes_bullets}

   {EVIDENCE}
   ```

   Author `## Summary` and `## Changes` only at creation. `{EVIDENCE}` is the Step 3b-bis block; omit it only when the caller skips Step 3b-bis.

   **Summary text**: 1–3 sentences. Source:
   - If `{has_fab}` AND `{has_intake}`: derive from intake's `## Why` section.
   - Otherwise: auto-generate from commit messages or `git diff --stat`.

   **Changes bullets**: Bulleted list. Source:
   - If `{has_fab}` AND `{has_intake}`: subsection headings from intake's `## What Changes` section.
   - Otherwise: omit the `## Changes` section entirely.

   Print after body assembly: `  ✓ body  — meta + summary + changes + evidence` (skip the "meta" token when `$META` was empty/omitted, and the "evidence" token when `{EVIDENCE}` was omitted).

4. Create PR: write the assembled body to a temporary file outside the repository, then run `gh pr create --draft --base "$base_branch" --title "{pr_title}" --body-file "$tmp"` and remove the file. `{pr_title}` is the already-prefixed title from step 2. The body comes from step 3 and includes the Meta block when `{has_fab}`. `$base_branch` is the PR target from Step 1. The body file keeps transcript backticks and shell syntax literal.
   - If body generation failed for any reason → create with `gh pr create --draft --base "$base_branch" --fill` instead (silent fallback; evaluated before the creation attempt, so a body failure never reaches the STOP below)
   - If PR creation itself fails → report the error and STOP
5. Get the PR URL: `gh pr view --json url -q '.url'`
6. If the `--fill` fallback created the PR and Step 3b-bis produced `{EVIDENCE}`, run 3d's evidence upsert. That upsert owns the `{MEDIA}` upload. Otherwise, upload `{MEDIA}` once here, per Step 3b-bis.

Print: `  ✓ pr     — <PR URL>`

**If an OPEN PR already exists** (from Step 1), just print: `  ✓ pr     — <existing PR URL> (existing)`, then run **Step 3d**.

#### 3d. Sync an existing OPEN PR (if an OPEN PR already existed)

**Meta** (only when `{has_fab}`). Guard first, without reasoning about fences. On entry to this step, re-read the body losslessly. Evidence production may have run long enough for the author to edit the PR, so base every check below on this fresh read. Then work out the **Meta region** from whole-line markers:

- When there is exactly one `<!-- fab pr-meta:start -->` line followed by exactly one `<!-- fab pr-meta:end -->` line, the region runs from the start line through the end line.
- Otherwise, use a conservative region from the first `## Meta` line or lone start marker to the end of the body for the evidence guard.

Apply Step 3b-bis's marker scan to the fresh read, then decide:

- **Fab evidence markers ambiguous**: skip the sync and write nothing to the body in this step, because an ambiguous body is never written. Print `  ⚠ meta   — skipped: ambiguous fab evidence markers; keep one evidence start/end pair outside the Meta block`, and continue.
- **Author-evidence signal or `<!-- fab evidence:` line inside the region**: skip the sync to protect the existing evidence. Print `  ⚠ meta   — skipped: evidence sits inside the ## Meta region`, and continue.

Otherwise, run `fab pr-sync` with the resolved inputs (`_cli-fab-pr.md` § fab pr-sync):

```bash
fab pr-sync "{name}" --type {type} --issues "{issues}"
```

If it exits non-zero, report the error and STOP. On exit 0, use its stdout to decide how to continue to the evidence upsert.

- `PR meta refreshed` → print `  ✓ meta   — synced ## Meta on existing PR`.
- `PR meta already current — no edit` → continue silently.
- `PR meta not refreshed — <reason>; body left unchanged` → print `  ⚠ meta   — skipped: fab pr-sync refused (<reason>)` with the reason from stdout and continue.

**Evidence upsert** (only when Step 3b-bis produced `{EVIDENCE}` on this invocation). Re-read the body losslessly again. This read reflects the Meta sync and any later author edits. Then apply Step 3b-bis's marker-first rules to that body. If the markers are now ambiguous, write nothing, drop `{MEDIA}`, and print the `⚠ evidence — skipped` line:

- **Current fab block present** (a concurrent run already published evidence for this code and base): write nothing, drop `{MEDIA}`, and print `  ✓ evidence — existing (current)` in place of the earlier evidence line.
- **Stale fab block present**: replace it from its start-marker line through its end-marker line, inclusive.
- **No fab block, author evidence present**: write nothing. The author's evidence wins. Print `  ✓ evidence — existing (author-provided)` in place of the earlier evidence line, and drop `{MEDIA}`.
- **Neither**: append `{EVIDENCE}` after a blank line at the end of the body.

Leave every other byte intact. Write the body to a temporary file outside the repository, run `gh pr edit --body-file "$tmp"`, then remove the file. If the edit fails, report the error and STOP. The ship stage stays `active`, and the stale or missing block is produced again on the re-run. After a successful write, upload `{MEDIA}` once, per Step 3b-bis.

### Step 4a: Record PR URL

After the PR URL is known (from step 3c or from the existing PR in step 1), attempt to record it in the resolved change's `.status.yaml` (`{name}` from Step 0 — the active change or the explicit override):

1. If `{has_fab}` (Step 0), call: `fab status add-pr {name} <pr_url>`
2. If `{has_fab}` is false, skip silently — do not print any error or warning

This step MUST NOT block or fail the PR workflow. Any error is silently ignored.

### Step 4b: Finish Ship Stage

If `{has_fab}` is false, skip silently.

Otherwise act on `{ship_state}` / `{ship_blocked_by}` from Step 0a (re-read `fab status progress-map {name} --json` if uncertain):

- `progress.ship` is `done` or `skipped` — no-op.
- `{ship_blocked_by}` is non-empty (an earlier stage is still `active`, `ready`, or `failed`) — skip `finish` and print:

  ```
    ⚠ status — ship not finished because '{stage}' is still {state}
  ```

- Otherwise (`progress.ship` is `active`) — run:

  ```bash
  fab status finish {name} ship git-pr
  ```

  This marks `ship` as `done` — the automatic pipeline's terminal stage. If it exits non-zero, report stderr and STOP.

### Step 4c: Commit and Push Status Update

If `{has_fab}` is true (even if `prs:` already held the PR URL prior to Step 4a — Step 4b may have just transitioned `ship` to `done`):

1. Stage the status and history files: `git add fab/changes/{name}/.status.yaml fab/changes/{name}/.history.jsonl`
2. Check for changes: `git diff --cached --quiet`
3. If changes exist: commit (`git commit -m "Update ship status and record PR URL"`) and push (`git push`). If commit or push fails → report the error and STOP.
4. If no changes (already committed): skip commit+push silently

Print (if committed): `  ✓ status — committed and pushed status updates (.status.yaml, .history.jsonl)`

If `{has_fab}` is false, skip this step silently.

### Step 5: Report

Print:
```

Shipped.
```

---

## Rules

- Fail fast — if any step fails, report the error and stop immediately. Exception: evidence production in Step 3b-bis never stops the ship (see its failure policy)
- Always operate on CWD — no repo detection
- No merge support — stop at PR creation

---

## PR Type Reference

| Type | Description |
|------|-------------|
| `feat` | New feature or capability |
| `fix` | Bug fix |
| `refactor` | Restructure without behavior change |
| `docs` | Documentation-only changes |
| `test` | Adding/fixing tests only |
| `ci` | CI/CD and build system changes |
| `chore` | Maintenance, cleanup, housekeeping |

Derived from [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), consolidated: `style` → `refactor`, `perf` → `feat`/`refactor`, `build` → `ci`.
