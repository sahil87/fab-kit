---
name: _generation
description: "Plan Generation Procedure — co-generates requirements, tasks, and acceptance criteria at apply entry for fab-continue, fab-ff, and fab-fff."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Plan Generation

> | Procedure | Consumers | Entry | Source posture |
> |-----------|-----------|-------|----------------|
> | Plan Generation | `/fab-continue`, `/fab-ff`, `/fab-fff` | Apply entry | Forward intake |
>
> **Orchestration** (stage guards, question handling, design decisions, resumability)
> remains in each skill's own file. This partial covers the mechanics of producing `plan.md`.

## Contents

- Plan Generation Procedure

---

## Plan Generation Procedure

> Generates requirements, tasks, and acceptance criteria in a single walk. The procedure derives
> `## Requirements` from the intake, then — in the same pass — emits an imperative Task entry and a
> declarative Acceptance entry per requirement. **One skill call, one context window** co-generating
> all three sections is the strongest alignment guarantee: the same agent that writes a requirement
> immediately consumes it. No mid-change ID rewrites: newly generated plans use `R#` for requirements,
> `T{NNN}` for tasks, and `A-{NNN}` for acceptance items.

> **Invocation**: Run at apply entry before any task. Canonical flow: `intake.md → plan.md → code`.

**Forward-plan traceability contract** (steps 4–6): every requirement-derived work item uses these two formats; non-requirement acceptance categories are exempt.

| Entry | Required format |
|-------|-----------------|
| Task | `- [ ] T{NNN} [{markers}] {description with file paths} <!-- R# -->` |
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
     **four-field shape** (**Decision** / **Why** / **Rejected** / *Introduced by*) matching the
     memory `## Design Decisions` entry shape (FKF §3.3), so hydrate's pattern capture can lift a
     plan DD entry into memory DD without reshaping; and a `### Deprecated Requirements` subsection
     if the change removes existing requirements.
   - **No `[NEEDS CLARIFICATION]` markers.** Those are an intake-only construct (a human still needs
     to decide). An under-specified requirement encountered here is resolved inline as a graded SRAD
     assumption (Certain/Confident/Tentative) recorded in the plan's `## Assumptions` section — not
     as a marker. (Apply does not *clarify*; it *decides and records*.)
4. **Walk the `## Requirements` just generated.** For each requirement, emit a Task and Acceptance paired by the same logical work item under the traceability contract above:
   - The Task entry goes under `## Tasks` and describes *what to implement, in which file*
   - The Acceptance entry goes under `## Acceptance` and describes *what must be true for
     review to pass* (a declarative outcome, not a step)
   - The `R# → T# → test → A#` chain lets apply↔review localize a failure to its requirement.
5. **Tasks subsection** (`## Tasks`):
   - Group by phase. Phases execute sequentially; within a phase, `[P]`-marked tasks may run
     in parallel:
     - **Phase 1: Setup** — scaffolding, dependencies, configuration
     - **Phase 2: Core Implementation** — primary functionality, ordered by dependency
     - **Phase 3: Integration & Edge Cases** — wiring, error states, validation
     - **Phase 4: Polish** — documentation, cleanup (only if warranted)
   - IDs are sequential, three-digit: T001, T002, ...
   - Mark parallelizable tasks with `[P]`
   - Include exact file paths in descriptions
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
     - `fab/project/code-quality.md` → **Code Quality** items. If
       `fab/project/code-quality.md` exists: one item per relevant principle from
       `## Principles`, one per relevant anti-pattern from `## Anti-Patterns` that applies to
       the change's scope, plus the two baseline items. If no `fab/project/code-quality.md`:
       include the two baseline items only (pattern consistency, no unnecessary duplication)
     - Security-relevant changes → **Security** items (only if applicable)
     - Additional categories from `fab/project/config.yaml` `checklist.extra_categories` (if
       any)
   - **Requirement-derived categories** (Functional Completeness, Behavioral Correctness,
     Removal Verification, Scenario Coverage, Edge Cases & Error Handling, Security) use the
     traceability contract above
   - **Non-requirement-derived categories** (Code Quality, `checklist.extra_categories`) carry
     no R# reference: `- [ ] A-{NNN}: {declarative outcome}` (an optional label may precede the
     colon, e.g. `A-007 Pattern consistency: ...`) — these accept project-wide standards, not a
     specific requirement
   - IDs are sequential, three-digit, zero-padded: A-001, A-002, ...
7. **Assumptions section** (`## Assumptions`): persist every graded decision from steps 3–6 exactly per `_srad.md` § Assumptions Summary Block's plan-artifact rules.
8. Write the completed plan to `fab/changes/{name}/plan.md`. `fab status refresh` recomputes
   `.status.yaml` `plan.generated`, `plan.task_count`, `plan.acceptance_count`, and
   `plan.acceptance_completed`, self-healed at the next `advance`/`finish`/`preflight`; no
   manual `fab status set-acceptance` calls are required at generation time. Skills that wish
   to assert the counts explicitly MAY call `fab status set-acceptance <change> <field> <value>`
   (valid fields: `generated`, `task_count`, `acceptance_count`, `acceptance_completed`).
