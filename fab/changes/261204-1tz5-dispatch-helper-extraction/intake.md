# Intake: Dispatch Helper Extraction

**Change**: 261204-1tz5-dispatch-helper-extraction
**Created**: 2026-12-04

## Origin

> Execute step L1 (Move dispatch machinery out of `_preamble.md` into a new `_dispatch` helper; fix helper declarations) of the plan at fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole plan first (Decisions and Rules bind you), then implement only the L1 Brief.
>
> After /fab-new creates the change, run `fab status set-base-branch <new-change> 261204-hq51-skill-correctness-drift-fixes`.

One-shot invocation from the operator executing the skill-optimization plan. The plan lives in the
main checkout at `/home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md`
(it is not committed on this branch — apply agents MUST read it from that absolute path). Its
**Decisions** table and **Rules for the operator** section bind this change. L1 depends on C1
(`261204-hq51-skill-correctness-drift-fixes`), which has since merged as #731; the branch was
fast-forwarded to `origin/main` (`fe5967ea`, which also includes #734 Review Loop Convergence
Limits — it edited `_preamble.md`, `_pipeline.md`, `_review.md`, `fab-continue.md`, `fab-ff.md`,
`fab-fff.md`, `fab-adopt.md`), and the base branch is `main`. Line numbers below were taken just
before that fast-forward — re-verify against HEAD before editing. P1 (review-worker
continuation) and P2 (hydrate in the apply worker) have already landed in the text being moved —
`_preamble.md` § Worker Continuation already carries the review continuation and the hydrate
handoff, and the reap table already defers apply until hydrate is done.

The L1 Brief, verbatim:

> - Create `src/kit/skills/_dispatch.md` from `_preamble.md` lines ~272–520 (Subagent Dispatch,
>   Standard Subagent Context, Per-Stage Model Resolution, Worker Continuation, CLI-Adapter Dispatch,
>   the pane readiness gate, Dispatch-Prompt Obligations) plus the rk section (~171–189), whose only
>   user is the dispatch escalation path. Add `_dispatch` to the `helpers:` allow-list
>   (`_preamble.md` § Skill Helper Declaration, ~line 119; the list is closed).
> - Keep in `_preamble.md` a ~1.5 KB core that non-driver dispatchers need (fab-proceed's prefix
>   steps): dispatch with the Agent tool, `general-purpose`; the five standard context files;
>   `model_alias` → the Agent tool `model` parameter; effort as a prompt line; and the rk detection
>   rule (`command -v rk` gate, fail silently).
> - Declarations: `fab-ff`, `fab-fff`, `fab-adopt` add `_dispatch`. `fab-continue` reads it at the
>   point of use (post-intake dispatch), like `_generation`/`_review`. Workers get their obligations
>   in the prompt and load nothing extra.
> - Drop `_review` from `fab-ff`, `fab-fff`, `fab-adopt` `helpers:` (review is dispatched in both
>   lanes and the worker reads `_review.md` itself; fab-adopt only passes `mode: diff-only`).
> - Make `_srad` stage-conditional in `fab-continue.md` (intake regeneration and Plan Generation
>   only).
> - In the moved text, collapse the restatements of `_cli-fab-pane.md` (descent ladder and reason
>   strings ~`_preamble.md:372,424`; wait tick and exit 0; pane-reachable states; reap's Go guard;
>   no GC; `restart --pane/--headless`) into pointers, and state the per-stage dispatch steps once
>   (they appear at `_preamble.md:327,372`, `_pipeline.md:96-100`, `fab-continue.md:69-73`,
>   `fab-fff.md:62`). Add one "self-managed stage dispatch (ship/review-pr)" section that
>   `fab-fff.md:62-65`, `fab-continue.md:75,85-87` and `fab-adopt.md:117` point at.
> - Measure and report bytes loaded for: a non-driver skill, `/fab-ff`, a dispatched worker. Target:
>   preamble ~16 KB, worker ~42 KB.
> - Specs/memory: `docs/specs/skills.md` § Skill Helpers, `docs/memory/_shared/` context-loading
>   convention.
> - Non-goals: rewording rules beyond what the move needs (S1 does that).

## Why

`_preamble.md` is read by **every** skill and **every** dispatched worker. On this branch it is
56,592 bytes, and the dispatch machinery (§ Subagent Dispatch through § Dispatch-Prompt Obligations,
current lines 266–542, plus § HexoKit (rk) Reference at 171–186) is roughly 35 KB of it. Only the
pipeline drivers (`/fab-ff`, `/fab-fff`, `/fab-adopt`, post-intake `/fab-continue`) ever execute that
machinery. A non-driver skill (`/fab-status`, `/git-branch`, `/docs-*`) and every dispatched worker
pay for it on every load.

Baseline bytes loaded (this branch, before the change):

| Load | Files | Bytes |
|------|-------|-------|
| Non-driver skill (e.g. `/fab-status`) | `_preamble` + own file | 56,592 + own |
| `/fab-ff` | `_preamble` + `fab-ff` + `_generation` + `_review` + `_srad` + `_pipeline` | ≈123,100 |
| Dispatched apply worker | `_preamble` + `fab-continue` + `_srad` + `_generation` | ≈115,900 |
| Dispatched review worker | `_preamble` + `fab-continue` + `_srad` + `_review` | ≈113,500 |

(The plan's baseline figures — preamble 54 KB, worker ~99 KB — are from `a6baa207`; P1/P2/C1 grew
the preamble since.) Plan targets: preamble ~16 KB, dispatched worker ~42 KB.

If we don't do it: every skill invocation and worker spawn keeps re-reading ~35 KB of text it never
uses, the per-stage dispatch steps keep drifting across five copies (`_preamble.md` twice,
`_pipeline.md` § Stage Dispatch Procedure, `fab-continue.md` Normal Flow Step 1, `fab-fff.md` Step 4),
and the dispatch text keeps restating `_cli-fab-pane.md` runtime facts (drift mechanism the plan's
owner-or-pointer decision exists to remove).

Why this approach: the plan's binding decision "Load-structure first, prose second" — L* steps move
text with minimal rewording, which is the largest saving per unit of risk. Prose tightening beyond
what the move needs is S1's job.

## What Changes

### 1. New helper `src/kit/skills/_dispatch.md`

Frontmatter mirrors the other partials:

```yaml
---
name: _dispatch
description: "Stage-dispatch machinery for the pipeline drivers — subagent dispatch, standard subagent context, per-stage model resolution, worker continuation, CLI-adapter dispatch (existing-record check, wait, reap, recovery), the pane readiness gate, dispatch-prompt obligations, self-managed stage dispatch, and rk escalation."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
```

Body (with a `## Contents` list, since it is >100 lines) moves these sections out of `_preamble.md`
verbatim except where the collapse rules below apply:

- § Subagent Dispatch (Driver Skills) — current `_preamble.md:266-278`
- § Standard Subagent Context — `:280-295`
- § Per-Stage Model Resolution — `:297-322`
- § Worker Continuation (incl. #### Pane-arm continuation) — `:324-359`
- § CLI-Adapter Dispatch (existing-record check, numbered launch/wait/handle/keep-state steps, state table, recovery policy, timeout classification, pane-mode bullets) — `:361-447`
- #### The pane readiness gate (incl. judgment rounds, stall guard) — `:449-476`
- § Dispatch-Prompt Obligations (incl. block-contract carve-out, self-managing stages) — `:478-542`
- § HexoKit (rk) Reference's command-reference/escalation content — `:184-186` (the detection rule stays in the preamble core; see §2)

Section anchors keep their names (`§ Worker Continuation`, `§ CLI-Adapter Dispatch`,
`§ Dispatch-Prompt Obligations`, `§ Standard Subagent Context`, `§ Per-Stage Model Resolution`,
`§ The pane readiness gate`, `§ Pane-arm continuation`) so every retargeted pointer only changes its
file name (`_preamble.md` → `_dispatch.md`).

**New: `## Stage Dispatch Procedure`** — the single owner of the per-stage dispatch steps currently
stated at `_preamble.md:299-322` (resolve + surface), `_preamble.md:365-372` (branch once),
`_pipeline.md` § Stage Dispatch Procedure (lines ~96-100, five steps), `fab-continue.md` Normal Flow
Step 1 (~69-73), and `fab-fff.md` Step 4 (~62). Content (one copy):

1. `fab dispatch resolve <stage> -o yaml` immediately before dispatch; surface at minimum
   `result.cli`, `result.model`, `model_alias`, `result.effort`, and `dispatch:` presence.
2. Run the existing-record check and stage-progress re-read (§ CLI-Adapter Dispatch).
3. Branch on `dispatch:` key presence only: absent → native Agent-tool dispatch through the two
   seams; present → CLI adapter by `dispatch.rung`.
4. Worker prompt names the `/fab-continue` Behavior section (or skill) and carries
   § Dispatch-Prompt Obligations.
5. For review, resolve once for the single review worker and include `change_type` from
   `.status.yaml` (preflight does not emit it).
6. Read the result; the sequencer owns every transition (self-managed stages excepted).

`_pipeline.md` § Stage Dispatch Procedure, `fab-continue.md` Step 1 and `fab-fff.md` Step 4 replace
their copies with a pointer at `_dispatch.md` § Stage Dispatch Procedure, keeping only their local
deltas (e.g. `_pipeline.md`'s "including continuation fallbacks" scope sentence, `fab-continue`'s
one-stage-sequencer framing).

**New: `## Self-Managed Stage Dispatch (ship/review-pr)`** — one section owning: resolve
`ship`/`review-pr`, branch on `dispatch:`, native → subagent invoking `/git-pr {name}` /
`/git-pr-review {name}` with the explicit change argument; present → CLI adapter (headless `start`
or pane `open` → gate → `deliver`), `wait`, immediate reap at done-read ("every other stage" row,
never named, never continued); the worker writes `ship-result.yaml` / `review-pr-result.yaml` and
self-manages its own stage's `fab status` start/finish/fail (the carve-out from
§ Dispatch-Prompt Obligations), and the dispatching site's only-if-still-active guard reconciles.
Pointed at by `fab-fff.md` Step 4 (~62-65), `fab-continue.md:75` and its ship/review-pr rows
(~85-87), and `fab-adopt.md`'s ship dispatch (~117-129, now at "Run `fab dispatch resolve ship -o
yaml` … per `_preamble.md` § Per-Stage Model Resolution").

**Collapse `_cli-fab-pane.md` restatements into pointers** (the moved text keeps the
sequencer-facing decision, drops the runtime fact that `_cli-fab-pane.md` owns):

| Restatement (current `_preamble.md`) | Replace with |
|---|---|
| Descent ladder mechanics (`:372`) and the exact reason strings (`:444`) | One sentence: branch on key presence; ladder, reasons and no-rung errors → `_cli-fab-pane.md` § fab dispatch resolve |
| `wait`'s ~2s tick, terminal-state return, `running` on bound expiry, timeout exits 0 (`:392`) | Keep "blocking `fab dispatch wait … --timeout 300`, never a sleep/status poll loop"; mechanics → `_cli-fab-pane.md` § wait |
| Pane mode reaches only `running`/`done`/`orphaned` (`:445`) | Pointer → `_cli-fab-pane.md` § status |
| Reap's Go guard behaviour (`:381`, `:402`, `:408`) | Keep the sequencer's reap timing table and arm gate; guard semantics → `_cli-fab-pane.md` § reap |
| `.fab-dispatch/` no GC, reap removes no files (`:410`) | Pointer → `_cli-fab-pane.md` § clean / § reap |
| `restart --pane/--headless` mutual exclusion, forced prerequisites, re-resolution errors (`:444`) | Pointer → `_cli-fab-pane.md` § restart |

Every rule removed this way MUST already be stated in `_cli-fab-pane.md`; if a sentence is not, it
stays (plan Rule 6: when unsure whether a sentence is load-bearing, keep it and note it in the PR
body).

### 2. `_preamble.md` keeps a ~1.5 KB dispatch core

Replace § Subagent Dispatch … § Dispatch-Prompt Obligations and § HexoKit (rk) Reference with a
short § Subagent Dispatch (core) section that a non-driver dispatcher (fab-proceed's prefix steps)
needs:

- Dispatch sub-skills with the Agent tool, `subagent_type: "general-purpose"`; never the Skill tool
  except a terminal hand-off (e.g. `/fab-proceed` → `/fab-fff`) — keep the C1 item-11 wording.
- Every dispatch prompt instructs the worker to read the five standard context files
  (`fab/project/config.yaml`, `fab/project/constitution.md` required; `context.md`,
  `code-quality.md`, `code-review.md` optional) — also at every nesting level.
- `fab dispatch resolve <role-or-stage> -o yaml` → pass `model_alias` as the Agent tool `model`
  parameter (omit when empty); effort becomes an imperative prompt line (omit when empty).
- rk detection rule: check `command -v rk >/dev/null 2>&1` before any rk use; fail silently when
  absent.
- One pointer: pipeline-stage dispatch (continuation, CLI adapter, readiness gate, obligations) is
  owned by the `_dispatch` helper.

`fab-proceed.md:143` (`_preamble.md` § Subagent Dispatch) keeps pointing at the preamble core;
`fab-proceed.md:151` (`_preamble.md` § CLI-Adapter Dispatch) retargets to `_dispatch.md`.

The preamble `## Contents` list, the "Common fab Commands" and Context Loading text are otherwise
untouched (S1 trims them).

### 3. Helper allow-list and declarations

- `_preamble.md` § Skill Helper Declaration allowed values add `_dispatch` (closed list, now 10).
  Its example and the "Stage-conditional loading" sentence update: `/fab-continue` uses in-body reads
  for `_generation`, `_review`, `_srad`, and `_dispatch`.
- `fab-ff.md`, `fab-fff.md`: `helpers: [_generation, _srad, _pipeline, _dispatch]` (drop `_review`,
  add `_dispatch`).
- `fab-adopt.md`: `helpers: [_srad, _generation, _pipeline, _dispatch]` (drop `_review`; it only
  passes `mode: diff-only` to the dispatched reviewer, which reads `_review.md` itself).
- `fab-continue.md`: `helpers:` becomes empty/omitted. Its "Stage-conditional helpers" blockquote
  (line ~11) adds: read `.agents/skills/_dispatch/SKILL.md` before any post-intake dispatch
  (Normal Flow Step 1); read `.agents/skills/_srad/SKILL.md` only for intake regeneration and Plan
  Generation. Line ~98 ("`_srad.md`, loaded via `helpers:`") updates accordingly.
- Workers load nothing extra: dispatched prompts already carry the obligations.
- Check whether `_pipeline.md`, `_review.md` or any helper body assumes `_review` is loaded by the
  driver (e.g. the light lane's inline review — review is dispatched in both lanes, so it should not);
  fix any such assumption.
- `fab-incognito.md`'s helper list / catalogue: add `_dispatch` (its payload is the process partials;
  dispatch machinery left the preamble, so incognito must load it to keep discussing it).

### 4. Pointer retargeting (sibling sweep)

Retarget every `_preamble.md § {moved section}` citation to `_dispatch.md § {same section}`. Known
sites in `src/kit/skills/`: `_pipeline.md` (~13), `fab-continue.md` (~9), `fab-fff.md` (~5),
`_review.md` (4), `fab-adopt.md` (3), `fab-proceed.md` (1 of 3), `fab-ff.md` (1), `_cli-fab-pane.md`,
`_cli-agents.md`, `_cli-external.md` (rk escalation), `code-dedupe.md`, `docs-reorg-memory.md`.
Grep: `grep -rn -E '_preamble[^§]*§ (Subagent Dispatch|Standard Subagent Context|Per-Stage Model Resolution|Worker Continuation|CLI-Adapter Dispatch|Pane-arm|The pane readiness gate|Dispatch-Prompt Obligations|HexoKit)' src/kit`.

### 5. Specs and memory

- `docs/specs/skills.md` § Skill Helpers: allowed values 9 → 10 (`_dispatch`), the mapping table
  (fab-ff/fab-fff/fab-adopt lose `_review` and gain `_dispatch`; fab-continue becomes "none
  (+ `_generation`/`_review`/`_srad`/`_dispatch` in-body)"; fab-incognito adds `_dispatch`), the
  "Not allowed" line (`_cli-rk` content now in `_dispatch`/preamble core), § Partial Flow Skeletons
  (`_preamble` skeleton loses dispatch; new `_dispatch` skeleton), and the new-skill checklist line
  213.
- Other aggregate specs (plan Rule 5): `docs/specs/harness-adapters.md` (14 mentions),
  `docs/specs/stage-models.md` (3), `docs/specs/glossary.md` (1), `docs/specs/architecture.md` —
  retarget `_preamble.md § X` to `_dispatch.md § X` where they name the owner.
  `docs/specs/findings/*` are historical — leave them.
- `docs/memory/_shared/context-loading.md`: the always-load / helper convention (preamble no longer
  carries dispatch; `_dispatch` helper; fab-continue's in-body reads now include `_srad` and
  `_dispatch`).
- Sweep `docs/memory/pipeline/*.md` and `docs/memory/runtime/dispatch.md` for "`_preamble.md` §
  {moved section}" owner citations and retarget.

### 6. Measurement (report in the PR body)

Report bytes loaded after the change, same rows as the baseline table in Why: non-driver skill,
`/fab-ff`, dispatched apply worker, dispatched review worker. Targets: preamble ~16 KB, worker
~42 KB. Note: the worker target also depends on L2 (`_generation` split) and S1; this change reports
what it achieves without claiming those.

## Affected Memory

- `_shared/context-loading`: (modify) preamble no longer carries dispatch machinery; new `_dispatch` helper in the closed allow-list; fab-continue's in-body helper reads gain `_srad` (stage-conditional) and `_dispatch`; fab-ff/fab-fff/fab-adopt drop `_review`
- `pipeline/execution-skills`: (modify) retarget owner citations from `_preamble.md` § Worker Continuation / CLI-Adapter Dispatch / Dispatch-Prompt Obligations to `_dispatch.md`; record the self-managed stage dispatch section
- `runtime/dispatch`: (modify) retarget owner citations of the dispatch procedure to `_dispatch.md`

## Impact

- `src/kit/skills/`: new `_dispatch.md`; edits to `_preamble.md`, `_pipeline.md`, `fab-continue.md`,
  `fab-ff.md`, `fab-fff.md`, `fab-adopt.md`, `fab-proceed.md`, `fab-incognito.md`, `_review.md`,
  `_cli-fab-pane.md`, `_cli-agents.md`, `_cli-external.md`, and any other file citing a moved
  section.
- Go: check whether anything enumerates skill/helper files or tests preamble content
  (e.g. `src/go/fab-kit/cmd/fab/*_test.go` guards on `src/kit/skills`, `fab sync` deploy list,
  `fab help`/skill catalogue). A new partial `_dispatch.md` must deploy like the others
  (`.agents/skills/_dispatch/SKILL.md`). Run the kit-content Go tests after editing.
- `docs/specs/skills.md`, `harness-adapters.md`, `stage-models.md`, `glossary.md`,
  `architecture.md`; `docs/memory/_shared/context-loading.md`, `docs/memory/pipeline/*`,
  `docs/memory/runtime/dispatch.md`.
- No behaviour change (plan Rule 6): prose moves only, plus pointer collapses.
- No migration (no user data changes); deployed copies refresh via `fab sync`.

## Open Questions

- Does any Go test or `fab sync` code enumerate the partial set (so `_dispatch.md` needs registering)? Apply checks and handles it.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the L1 Brief only; S1 does further rewording | User: "implement only the L1 Brief"; plan non-goal | S:95 R:90 A:95 D:95 |
| 2 | Certain | Base branch is `main` (C1 merged as #731; branch fast-forwarded to `origin/main`) | User: "rebase to latest"; L1's C1 dependency is satisfied on main | S:95 R:85 A:95 D:95 |
| 3 | Certain | Edit `src/kit/skills/` only, never deployed copies | Plan Rule 5; constitution | S:95 R:90 A:95 D:95 |
| 4 | Confident | Moved sections keep their heading names so retargeting only changes the file name | Minimises pointer churn and review diff; consistent with "move, don't reword" | S:75 R:85 A:85 D:80 |
| 5 | Confident | fab-continue drops `helpers:` entirely and reads `_srad`/`_dispatch` in-body | Brief: `_dispatch` at point of use, `_srad` stage-conditional; `_srad` was its only declared helper | S:80 R:85 A:85 D:80 |
| 6 | Confident | `fab-incognito` adds `_dispatch` to its helpers | Its payload is the process partials; without it the dispatch machinery it discusses disappears from its load | S:65 R:85 A:80 D:70 |
| 7 | Confident | A `_cli-fab-pane.md` restatement is collapsed only if `_cli-fab-pane.md` actually states it; otherwise kept and noted in the PR | Plan Rule 6 and owner-or-pointer decision | S:85 R:80 A:85 D:85 |
| 8 | Confident | Retarget aggregate specs and memory owner citations; leave `docs/specs/findings/*` and logs untouched | Plan Rule 5 sibling sweep; findings/logs are historical | S:80 R:85 A:85 D:80 |
| 9 | Tentative | The ~1.5 KB preamble core keeps the "Why not the Skill tool" rationale as one clause, not a paragraph | Brief sizes the core at ~1.5 KB; the rationale is load-bearing for fab-proceed's terminal hand-off but can shrink | S:55 R:85 A:70 D:60 |

9 assumptions (3 certain, 5 confident, 1 tentative, 0 unresolved).
