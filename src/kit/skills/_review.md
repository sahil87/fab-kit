---
name: _review
description: "Review behavior — a single review sub-agent whose prompt carries both checklists: the plan-conformance steps (requirements/tasks/acceptance validation) and the holistic-diff focus areas, which the worker judges itself with full repo access. A `mode` parameter (full | diff-only) selects whether the plan-conformance steps are included (full) or omitted (diff-only, used by fab-adopt)."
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
> and the shape of its findings.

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

---

## Preconditions

- `plan.md` MUST exist with both `## Tasks` and `## Acceptance` sections populated. If `## Acceptance` is missing, STOP with "plan.md missing Acceptance section."
- All tasks under `## Tasks` MUST be `[x]`. If not: STOP with "{N} of {total} tasks are incomplete."

---

## Review Agent Dispatch

The dispatched worker IS the single review agent: it reads this file, runs the applicable merged checklists inline with full repository access, and returns one unified findings list. There is no nested/parallel dispatch or findings-merge step. Sequencer dispatch lives in `fab-continue.md` Normal Flow and `_pipeline.md` Step 2.

A continued reviewer re-runs this whole procedure on the current diff. See `_preamble.md` § Worker Continuation for the prompt rules.

**Framing** (present in this file, which the worker reads): *"conformance to plan.md is necessary but not sufficient; also judge the diff on its own merits against the repo."* There is **no read-prohibition** and **no phase-ordering** on `plan.md` — the worker MAY read anything in any order (`plan.md` rides in the review diff regardless, so an ordering instruction would be flaky).

**Context the worker operates on**:
- Standard subagent context files (per `_preamble.md` § Standard Subagent Context)
- In every review attempt, compute the diff and changed-file list from the merge base to the **current worktree**. This includes committed, staged, and unstaged changes. The merge base is taken against the branch returned by `fab resolve --base-branch` (see `_cli-fab.md` § fab resolve). The sequencer supplies the change's `{id}`.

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

  If preparing the diff exits non-zero, return `status: failure` with the error from stderr as the reason and no verdict (sequencer handling: `_preamble.md` § Dispatch-Prompt Obligations, obligation 1).

  In `diff-only` mode, exclude untracked files under the change's own `fab/changes/{name}/` folder, which holds artifacts reconstructed from the diff. Apply the expected-area check in `git-pr.md` Step 3a item 1 to the remaining untracked paths before opening any of their contents. Add in-area files to the changed-file list. Check each in-area path for a symlink (`test -L`) before opening it. For a symlink, review only the target path text from `readlink`, which is what Git records. Leave the target unopened whether it is inside or outside the expected write areas or missing. Inspect the contents of other in-area files directly. Leave out-of-area files unopened and report their paths together in one finding because the boundary commit stops on them.
- Full tool access (Read, Edit, Write, Bash, per `_preamble.md` § Standard Subagent Context) — the worker MAY read any file in the repo, and MAY modify `plan.md` (marking acceptance checkmarks in the Plan-Conformance Steps below)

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

   Parsimony findings feed the single unified findings list (see Findings & Verdict).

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

---

## Findings & Verdict

Return one unified prioritized findings set with a **three-tier priority scheme**, consolidating plan-conformance, holistic-diff, and parsimony findings:

- **Must-fix**: Requirements mismatches (vs. `plan.md` `## Requirements`), failing tests, acceptance violations, interface violations, regressions, or structural issues that must be resolved before ship
- **Should-fix**: Code quality issues, pattern inconsistencies, missing cross-references — addressed when clear and low-effort
- **Nice-to-have**: Style suggestions, minor improvements, optional refactors

Each finding includes: severity tier, description, and file:line reference where applicable.

**Pass/fail rule** (deterministic — no agent discretion; owned by the sequencer, restated here for the contract):

- If **any must-fix** finding exists → review **fails**
- **No must-fix findings (including zero findings) → review passes.** should-fix and nice-to-have findings are reported but never block.

Zero findings passes — so an empty `diff-only` result (the worker judged the diff and found nothing worth reporting) **passes** best-effort (adoption must not hard-block on a clean holistic read).

The findings set is returned to the sequencer for verdict and rework decisions.

> **Note**: The rework loop (bounded retry, escalation rule, pass/fail state transitions) is defined
> in the sequencer (`fab-continue.md` Verdict section for manual rework; `_pipeline.md`
> § Auto-Rework Loop for `/fab-ff`/`/fab-fff`), not in this file. This file defines only the
> review procedure and the findings shape.
