---
name: _generation
description: "Plan Generation Procedure — co-generates requirements, tasks, and acceptance criteria at apply entry for fab-continue, fab-ff, and fab-fff."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Plan Generation

## Contents

- Plan Generation Procedure

---

## Plan Generation Procedure

At apply entry, generate requirements, tasks, and acceptance in one pass before implementation. Keep existing IDs stable.

**Forward-plan traceability contract** (steps 4–6): every requirement-derived work item uses these two formats; non-requirement acceptance categories are exempt.

| Entry | Required format |
|-------|-----------------|
| Task | `- [ ] T{NNN} [{markers}] {description with exact file paths} <!-- R# -->` |
| Acceptance | `- [ ] A-{NNN} R#: {declarative outcome}` |

1. Read the template from `$(fab kit-path)/templates/plan.md`
2. Fill in metadata fields:
   - `{CHANGE_NAME}`: From the intake (the human-readable name)
   - `{YYMMDD-XXXX-slug}`: The change folder name
   - Keep the `Intake` link pointing at `intake.md`
3. **Generate `## Requirements` from the intake-derived design**:
   - For each domain/topic affected by this change, create a `### {Domain}: {Topic}` section with
     RFC 2119 requirement statements (MUST, SHALL, SHOULD, MAY), each with a stable `R#` ID and at
     least one GIVEN/WHEN/THEN scenario.
   - Include a `### Non-Goals` subsection (optional) for meaningful scope exclusions; a
     `### Design Decisions` subsection (optional) for architectural choices — each entry in the
     four-field shape from the Design Decisions section of `$(fab kit-path)/templates/memory.md`.
     Include `### Deprecated Requirements` when removing requirements.
   - Resolve under-specified requirements in apply as graded SRAD assumptions (Certain, Confident,
     or Tentative) in `## Assumptions`. Omit intake-only `[NEEDS CLARIFICATION]` markers and continue
     the apply stage.
4. **Walk the `## Requirements` just generated.** For each requirement, emit a Task and Acceptance paired by the same logical work item under the traceability contract above:
   - The Task entry goes under `## Tasks` and describes *what to implement, in which file*
   - The Acceptance entry goes under `## Acceptance` and describes *what must be true for
     review to pass* (a declarative outcome, not a step)
5. **Tasks subsection** (`## Tasks`):
   - Group by phase in execution order. See `fab-continue.md` § Task Execution (main sub-step).
     - **Phase 1: Setup** — scaffolding, dependencies, configuration
     - **Phase 2: Core Implementation** — primary functionality, ordered by dependency
     - **Phase 3: Integration & Edge Cases** — wiring, error states, validation
     - **Phase 4: Polish** — documentation, cleanup (only if warranted)
   - IDs are sequential, three-digit: T001, T002, ...
   - Mark parallelizable tasks with `[P]`
   - Each task should be completable in one focused session
   - Include an `## Execution Order` section after `## Tasks` only for non-obvious
     dependencies between tasks; omit when ordering is self-evident
6. **Acceptance subsection** (`## Acceptance`):
   - Populate items derived from:
     - `## Requirements` — every requirement gets at least one item under **Functional Completeness**
     - Changed requirements → **Behavioral Correctness** items
     - Deprecated requirements → **Removal Verification** items
     - Key scenarios from `## Requirements` → **Scenario Coverage** items
     - Edge cases identified in `## Requirements` → **Edge Cases & Error Handling** items
     - **Code Quality** always checks pattern consistency and unnecessary duplication. When
       `fab/project/code-quality.md` exists, add one item per applicable rule in `## Principles`
       and `## Anti-Patterns`.
     - Security-relevant changes → **Security** items (only if applicable)
     - Additional categories from `fab/project/config.yaml` `checklist.extra_categories` (if
       any)
   - **Requirement-derived categories** (Functional Completeness, Behavioral Correctness,
     Removal Verification, Scenario Coverage, Edge Cases & Error Handling, Security) use the
     traceability contract above
   - **Non-requirement-derived categories** (Code Quality, `checklist.extra_categories`) carry
     no R# reference. Use `- [ ] A-{NNN}: {declarative outcome}` or an optional label before the
     colon, as in `A-007 Pattern consistency: ...`.
   - IDs are sequential, three-digit, zero-padded: A-001, A-002, ...
7. **Assumptions section** (`## Assumptions`): persist every graded decision from steps 3–6 exactly per `_srad.md` § Assumptions Summary Block's plan-artifact rules.
8. **Emit every item unchecked.** Write each `## Tasks` and `## Acceptance` item as `- [ ]`, with
   no verification, completion, or evidence annotation. Generation runs before any implementation,
   so nothing is done or verified yet. Apply checks a task only after implementing and testing it,
   and review checks an acceptance item only after verifying it. Task execution skips checked
   tasks, so a pre-checked plan silently bypasses implementation and review.
9. Write the completed plan to `fab/changes/{name}/plan.md`, then confirm it contains no checked
   items: `grep -c '^- \[x\]' fab/changes/{name}/plan.md` MUST print `0`. If it prints anything
   else, rewrite those lines unchecked and strip their annotations before continuing. `fab status refresh` recomputes
   `.status.yaml` `plan.generated`, `plan.task_count`, `plan.acceptance_count`, and
   `plan.acceptance_completed`, self-healed at the next `advance`/`finish`/`preflight`; no
   manual `fab status set-acceptance` calls are required at generation time. Skills that wish
   to assert the counts explicitly MAY call `fab status set-acceptance <change> <field> <value>`
   (valid fields: `generated`, `task_count`, `acceptance_count`, `acceptance_completed`).
