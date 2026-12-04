# Intake: Review Loop Convergence Limits

**Change**: 261204-jtvt-review-loop-convergence-limits
**Created**: 2026-12-04

## Origin

> /fab-new jtvt

Backlog item `[jtvt]` (fab/backlog.md, filed 2026-12-04), quoted in full:

> Review loop does not converge on larger changes: add convergence limits to the auto-rework loop (`_pipeline.md` § Auto-Rework Loop, `_review.md`). Evidence from gig, 2026-12-03/04: change 4z12 (interactive role menu) took 9 review entries across two 3-cycle budgets, nmel 7 and o64m 7, while the other 13 changes took 1 to 4. In 4z12 every fresh full review found 3 to 5 new must-fix items (7, 3, 3, 5, then 5, 4, 4, 5 after a rebuild) while acceptance met rose 15 to 23; the unmet count never fell below 3. Acceptance items grew only 22 to 27, each time the plan was revised, and the loop failed just as often while the count was flat, so a cap on the count alone would not have stopped it. Drivers: (1) every cycle gets a fresh, full, adversarial review with a zero-must-fix gate and no severity floor, so constructed inputs outside any stated scenario (U+FFFD typed into a filter, a FIFO in place of a settings file, 64-character names at the minimum width) block the change; (2) about a third of the findings were in code the previous rework had just added; (3) the escalation rule (no third fix-code in a row) pushes "revise plan", which in practice adds requirements and widens what the next reviewer checks. Candidate limits: (a) after the first full review, re-reviews are delta reviews: confirm each prior finding is fixed and review only the rework diff for regressions; (b) a must-fix must cite a requirement or acceptance item as written, or be data loss, an unintended launch or a terminal left broken; other findings are should-fix and go to the backlog through `idea` instead of into rework; (c) rework may not add requirements or acceptance items unless the user directs it, and any that are added get counted and surfaced; (d) stop early when the must-fix count has not fallen across two cycles, reporting the trend. A project-level stopgap exists today in `fab/project/code-review.md` (Severity Definitions, Project-Specific Review Rules).

Interaction was conversational (`/fab-new` interactive SRAD). Decisions the user made:

- **(a) Delta re-review — adopted.**
- **(b) Must-fix severity floor — adopted** after the agent explained it (a finding blocks only if it quotes the `R#`/`A-###` it violates, or falls in an always-serious class).
- **(c) Scope growth — adopted in a reshaped form, proposed by the user**: *"even if scope has to be increased - it should be in the purview of the main agent - not the review agent. The review agent can suggest scope increase, but not do it."* The agent agreed and added one refinement (see What Changes § 4): the main agent may grow the plan autonomously only toward the intake, never past it. That refinement is the agent's, not the user's, and is flagged for confirmation below (row 7).
- **(d) Stall early-stop — rejected.** The user declined it; at `Max cycles: 3` it saves at most one cycle.
- **Non-blocking findings sink — a `plan.md` section**, chosen over the backlog item's `idea` proposal and over report-only.
- **Configurability — hard-coded.** No new `fab/project/code-review.md` knobs; only `Max cycles` stays configurable.

## Why

**The problem.** `/fab-ff` and `/fab-fff` run review → rework → re-review until a review comes back with zero must-fix findings or `{max_cycles}` rework cycles are spent. On larger changes in gig the loop did not converge. Change 4z12 took 9 review entries across two 3-cycle budgets, and every review found 3 to 5 new must-fix items. The run did not stall because the work stopped getting better: acceptance met rose from 15 to 23. It stalled because every re-review moved the target.

Three mechanisms in the current kit cause that:

1. **Every re-review is a full, adversarial review.** `_preamble.md` § Worker Continuation (Review bullet) says a continued reviewer must "Review the **current state in full** by running every applicable `_review.md` check" and "Return the **complete** findings set". A full re-review of a large diff always finds something new, and about a third of 4z12's findings were in code the previous rework had just added.
2. **No severity floor.** `_review.md` § Findings & Verdict defines must-fix broadly ("Requirements mismatches …, failing tests, acceptance violations, interface violations, regressions, or structural issues"), and one must-fix fails review. The reviewer decides what counts. So edge cases that no requirement or scenario mentions block the change: U+FFFD typed into a filter, a FIFO in place of a settings file, 64-character names at the minimum terminal width.
3. **The escalation rule pushes scope growth.** `_pipeline.md` § Auto-Rework Loop forbids a third "Fix code" in a row and forces "Revise plan" or "Revise requirements". In practice that adds requirements and acceptance items (4z12 went from 22 to 27), and each one gives the next reviewer more to check. Reviewer findings like "missing functionality" route straight into revising the plan. In effect the reviewer sets the scope.

**If we don't fix it**, large changes burn their whole rework budget and park at `review: failed`. The user then has to rework by hand or re-run, which defeats the unattended post-intake pipeline the constitution promises ("everything after intake through `ship` … runs unattended unless review-rework exhausts"). The backlog item notes that a cap on the acceptance-item count alone would not have helped: the loop failed just as often while the count was flat.

**Why this approach.** The three adopted limits each target one mechanism: delta re-review targets (1), the severity floor targets (2), and moving scope decisions to the main agent targets (3). The stall early-stop (d) was rejected because it treats the symptom (it cuts the budget short) and saves at most one cycle. Hard-coding the limits (like the existing escalation threshold) avoids new config parsing. A project-level stopgap already exists in gig's own `fab/project/code-review.md`; this change makes the behavior kit-wide.

## What Changes

All changes are skill prose under `src/kit/` (plus the scaffold and this repo's project file). No Go code, no `.status.yaml` fields, no new config knobs, and no migration (no user data is restructured).

### 1. Delta re-review (`_review.md`, `_preamble.md` § Worker Continuation, `_pipeline.md` § Auto-Rework Loop item 4)

The **first** review of a run stays a full review exactly as today (plan-conformance steps in `full` mode plus the holistic-diff focus areas). Every **re-review inside the auto-rework loop** becomes a **delta review**:

1. **Prior-finding confirmation.** For each must-fix finding from the previous review, confirm it is resolved at the cited location (or explain why it is not). An unresolved prior must-fix stays must-fix.
2. **Rework-diff review.** Review only the **rework diff**: the changes made since the previous review saw the tree. Look for regressions and new defects in the new or changed code. Code the rework did not touch is out of scope, and a delta re-review MUST NOT raise new findings against it.
3. **Objective checks still run in full.** Run the affected tests (scoped as today). Re-mark `## Acceptance` items whose code or tests the rework diff touched. Items untouched by the rework keep their previous marks.
4. **Return** a complete findings set for the *current state*: unresolved prior findings plus new delta findings, with the verdict rule unchanged (any must-fix → fail).

**Rework-diff mechanism (proposed; plan may refine).** The sequencer captures a tree snapshot of the worktree each time it dispatches or continues a review, without touching the real index or the stash stack:

```bash
tmp_index=$(mktemp)
GIT_INDEX_FILE="$tmp_index" git read-tree HEAD
GIT_INDEX_FILE="$tmp_index" git add -A          # tracked + untracked, honours .gitignore
snap=$(GIT_INDEX_FILE="$tmp_index" git write-tree)
rm -f "$tmp_index"
```

The re-review prompt carries the previous snapshot OID and the current one, and the rework diff is `git diff <prev-snap> <cur-snap>` (plus `--name-only`). Snapshots live only in the sequencer's context, like the rework budget, with no disk state. The loose tree objects are harmless and get garbage-collected.

**Both continuation arms and the fresh fallback** run the delta review. A continued reviewer (native `review-{id}` handle or pane `fab dispatch deliver … review`) already has the prior findings in context. A fresh fallback worker gets the prior findings set and both snapshot OIDs in its prompt. So `_preamble.md` § Worker Continuation's Review bullet is rewritten from "review the current state in full … return the complete findings set" to the delta procedure above. The memory Design Decision "Worker Continuation Has a Mandatory Fresh Fallback" currently justifies full re-review with "A continued reviewer can anchor on an earlier verdict, so it runs a full review of the current state". That rationale must be rewritten: delta review checks the earlier verdict deliberately rather than guarding against anchoring on it.

**`/fab-adopt`** consumes the same loop in `diff-only` mode. Its re-reviews become delta re-reviews of the holistic-diff areas on the rework diff, for consistency.

**Manual `/fab-continue` review** (Path A, user-driven rework) is unchanged: it dispatches a fresh full review. Delta review applies only inside the autonomous loop.

`_review.md` § Review Mode gains the re-review variant. It is orthogonal to `mode` (`full` | `diff-only`), which keeps selecting whether plan-conformance steps are included. The plan picks the exact naming, e.g. a `pass: initial | re-review` parameter.

### 2. Must-fix severity floor (`_review.md` § Findings & Verdict, Plan-Conformance step 6)

A finding may be classified **must-fix** only when it states a **basis** from this closed list:

| Basis | What the finding must carry |
|-------|-----------------------------|
| Requirement / acceptance violation | The `R#` or `A-###` ID **and a quote** of the requirement or acceptance text as written in `plan.md`, plus how the code violates it |
| Failing test | The failing test name and command (existing tests or tests the change adds) |
| Project rule | A rule in `fab/project/code-review.md` § Project-Specific Review Rules that declares itself must-fix, cited by its bolded name |
| Parsimony must-fix category | `zero-call-sites` or `duplicated-logic` from the Parsimony Pass table (these keep their must-fix severity) |
| Always-serious class | Data loss or corruption; a security exposure; a crash, hang, or broken state (e.g. a terminal left unusable, an unintended process launch) on a path the change touches |

Any other finding, however correct, is **should-fix**: it is reported but never blocks. That covers constructed edge inputs outside every stated scenario, robustness hardening, and "a better design would be…". The reviewer applies the floor itself. The **sequencer re-checks it deterministically**: a must-fix finding returned without a basis is downgraded to should-fix before the verdict is taken. Example finding shapes:

```yaml
must_fix:
  - "basis: A-014 'Filter input accepts any printable character and narrows the list' — src/menu/filter.go:88 drops multi-byte runes, so 'é' narrows nothing"
  - "basis: always-serious (crash) — src/menu/render.go:41 indexes names[0] with an empty preset list → panic on first launch"
should_fix:
  - "src/settings/load.go:23 — a FIFO at the settings path blocks the read forever (no stated scenario covers non-regular files)"
```

This floor is kit-fixed (hard-coded). A project's `## Severity Definitions` in `code-review.md` still classifies findings *within* the floor. It cannot widen must-fix beyond the floor, but a project adds must-fix classes through `## Project-Specific Review Rules` (the "Project rule" basis). The floor applies to **every** review (manual `/fab-continue`, `/fab-ff`, `/fab-fff`, `/fab-adopt`), since it lives in `_review.md`.

Update the scaffold `src/kit/scaffold/fab/project/code-review.md` `## Severity Definitions` text to describe must-fix in floor terms. Update this repo's `fab/project/code-review.md` the same way (its Project-Specific Review Rules are already phrased as must-fix rules and become valid "Project rule" bases).

### 3. Non-blocking findings recorded in `plan.md` (`_review.md`, sequencer)

Should-fix findings (including must-fix items downgraded by the floor) and scope suggestions (§ 4) that rework does not address are recorded in a new top-level `plan.md` section:

```markdown
## Deferred Findings

- should-fix — `src/settings/load.go:23` — a FIFO at the settings path blocks the read forever (no stated scenario covers non-regular files)
- scope — `src/menu/filter.go` — normalise U+FFFD in filter input (no requirement covers invalid UTF-8)
```

Rules:

- Plain `- ` bullets, **no checkboxes**. `fab status refresh` counts checkboxes, and this section must not perturb `plan.task_count` or the acceptance counts. The plan must verify which sections the Go parser scans.
- The reviewer owns the section, the same way it owns `## Deletion Candidates`. A full review **replaces** it. A delta re-review **updates it in place**: it adds new non-blocking findings and removes entries the rework resolved. Placement is immediately below `## Deletion Candidates` when present, otherwise below `## Notes` (or at end of file). The heading text is a stable contract.
- Omitted entirely when there are no deferred findings (not written as "None").
- Nice-to-have findings stay output-only and are not recorded.
- Nothing is filed to the `idea` backlog. The user chose the `plan.md` section over the backlog item's `idea` proposal. The section rides in the PR diff.

### 4. Scope decisions belong to the main agent (`_review.md`, `_pipeline.md` § Auto-Rework Loop decision heuristics + escalation rule)

**The reviewer suggests scope; it never adds scope.**

- The review worker MUST NOT add or edit `## Requirements`, `## Tasks`, or `## Acceptance` items in `plan.md`. Its only plan writes stay acceptance checkmarks, `## Deletion Candidates`, and `## Deferred Findings`.
- A finding whose fix would need a **new** requirement or acceptance item (missing functionality no `R#`/`A-###` covers, an uncovered scenario) is a **scope suggestion**. It is a distinct, non-blocking finding kind, and under the floor in § 2 it cannot be must-fix unless it falls in the always-serious class.

**The main agent (the sequencer) decides scope.** At the triage step of each cycle (§ Auto-Rework Loop item 2), and at review pass, the sequencer considers each scope suggestion:

- **Accept**: add the requirement, tasks, and acceptance items to `plan.md`. This is allowed only when the intake's What Changes already covers the behavior, meaning the plan under-captured the intake. <!-- assumed: intake-bounded scope growth — agent refinement of the user's "main agent decides" rule; growth past the intake needs the user -->
- **Defer**: otherwise, record it in `## Deferred Findings` as `scope — …`.
- Every accepted addition is **counted and surfaced**. Each cycle line in the loop's output (and the Stop summary) states the `R#`/`A-###` items added, e.g. `Cycle 2: Revise plan — added R9, A-031, A-032 (intake § 3 covers filter normalisation)`. The final pipeline output carries the total.

**Decision heuristics and escalation rule.** The "Revise plan" and "Revise requirements" paths stay available to the sequencer, but they may restructure or correct *existing* items freely and may *add* items only under the Accept rule above. The escalation rule (no third consecutive "Fix code") is kept. When the only escalation route left would grow scope past the intake, the sequencer **stops** with the Stop summary and names the scope question for the user instead of revising. <!-- assumed: escalation keeps its 2-fix-code threshold but may not force scope growth past the intake; plan may refine the stop wording -->

### 5. Explicit non-goals

- **No stall early-stop** (candidate (d), rejected by the user). The loop still runs up to `{max_cycles}`.
- **No new config knobs.** Only `Max cycles` stays configurable. The floor, the delta procedure, and the scope rule are hard-coded.
- **No change to the cycle-count invariant or the per-cycle `fail`/`reset`/`finish apply` choreography** in `_pipeline.md`. `stage_metrics.review.iterations` keeps counting exactly as today.
- **No Go changes**, no `.status.yaml` schema change, no migration.
- **No `idea` integration.**

## Affected Memory

- `pipeline/execution-skills`: (modify) Auto-Rework Loop: delta re-review after the first full review; reviewer suggests and the sequencer decides scope (intake-bounded accept, counted and surfaced); escalation that would grow scope past the intake stops instead. Review findings: severity floor with closed must-fix basis list and sequencer downgrade; `## Deferred Findings` plan section. Rewrite the "Worker Continuation Has a Mandatory Fresh Fallback" Design Decision's full-re-review rationale. Add Design Decisions for the floor and for delta review, recording rejected (d) and the rejected `idea` sink.
- `_shared/configuration`: (modify) `code-review.md` § Severity Definitions now classifies *within* the kit-fixed must-fix floor (it no longer simply "overrides the hardcoded defaults"); Project-Specific Review Rules are the route to add must-fix classes.
- `pipeline/schemas`: (modify) only if it documents `plan.md`'s section contracts (e.g. `## Deletion Candidates`). If so, add `## Deferred Findings` and its no-checkbox rule.

## Impact

- **Kit skills (`src/kit/skills/`)**: `_review.md` (Review Mode re-review variant, severity floor, finding basis, scope-suggestion kind, `## Deferred Findings`, reviewer plan-write restriction); `_pipeline.md` § Auto-Rework Loop (snapshot capture, item 2 triage incl. scope decisions, item 4 delta re-review prompt, decision heuristics, escalation rule, cycle-summary format, Stop summary); `_preamble.md` § Worker Continuation (Review bullet rewritten for delta review; fresh-fallback prompt carries prior findings + snapshot OIDs); `fab-continue.md` (Review Behavior / verdict: floor downgrade on the manual path; confirm the manual path stays full review); `fab-adopt.md` (loop consumption in `diff-only` mode); `fab-ff.md` / `fab-fff.md` (twin sweep for restated loop or summary prose).
- **Scaffold**: `src/kit/scaffold/fab/project/code-review.md` § Severity Definitions (and its Rework Budget escalation line if it restates the forced revise).
- **This repo's project file**: `fab/project/code-review.md` § Severity Definitions and § Rework Budget escalation line.
- **Docs**: `docs/memory/` files above. `docs/specs/` (`skills.md`, `glossary.md`, `user-flow.md`, `harness-adapters.md`) mention the rework loop. They are human-curated (Constitution VI), so check them for now-false claims and flag them rather than rewriting design intent.
- **Sibling sweep** (code-quality.md): grep for "current state in full", "complete findings set", "Must-fix items are always addressed", "escalate to \"Revise plan\"", and the must-fix definition across `src/kit/` and `docs/memory/`.
- **Constitution V**: no deployed file may cite fab-kit-only docs. The rules are restated in the skills.
- **Go**: none expected. Verify that the plan parser behind `fab status refresh` ignores un-checkboxed bullets in a new top-level section.

## Open Questions

- Exact naming of the re-review variant in `_review.md` (`pass: initial | re-review` vs. a third `mode` value). Recommendation: a separate parameter, keeping `mode` about plan-conformance.
- Whether the sequencer's floor re-check should also run on the manual `/fab-continue` path. Recommendation: yes; the floor is review-wide.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Adopt (a) delta re-review inside the auto-rework loop; first review stays full | Discussed — user selected (a) | S:95 R:75 A:90 D:90 |
| 2 | Certain | Adopt (b) must-fix severity floor | Discussed — user chose "Yes, adopt (b)" after explanation | S:95 R:75 A:90 D:90 |
| 3 | Certain | Reject (d) stall early-stop | Discussed — user chose "No" | S:95 R:85 A:95 D:95 |
| 4 | Certain | Non-blocking findings go to a `plan.md` section, not `idea` | Discussed — user chose "plan.md section" | S:90 R:80 A:90 D:85 |
| 5 | Certain | New limits hard-coded; only `Max cycles` configurable | Discussed — user chose "Hard-coded" | S:95 R:80 A:95 D:95 |
| 6 | Confident | Reviewer suggests scope, never adds it; the sequencer (main agent) decides | Discussed — user's own reshaping of (c): "review agent can suggest scope increase, but not do it" | S:85 R:70 A:80 D:70 |
| 7 | Confident | Sequencer may accept scope autonomously only when the intake already covers it; growth past the intake stops and asks the user | Agent's refinement of the user's rule, offered in reply; not yet confirmed | S:45 R:65 A:55 D:45 |
| 8 | Confident | Floor basis list: R#/A-### quoted, failing test, project must-fix rule, parsimony must-fix categories, always-serious class (data loss, security, crash/hang/broken state) | Generalises the backlog's gig-specific classes (unintended launch, broken terminal) and keeps today's objective must-fix sources | S:70 R:75 A:70 D:60 |
| 9 | Confident | Sequencer deterministically downgrades a basis-less must-fix to should-fix | A reviewer-only floor is advisory; the sequencer already owns the verdict rule | S:65 R:85 A:75 D:70 |
| 10 | Confident | Floor applies to every review (manual too); delta review only inside the autonomous loop | Floor lives in `_review.md` and is review-wide; manual Path A is user-driven so convergence pressure doesn't apply | S:60 R:80 A:70 D:65 |
| 11 | Confident | Rework diff via temp-index tree snapshots (`GIT_INDEX_FILE` + `add -A` + `write-tree`), held in sequencer context | Avoids the shared stash stack and real index, and captures untracked files; plan may choose another mechanism | S:40 R:85 A:60 D:50 |
| 12 | Confident | `## Deferred Findings` is reviewer-owned like `## Deletion Candidates`: full review replaces it, delta updates it in place, plain bullets with no checkboxes | Mirrors an existing reviewer-owned section contract; no checkboxes keeps refresh counters stable | S:55 R:85 A:75 D:65 |
| 13 | Confident | Escalation rule's 2-fix-code threshold kept; it may not force scope growth past the intake | Keeps the existing hard rule while removing driver (3); the user didn't ask to drop it | S:55 R:75 A:65 D:60 |
| 14 | Confident | `/fab-adopt`'s loop re-reviews also become delta (diff-only areas on the rework diff) | It consumes the same loop; consistency | S:50 R:85 A:75 D:70 |
| 15 | Confident | Skill-prose only: no Go, no `.status.yaml`, no migration; cycle-count invariant untouched | All three limits live in sequencer/reviewer behavior; no user data is restructured | S:70 R:80 A:85 D:80 |

15 assumptions (5 certain, 10 confident, 0 tentative, 0 unresolved).
