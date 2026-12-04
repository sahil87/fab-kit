---
name: _review
description: "Review procedure for one worker. Mode (full | diff-only) selects the applicable checks. Pass (initial | re-review) selects the initial diff or the rework delta."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Shared Review Dispatch

> This file defines shared review logic used by `/fab-continue`, `/fab-ff`, `/fab-fff`, and
> `/fab-adopt` (which consumes the `diff-only` mode). The consuming skills reference this file by name
> rather than inlining review logic, ensuring review behavior is authoritative in one location —
> the same pattern as `_generation.md` for artifact generation procedures.
>
> **Orchestration** (stage guards, Verdict pass/fail transitions, rework options, rework loop)
> remains in each consuming skill's own file. This partial covers only what the review worker does
> and the shape of its findings. Sequencers handle results per `_pipeline.md` § Review Result Handling.

## Contents

- Review Mode
- Preconditions
- Review Agent Dispatch
- Findings & Verdict

---

## Review Mode

Only these two modes are valid:

| `mode` | Prompt carries | Preconditions checked | Used by |
|--------|----------------|-----------------------|---------|
| `full` (default — param omitted) | plan-conformance steps + holistic-diff focus areas | yes (see Preconditions) | `/fab-continue`, `/fab-ff`, `/fab-fff` |
| `diff-only` | holistic-diff focus areas only (plan-conformance steps omitted) | no (skipped — no forward plan to conform to) | `/fab-adopt` |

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

The dispatched worker reads this file, runs the applicable checks inline with full repository access, and returns one unified findings list. There is no nested or parallel dispatch and no findings-merge step. Sequencer dispatch lives in `fab-continue.md` Normal Flow and `_pipeline.md` Step 2. Follow the initial-pass context below or § Re-Review Pass according to `pass`.

**Framing** (present in this file, which the worker reads): *"conformance to plan.md is necessary but not sufficient; also judge the diff on its own merits against the repo."* There is **no read-prohibition** and **no phase-ordering** on `plan.md` — the worker MAY read anything in any order (`plan.md` rides in the review diff regardless, so an ordering instruction would be flaky).

**Context the worker operates on**:
- Standard subagent context files (per `_dispatch.md` § Standard Subagent Context)
- For the initial pass, compute the diff and changed-file list from the merge base to the **current worktree**. This includes committed, staged, and unstaged changes. The merge base is taken against the branch returned by `fab resolve --base-branch` (see `_cli-fab.md` § fab resolve). The sequencer supplies the change's `{id}`.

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

  If preparing the diff exits non-zero, return `status: failure` with the error from stderr as the reason and no verdict (sequencer handling: `_dispatch.md` § Dispatch-Prompt Obligations, obligation 1).

  In `diff-only` mode, exclude untracked files under the change's own `fab/changes/{name}/` folder, which holds artifacts reconstructed from the diff. Apply the expected-area check in `git-pr.md` Step 3a item 1 to the remaining untracked paths before opening any of their contents. Add in-area files to the changed-file list. Check each in-area path for a symlink (`test -L`) before opening it. For a symlink, review only the target path text from `readlink`, which is what Git records. Leave the target unopened whether it is inside or outside the expected write areas or missing. Inspect the contents of other in-area files directly. Leave out-of-area files unopened and report their paths together in one finding because the boundary commit stops on them.
- Full tool access (Read, Edit, Write, Bash, per `_dispatch.md` § Subagent Dispatch (Driver Skills)). The worker's only writes to `plan.md` are acceptance checkmarks with verification annotations, `## Deletion Candidates`, and `## Deferred Findings`. The worker MUST preserve the items in `## Requirements`, `## Tasks`, and `## Acceptance` as written.

### Plan-Conformance Steps (`full` mode only)

Inputs are `plan.md` (`## Requirements`, `## Tasks`, `## Acceptance`), touched source, target memory, and `change_type`. The sequencer carries `change_type` from `.status.yaml` because `fab preflight` does not emit it (see `fab-continue.md` Normal Flow / `_pipeline.md` Step 2); parsimony and deletion-candidate skip conditions key on it.

Validate against `plan.md`'s `## Requirements`, `## Tasks`, and `## Acceptance`; the tasks-all-`[x]` check is a Precondition and is not repeated here:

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
6. **Parsimony pass** (skipped when `change_type` — carried in the prompt, see Context above — is `docs`, `chore`, or `ci`, or when `fab/project/code-review.md` `## Parsimony Pass` `Enabled: false`): Evaluate the apply-stage diff against the question *"Could the plan's `## Requirements` be satisfied with less code?"* Threshold for stricter scrutiny: **100 net added lines** (advisory, hard-coded — not project-configurable). Below threshold the pass still runs and MAY emit findings. Findings MUST cite specific file paths and line ranges; abstract findings (e.g., "the code could be smaller") MUST NOT be emitted. Each finding is classified into exactly one of these four categories with the mapped severity:

   | Category | Finding shape | Severity |
   |----------|---------------|----------|
   | `reuse-existing-utility` | Newly added code that duplicates a utility already present in the repo | Should-fix |
   | `zero-call-sites` | Newly added function/symbol/branch with zero call sites in the diff | Must-fix |
   | `duplicated-logic` | New code added alongside an existing implementation of the same logic | Must-fix |
   | `verbosity` | Redundant defensive checks, dead branches, or boilerplate that adds no behavior | Nice-to-have |

   Parsimony findings feed the single unified findings list. Use the parsimony basis in § Findings & Verdict for must-fix categories.

7. **Deletion-candidate prompt** (skipped under the same conditions as Step 6): Answer *"What existing code (files, functions, branches, config) did this change make redundant or unused?"* Output as a structured list of candidates, each naming a specific symbol, file path, or block, with a one-line justification. The worker MAY answer the literal `None — this change adds new functionality without making existing code redundant` when truthful — the prompt's value is in *forcing the question*. The worker MUST NOT auto-delete; findings are surfaced for the human reviewer to act on.

   Append (or replace, on rework) the output as a new top-level `## Deletion Candidates` section in `plan.md`, placed immediately below the `## Notes` section (or at end of file when `## Notes` is absent). The section heading is a stable parser contract — do NOT alter the heading text. Format:

   ```markdown
   ## Deletion Candidates

   - `{file:line or symbol}` — {one-line justification}
   - `{file:line or symbol}` — {one-line justification}
   ```

   When the change type is in the skip list (`docs`, `chore`, `ci`), the section is omitted entirely from `plan.md` (NOT written as "None"). On rework cycles, an existing `## Deletion Candidates` section SHALL be replaced in place (not duplicated). The section is distinct from `## Acceptance > ### Removal Verification`: removal-verification covers *planned* removals declared in `plan.md` `## Requirements` (`### Deprecated Requirements`); deletion-candidates covers *discovered* opportunities the apply agent missed.

### Holistic-Diff Focus Areas (both modes)

Beyond plan conformance, the agent judges the diff on its own merits against the repo (the framing line above). With full repository access and the diff + changed-file list in hand, it looks for:

1. **Interface contract violations** — types, return values, API shape mismatches between changed code and callers/dependents
2. **Inconsistencies with documented patterns** — naming conventions, error handling style, or structural patterns described in memory files (`docs/memory/`) that the changed code violates
3. **Missing cross-references** — memory files or spec files that should reference the changed behavior but do not
4. **Behavioral regressions requiring full-repo context** — issues visible only with full codebase access (not just the changed files)
5. **Structural issues** — duplication of existing utilities, abstraction violations, or architectural drift visible only in the broader codebase context

### Re-Review Pass

Re-read `plan.md` when present and the files the sequencer edited. Apply the preconditions for the selected mode. Use the prior findings and the sequencer's `<prev-snap>` and `<cur-snap>` tree OIDs.

1. **Confirm prior findings.** Check each prior must-fix at its cited location and explain why it is resolved or still open. Carry forward each unresolved must-fix with its basis. Re-run a previously failing test as needed to confirm resolution. Check prior non-blocking findings for resolution in the rework as well.
2. **Review the rework diff.** Get the file list with `git diff --name-only <prev-snap> <cur-snap>` and inspect hunks with `git diff <prev-snap> <cur-snap>`. In `diff-only` mode, apply the initial-pass expected-area and symlink safeguards to added paths before reading hunks. Limit the patch to eligible paths and exclude the reconstructed change artifacts. If preparing the diff fails, return `status: failure` with the error and no verdict. Review the changed hunks using the applicable focus areas and checks. Read surrounding code for context and cite the changed hunk that causes each new defect. A re-review MUST NOT raise new findings against untouched code. Skip prior review bookkeeping in `plan.md` (checkmarks, verification annotations, and review-owned sections).
3. **Run objective checks in `full` mode.** Run affected tests, scoped to touched modules or files as in the initial pass. Re-mark only acceptance items whose implementation or tests the rework diff touched. Preserve the marks of all other items. In `diff-only` mode, skip this step and apply the holistic focus areas in step 2.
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

Return the findings in the format supplied in the dispatch prompt (see `_dispatch.md` § Dispatch-Prompt Obligations). Compute the worker verdict using the verdict rule in `_pipeline.md` § Review Result Handling step 3. The sequencer applies that procedure to the returned result.

### Deferred Findings

Record unresolved should-fix findings and scope suggestions in a top-level `## Deferred Findings` section of `plan.md`, when the plan exists. Place the section immediately after `## Deletion Candidates` if present, otherwise immediately after `## Notes` if present, otherwise at the end of the file. Use plain bullets without checkboxes and keep the heading text stable:

```markdown
## Deferred Findings

- should-fix — `{file:line or path}` — {description}
- scope — `{file:line or path}` — {description}
```

On an initial pass, replace the section. On a re-review, update it in place by adding new entries and removing entries resolved by the rework. Keep unresolved entries without duplicates. Remove the section when empty. Nice-to-have findings stay in the result only. Sequencer downgrades use this same section contract.
