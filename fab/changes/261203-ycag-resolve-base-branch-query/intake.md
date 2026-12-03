# Intake: fab resolve --base-branch query

**Change**: 261203-ycag-resolve-base-branch-query
**Created**: 2026-12-03

## Origin

> Execute step B1 (`fab resolve --base-branch`) of the plan at
> `fab/plans/sahil/26-12-03-skill-optimization.md`. Read the whole plan first (Decisions and Rules
> bind you), then implement only the B1 Brief.

One-shot `/fab-new` invocation, no prior discussion. The plan's B1 Brief, verbatim:

> ### B1 — `fab resolve --base-branch [<change>]`
>
> A read-only query (allowed under the no-mutating-git decision). Expose the chain Go already has
> (`impact.ResolveBaseRef`, `impact.go:123`): the recorded base if its ref resolves, else
> `origin/HEAD` if it resolves, else `gh repo view` default branch, else `main`/`master`. Prints
> the branch name. Replace the six copies of the 3-line probe (`fab-new.md:130-133`,
> `git-branch.md:123-129`, `git-pr.md:84-87,92-98`, `_review.md:55-69`, `fab-adopt.md:52`). Tests
> for each rung; `_cli-fab.md` § resolve.

Plan-level constraints that bind this change (from the plan's Decisions and Rules):

- **fab runs no mutating git operation.** `fab` may read git state (refs, merge-base). This query
  only reads. Checkout, branch create/rename, commit, rebase and push stay in skill prose.
- **Owner-or-pointer.** Every rule moved keeps exactly one owner. After this change the chain is
  owned by the binary and documented once in `_cli-fab.md` § fab resolve; skills call the command
  and do not restate the rungs.
- **Deployed content cites no fab-kit-only path** (Constitution V): no `src/go/*` or
  `docs/memory/*` citation in `src/kit/**`.
- **Rule 5**: edit `src/kit/skills/`, never `.claude/skills/` or `.agents/skills/`. Sweep the
  memory files and the aggregate specs (`skills.md`, `glossary.md`, `architecture.md`,
  `harness-adapters.md`, `stage-models.md`) up front.
- **Rule 7**: a Go change ships tests and updates the owning CLI reference in the same change.
- B1 is independent of the prose sweeps. It deletes the prose it replaces; if an S* step is in
  flight on the same file, the later of the two rebases.
- Plan line refs are baseline refs (`a6baa207`). Re-verify them against HEAD before editing.

## Why

The same default-branch probe is hand-copied into five skill files, six times:

```bash
base_branch=$(git symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null | sed 's|^origin/||')
# origin/HEAD can dangle (default-branch rename, stale fetch) — accept its target only when the ref resolves
{ [ -n "$base_branch" ] && git rev-parse --verify -q "refs/remotes/origin/$base_branch" >/dev/null; } || base_branch=$(gh repo view --json defaultBranchRef -q .defaultBranchRef.name 2>/dev/null)
[ -n "$base_branch" ] || base_branch=$(git rev-parse --verify -q refs/remotes/origin/main >/dev/null && echo main || echo master)
```

`_review.md` carries it twice in one snippet (once for an empty recorded base, once for a vanished
one). Every copy is long shell that an agent must transcribe exactly, every copy costs load bytes
in a skill that is read on each run, and the copies can drift from each other and from the Go
chain (`impact.ResolveBaseRef`) that `fab pr-meta` and the `true_impact` write already use. This
is the drift mechanism the plan exists to remove.

If we do nothing, the six copies stay, S1 and S3 can only trim around them, and a future change to
the chain has to be made in six prose sites plus Go.

A CLI query is the right shape because the chain is deterministic, already half-implemented in Go,
and read-only. An earlier decision kept the chain inlined per skill instead of in a shared `_`
helper because a helper would add load cost to every skill. A command has no load cost, so that
objection does not apply.

## What Changes

### 1. Go: two new output modes on `fab resolve`

File: `src/go/fab/cmd/fab/resolve.go` (and `resolve_test.go`).

```
fab resolve [--id|--folder|--dir|--status|--pane|--base-branch|--default-branch] [--or-none] [--server <name>] [<change>]
```

| Flag | Takes `<change>`? | Output |
|------|-------------------|--------|
| `--base-branch` | Yes (optional; bare = the active change, like every other mode) | The change's base branch as a plain branch name: the recorded `.status.yaml` `base_branch` when `refs/remotes/origin/<recorded>` resolves, else the default-branch chain below |
| `--default-branch` | No | The repository's default branch as a plain branch name, from the default-branch chain alone. Ignores any change and any recorded base |

**Default-branch chain** (first match wins; the result is always non-empty):

1. `git symbolic-ref --short refs/remotes/origin/HEAD`, with `origin/` stripped, accepted only
   when `refs/remotes/origin/<target>` itself resolves (`origin/HEAD` can dangle after a
   default-branch rename or a stale fetch).
2. `gh repo view --json defaultBranchRef -q .defaultBranchRef.name`, accepted when it exits 0 with
   non-empty output. Any failure (gh missing, not authenticated, no network) falls through
   silently. The answer is **not** ref-verified, matching the prose it replaces.
3. `main` when `refs/remotes/origin/main` resolves, else the literal `master` (unverified, matching
   the prose's `echo main || echo master`).

**Output form**: the plain branch name and a newline, on stdout. Never a remote-tracking ref (no
`origin/` prefix): callers build `origin/$base_branch` themselves and pass the plain name to
`fab status set-base-branch` and `gh pr create --base`.

**Why `--default-branch` exists although the Brief names only `--base-branch`**: three of the six
copies need default-branch *identity*, not the change-relative base, and one of them runs before
any change exists:

- `git-pr.md` Step 1 resolves `default_branch` for the Step 2 default-branch guard. On a stacked
  change whose recorded base is `dep`, `--base-branch` answers `dep`; the guard needs `main`.
- `fab-adopt.md` Step 0 resolves `default_branch` before `fab change new` runs. A bare
  `--base-branch` there would read whatever change happens to be active.
- `fab-new.md` Step 11 and `git-branch.md` Step 4 "always write" the chain-resolved default on
  create/rename/`--track`. `--base-branch {name}` would return a previously recorded base
  instead, which changes behaviour.

**Change resolution and flag interplay**:

- `--base-branch` resolves `<change>` exactly as the other modes do (`resolve.ToFolder`), then
  loads the change's `.status.yaml` and reads `base_branch`. No resolvable change is the same
  error as today; with `--or-none` it prints `(none)` and exits 0, per the existing rule that
  `--or-none` composes with every mode that resolves a change.
- `--default-branch` performs no change resolution. Passing a `<change>` argument or `--or-none`
  with it is a usage error (exit 2 per the exit-code convention, i.e. rejected before `RunE`):
  the file's stated approach is that conflicting flags fail loudly.
- Both new flags join the existing mutually-exclusive output-mode group, which grows from five to
  seven.
- `fab change resolve` stays the flag-free wrapper. It gains neither flag.
- git runs pinned to the repo root (`filepath.Dir(fabRoot)`), as the `impact` package's callers
  already do. `gh` runs in the same directory.
- Add both forms to the command's `Example:` block.

### 2. Go: where the chain lives

File: `src/go/fab/internal/impact/impact.go` (and `impact_test.go`), next to `ResolveBaseRef`.

Add exported functions that return a plain branch name, for example:

```go
// ResolveBaseBranch: recorded base when origin/<recorded> resolves, else ResolveDefaultBranch.
func ResolveBaseBranch(repoDir, recorded string) string

// ResolveDefaultBranch: origin/HEAD target (verified) → gh default branch → main/master.
// Always non-empty.
func ResolveDefaultBranch(repoDir string) string
```

Constraints:

- **`ResolveBaseRef` keeps its exact behaviour**: no `gh` call, returns a remote-tracking ref,
  returns `""` when nothing resolves. Its consumers (`prmeta.go:664`,
  `internal/status/true_impact.go:35`) run inside `fab pr-meta` and the stage-finish hooks; adding
  a network call there is out of scope.
- **No duplicated rungs.** The recorded-base rung and the `origin/HEAD` rung are shared between
  `ResolveBaseRef` and the new functions through a common unexported helper, so the two chains
  cannot drift on the rungs they have in common (`fab/project/code-quality.md`: no duplicating
  existing utilities).
- The `gh` rung needs a test seam. `prmeta.go` `ghOwnerRepo` already shells out to `gh` the same
  way (`exec.Command("gh", "repo", "view", ...)`, `""` on any failure); follow that pattern and
  stub `gh` in tests with a script on `PATH`.

Known and accepted difference, unchanged by this change: when `origin/HEAD` dangles and `gh`
names a default other than `main`/`master`, the skills (now this command) answer with gh's name
while `ResolveBaseRef` answers `origin/main`. Record it in memory; do not fix it here.

### 3. Tests

- `internal/impact`: one test per rung, in temp git repos with remote refs created by
  `git update-ref refs/remotes/origin/<x>`:
  1. recorded base resolves → recorded
  2. recorded base set but its ref is gone → falls through to `origin/HEAD`'s target
  3. recorded base empty → `origin/HEAD`'s target
  4. `origin/HEAD` missing or dangling, `gh` stub answers → gh's name
  5. `gh` fails or is absent, `origin/main` exists → `main`
  6. nothing resolves → `master`
  Plus a regression test that `ResolveBaseRef` still returns `""` when nothing resolves and never
  invokes `gh` (a stub that fails the test if run).
- `cmd/fab/resolve_test.go`: both flags are wired and print a plain name; the seven-flag group is
  mutually exclusive (extend `TestResolveOutputFlagsMutuallyExclusive`); `--base-branch --or-none`
  prints `(none)` when no change resolves; `--base-branch` without `--or-none` still errors;
  `--default-branch` rejects a `<change>` argument and rejects `--or-none`;
  `fab change resolve` still has neither flag.
- Run the affected packages' tests (`./internal/impact/...`, `./cmd/fab/...`) before finishing.

### 4. Skill prose: replace the six copies

Keep each skill's variable names (`default_branch`, `base_branch`) so later steps that
interpolate them are untouched. Do not renumber any step.

| Site (baseline ref; re-verify) | Today | After |
|---|---|---|
| `fab-new.md` Step 11 "Record the base" (~130-133) | 3-line probe into `base_branch` | `base_branch=$(fab resolve --default-branch)` |
| `git-branch.md` Step 4 "Record the base" (~123-129) | `--base` value, else 3-line probe | `base_branch="{--base argument if given}"` then `[ -n "$base_branch" ] \|\| base_branch=$(fab resolve --default-branch)`. A `--base` value is still kept verbatim (it may name an unpushed dependency branch) |
| `git-pr.md` Step 1 (~84-87) | 3-line probe into `default_branch` | `default_branch=$(fab resolve --default-branch)` |
| `git-pr.md` Step 1 (~92-98) | `get-base-branch`, fall back to `$default_branch` when empty or vanished | With `{has_fab}`: `base_branch=$(fab resolve --base-branch "{name}")`. Without: `base_branch="$default_branch"` |
| `_review.md` Review Agent Dispatch (~55-69) | 13-line snippet, chain written twice | `base_branch=$(fab resolve --base-branch "{id}")`, then the existing `base=$(git merge-base HEAD "origin/$base_branch")` and `git diff "$base"...HEAD` |
| `fab-adopt.md` Step 0 (~50-53) | 3-line probe into `default_branch` | `default_branch=$(fab resolve --default-branch)` |

Notes:

- The always-write / write-if-absent split in `fab-new.md` and `git-branch.md` is unchanged; only
  how `$base_branch` is resolved changes. The HTML sync comment above fab-new's table still holds.
- Surrounding prose that describes the chain rung by rung ("recorded field → default-branch chain
  when empty → fail open to the chain when the recorded ref has vanished", "origin/HEAD can
  dangle…") collapses to a pointer at `_cli-fab.md` § fab resolve. Keep the facts later steps
  depend on: `default_branch` and `base_branch` are always non-empty; `git-pr.md` Step 2's literal
  `main`/`master` safety net stays.
- `fab-adopt.md` Step 0 item 4 (the PR's `baseRefName` when a PR is open, else `default_branch`,
  with a ref-exists check) is **not** one of the six copies and stays as it is.
- `_pipeline.md` § PR Boundary Procedure points at "`$base_branch` resolved per `git-pr.md`
  Step 1"; that pointer stays valid.

### 5. CLI reference and help surfaces

- `src/kit/skills/_cli-fab.md` § fab resolve (extended): new signature, two table rows, the
  default-branch chain stated once (this section becomes the chain's owner in deployed content),
  "five output-mode flags" → seven, and the `--default-branch` restrictions.
- `src/kit/skills/_preamble.md` § Common fab Commands: the `fab resolve` row's signature.
- `src/go/fab/cmd/fab/skill.md` line 42 and its byte-identical copy `docs/site/skill.md`: the
  Resolution line's signature. Check for a sync script or drift test covering the pair and keep
  both in step.
- Before changing the CLI surface, check the change against the toolkit standards that govern it
  (`shll standards`: at least `principles`, `help-dump`, `skill`), per the constitution's Toolkit
  Standards article.

### 6. Non-goals

- Moving branch creation, rebase or push into the binary (ruled out by the no-mutating-git
  decision).
- Trimming the twin 6-case branch table in `fab-new.md` / `git-branch.md` (S3) or any other prose
  sweep (S1, S3).
- Changing `ResolveBaseRef`'s behaviour or adding a `gh` rung to `fab pr-meta` / `true_impact`.
- Adding `Bash(fab:*)` to `git-pr.md` frontmatter (C1 item 19 owns it; `git-pr` already runs
  `fab` commands today). Mention it in the PR body.
- A migration (no user data changes) or a version-skew fallback (deployed skills ship from the
  same release as the binary).

## Affected Memory

- `pipeline/change-lifecycle`: (modify) "Default-branch resolution convention" — the chain is now owned by `fab resolve --default-branch` / `--base-branch` instead of being inlined per skill; drop the "deliberately not a shared `_` helper" rationale in favour of present truth; `/git-branch` "Record the base" step
- `pipeline/execution-skills`: (modify) `/git-pr` resolved default-branch guard, the review worker's base-resolution snippet, `/fab-adopt` Step 0, and the "verify git state before mutating" design decision where it restates the chain
- `pipeline/schemas`: (modify) `base_branch` readers list and the Design Decision on the shared `impact` base-resolution helpers (new branch-name siblings; the accepted gh-rung difference from `ResolveBaseRef`)
- `distribution/kit-architecture`: (modify) the `fab resolve` signature line and its "five output-mode flags" statement

## Impact

- **Go**: `src/go/fab/cmd/fab/resolve.go`, `resolve_test.go`; `src/go/fab/internal/impact/impact.go`, `impact_test.go`. `resolve.go` gains a dependency on `internal/impact` and on status-file loading for the recorded base.
- **Skills** (`src/kit/skills/`): `fab-new.md`, `git-branch.md`, `git-pr.md`, `_review.md`, `fab-adopt.md`, `_cli-fab.md`, `_preamble.md`.
- **Help/site**: `src/go/fab/cmd/fab/skill.md`, `docs/site/skill.md`.
- **Specs**: `docs/specs/skills.md` (git-branch section ~971-991 restates the chain as "`origin/HEAD` → `gh repo view` → main/master probe" and lists tools; check the git-pr, fab-new, fab-adopt and review sections too); `docs/specs/templates.md` (~76) only if it restates the chain.
- **Runtime**: one `fab` process replaces three to thirteen lines of shell per site. `gh` is still reached only when `origin/HEAD` is missing or dangling.
- **Dependencies**: none new. `gh` stays optional (a failed call falls through).
- This repo pins `fab` to 2.32.2 (`fab/.fab-version`), so the new flags are not available to this repo's own pipeline until the next release and `fab-kit upgrade-repo`. The deployed skills here also come from that pin, so they do not call the new flags before then.

## Open Questions

None.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the plan's B1 Brief only; the plan's Decisions and Rules bind | Stated in the invocation and in the plan | S:95 R:85 A:95 D:95 |
| 2 | Certain | The command is read-only: git ref reads and `gh repo view` only | Plan decision "fab runs no mutating git operation"; the Brief calls it a read-only query | S:90 R:80 A:90 D:95 |
| 3 | Confident | Add a second mode, `--default-branch`, beside the Brief's `--base-branch` | The Brief requires replacing all six copies; three need default-branch identity (git-pr's ship guard, fab-adopt before a change exists, the always-write rows in fab-new/git-branch) that a change-relative flag cannot answer. A separate explicit flag beats overloading bare `--base-branch` | S:55 R:60 A:75 D:60 |
| 4 | Confident | `impact.ResolveBaseRef` keeps its behaviour; the new branch-name functions share its first two rungs and add the `gh` rung only for the new command | Adding `gh` to `ResolveBaseRef` would put a network call in stage-finish hooks and `fab pr-meta`; the Brief asks to expose the chain, not to change those consumers | S:60 R:75 A:80 D:65 |
| 5 | Confident | gh's answer is not ref-verified and the last rung prints literal `master` | Exact parity with the prose being replaced; an unfetched default branch is still the right `--base` name | S:65 R:80 A:80 D:70 |
| 6 | Confident | `--base-branch` resolves the change like every other mode (`--or-none` → `(none)`); `--default-branch` rejects `<change>` and `--or-none` as usage errors | Follows `resolve.go`'s existing rules: `--or-none` composes with change-resolving modes, conflicting flags fail loudly | S:50 R:70 A:75 D:60 |
| 7 | Confident | fab-new and git-branch call `--default-branch`, not `--base-branch {name}` | Preserves "create/rename/`--track` always write the chain-resolved default"; `--base-branch` would return an earlier recorded base | S:60 R:80 A:80 D:65 |
| 8 | Confident | `git-pr.md` frontmatter `allowed-tools` is left to C1 item 19 | The plan assigns it there; git-pr already runs `fab` commands, so B1 opens no new gap | S:70 R:90 A:75 D:70 |
| 9 | Certain | No migration and no version-skew fallback | No user data changes; deployed skills come from the same release as the binary | S:85 R:85 A:90 D:90 |
| 10 | Certain | Memory's "chain is inlined per skill, deliberately not a shared helper" decision is rewritten to present truth | The load-cost objection applied to a `_` helper, not to a CLI query; plan rule 5 requires the memory sweep | S:70 R:85 A:85 D:80 |

10 assumptions (4 certain, 6 confident, 0 tentative, 0 unresolved).
