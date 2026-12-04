---
name: _review
description: "Review procedure for one worker. Mode (full | diff-only) selects the applicable checks. Pass (initial | re-review) selects the initial diff or the rework delta."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Shared Review Dispatch

> Review procedure for one worker. For sequencer orchestration, see `fab-continue.md` § Normal Flow and `_pipeline.md` § Step 2: Review.

## Contents

- Review Mode
- Preconditions
- Review Agent Dispatch
- Findings & Verdict

---

## Review Mode

Use only these modes.

| `mode` | Checks | Used by |
|--------|--------|---------|
| `full` (default) | § Preconditions, § Plan-Conformance Steps, and § Holistic-Diff Focus Areas | `/fab-continue`, `/fab-ff`, `/fab-fff` |
| `diff-only` | § Holistic-Diff Focus Areas only | `/fab-adopt` |

The `pass` parameter independently selects the review scope:

| `pass` | Procedure |
|--------|-----------|
| `initial` (default) | Review the initial diff with all checks applicable to `mode`. |
| `re-review` | Follow § Re-Review Pass with the same `mode` as the initial pass. |

---

## Preconditions

- `plan.md` MUST exist with both `## Tasks` and `## Acceptance` sections populated. If `## Acceptance` is missing, STOP with "plan.md missing Acceptance section."
- All tasks under `## Tasks` MUST be `[x]`. If not: STOP with "{N} of {total} tasks are incomplete."

---

## Review Agent Dispatch

Run the checks inline with full repository access. Skip nested and parallel dispatch. Use § Review Mode to select the pass.

Judge the diff on its merits against the repository as well as checking plan conformance. Read files, including `plan.md`, in any order.

**Context the worker operates on**:
- Standard subagent context files (per `_dispatch.md` § Standard Subagent Context)
- For the initial pass, compare the **current worktree** (committed, staged, and unstaged changes) against the base below. Use the supplied change `{id}`. See `_cli-fab.md` § fab resolve for branch resolution.

  ```bash
  base_branch=$(fab resolve --base-branch "{id}") || exit 1
  base_ref="refs/remotes/origin/$base_branch"
  base_oid=$(git show-ref --verify --hash "$base_ref" 2>/dev/null) || {
    printf 'Base ref %s not found locally. Run git fetch origin, then retry review.\n' "$base_ref" >&2
    exit 1
  }
  base=$(git merge-base HEAD "$base_oid") || {
    printf 'Cannot compute a merge base with %s.\n' "$base_ref" >&2
    exit 1
  }
  git diff "$base"
  git diff --name-only "$base"
  git ls-files --others --exclude-standard
  ```

  On diff-preparation failure, return `status: failure` with stderr as the reason. See `_dispatch.md` § Dispatch-Prompt Obligations for the failure result contract.

  In `diff-only` mode, exclude all untracked files under `fab/changes/{name}/`. Before opening other untracked files, apply `git-pr.md` Step 3a item 1. Report out-of-area paths together in one finding and leave them unopened. Add in-area files to the changed-file list. Before reading a file, check `test -L`. For symlinks, review only the path printed by `readlink` and leave the target unopened regardless of its location or existence. Read other in-area files directly.
- Use full tool access per `_dispatch.md` § Subagent Dispatch (Driver Skills). In `plan.md`, edit only acceptance checkmarks and verification annotations, `## Deletion Candidates`, and `## Deferred Findings`. Preserve the requirements, task, and acceptance item text.

### Plan-Conformance Steps (`full` mode only)

Check `plan.md` (Requirements, Tasks, Acceptance), touched source, and target memory. Use the prompt's `change_type` per `_dispatch.md` § Stage Dispatch Procedure.

1. **Acceptance items**: Inspect code/tests per item under `plan.md` `## Acceptance`. Mark `[x]` in place if met, `[x] **N/A**: {reason}` if N/A, leave `[ ]` with reason if not met
2. **Run affected tests**: Scoped to touched modules/files
3. **Spot-check requirements**: Verify key requirements and GIVEN/WHEN/THEN scenarios in `plan.md` `## Requirements`
4. **Memory drift check**: Compare implementation against referenced memory (warning only)
5. **Code quality check**: For each file modified during apply, verify:
   - Naming conventions consistent with surrounding code
   - Functions focused and appropriately sized
   - Error handling consistent with codebase style
   - Existing utilities reused where applicable
   - If `fab/project/code-quality.md` exists, check each applicable principle from `## Principles`
   - If `fab/project/code-quality.md` exists, check for violations listed in `## Anti-Patterns`
6. **Parsimony pass.** Skip when `change_type` is `docs`, `chore`, or `ci`, or when `## Parsimony Pass` sets `Enabled: false` in `fab/project/code-review.md`. Ask *"Could the plan's `## Requirements` be satisfied with less code?"* Review the apply diff at any size, with stricter scrutiny from **100 net added lines** (fixed advisory threshold). Cite file paths and line ranges and assign each finding exactly one category.

   | Category | Finding shape | Severity |
   |----------|---------------|----------|
   | `reuse-existing-utility` | Newly added code that duplicates a utility already present in the repo | Should-fix |
   | `zero-call-sites` | Newly added function/symbol/branch with zero call sites in the diff | Must-fix |
   | `duplicated-logic` | New code added alongside an existing implementation of the same logic | Must-fix |
   | `verbosity` | Redundant defensive checks, dead branches, or boilerplate that adds no behavior | Nice-to-have |

   Use § Findings & Verdict, including its parsimony basis.

7. **Deletion-candidate prompt.** Use Step 6's skip rules. Ask *"What existing code (files, functions, branches, config) did this change make redundant or unused?"* List each symbol, path, or block with a one-line justification. Use `None — this change adds new functionality without making existing code redundant` when accurate. Leave deletion decisions to the human reviewer.

   Write the output in `plan.md` under the exact heading `## Deletion Candidates` immediately after `## Notes`, or at the end if Notes is absent. On rework, replace the section in place.

   ```markdown
   ## Deletion Candidates

   - `{file:line or symbol}` — {one-line justification}
   - `{file:line or symbol}` — {one-line justification}
   ```

   For a skipped change type, omit the section. Keep planned removals under `## Acceptance > ### Removal Verification` and use this section for newly discovered opportunities.

### Holistic-Diff Focus Areas (both modes)

With the diff and changed-file list, check for:

1. **Interface contract violations** — types, return values, API shape mismatches between changed code and callers/dependents
2. **Inconsistencies with documented patterns** — naming conventions, error handling style, or structural patterns described in memory files (`docs/memory/`) that the changed code violates
3. **Missing cross-references** — memory files or spec files that should reference the changed behavior but do not
4. **Behavioral regressions requiring full-repo context** — issues visible only with full codebase access (not just the changed files)
5. **Structural issues** — duplication of existing utilities, abstraction violations, or architectural drift visible only in the broader codebase context

### Re-Review Pass

Re-read `plan.md` when present and the files the sequencer edited. Apply the preconditions for the selected mode. Use the supplied prior findings and snapshot tree OIDs.

1. **Confirm prior findings.** Check and explain each prior must-fix at its citation. Carry forward unresolved must-fixes with their basis. Rerun previously failing tests as needed and check whether prior non-blocking findings were resolved.
2. **Review the delta.** List files with `git diff --name-only <prev-snap> <cur-snap>` and inspect `git diff <prev-snap> <cur-snap>`. In `diff-only` mode, apply § Review Agent Dispatch safeguards to added paths before reading hunks. Restrict the patch to eligible paths and exclude reconstructed change artifacts. Use the initial-pass failure contract for diff errors. Skip prior review bookkeeping in `plan.md`. Read surrounding code for context and apply the relevant checks. Cite a changed hunk for every new finding.
3. **Check tests and acceptance in `full` mode.** Run affected tests for touched modules or files. Re-mark only acceptance items whose implementation or tests changed.
4. **Return the current findings.** Combine unresolved prior findings with new delta findings, without duplicates. Apply § Findings & Verdict, including its instructions for updating `## Deferred Findings`.

---

## Findings & Verdict

Return one unified prioritized findings set with a **three-tier priority scheme**, consolidating plan-conformance, holistic-diff, and parsimony findings:

- **Must-fix** requires one of the five bases below, with its evidence. Begin each `must_fix` string with `basis: {basis} — `, using the exact label in the first column.
- **Should-fix** covers defects without a must-fix basis, including findings downgraded by the floor, and scope suggestions. These findings never block.
- **Nice-to-have** covers optional improvements such as style suggestions and refactors.

| `{basis}` | Finding must carry |
|-----------|--------------------|
| `requirement / acceptance violation` | The `R#` or `A-###` ID, a quote of its text as written in `plan.md`, and how the implementation violates it. This basis is available only in `full` mode. |
| `failing test` | The failing test name and the command that failed. |
| `project rule` | A rule in `fab/project/code-review.md` under `## Project-Specific Review Rules` that declares itself must-fix, cited by name. |
| `parsimony must-fix category` | `zero-call-sites` or `duplicated-logic` from the Parsimony Pass table. |
| `always-serious class` | Evidence of data loss or corruption, a security exposure, or a crash, hang, or broken state on a path the change touches. Examples include a terminal left unusable or an unintended process launch. |

The floor is kit-fixed. Project `## Severity Definitions` classify findings within the floor. Projects add must-fix classes through `## Project-Specific Review Rules` only.

Include a description and a file:line reference where applicable. A finding whose fix requires a new requirement or acceptance item is a **scope suggestion**. Return it in `should_fix` with the prefix `scope — `, followed by the path and description. Only an `always-serious class` basis can make such an issue must-fix.

**Verdict.** Any must-fix finding means `fail`. An empty `must_fix` list means `pass`, including an empty `diff-only` result. The worker uses its findings, and the sequencer uses the findings after `_pipeline.md` § Review Result Handling.

Return the findings and verdict in the format supplied by the dispatch prompt, within the result contract in `_dispatch.md` § Dispatch-Prompt Obligations.

### Deferred Findings

Record unresolved should-fix findings and scope suggestions in a top-level `## Deferred Findings` section of `plan.md`, when the plan exists. Place the section immediately after `## Deletion Candidates` if present, otherwise immediately after `## Notes` if present, otherwise at the end of the file. Use plain bullets without checkboxes and keep the heading text stable:

```markdown
## Deferred Findings

- should-fix — `{file:line or path}` — {description}
- scope — `{file:line or path}` — {description}
```

On an initial pass, replace the section. On a re-review, update it in place by adding new entries and removing entries resolved by the rework. Keep unresolved entries without duplicates. Remove the section when empty. Nice-to-have findings stay in the result only. Sequencer downgrades use this same section contract.
