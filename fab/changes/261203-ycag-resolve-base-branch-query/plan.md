# Plan: fab resolve --base-branch query

**Change**: 261203-ycag-resolve-base-branch-query
**Intake**: `intake.md`

## Requirements

### CLI: fab resolve output modes

#### R1: `--default-branch` prints the repository's default branch
`fab resolve --default-branch` MUST print the repository's default branch as a plain branch name
(no `origin/` prefix) followed by a newline, and exit 0. It MUST resolve the name through the
default-branch chain, first match wins, and the result MUST always be non-empty:

1. the target of `refs/remotes/origin/HEAD`, read as a **full ref name**
   (`git symbolic-ref refs/remotes/origin/HEAD`, no `--short`), accepted only when that full ref
   itself resolves, and reduced to a branch name by stripping `refs/remotes/origin/` — a tag or
   branch whose name collides with the shortened form (`origin/develop`) MUST NOT make the rung
   skip a valid target;
2. the output of `gh repo view --json defaultBranchRef -q .defaultBranchRef.name`, accepted when
   `gh` exits 0 with non-empty output; any `gh` failure falls through silently; the answer is not
   ref-verified;
3. `main` when `refs/remotes/origin/main` resolves, else the literal `master`.

`--default-branch` MUST run git and `gh` in the **current Git worktree** (resolved from the process
cwd), independent of any `fab/` root: an unrelated `fab/` directory above a standalone checkout
MUST NOT redirect the query to another directory. (`--base-branch` stays pinned to the project
root of the resolved change — see R2.) The command MUST NOT run any mutating git operation.
<!-- rework cycle 1: revised — was "pinned to filepath.Dir(fabRoot)" for both modes -->

- **GIVEN** sibling directories `workspace/fab/` and `workspace/project/.git`, with `project`'s `origin/HEAD` → `origin/release`, and `gh` unavailable
- **WHEN** `fab resolve --default-branch` runs with cwd `workspace/project`
- **THEN** stdout is `release\n`

- **GIVEN** a repo whose `origin/HEAD` → `refs/remotes/origin/develop` and a tag named `origin/develop`
- **WHEN** `fab resolve --default-branch` runs
- **THEN** stdout is `develop\n`

- **GIVEN** a repo whose `origin/HEAD` points at `origin/develop` and that ref exists
- **WHEN** `fab resolve --default-branch` runs
- **THEN** stdout is `develop\n` and the exit code is 0

- **GIVEN** a repo whose `origin/HEAD` dangles and a `gh` on `PATH` that answers `trunk`
- **WHEN** `fab resolve --default-branch` runs
- **THEN** stdout is `trunk\n`

- **GIVEN** a repo with no `origin/HEAD`, a failing or absent `gh`, and no `origin/main`
- **WHEN** `fab resolve --default-branch` runs
- **THEN** stdout is `master\n`

#### R2: `--base-branch [<change>]` prints the change's base branch
`fab resolve --base-branch [<change>]` MUST resolve the change exactly as the other output modes
do (bare = the active change), read `base_branch` from that change's `.status.yaml`, and print the
recorded value as a plain branch name when `refs/remotes/origin/<recorded>` resolves. When the
recorded value is empty or its ref does not resolve, it MUST print the R1 chain's result instead.
git and `gh` run pinned to the project root of the resolved change (`filepath.Dir(fabRoot)`).

- **GIVEN** a change whose `.status.yaml` records `base_branch: parent` and `origin/parent` exists
- **WHEN** `fab resolve --base-branch <change>` runs
- **THEN** stdout is `parent\n`

- **GIVEN** a change that records `base_branch: parent` but `origin/parent` no longer exists, and `origin/HEAD` → `origin/main`
- **WHEN** `fab resolve --base-branch <change>` runs
- **THEN** stdout is `main\n`

- **GIVEN** a change with no recorded `base_branch`
- **WHEN** `fab resolve --base-branch <change>` runs
- **THEN** stdout equals what `fab resolve --default-branch` prints

#### R3: Flag interplay
Both flags MUST join the mutually-exclusive output-mode group (seven flags). `--base-branch` MUST
compose with `--or-none` under the existing rule: a state-sentinel resolution failure prints
`(none)` and exits 0; without `--or-none` the failure stays an error. `--default-branch` performs
no change resolution; combining it with a `<change>` argument or with `--or-none` MUST be a usage
error rejected before `RunE` (exit 2 per the exit-code convention). `fab change resolve` MUST gain
neither flag. The command's `Example:` block SHOULD show both forms.

- **GIVEN** no change matching `zzzz`
- **WHEN** `fab resolve --base-branch --or-none zzzz` runs
- **THEN** stdout is `(none)\n` and the exit code is 0

- **GIVEN** any repo
- **WHEN** `fab resolve --default-branch --base-branch` runs
- **THEN** the command fails with cobra's flags-group error

- **GIVEN** any repo
- **WHEN** `fab resolve --default-branch ab12` or `fab resolve --default-branch --or-none` runs
- **THEN** the command fails as a usage error and prints no branch name

#### R8: Ref checks are exact, names are returned verbatim, and local git operations use the full remote ref
<!-- rework cycle 2: added -->
Every existence check in the chain (the recorded-base rung, the `origin/HEAD` target, the
`origin/main` rung) MUST verify the exact ref `refs/remotes/origin/<name>` (`git show-ref --verify`),
never a revision lookup that can fall back to a same-named tag. Names read from git or `gh` MUST
have only the trailing line ending removed — no other trimming — so the printed name identifies
the selected branch exactly. `--default-branch` MUST run git in the process cwd without passing
through a path that is whitespace-trimmed.

Consumers that feed the resolved name to a **local** git operation MUST use the fully-qualified
remote-tracking ref (`refs/remotes/origin/$base_branch`), because the shorthand `origin/<name>`
resolves a same-named tag first: the merge-base in `_review.md` and `fab-adopt.md` Step 0 item 4,
the rebase in `git-pr.md` Step 3a-ter, and `impact.MergeBase` when handed an `origin/<name>` ref.
The plain name stays the value for `gh pr create --base` and `fab status set-base-branch`, and
`ResolveBaseRef` keeps returning `origin/<name>`.

<!-- rework cycle 3: added -->
A diff base MUST be pinned to a verified commit before it is used: `_review.md`, `fab-adopt.md`
Step 0 item 4 and `impact.MergeBase` resolve the selected remote-tracking ref to its OID with an
exact lookup (`git show-ref --verify --hash refs/remotes/origin/<name>`) and compute the
merge-base from that OID. When the ref does not exist locally (e.g. `gh` named a default branch
that was never fetched) or the merge-base fails, the consumer MUST stop with an error instead of
continuing to a `git diff` with an empty base — an empty diff must never be mistaken for "no
changes".

- **GIVEN** `gh` answers `trunk`, `refs/remotes/origin/trunk` is absent, and a tag named `refs/remotes/origin/trunk` exists at HEAD
- **WHEN** the `_review.md` or `fab-adopt.md` diff-base snippet runs
- **THEN** it stops with an error naming the missing ref and runs no `git diff`

- **GIVEN** the same refs
- **WHEN** `impact.MergeBase(dir, "origin/trunk")` runs
- **THEN** it returns an error

- **GIVEN** a vanished recorded base `parent`, a tag named `refs/remotes/origin/parent`, and `origin/HEAD` → `origin/release`
- **WHEN** `fab resolve --base-branch <change>` runs
- **THEN** stdout is `release\n`

- **GIVEN** no `origin/main`, a failing `gh`, and a tag named `refs/remotes/origin/main`
- **WHEN** `fab resolve --default-branch` runs
- **THEN** stdout is `master\n`

- **GIVEN** a checkout whose directory name ends in a space, with `origin/HEAD` → `origin/release`
- **WHEN** `fab resolve --default-branch` runs there
- **THEN** stdout is `release\n`

- **GIVEN** `origin/HEAD` targeting a branch whose name ends in U+00A0
- **WHEN** `fab resolve --default-branch` runs
- **THEN** the printed name keeps the trailing U+00A0

- **GIVEN** a tag `origin/release` at HEAD and `refs/remotes/origin/release` one commit behind
- **WHEN** `impact.MergeBase(dir, "origin/release")` runs
- **THEN** it returns the remote-tracking ref's commit, not HEAD

#### R9: A review that could not run is not a verdict
<!-- post-exhaustion rework, user-directed: added -->
A review result with `status: failure` (the worker could not run the review, e.g. R8's diff-base
stop) carries no verdict. Every sequencer that reads a review result (`_pipeline.md` Step 2 and
its re-reviews, `fab-continue.md`'s review row, `fab-adopt.md` Step 3) MUST check `status` before
`verdict`: on `failure` it surfaces the result's `reason` and stops with review left `active` for
retry — no `fail`, `reset` or `finish`, and no rework cycle consumed. The rule MUST have one
owner in deployed content (`_preamble.md` § Dispatch-Prompt Obligations, which owns the result
contract); the sequencers point at it.

- **GIVEN** a review worker that cannot prepare its diff because the base ref is not fetched
- **WHEN** it writes `review-result.yaml` with `status: failure` and a `reason`
- **THEN** the sequencer surfaces the reason and stops with `progress.review` still `active`, having run no `fail`/`reset` and counted no rework cycle

- **GIVEN** `fab-adopt.md`'s "Pass on zero findings" rule
- **WHEN** the review result has `status: failure`
- **THEN** the pass branch is not taken

### Go: internal/impact

#### R4: Branch-name resolvers share rungs with `ResolveBaseRef`, which is unchanged
`internal/impact` MUST export the two branch-name resolvers the command uses (recorded-then-chain,
and chain-only). The recorded-base rung and the `origin/HEAD` rung MUST be implemented once and
shared with `ResolveBaseRef`. `ResolveBaseRef`'s observable behaviour MUST NOT change: it returns
a remote-tracking ref, returns `""` when nothing resolves, and never invokes `gh`.

- **GIVEN** a repo where nothing resolves and a `gh` stub on `PATH` that records being invoked
- **WHEN** `ResolveBaseRef(dir, "")` runs
- **THEN** it returns `""` and the stub was not invoked

- **GIVEN** the existing `TestResolveBaseRef` table
- **WHEN** the package tests run
- **THEN** every existing case passes unmodified

### Tests

#### R5: Each rung and each flag rule is covered by a test
The change MUST ship tests for every rung of the chain (recorded resolves; recorded vanished;
recorded empty; `gh` answers; `gh` fails with `origin/main` present; nothing resolves) and for the
R3 flag rules. Tests MUST NOT reach the network: `gh` is stubbed with a script on `PATH`.

- **GIVEN** the changed packages
- **WHEN** `go test ./internal/impact/... ./cmd/fab/...` runs in `src/go/fab`
- **THEN** all tests pass

### Skills: probe replacement

#### R6: The six probe copies call the command
The hand-written default-branch probe MUST be removed from `fab-new.md`, `git-branch.md`,
`git-pr.md` (both sites), `_review.md`, and `fab-adopt.md` in `src/kit/skills/`, replaced as
follows, keeping variable names and step numbers:

| Site | Replacement |
|---|---|
| `fab-new.md` Step 11 Record the base | `base_branch=$(fab resolve --default-branch)` |
| `git-branch.md` Step 4 Record the base | `--base` value kept verbatim, else `base_branch=$(fab resolve --default-branch)` |
| `git-pr.md` Step 1 `default_branch` | `default_branch=$(fab resolve --default-branch)` |
| `git-pr.md` Step 1 `base_branch` | with `{has_fab}`: `base_branch=$(fab resolve --base-branch "{name}")`; without: `base_branch="$default_branch"` |
| `_review.md` Review Agent Dispatch | `base_branch=$(fab resolve --base-branch "{id}")`, then the existing merge-base and diff lines |
| `fab-adopt.md` Step 0 `default_branch` | `default_branch=$(fab resolve --default-branch)` |

Behaviour that MUST be preserved: the always-write / write-if-absent split in `fab-new.md` and
`git-branch.md`; `git-pr.md` Step 2's literal `main`/`master` safety net; `default_branch` and
`base_branch` always non-empty; `fab-adopt.md` Step 0 item 4 (PR `baseRefName` logic) untouched.
Prose that restates the chain rung by rung MUST collapse to a pointer at `_cli-fab.md` § fab
resolve (owner-or-pointer). No edit under `.claude/skills/` or `.agents/skills/`.

- **GIVEN** the edited skill sources
- **WHEN** `git grep -n defaultBranchRef -- src/kit/skills` runs
- **THEN** the only hits are in `_cli-fab.md` § fab resolve (the chain's owner)

- **GIVEN** `git-pr.md` after the edit
- **WHEN** its step headings are compared with the base
- **THEN** no step was renumbered, added or removed

### Docs: CLI reference, help surfaces, specs

#### R7: The CLI reference owns the chain and every signature restatement is current
`src/kit/skills/_cli-fab.md` § fab resolve (extended) MUST document the new signature, both
flags, the default-branch chain (stated once, here), the seven-flag exclusion group, and the
`--default-branch` restrictions, citing no fab-kit-only path. The `fab resolve` signature MUST
also be updated in `_preamble.md` § Common fab Commands, `src/go/fab/cmd/fab/skill.md`, and its
copy `docs/site/skill.md`. `docs/specs/skills.md` (and any other aggregate spec that restates the
chain or the affected skills' tool lists) MUST be swept to match.

- **GIVEN** the edited docs
- **WHEN** a reader looks up `fab resolve` in `_cli-fab.md`
- **THEN** both flags and the chain are documented and "five output-mode flags" no longer appears

- **GIVEN** `src/go/fab/cmd/fab/skill.md` and `docs/site/skill.md`
- **WHEN** compared with `cmp`
- **THEN** they are byte-identical

### Non-Goals

- Moving checkout, branch create/rename, rebase or push into the binary — ruled out by the plan's no-mutating-git decision
- Trimming the twin 6-case branch table or any other prose sweep — owned by plan steps S1/S3
- Adding a `gh` rung to `ResolveBaseRef`, `fab pr-meta` or `true_impact`
- Adding `Bash(fab:*)` to `git-pr.md` frontmatter — owned by plan step C1 item 19
- A migration or a version-skew fallback
- Editing `docs/memory/` — hydrate's job

### Design Decisions

#### Default-branch identity is its own output mode
**Decision**: `fab resolve` gains `--default-branch` (no change argument) beside `--base-branch [<change>]`.
**Why**: Three of the six replaced probes need the repository default independent of any recorded base: `/git-pr`'s ship guard on a stacked change, `/fab-adopt` before a change exists, and the always-write rows of `/fab-new` and `/git-branch`.
**Rejected**: Overloading bare `--base-branch` to mean "default when no change resolves" — bare resolution means the active change in every other mode, and an unrelated active change would answer with its own recorded base.
*Introduced by*: 261203-ycag-resolve-base-branch-query

#### The `gh` rung lives only in the branch-name resolvers
**Decision**: `ResolveBaseRef` stays `gh`-free and may return `""`; the new branch-name resolvers share its recorded-base and `origin/HEAD` rungs and add the `gh` rung and the literal `main`/`master` tail.
**Why**: `ResolveBaseRef` runs inside stage-finish hooks and `fab pr-meta`, where a network call is unwanted; the skill-facing chain already had the `gh` rung in prose, so the command keeps exact parity with what it replaces.
**Rejected**: One chain for both — either adds a network call to every stage finish or drops the `gh` rung the skills rely on when `origin/HEAD` is missing.
*Introduced by*: 261203-ycag-resolve-base-branch-query

## Tasks

### Phase 1: Core Implementation (Go)

- [x] T001 Add the branch-name resolvers to `src/go/fab/internal/impact/impact.go`: an unexported helper carrying the recorded-base and `origin/HEAD` rungs, used by `ResolveBaseRef` (behaviour unchanged) and by new exported `ResolveBaseBranch(repoDir, recorded string) string` and `ResolveDefaultBranch(repoDir string) string`; add the `gh repo view --json defaultBranchRef -q .defaultBranchRef.name` rung (pinned to `repoDir`, `""` on any failure, following `prmeta.go` `ghOwnerRepo`) and the `main`/`master` tail <!-- R1 R2 R4 -->
- [x] T002 Add tests to `src/go/fab/internal/impact/impact_test.go`: one case per rung for both new functions using `setupRefRepo` and a `gh` stub script on `PATH` (via `t.Setenv`), plus the regression that `ResolveBaseRef` returns `""` when nothing resolves and never invokes `gh` <!-- R4 R5 -->
- [x] T003 Add `--base-branch` and `--default-branch` to `src/go/fab/cmd/fab/resolve.go`: register both in the mutually-exclusive output-mode group, reject `--default-branch` with a `<change>` argument or `--or-none` before `RunE`, read the recorded base from the resolved change's `.status.yaml` for `--base-branch`, print the plain branch name, update `Use`/`Example`; leave `fab change resolve` flag-free <!-- R1 R2 R3 -->
- [x] T004 Extend `src/go/fab/cmd/fab/resolve_test.go`: both flags wired (temp git repo with remote refs plus a change folder with `.status.yaml`), seven-flag mutual exclusion, `--base-branch --or-none` → `(none)`, `--base-branch` without `--or-none` still errors, `--default-branch` rejects `<change>` and `--or-none`, `fab change resolve` has neither flag <!-- R3 R5 -->

### Phase 2: Skill prose

- [x] T005 [P] `src/kit/skills/fab-new.md` Step 11 "Record the base": replace the 3-line probe with `base_branch=$(fab resolve --default-branch)`; keep the always-write / write-if-absent split and the sync comment accurate <!-- R6 -->
- [x] T006 [P] `src/kit/skills/git-branch.md` Step 4 "Record the base": keep the `--base` value verbatim, else `base_branch=$(fab resolve --default-branch)` <!-- R6 -->
- [x] T007 [P] `src/kit/skills/git-pr.md` Step 1: `default_branch=$(fab resolve --default-branch)`; `base_branch=$(fab resolve --base-branch "{name}")` when `{has_fab}`, else `$default_branch`; update the "Determine" bullets and any later rung-by-rung restatement; no step renumbering <!-- R6 -->
- [x] T008 [P] `src/kit/skills/_review.md` Review Agent Dispatch: replace the 13-line snippet with `base_branch=$(fab resolve --base-branch "{id}")` plus the existing merge-base and diff lines; collapse the rung-by-rung description to a pointer <!-- R6 -->
- [x] T009 [P] `src/kit/skills/fab-adopt.md` Step 0: `default_branch=$(fab resolve --default-branch)`; leave item 4 untouched <!-- R6 -->

### Phase 3: Reference docs and specs

- [x] T010 `src/kit/skills/_cli-fab.md` § fab resolve (extended): new signature, two flag rows, the default-branch chain stated once, seven-flag group, `--default-branch` restrictions; update the `fab resolve` row in `src/kit/skills/_preamble.md` § Common fab Commands <!-- R7 -->
- [x] T011 Update the Resolution signature line in `src/go/fab/cmd/fab/skill.md` and `docs/site/skill.md` (keep them byte-identical; honour any sync script or drift test) <!-- R7 -->
- [x] T012 Sweep `docs/specs/skills.md` (git-branch section's chain restatement and Tools line; git-pr, fab-new, fab-adopt, review sections) and the other aggregate specs (`glossary.md`, `architecture.md`, `templates.md`) for restatements of the probe or the `fab resolve` signature; update each to name the command <!-- R7 -->

### Phase 4: Verification

- [x] T013 Run `go build ./...`, `go vet ./...` and `go test ./internal/impact/... ./cmd/fab/...` in `src/go/fab` (widen to `go test ./...` across `src/go/fab` and `src/go/fab-kit` since deployed-content guard tests live there); check the CLI surface against `shll standards principles`, `help-dump` and `skill`; confirm `git grep -n defaultBranchRef -- src/kit/skills` hits only `_cli-fab.md` and that no file under `.claude/skills/` or `.agents/skills/` was edited <!-- R5 R6 R7 -->

### Phase 5: Rework (review cycle 1)

- [x] T014 `src/go/fab/internal/impact/impact.go`: in the shared `origin/HEAD` rung, read the full symbolic target (`git symbolic-ref refs/remotes/origin/HEAD`, no `--short`), verify that full ref, and derive `origin/<branch>` / `<branch>` by stripping the `refs/remotes/` / `refs/remotes/origin/` prefix; reject a target outside `refs/remotes/origin/`. Keep `ResolveBaseRef`'s contract (returns `origin/<x>` or `""`, no `gh`). Add a collision test to `impact_test.go` (tag named `origin/develop` + `origin/HEAD` → `origin/develop`) for `ResolveDefaultBranch`, `ResolveBaseBranch` with a vanished recorded base, and `ResolveBaseRef` <!-- R1 R2 R4 -->
- [x] T015 `src/go/fab/cmd/fab/resolve.go` `resolveDefaultBranchOutput`: resolve the repo dir from the current Git worktree (process cwd) unconditionally — never from `resolve.FabRoot()` — so an unrelated ancestor `fab/` cannot redirect the query; `--base-branch` keeps `filepath.Dir(fabRoot)`. Add a regression test to `resolve_test.go` for the sibling layout (`workspace/fab/` beside `workspace/project/.git`, cwd in `project`, `origin/HEAD` → `origin/release`, `gh` stubbed to fail → prints `release`). Update the `--default-branch` wording in `src/kit/skills/_cli-fab.md` § fab resolve (and `skill.md` / `docs/site/skill.md` if they state where it runs) to say it answers for the current Git worktree <!-- R1 R7 -->
- [x] T016 `docs/specs/templates.md` (~line 76): the raw-field example omits the required argument — write it as `fab status get-base-branch <change> [--json]` <!-- R7 -->
- [x] T017 Re-run `go build ./...`, `go vet ./...` and `go test ./...` in `src/go/fab` (and `src/go/fab-kit` if any `src/kit/**` file changed); confirm `cmp src/go/fab/cmd/fab/skill.md docs/site/skill.md` <!-- R5 -->

### Phase 6: Rework (review cycle 2)

- [x] T018 `src/go/fab/internal/impact/impact.go`: make `refExists` an exact check (`git show-ref --verify --quiet <full-ref>`) so the recorded-base and `origin/main`/`origin/master` rungs cannot match a tag; replace `strings.TrimSpace` on names read from git (`symbolic-ref`) and `gh` with removal of the trailing line ending only; in `MergeBase`, qualify an `origin/<name>` base ref to `refs/remotes/origin/<name>` before calling git (keep `ResolveBaseRef`'s return value and the existing error wording). Tests in `impact_test.go`: tag `refs/remotes/origin/parent` with vanished recorded base; tag `refs/remotes/origin/main` with no `origin/main`; `origin/HEAD` target and `gh` answer ending in U+00A0; `MergeBase` with tag `origin/release` and the remote ref on a different commit; the existing `ResolveBaseRef` table still passes <!-- R8 R4 -->
- [x] T019 `src/go/fab/cmd/fab/resolve.go` `resolveDefaultBranchOutput`: drop the `pane.GitWorktreeRoot` lookup (it whitespace-trims the path) and run the chain in the process cwd (`impact.ResolveDefaultBranch("")`), keeping a clear error when cwd is not inside a Git worktree; remove the now-unused `pane` import if nothing else needs it. Add a `resolve_test.go` case for a checkout directory whose name ends in a space; keep the sibling-`fab/` regression passing <!-- R8 R1 -->
- [x] T020 Skills: use the fully-qualified ref for local git operations — `src/kit/skills/_review.md` (`git merge-base HEAD "refs/remotes/origin/$base_branch"`), `src/kit/skills/fab-adopt.md` Step 0 item 4 (same merge-base line), `src/kit/skills/git-pr.md` Step 3a-ter (`git rebase "refs/remotes/origin/$base_branch"` in the code block and step 4's prose). Leave user-facing messages (`origin/{base_branch}`), `gh pr create --base "$base_branch"` and step numbers unchanged. Add one sentence to `src/kit/skills/_cli-fab.md` § fab resolve telling consumers to qualify the printed name as `refs/remotes/origin/<name>` for local git operations; sweep `docs/specs/skills.md` if it quotes any of the changed lines <!-- R8 -->
- [x] T021 Re-run `go build ./...`, `go vet ./...`, `go test ./...` in `src/go/fab` and `go test ./...` in `src/go/fab-kit`; confirm `cmp src/go/fab/cmd/fab/skill.md docs/site/skill.md` <!-- R5 -->

### Phase 7: Rework (review cycle 3)

- [x] T022 `src/kit/skills/_review.md` (Review Agent Dispatch snippet) and `src/kit/skills/fab-adopt.md` (Step 0 item 4 snippet): resolve the selected ref to an OID with `git show-ref --verify --hash "refs/remotes/origin/$base_branch"`, stop on failure (review: return a failed result naming the missing ref and suggesting `git fetch origin`; adopt: STOP `Base branch origin/{base_branch} not found locally — run git fetch origin, then re-run /fab-adopt.` and add the matching Error Handling row), compute `base=$(git merge-base HEAD "$base_oid")` and stop if it fails, and only then run the `git diff` lines. Keep fab-adopt's fail-open to `default_branch` for a vanished PR base; the new stop applies only when the final selected ref is absent. Sweep `docs/specs/skills.md` if it quotes the changed lines <!-- R8 -->
- [x] T023 `src/go/fab/internal/impact/impact.go` `MergeBase`: for an `origin/<name>` base ref, resolve the exact ref to an OID (`show-ref --verify --hash`) and return an error when it is missing, then compute the merge-base from the OID — no revision-lookup fallback. Tests in `impact_test.go`: tag named `refs/remotes/origin/trunk` with the remote-tracking ref absent → error; existing `MergeBase` tests still pass <!-- R8 -->
- [x] T024 `src/go/fab/cmd/fab/resolve.go`: return the `fmt.Fprintln` error on the `--base-branch` output path (as `--default-branch` already does), with a test using a failing writer <!-- R2 -->
- [x] T025 Re-run `go build ./...`, `go vet ./...`, `go test ./...` in `src/go/fab` and `go test ./...` in `src/go/fab-kit` <!-- R5 -->

### Phase 8: Rework (post-exhaustion, user-directed)

- [x] T026 `src/kit/skills/_preamble.md` § Dispatch-Prompt Obligations (obligation 1, the `status` vs `verdict` paragraph): state the rule — a review result with `status: failure` carries no verdict; sequencers check `status` first, surface `reason`, stop with review `active`, run no `fail`/`reset`/`finish`, count no rework cycle <!-- R9 -->
- [x] T027 Point the review callers at it: `src/kit/skills/_pipeline.md` Step 2 (covering every re-review), `src/kit/skills/fab-continue.md` review row, `src/kit/skills/fab-adopt.md` Step 3 Verdict, and the `status: failure` return in `src/kit/skills/_review.md` <!-- R9 -->
- [x] T028 Run `go test ./...` in `src/go/fab-kit` (deployed-content guard tests) after the skill edits <!-- R9 -->

## Execution Order

- T001 blocks T002 and T003; T003 blocks T004
- T005–T009 are independent of each other and of Phase 1, but T010 should be written after T003 so the reference matches the shipped flags and error text
- T013 runs last

## Acceptance

### Functional Completeness

- [x] A-001 R1. The source-built CLI preserved trailing U+00A0 in both the Git and gh branch names from a checkout whose path ends in a space. A dangling remote HEAD selected gh. With gh unavailable, the CLI returned `main` while its exact remote ref existed and `master` when only a same-named tag remained.
- [x] A-002 R2. Both the active lookup and the explicit change ID returned `stack/parent`. Removing its remote ref made both select the worktree default despite a tag named `refs/remotes/origin/stack/parent`. Removing the status field also selected the default.
- [x] A-003 R3: both flags are in the mutually-exclusive output-mode group; `--default-branch` rejects `<change>` and `--or-none` as usage errors; `fab change resolve` has neither flag; `Example:` shows both forms
- [x] A-004 R4: `impact` exports the two branch-name resolvers; the recorded-base and `origin/HEAD` rungs exist once and are shared with `ResolveBaseRef`
- [x] A-005 R6: all six probe sites call the command with the replacements in the R6 table
- [x] A-006 R7: `_cli-fab.md` § fab resolve documents both flags and owns the chain; `_preamble.md`, `skill.md`, `docs/site/skill.md` and the aggregate specs carry the new signature

### Behavioral Correctness

- [x] A-007 R4: `ResolveBaseRef` behaves exactly as before (existing table test unmodified and passing; no `gh` invocation; `""` when nothing resolves)
- [x] A-008 R6/R8. The branch-creation skills preserve the base-write rules, and the ship guard covers literal `main` and `master`. Both review and adoption stopped before running a diff when the remote ref was missing or a shallow checkout hid the merge-base. Once the remote ref resolved, both used its commit despite a colliding tag at HEAD.

### Removal Verification

- [x] A-009 R6: no hand-written `symbolic-ref` / `defaultBranchRef` / `echo main || echo master` probe remains in `src/kit/skills/` outside the `_cli-fab.md` description of the chain

### Scenario Coverage

- [x] A-010 R5: tests exist and pass for every rung (recorded resolves, recorded vanished, recorded empty, `gh` answers, `gh` fails with `origin/main`, nothing resolves → `master`)
- [x] A-011 R5: tests exist and pass for `--base-branch --or-none` → `(none)` and for `--base-branch` erroring without it

### Edge Cases & Error Handling

- [x] A-012 R1: a dangling `origin/HEAD` is not accepted; a failing or absent `gh` falls through silently without failing the command
- [x] A-013 R5: no test reaches the network (`gh` is a `PATH` stub)

### Code Quality

- [x] A-014 Pattern consistency: new Go code follows the naming, comment and error-handling style of `impact.go` and `resolve.go`
- [x] A-015 No unnecessary duplication: shared rungs are implemented once; no second copy of the chain in Go or in skill prose
- [x] A-016 Readability: no god function; flag validation is easy to follow
- [x] A-017 CLI ⇒ docs + tests: the signature change ships with the `_cli-fab.md` update and tests
- [x] A-018 Canonical source only: no edit under `.claude/skills/` or `.agents/skills/`
- [x] A-019 Owner-or-pointer: the chain is stated once in deployed content (`_cli-fab.md`); skills point at it and do not restate it
- [x] A-020 No fab-kit-only citations: no `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*` path cited from `src/kit/**`
- [x] A-021 Sibling sweep: `fab-new.md` ↔ `git-branch.md` twins and the aggregate specs are consistent with each other

### Sequencer handling

- [x] A-022 R9. Traced initial review, re-review, manual continuation and adoption to obligation 1 in `_preamble.md`. A returned `status: failure` surfaces the reason and leaves review active for retry before any verdict handling or rework accounting. The worker's diff-preparation error path points to the same obligation.

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- This repo's `fab` is pinned to 2.32.2 (`fab/.fab-version`); verify new flags with a source build (`go build -o <scratch>/fab ./cmd/fab` in `src/go/fab`), not plain `fab`.
- For the PR body: `git-pr.md` frontmatter still lacks `Bash(fab:*)` (plan step C1 item 19).

## Deletion Candidates

- None. The six shell probes have been removed. Branch creation uses the raw field to preserve a previously recorded base, and PR metadata and stage metrics use the local-only resolver.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Exported names `ResolveBaseBranch` / `ResolveDefaultBranch` in `internal/impact` | Sits beside `ResolveBaseRef` and mirrors its naming; the names are internal and cheap to change | S:60 R:90 A:80 D:70 |
| 2 | Confident | `--default-branch` + `<change>` / `--or-none` are rejected before `RunE` (cobra `Args` validator and flags-group), giving exit 2 | The exit-code convention classifies by execution phase; a malformed invocation belongs in the usage class | S:55 R:80 A:80 D:65 |
| 3 | Confident | `--base-branch` loads the recorded base through the existing status-file loader used by `fab status get-base-branch` | Reuses the one reader of `base_branch` instead of parsing YAML again | S:65 R:85 A:85 D:75 |
| 4 | Confident | Aggregate specs are edited in apply; `docs/memory/` is left to hydrate | Plan rule 5 asks for the spec sweep up front; memory is hydrate's stage | S:70 R:85 A:80 D:75 |

4 assumptions (0 certain, 4 confident, 0 tentative).
