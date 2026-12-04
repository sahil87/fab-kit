# Plan: Dispatch Helper Extraction

**Change**: 261204-1tz5-dispatch-helper-extraction
**Intake**: `intake.md`

> Source plan (binding Decisions + Rules): `/home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md` § L1.
> Edit `src/kit/skills/` only — never `.agents/skills/` or `.claude/skills/`. Line numbers below are
> HEAD (`fe5967ea`) refs; re-verify before editing. Prose moves; no behaviour change (plan Rule 6):
> when unsure whether a sentence is load-bearing, keep it and list it under `## Notes` → "PR body
> notes".

## Requirements

### Kit: `_dispatch` helper

#### R1: New `_dispatch` helper carries the moved dispatch machinery
`src/kit/skills/_dispatch.md` MUST exist with partial frontmatter (`name: _dispatch`, a one-line
`description`, `user-invocable: false`, `disable-model-invocation: true`, `metadata: internal: true`),
a header blockquote naming its consumers (`/fab-ff`, `/fab-fff`, `/fab-adopt` via `helpers:`;
post-intake `/fab-continue` via in-body read), and a `## Contents` list. It MUST carry, moved from
`_preamble.md` with headings unchanged except where R3/R4 restructure: § Subagent Dispatch (Driver
Skills) (`_preamble.md:266-278`), § Standard Subagent Context (`:280-295`), § Per-Stage Model
Resolution (`:297-322`), § Worker Continuation incl. #### Pane-arm continuation (`:324-359`),
§ CLI-Adapter Dispatch (`:361-447`), #### The pane readiness gate (`:449-476`), § Dispatch-Prompt
Obligations incl. block-contract carve-out and self-managing stages (`:478-545`), and the rk command
reference / escalation content of § HexoKit (rk) Reference (`:184-186`). Section heading text is
kept so pointer retargeting changes only the file name.

- **GIVEN** a driver reads `.agents/skills/_dispatch/SKILL.md`
- **WHEN** it looks for `§ Worker Continuation`, `§ CLI-Adapter Dispatch`, `§ Dispatch-Prompt Obligations`, `§ Pane-arm continuation`, `§ The pane readiness gate`, `§ Per-Stage Model Resolution`, `§ Standard Subagent Context`
- **THEN** each heading exists in `_dispatch.md` with the same rules it carried in `_preamble.md` (modulo R3/R4 pointer collapses)

#### R2: Preamble keeps only a small dispatch core
`_preamble.md` MUST no longer contain the sections moved by R1. It MUST keep a short
`## Subagent Dispatch (core)` section (target ≈1.5 KB) stating: dispatch sub-skills with the Agent
tool, `subagent_type: "general-purpose"`, never the Skill tool except a terminal hand-off (e.g.
`/fab-proceed` → `/fab-fff`), with a one-clause reason (the Skill tool expands into the caller's
context and loses the sequencer's pipeline); every dispatch prompt instructs the worker to read the
five standard context files (`fab/project/config.yaml`, `fab/project/constitution.md` required —
worker reports an error if missing; `context.md`, `code-quality.md`, `code-review.md` optional), at
every nesting level; run and surface `fab dispatch resolve <role-or-stage> -o yaml`, pass a non-empty
`model_alias` as the Agent tool `model` parameter (omit when empty), and express a non-empty effort as
an imperative prompt line (omit when empty); and a pointer that pipeline-stage dispatch (continuation,
CLI adapter, readiness gate, prompt obligations) is owned by the `_dispatch` helper. The § HexoKit (rk)
Reference section reduces to the detection rule: check `command -v rk >/dev/null 2>&1` before any rk
use and fail silently when absent, plus a one-line pointer to `_cli-external.md` § rk (HexoKit) /
`_dispatch.md` for the rest. The `## Contents` list MUST match the resulting headings.

- **GIVEN** a non-driver skill (e.g. `/fab-status`) loads only `_preamble`
- **WHEN** it reads the preamble
- **THEN** it reads no CLI-adapter, continuation, readiness-gate or prompt-obligation machinery
- **AND** `/fab-proceed`'s prefix-step dispatch (`fab-proceed.md` § Prefix-step dispatch, `_preamble.md` § Subagent Dispatch pointer) still finds everything it needs in the preamble core

#### R3: The per-stage dispatch steps are stated once
`_dispatch.md` MUST own a `## Stage Dispatch Procedure` section stating the per-stage steps once:
(1) `fab dispatch resolve <stage> -o yaml` immediately before dispatch, surfacing at minimum
`result.cli`, `result.model`, `model_alias`, `result.effort`, and `dispatch:` presence (an all-empty
resolution is flagged, not dispatched blind); (2) the existing-record check and stage-progress
re-read (§ CLI-Adapter Dispatch); (3) branch only on `dispatch:` key presence (absent → native
Agent-tool dispatch through the two seams; present → CLI adapter by `dispatch.rung`; never execute
`dispatch.command`); (4) the worker prompt names the `/fab-continue` Behavior section and carries
§ Dispatch-Prompt Obligations; (5) for review, resolve once for the single review worker and include
`change_type` from `.status.yaml` (preflight does not emit it); (6) read the result — the sequencer
owns every transition except for self-managed stages (R4). The copies at `_preamble.md:299-322`
("Immediately before dispatching…", "Every dispatch site MUST surface…", "Every post-intake stage
uses this resolution…") and `:365-372` (branch once) fold into this section or § Per-Stage Model
Resolution without duplication. `_pipeline.md` § Stage Dispatch Procedure (`:96-100`),
`fab-continue.md` Normal Flow Step 1 items 1–4 (`:69-73`) and `fab-fff.md` Step 4's resolve/surface
sentence (`:62`) MUST replace their copies with a pointer to `_dispatch.md` § Stage Dispatch
Procedure, keeping only their local deltas (`_pipeline.md`: "for each fresh apply, review, or
hydrate dispatch, including continuation fallbacks"; `fab-continue.md`: the one-stage-sequencer
framing and its local step 3 if not covered).

- **GIVEN** an operator greps `src/kit/skills` for "surface the resolved YAML"
- **WHEN** the change is applied
- **THEN** the full step list appears only in `_dispatch.md`; other sites point at it

#### R4: One self-managed stage dispatch section (ship/review-pr)
`_dispatch.md` MUST own a `## Self-Managed Stage Dispatch (ship/review-pr)` section: resolve
`ship`/`review-pr` per § Stage Dispatch Procedure (existing-record check on either branch); native →
a `general-purpose` subagent prompted to invoke `/git-pr {name}` / `/git-pr-review {name}` with the
explicit change folder name (never the 4-char id — a 4-char id can collide with PR type words);
present → CLI adapter (`headless` ⇒ `fab dispatch start`; `pane` ⇒ `open` → readiness gate →
`deliver`), blocking `wait`, state handling, and immediate reap at done-read (the "every other stage"
row; never named, never continued); the worker writes `ship-result.yaml` / `review-pr-result.yaml`
and self-manages its own stage's `fab status` start/finish/fail (the carve-out in § Dispatch-Prompt
Obligations); the dispatching site's only-if-still-active guard reconciles. `fab-fff.md` Step 4
(`:60-65`), `fab-continue.md` (`:75` and the ship/review-pr rows `:85-87`) and `fab-adopt.md`'s ship
dispatch (Step 5, `:129` "Run `fab dispatch resolve ship -o yaml` … per `_preamble.md` § Per-Stage
Model Resolution") MUST point at it and keep only their local deltas (which skill, `{name}` binding,
failure handling, guards).

- **GIVEN** `/fab-fff` reaches Step 4
- **WHEN** it dispatches ship
- **THEN** the mechanics it follows are those in `_dispatch.md` § Self-Managed Stage Dispatch, and `fab-fff.md` no longer restates the two-branch text

#### R5: `_cli-fab-pane.md` restatements collapse into pointers
In the moved text, each of these restatements MUST become a pointer at the named `_cli-fab-pane.md`
section **only if that section already states the fact**; otherwise the sentence stays and is listed
in `## Notes` → PR body notes: the descent-ladder mechanics and exact reason strings
(`_preamble.md:372`, `:444` → § fab dispatch resolve); `wait`'s ~2s tick, immediate terminal return,
`running` on bound expiry and timeout exit 0 (`:392` → § wait; keep "blocking `fab dispatch wait …
--timeout 300`, background via notify-on-exit, never a sleep/status poll loop"); pane mode reaches
only `running`/`done`/`orphaned` (`:445` → § status); reap's Go guard behaviour (`:381`, `:402`,
`:408` → § reap; keep the sequencer's reap timing table, shared-pane rule and arm gate); no GC and
reap removes no files (`:410` → § clean / § reap); `restart --pane/--headless` exclusivity, forced
prerequisites and re-resolution errors (`:444` → § restart). Sequencer-side decisions (which state
leads to which action, budgets, escalation, the never-send-keys rule and its pre-delivery carve-out)
stay in `_dispatch.md`.

- **GIVEN** a moved sentence restates a runtime fact
- **WHEN** `_cli-fab-pane.md` states the same fact
- **THEN** `_dispatch.md` points at it instead of restating it
- **AND** when `_cli-fab-pane.md` does not state it, the sentence is kept verbatim

### Kit: helper declarations

#### R6: `_dispatch` joins the closed allow-list and the drivers declare it
`_preamble.md` § Skill Helper Declaration MUST list `_dispatch` among the allowed values, update the
"Not allowed" line (`_cli-rk` content now lives in the preamble core + `_dispatch`/`_cli-external`),
and update the stage-conditional sentence: `/fab-continue` uses in-body reads for `_generation`,
`_review`, `_srad` and `_dispatch`. `fab-ff.md`, `fab-fff.md` and `fab-adopt.md` MUST declare
`_dispatch`. They MUST keep `_review` (deviation from the L1 Brief — see Design Decisions).
`fab-incognito.md` MUST declare `_dispatch` and list it in its partial catalogue, since the
machinery it discusses left the preamble.

- **GIVEN** `/fab-ff` starts
- **WHEN** it loads helpers
- **THEN** it reads `_generation`, `_review`, `_srad`, `_pipeline`, `_dispatch`

#### R7: `/fab-continue` loads `_dispatch` and `_srad` at point of use
`fab-continue.md` MUST drop `_srad` from frontmatter `helpers:` (removing the key, or leaving it
empty, consistent with other skills that declare none). Its "Stage-conditional helpers" blockquote
(`:11`) MUST add: read `.agents/skills/_dispatch/SKILL.md` before any post-intake dispatch (Normal
Flow Step 1 — the sequencer, not the worker); read `.agents/skills/_srad/SKILL.md` only for intake
regeneration (intake-`active` row) and Plan Generation (Apply Behavior entry with no `plan.md`).
The Intake-only sentence that says `_srad.md` is "loaded via `helpers:`" (`:98`) MUST say it is read
in-body. Dispatched workers load nothing extra: their prompts already carry the obligations.

- **GIVEN** a dispatched apply worker runs `/fab-continue` Apply Behavior with `plan.md` present
- **WHEN** it loads helpers
- **THEN** it reads neither `_dispatch` nor `_srad`
- **AND** a worker generating `plan.md` reads `_srad` and `_generation` before generating

### Kit: pointer integrity

#### R8: Every citation of a moved section names `_dispatch.md`
No file under `src/kit/` may cite `_preamble.md` (or `_preamble`) for a section moved by R1, R3 or R4.
Citations MUST name `_dispatch.md § {section}`. Known sites: `_pipeline.md`, `fab-continue.md`,
`fab-fff.md`, `fab-ff.md`, `fab-adopt.md`, `fab-proceed.md` (only the § CLI-Adapter Dispatch pointer;
its § Subagent Dispatch pointer targets the preamble core), `_review.md`, `_cli-fab-pane.md`,
`_cli-agents.md`, `_cli-external.md`, `code-dedupe.md`, `docs-reorg-memory.md`, plus
`src/kit/templates/` and `src/kit/reference/` if any. Citations of sections that stay in the
preamble (§ Change-name override, §2, § Gate Threshold, § Next Steps, § Skill Helper Declaration,
§ Subagent Dispatch core) stay. No deployed file gains a fab-kit-only path citation (Constitution V).

- **GIVEN** the grep `grep -rn -E '_preamble[^§]*§ ?(Subagent Dispatch \(Driver|Standard Subagent Context|Per-Stage Model Resolution|Worker Continuation|CLI-Adapter Dispatch|Pane-arm|The pane readiness gate|Dispatch-Prompt Obligations|HexoKit)' src/kit`
- **WHEN** run after apply
- **THEN** it prints nothing

### Specs

#### R9: Aggregate specs reflect the new helper
`docs/specs/skills.md` § Skill Helpers MUST list 10 allowed values incl. `_dispatch`; the mapping
table MUST show fab-ff/fab-fff `[_generation, _review, _srad, _pipeline, _dispatch]`, fab-adopt
`[_srad, _generation, _review, _pipeline, _dispatch]`, fab-continue "none (+ `_generation`/`_review`/
`_srad`/`_dispatch` in-body)", fab-incognito with `_dispatch`; the "Not allowed" line, the
stage-conditional paragraph, the example, § Partial Flow Skeletons (`_preamble` skeleton loses
dispatch; a `_dispatch` skeleton is added) and the new-skill checklist line (`:213`) MUST match.
`docs/specs/harness-adapters.md`, `docs/specs/stage-models.md`, `docs/specs/glossary.md` and
`docs/specs/architecture.md` MUST retarget `_preamble.md § {moved section}` owner citations to
`_dispatch.md`. `docs/specs/findings/*` and any `log.md` stay untouched (historical). Memory files
(`docs/memory/**`) are NOT edited at apply — hydrate owns them.

- **GIVEN** a reader of `docs/specs/skills.md`
- **WHEN** they look up which skills load `_dispatch`
- **THEN** the mapping matches the frontmatter of every skill

### Verification

#### R10: No behaviour change; tests and sizes reported
All rules present before the change MUST remain stated exactly once in the deployed set (moved,
pointed at, or — for collapsed `_cli-fab-pane.md` restatements — owned there). The Go guards over kit
content MUST pass: `cd src/go/fab-kit && go test ./cmd/fab/ -run 'Portability|CliFab|Clifab'` (and
the whole `./cmd/fab/` package if the name filter matches nothing). Apply MUST record in
`## Notes` → "Bytes loaded" the after-change sizes for: `_preamble.md`; a non-driver skill
(`_preamble` + `fab-status.md`); `/fab-ff` (`_preamble` + `fab-ff` + its helpers); a dispatched apply
worker (`_preamble` + `fab-continue` + `_generation` + `_srad`); a dispatched review worker
(`_preamble` + `fab-continue` + `_review`), next to the baseline (`_preamble` 56,815 bytes at
`fe5967ea`).

- **GIVEN** the change is applied
- **WHEN** the Go kit-content tests run
- **THEN** they pass and the byte table is in `## Notes`

### Non-Goals

- Rewording rules beyond what the move needs — S1 does that.
- Splitting `_generation.md` (L2) or `_cli-fab.md` (L3).
- Editing `docs/memory/**` at apply — hydrate updates `_shared/context-loading.md`, `pipeline/execution-skills.md`, `runtime/dispatch.md`.
- Any Go change; no migration (no user data changes).

### Design Decisions

#### Keep `_review` declared by the drivers
**Decision**: `fab-ff`, `fab-fff` and `fab-adopt` keep `_review` in `helpers:`; only `_dispatch` is added.
**Why**: The L1 Brief's premise ("the worker reads `_review.md` itself; fab-adopt only passes `mode: diff-only`") predates #734. On HEAD the sequencer itself uses `_review.md`: `_pipeline.md` § Review Result Handling validates every `must_fix` basis label against `_review.md` § Findings & Verdict and appends downgrades per § Deferred Findings on every review result, and `fab-adopt.md` Step 0 runs the diff commands in `_review.md` § Review Agent Dispatch. Dropping the declaration would remove content the sequencer executes on every run (plan Rule 6).
**Rejected**: Dropping `_review` and adding point-of-use reads — the reads fire on every non-resumed run (every run reviews), so nothing is saved and one more read instruction is added.
*Introduced by*: 261204-1tz5-dispatch-helper-extraction

#### Moved sections keep their heading names
**Decision**: Sections moved to `_dispatch.md` keep their exact heading text.
**Why**: Pointer retargeting becomes a file-name substitution, which keeps the diff reviewable and makes the R8 grep a complete check.
**Rejected**: Renaming headings while moving — that is S1-style rewording and multiplies pointer churn.
*Introduced by*: 261204-1tz5-dispatch-helper-extraction

## Tasks

### Phase 1: Setup

- [x] T001 Read the plan doc's L1 Brief, Decisions and Rules (`/home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md`), then `src/kit/skills/_preamble.md` in full and `src/kit/skills/_cli-fab-pane.md` §§ fab dispatch resolve / status / wait / reap / restart / clean, building the R5 collapse list (which restatements `_cli-fab-pane.md` already owns). Record any not-owned facts for `## Notes` → PR body notes. <!-- R5 -->

### Phase 2: Core Implementation

- [x] T002 Create `src/kit/skills/_dispatch.md`: frontmatter, consumer blockquote, `## Contents`, and the sections moved from `_preamble.md:184-186` and `:266-545` per R1 (headings unchanged). <!-- R1 --> <!-- rework: obligation 2 relists the five context files (point at Standard Subagent Context owner); rk probe/fallback duplicates _cli-external.md -->
- [x] T003 In `src/kit/skills/_dispatch.md`, add `## Stage Dispatch Procedure` (R3) and fold the duplicate step statements from the moved § Per-Stage Model Resolution / § CLI-Adapter Dispatch openings into it without losing any rule. <!-- R3 -->
- [x] T004 In `src/kit/skills/_dispatch.md`, add `## Self-Managed Stage Dispatch (ship/review-pr)` (R4), sourcing its content from `fab-fff.md` Step 4, `fab-continue.md:75,85-87` and the § Dispatch-Prompt Obligations self-managing-stages paragraph. <!-- R4 -->
- [x] T005 In `src/kit/skills/_dispatch.md`, apply the R5 collapses from T001's list (pointers to `_cli-fab-pane.md` §§; keep not-owned facts). <!-- R5 --> <!-- rework: automatic-launch messages + five descent reasons still spelled out (_dispatch.md ~164); _cli-fab-pane.md § start owns them — point there, keep forced-pane prerequisite rule -->
- [x] T006 Rewrite `src/kit/skills/_preamble.md`: remove the moved sections, add `## Subagent Dispatch (core)` (R2), reduce § HexoKit (rk) Reference to the detection rule + pointer, update `## Contents` and § Skill Helper Declaration (allowed values incl. `_dispatch`, "Not allowed" line, example, stage-conditional sentence) per R2/R6. <!-- R2 --> <!-- rework: preamble core resolve instruction over-scoped (docs-reorg-memory backfill has no selector) and lost the all-empty-resolution flag guard prefix callers need -->

### Phase 3: Integration & Edge Cases

- [x] T007 [P] Update helper declarations: add `_dispatch` to `src/kit/skills/fab-ff.md`, `fab-fff.md`, `fab-adopt.md` (keep `_review`); add `_dispatch` to `src/kit/skills/fab-incognito.md` `helpers:` and its partial catalogue. <!-- R6 -->
- [x] T008 Update `src/kit/skills/fab-continue.md`: drop `helpers: [_srad]`, extend the Stage-conditional helpers blockquote with `_dispatch` (before post-intake dispatch) and `_srad` (intake regeneration, Plan Generation), fix the Intake-only "loaded via `helpers:`" sentence, add the `_srad` read at Apply Behavior's Plan Generation entry if not already implied. <!-- R7 --> <!-- rework: dropping _srad from frontmatter breaks _srad.md / docs/specs/srad.md marker-writer membership rule (fab-continue intake regeneration still writes markers); key helper read on whether Plan Generation actually runs (no plan.md OR no ## Tasks) -->
- [x] T009 Replace the duplicated per-stage dispatch steps with pointers at `_dispatch.md` § Stage Dispatch Procedure in `src/kit/skills/_pipeline.md` (§ Stage Dispatch Procedure), `src/kit/skills/fab-continue.md` (Normal Flow Step 1) and `src/kit/skills/fab-fff.md` (Step 4), keeping local deltas. <!-- R3 --> <!-- rework: fab-continue.md ~66 repeats worker-target and result/transition steps owned by _dispatch.md § Stage Dispatch Procedure -->
- [x] T010 Point `src/kit/skills/fab-fff.md` Step 4, `src/kit/skills/fab-continue.md` ship/review-pr rows and `src/kit/skills/fab-adopt.md` Step 5 ship dispatch at `_dispatch.md` § Self-Managed Stage Dispatch, keeping local deltas (including fab-fff's Error Handling CLI-arm rows' pointer). <!-- R4 -->
- [x] T011 Retarget every remaining `_preamble.md § {moved section}` citation in `src/kit/` to `_dispatch.md` (sites listed in R8); verify with the R8 grep returning nothing, and grep `src/kit` for `src/go/|docs/(memory|specs|site)/` additions (none). <!-- R8 --> <!-- rework: code-dedupe.md ~92 and _cli-agents.md ~142 point at _dispatch for the universal rk absence check that stayed in _preamble -->

### Phase 4: Polish

- [x] T012 [P] Update `docs/specs/skills.md` § Skill Helpers (allowed values, mapping, Not allowed, stage-conditional paragraph, example, § Partial Flow Skeletons incl. a new `_dispatch` skeleton, checklist line ~213) per R9. <!-- R9 --> <!-- rework: skills.md ~148 loading diagram shows only pre-body declaration; describe both loading paths -->
- [x] T013 [P] Retarget moved-section owner citations in `docs/specs/harness-adapters.md`, `docs/specs/stage-models.md`, `docs/specs/glossary.md`, `docs/specs/architecture.md` (leave `docs/specs/findings/*`). <!-- R9 -->
- [x] T014 Run `cd src/go/fab-kit && go test ./cmd/fab/` (kit portability + `_cli-fab` doc guards) and `cd src/go/fab && go test ./cmd/fab/ -run Help`; fix any failure in the prose, not the tests. Measure bytes per R10 and write the table and PR body notes under `## Notes`. <!-- R10 --> <!-- rework: re-run tests and re-measure after cycle-1 fixes -->

## Execution Order

- T001 feeds T005.
- T002 blocks T003–T006 and T008–T011 (they edit or point at `_dispatch.md`).
- T006 must precede T011 so the final grep covers the preamble's own residual pointers.
- T014 runs last.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `src/kit/skills/_dispatch.md` exists with partial frontmatter, consumer blockquote, `## Contents`, and every section listed in R1 under its original heading.
- [x] A-002 R2: `_preamble.md` contains no moved section; it has a `## Subagent Dispatch (core)` section (≈1.5 KB) covering Agent tool + `general-purpose` + terminal hand-off exception, the five standard context files at every nesting level, `model_alias` → `model`, effort prompt line, and the `_dispatch` pointer; § HexoKit (rk) Reference is reduced to the `command -v rk` fail-silent detection rule plus a pointer; `## Contents` matches the headings.
- [x] A-003 R3: `_dispatch.md` § Stage Dispatch Procedure states the six steps once; `_pipeline.md`, `fab-continue.md` Step 1 and `fab-fff.md` Step 4 point at it with only local deltas.
- [x] A-004 R4: `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr) exists; `fab-fff.md` Step 4, `fab-continue.md` ship/review-pr rows and `fab-adopt.md`'s ship dispatch point at it.
- [x] A-005 R5: Every R5 restatement is either a pointer at a `_cli-fab-pane.md` section that states the fact, or kept verbatim and listed in `## Notes` → PR body notes.
- [x] A-006 R6: `_preamble.md` § Skill Helper Declaration lists `_dispatch`; fab-ff/fab-fff/fab-adopt/fab-incognito declare `_dispatch`; fab-ff/fab-fff/fab-adopt still declare `_review`.
- [x] A-007 R7: `fab-continue.md` declares no frontmatter `_srad`; its stage-conditional blockquote names in-body reads for `_generation`, `_review`, `_srad` (intake regeneration, Plan Generation) and `_dispatch` (before post-intake dispatch).
- [x] A-008 R8: The R8 grep over `src/kit` prints nothing; no new `src/go/` or `docs/{memory,specs,site}/` citation exists in `src/kit/**`.
- [x] A-009 R9: `docs/specs/skills.md` § Skill Helpers matches every skill's frontmatter and lists 10 allowed values; the other aggregate specs cite `_dispatch.md` for moved sections; `docs/specs/findings/*` unchanged.
- [x] A-010 R10: `go test ./cmd/fab/` in `src/go/fab-kit` passes; `## Notes` holds the before/after byte table.

### Behavioral Correctness

- [x] A-011 R1: Diffing the removed `_preamble.md` text against `_dispatch.md` shows no dropped rule — every removed sentence is present in `_dispatch.md`, folded into § Stage Dispatch Procedure / § Self-Managed Stage Dispatch, or replaced by a pointer to a `_cli-fab-pane.md` section that states it.
- [x] A-012 R3: No dropped local delta: `_pipeline.md` still scopes its procedure to fresh apply/review/hydrate dispatch incl. continuation fallbacks; `fab-continue.md` still frames itself as a one-stage sequencer.

### Scenario Coverage

- [x] A-013 R2: Reading only `_preamble.md` + `fab-proceed.md`, the prefix-step dispatch is fully specified (Agent tool, `general-purpose`, standard context, `model_alias`, effort line).
- [x] A-014 R7: A dispatched apply worker with `plan.md` present is instructed to load neither `_dispatch` nor `_srad`.

### Edge Cases & Error Handling

- [x] A-015 R5: The never-send-keys-to-a-worker rule, its pre-delivery carve-out, the one-restart budget, the shared-pane reap rule and the arm gate remain stated in `_dispatch.md` (sequencer-side, not collapsed).

### Code Quality

- [x] A-016 Pattern consistency: `_dispatch.md` frontmatter and header follow the other `_*.md` partials; pointers use the existing "`_file.md` § Section" form.
- [x] A-017 No unnecessary duplication: no rule is stated both in `_dispatch.md` and at a pointing site (owner-or-pointer).
- [x] A-018 Deployed skills edited only in `src/kit/skills/`; no file under `.agents/` or `.claude/` changed.
- [x] A-019 Sibling sweep: twin `fab-ff` ↔ `fab-fff` and the aggregate specs are updated consistently.

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- **Bytes loaded** (UTF-8 bytes of skill files. Project context and prompt payloads are excluded.)

  | Skill files loaded | Before (`fe5967ea`) | After | Change |
  |--------------------|-------------------:|------:|-------:|
  | Universal preamble | 56,815 | 20,756 | −36,059 |
  | Non-driver (`/fab-status`) | 61,129 | 25,070 | −36,059 |
  | Driver (`/fab-ff` with declared helpers) | 128,634 | 125,983 | −2,651 |
  | Dispatched apply worker (with plan generation) | 114,764 | 75,825 | −38,939 |
  | Dispatched review worker | 115,743 | 66,044 | −49,699 |

  The apply worker row includes `_generation` and `_srad` for plan generation. An apply worker whose plan already has a `## Tasks` heading loads only the preamble and `fab-continue`. The baseline review worker loaded `_srad` through the old `fab-continue` declaration. The measured preamble and worker totals are above the source plan’s approximate 16 KB and 42 KB targets. Later steps address the generation split and further prose reduction.
- **PR body notes**
  - `fab-ff`, `fab-fff`, and `fab-adopt` keep `_review` in `helpers:` because their sequencers use it (see Design Decisions).
  - The forced-prerequisite hard-error rule for `restart` stays in `_dispatch.md`. The CLI reference describes flag exclusions and current-environment selection in its restart rules and does not explicitly state the forced-pane prerequisite failure.
  - `_dispatch.md` points to `_cli-fab-pane.md` § start for the exact automatic-launch mode messages and descent reasons.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Keep `_review` in fab-ff/fab-fff/fab-adopt `helpers:` despite the Brief | #734 made the sequencer execute `_review.md` content on every review result and in fab-adopt Step 0; plan Rule 6 says keep load-bearing text | S:70 R:85 A:85 D:75 |
| 2 | Certain | No Go registration is needed for a new partial | `fab sync` deploys `src/kit/skills/*.md` by glob; no Go code enumerates partial names (grep) | S:90 R:90 A:90 D:90 |
| 3 | Confident | `fab-incognito` declares `_dispatch` | Its payload is the process partials; the dispatch machinery left the preamble | S:65 R:85 A:80 D:70 |
| 4 | Confident | Memory files are left to hydrate | Hydrate stage owns `docs/memory/**`; apply edits kit + specs | S:80 R:90 A:85 D:80 |
| 5 | Tentative | Preamble core lands near 1.5–2 KB and the preamble near ~20 KB, short of the ~16 KB target | The remaining gap (Context Loading, Common fab Commands, Confidence Scoring) is S1's trim | S:55 R:90 A:70 D:60 |

5 assumptions (1 certain, 3 confident, 1 tentative).
