# Intake: Continue the Review Worker Across Rework Cycles

**Change**: 261203-2izi-continue-review-worker-across-rework
**Created**: 2026-12-03

## Origin

> Execute step P1 (Continue the review worker across rework cycles) of the plan at
> `fab/plans/sahil/26-12-03-skill-optimization.md`. Read the whole plan first (Decisions and Rules
> bind you), then implement only the P1 Brief.

One-shot `/fab-new` invocation, no preceding discussion in this session. The design was settled
before this change: the plan doc records a `/fab-discuss` audit of all skill files (2026-12-03) and
the user's decisions, which bind this change. **The apply agent MUST read the whole plan first**
(`fab/plans/sahil/26-12-03-skill-optimization.md` — § Decisions, § Current state, § Rules for the
operator, and the **P1** Brief) and implement only P1. Nothing from P2 or any later step belongs here.

Plan decisions that bind this change (quoted from § Decisions):

- **Review worker is always continued.** Across rework cycles the sequencer re-uses the same review
  worker (native handle `review-{id}`, or the still-live review pane). No exception by rework type:
  "fix code", "revise plan" and "revise requirements" all continue the reviewer. A fresh reviewer is
  dispatched only when the old one is unreachable. *User decision (2026-12-03): keep the rule simple.*
- **Continuation is an optimization, never correctness.** Every unreachable case (session restarted,
  pane reaped or dead, send or delivery fails, headless arm) falls back to a fresh dispatch with the
  full dispatch-prompt obligations. Same rule apply continuation already has. Keeps Constitution III.
- **Continuation prompts force a re-read.** A continued reviewer re-computes the diff and re-reads
  `plan.md` from disk and reviews the **current** state, treating its own earlier findings as
  context, not a checklist.
- **Pane lifetimes.** The review pane lives until review passes or the loop exhausts. (The apply
  pane's lifetime changes in P2, not here: in P1 it still ends when review passes.)
- **Owner-or-pointer holds.** Every rule moved or trimmed keeps exactly one owner; everything else
  points at it (`fab/project/code-quality.md` § Anti-Patterns).
- **Deployed content cites no fab-kit-only path** (Constitution V). Do not add `src/go/*`,
  `docs/memory/*`, `docs/specs/*` or `docs/site/*` citations to `src/kit/**`.

Plan rules that bind this change (§ Rules for the operator): edit `src/kit/skills/`, never
`.claude/skills/` or `.agents/skills/` (rule 5); sweep the skill's memory file and the aggregate
specs (`skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) up
front (rule 5); merge mode is `cherry-pick-ladder` — a PR is created and merged after the user's
review (rule 3). P1 has no user gate and no dependency; P2 depends on it and rewrites the same
sections, so P1's wording should leave P2 a clean base.

## Why

**The problem.** In the auto-rework loop (`/fab-ff`, `/fab-fff`, and `/fab-adopt` as a partial
consumer), every re-review dispatches a **fresh** review worker. Each one starts cold: it re-reads
the always-load layer, `_review.md`, the change artifacts and the whole diff before doing any work,
although the delta since its predecessor's review is a handful of fixes. The measured cost
(medians, `/fab-ff` + `/fab-fff` runs, >5 tasks, since 2026-08-10):

| Stage | Median |
|---|---|
| First review | 5.1 min |
| Re-review after rework | 6.3 min |
| Rework apply before apply continuation shipped | 5.7 min |
| Rework apply after | 3.7 min |

A re-review costs as much as (more than) a first review. 32% of full-lane runs rework (22 of 69),
averaging 0.46 extra cycles per run, so this is paid often.

**If we do nothing.** Every rework cycle keeps paying a full cold-start review. The apply side of
the same loop already got its fix (apply-worker continuation: 5.7 → 3.7 min), so the reviewer is now
the slow half of each cycle.

**Why this approach.** The apply worker's continuation machinery already exists and is generic
enough to carry a second stage: a native named handle (`apply-{id}`) resumed with SendMessage, and a
still-live tmux pane re-delivered into with `fab dispatch deliver <change> <stage> --prompt-file`.
`deliver` is not stage-restricted in Go (verified at HEAD: `src/go/fab/cmd/fab/dispatch_deliver.go`
has no stage check; it refuses only a headless record, a dead pane, a missing prompt file, and a
delivered worker with no result). So review continuation is **wiring in skill prose only** — no Go
change.

**The trade-off, accepted.** The existing design deliberately kept review workers fresh for
"reviewer independence" (memory records "Reusing the review worker too" as **Rejected**). The user
reversed that on 2026-12-03 for speed and simplicity. What is given up, precisely: a continued
reviewer is **not independent of its own earlier verdict** — it may anchor on its previous findings.
What is kept: the reviewer is still a separate dispatched context from the **apply author** (review
never runs inline, in either lane), and the continuation prompt forces a full re-review of the
current state rather than a check-off of old findings.

**Rejected alternatives** (from the plan): continuing only for "fix code" and dispatching fresh for
"revise plan"/"revise requirements" — rejected by the user to keep the rule simple (one rule, no
branch on rework type).

## What Changes

All skill edits are in `src/kit/skills/`. Line numbers below are **HEAD refs at intake time**
(commit `f33af1fb`); re-verify before editing. The plan's own line refs are baseline (`a6baa207`)
and are a few lines off in places.

### 1. `_pipeline.md` § Auto-Rework Loop item 4 — resume-first re-review

Current text (line 190):

```
4. **Fresh re-review**: run the Stage Dispatch Procedure for `review` with the Step 2 target in a **fresh** worker. Never reuse a prior review worker's context.
```

Replace with a **resume-first re-review** that mirrors item 3's shape (item 3 is at line 189 and is
the model to copy for structure and for pointing at the owner):

- Reach the existing review worker when there is one, by the arm's own mechanism:
  - **Native**: the handle `review-{id}` from **this** sequencer session, continued with SendMessage.
  - **Pane**: the still-live review pane, delivered into with
    `fab dispatch deliver <change> review --prompt-file .fab-dispatch/{id}/review-continuation.md`.
- Both are owned by `_preamble.md` § Worker Continuation (naming, the continuation prompt's content
  rules, block-contract restatement, profile fixity, and the fallback) — item 4 points there and
  does not restate the mechanics.
- Otherwise (every unreachable case § Worker Continuation enumerates) run the Stage Dispatch
  Procedure for `review` with the Step 2 target in a fresh worker — the mandatory fallback.
- **Always continue, whatever rework action item 2 chose** (fix code / revise plan / revise
  requirements). State this explicitly; it is the user's decision and the one place a reader would
  expect a branch.
- **BOTH lanes**: unlike item 3 (which forks FULL = continue the apply worker, LIGHT = inline),
  item 4 has no lane fork — review is dispatched in both lanes, so it is continued in both.

Do **not** touch the cycle-count choreography: items 1, 2, 3 and 5 keep their transitions exactly
(`fail review` + `reset apply`, one rework action, `finish apply` re-activating review once per
cycle, verdict handling). The blockquote "Cycle-count invariant" above the choreography (lines
181–183) is C1's to clean up, not P1's — leave it.

### 2. `_pipeline.md` Step 2 — name the first review worker

Step 2 (line 169) currently reads: "Run the Stage Dispatch Procedure for `review`, targeting
`/fab-continue` Review Behavior for `{id}`. The single worker reads `_review.md`, …".

Add the naming wiring, mirroring how Step 1's FULL-lane paragraph (line 149) does it for apply: on
the **native** branch, **name the worker `review-{id}`** per `_preamble.md` § Worker Continuation —
that name is what a later re-review resumes. On the **pane** branch nothing extra is named: the pane
itself is the handle, which is why `_preamble.md` § CLI-Adapter Dispatch step 3 does not reap the
review pane at done-read. This applies in **both lanes** (review is dispatched in both).

### 3. `_pipeline.md` § Light Lane — bullets "Dispatched" and "Rework"

- **"Dispatched"** (line 162) currently says review "stays a fresh dispatched worker in BOTH lanes —
  reviewer independence is the pipeline's highest-value dispatch; author self-review would share
  the author's blind spots, and a fresh reviewer over a tiny diff is cheap anyway." Rewrite to
  present truth: review (Step 2 and every re-review) stays a **dispatched** worker in BOTH lanes —
  never inline, because author self-review would share the author's blind spots; the first review is
  a fresh dispatch and each re-review continues that same worker (§ Auto-Rework Loop item 4).
- **"Rework"** (line 163) ends: "Worker continuation (`_preamble.md` § Worker Continuation) is a
  FULL-lane-only concern — in the light lane the sequencer IS the apply author and remembers what
  the reviewer rejected." That is now true of the **apply** worker only. Reword so it says
  apply-worker continuation is full-lane-only (same reason as today) while review-worker
  continuation applies in both lanes.

### 4. `_pipeline.md` § Worker release

Current (line 193) opens "**Worker release** (FULL lane only — the light lane has no apply
worker): once review passes (item 5's `finish review`) or the loop stops at exhaustion, the
sequencer STOPS continuing the apply worker…".

Extend it to cover the review worker, released **at the same moments** (review passes, or the loop
stops at exhaustion):

- Apply worker: unchanged, still FULL lane only.
- Review worker: **both lanes**. Native arm: passive release, the handle is simply never used again.
  Pane arm: this is the moment `_preamble.md` § CLI-Adapter Dispatch step 3 defers the review reap
  to — take the reap action there, including its arm gate; do not restate it here.
- Keep the closing sentence about hydrate and later stages dispatching fresh (P2 changes it; P1 does
  not).

### 5. `_pipeline.md` — remaining "fresh re-review" restatements

- Shared Error Handling row "Review fails" (line 238) lists the per-cycle choreography as "(fail+reset
  pair, one rework action, re-apply, fresh re-review)". Change "fresh re-review" to match item 4
  (e.g. "re-review").
- Grep `_pipeline.md`, `fab-ff.md`, `fab-fff.md`, `fab-adopt.md`, `fab-proceed.md` for any other
  claim that a re-review is fresh or that review workers are never reused, and fix each. (At intake
  time `fab-ff.md`, `fab-fff.md`, `fab-adopt.md` and `fab-proceed.md` had no such claim; the
  frontmatter descriptions say "sub-agent review in both lanes", which stays true.)

### 6. `_preamble.md` § Worker Continuation (lines 331–359) — widen to review

This section **owns** the continuation mechanics. It is written for the apply worker only. Widen it
so it covers both workers, keeping the apply rules intact and stating the review differences once.

- **Intro paragraphs** (lines 333, 335): "MAY keep its **apply** worker alive across rework cycles"
  and "share every rule that matters: apply-only scope, a mandatory fresh-dispatch fallback, profile
  fixity, and reviewer independence" — rewrite. The loop now keeps **both** its apply worker and its
  review worker alive across rework cycles. Drop "apply-only scope" and "reviewer independence" from
  the list of shared rules.
- **Naming** (line 337): add that the native branch names the first **review** dispatch
  `review-{id}` (e.g. `review-tv3g`), from the same auto-rework-capable drivers (`/fab-ff`,
  `/fab-fff`, and `/fab-adopt` as a partial consumer of that loop), in both lanes.
- **Continuation** (line 338): the existing text describes the **apply** continuation prompt
  (triaged findings + chosen rework action + re-read every artifact the sequencer edited). Keep it
  as the apply prompt's content rules and add the **review continuation prompt's content rules**:
  1. Re-compute the diff against the base (the `_review.md` base-resolution snippet), not reuse the
     diff it holds in context.
  2. Re-read `plan.md` from disk, and any other file the sequencer edited at item 2 — its in-context
     copies predate the rework cycle.
  3. Review the **current state in full**: run every applicable `_review.md` check again (the whole
     Shared Review Dispatch for its mode), not only a check of whether its previous findings were
     addressed. Its own earlier findings are **context, not a checklist**.
  4. Return a **complete** findings set and verdict for the current state (not a delta against the
     previous set).
  5. Carry § Dispatch-Prompt Obligations **1 and 3** (the result — `review-result.yaml` on the pane
     arm, the returned result on the native arm — and the terminal `fab status refresh <change>`)
     and re-state the block contract (results only, no `fab status` transition command).
  6. Deliberately does **not** re-carry the standard subagent context files — the worker holds them.
- **Fallback rule** (lines 339–348): unchanged in substance; make the wording stage-neutral where it
  says "the named worker" so it reads correctly for `review-{id}` too. The four-row unreachable
  table applies to both workers. "A fresh fallback dispatch re-establishes the name" holds for
  review as well.
- **Profile fixity** (line 349): applies to both. A continued reviewer keeps the model and effort it
  was first dispatched with; `fab dispatch resolve review -o yaml` is **not** re-run on the resume
  path. Resolution runs, and is surfaced, only on fresh dispatches (initial or fallback).
- **Scope guard** (line 350) currently reads:

  ```
  - **Scope guard.** Continuation exists **only** for the apply worker inside the auto-rework loop. **Review workers are never named and never continued** (`_pipeline.md` Auto-Rework Loop item 4's fresh-worker rule is reviewer-independence design and is untouched). Hydrate and every other stage are unaffected and always dispatch fresh. Within the CLI-adapter branch, **headless is non-resumable by decision**; the pane arm resumes through its own mechanism, below.
  ```

  Rewrite: continuation exists for the **apply and review** workers **inside the auto-rework loop**
  only. Apply continuation is full-lane-only (the light lane has no apply worker); review
  continuation applies in both lanes. A sequencer with no rework loop — a manual `/fab-continue`
  invocation — names nothing and continues nothing: each invocation dispatches fresh. Hydrate and
  every other stage always dispatch fresh. Headless stays non-resumable by decision. Remove the
  "never named and never continued" sentence and the reviewer-independence parenthetical.
- **§ Pane-arm continuation** (lines 352–359): generalize from "the apply pane" to "the stage's
  pane" for the two continuable stages. Step 1 names the prompt file per stage:
  `.fab-dispatch/{id}/apply-continuation.md` and `.fab-dispatch/{id}/review-continuation.md`, each
  under its own content rules above. Step 2's command is
  `fab dispatch deliver <change> <stage> --prompt-file .fab-dispatch/{id}/<stage>-continuation.md`.
  Steps 3 (fallback) and 4 (profile fixity) are already stage-neutral in substance; fix the literal
  `fab dispatch resolve apply -o yaml` in step 4 to cover both.

`_preamble.md` § Standard Subagent Context (line 289) and Dispatch-Prompt Obligation 2 (line 512)
already describe the continuation carve-out stage-neutrally ("a continuation message to an
already-running named worker"); they should need no edit — confirm and leave.

### 7. `_preamble.md` § CLI-Adapter Dispatch step 3 — review joins the deferred reap

The reap table (lines 382–385) currently has two rows:

```
| apply | **NOT** at done-read — the pane must survive for a rework cycle to be delivered into. Reap it once **review passes**, or when the run stops/escalates past apply for good — and **only if step 1 landed on the pane arm** |
| every other stage | immediately after reading its `done` result, as before |
```

Add a **review** row (apply row unchanged):

- review, dispatched by a sequencer running the auto-rework loop: **NOT** at done-read — the pane
  must survive for a re-review to be delivered into. Reap it once **review passes**, or when the
  loop exhausts or the run stops for good — and **only if step 1's review launch landed on the pane
  arm**.
- review, dispatched by a sequencer with **no** rework loop (manual `/fab-continue`): immediately
  after reading its `done` result, as today — nothing will continue it.

Then widen the supporting prose:

- Line 380's lead-in ("because the apply pane is the pane arm's resume target") — both panes are
  resume targets.
- Line 389's paragraph "The **deferred apply reap is different, and is gated on the arm**…" — the
  same reasoning and the same gate apply to the deferred review reap. The gate for review is: run it
  only when the review launch landed on pane (equivalently `.fab-dispatch/{4-char-change-id}/review.yaml`
  exists and carries a `pane:`). On the native arm review wrote no record, and a missing record is a
  real `fab dispatch reap` error, so an ungated call would halt the pipeline. State the gate once
  for both deferred reaps rather than duplicating the paragraph.
- Line 378 ("**Remember this landing**: `rung: pane` is the pane arm, and step 3's deferred apply
  reap fires only here") and line 425 ("the same reap handling at the stage-aware moment step 3
  fixes") — adjust "deferred apply reap" to cover both.

### 8. `fab-continue.md` — manual review re-runs stay fresh (one clause)

Manual `/fab-continue` is a one-stage sequencer; a manual review re-run after rework is a
**separate invocation** with no surviving handle, so it keeps dispatching a fresh review worker.
Say so in **one clause** where Review Behavior describes dispatch (the blockquote at line 176,
"This section is the review block — it always runs in a dispatched sub-agent…"), so the manual path
and the driver path do not look inconsistent. Suggested shape: "…a manual `/fab-continue` review
always dispatches a fresh worker — only the drivers' Auto-Rework Loop continues its reviewer across
cycles (`_pipeline.md` § Auto-Rework Loop item 4)".

Also check, and adjust only if now wrong:

- Normal Flow Step 1 dispatch contract item 3 (line 71): "Target the named Behavior section of this
  file in a fresh worker" — still true for `/fab-continue` (it never continues). Leave.
- § Verdict **Pass** (line 184): "This is also the moment `_preamble.md` § CLI-Adapter Dispatch
  step 3 defers the apply pane's reap to — take that action there if it applies." Still true (the
  manual apply pane is reaped at review pass). The manual review pane is reaped at done-read per the
  new table row, so no review clause is needed here. Leave unless the final preamble wording makes
  it misleading.

### 9. `_review.md` — one line under Review Agent Dispatch

Under `## Review Agent Dispatch` (line 47), add one line: a **continued** reviewer (a re-review
delivered to the same worker by the Auto-Rework Loop) re-runs this whole procedure on the current
diff — it re-resolves the base, re-computes the diff, re-reads `plan.md`, and returns a complete
findings set; its earlier findings are context, not a checklist. Point at `_preamble.md` § Worker
Continuation as the owner of the continuation prompt rules rather than restating them
(owner-or-pointer).

### 10. `_cli-fab-pane.md` — keep the CLI reference stage-accurate (wording only)

No command changes. Two sentences currently describe continuation and deferred reap as apply-only
and become inaccurate:

- § deliver, `--prompt-file` bullet (line 278): "…delivers it into the still-live apply pane instead
  of paying a cold start." → the still-live apply **or review** pane (or "the stage's still-live
  pane"). The parenthetical describing the prompt content ("triaged findings + rework action + the
  re-read-from-disk instruction") is the apply prompt; make it neutral or point at the owner.
- § reap (line 353): "WHEN the pipeline calls it — and, for the deferred apply reap, WHETHER — is
  wiring…" → "for a deferred reap (apply, review)".

`fab dispatch deliver --help` (Go) uses `apply` in its example and stays as is — no Go change.

### 11. Memory — `docs/memory/pipeline/execution-skills.md` (rewrite, not append)

Memory is present-truth; rewrite the affected passages rather than appending a changelog.

- Paragraph "**Apply-worker continuation (native and pane arms — full lane only) (tv3g, 3oz7)**"
  and its bullets (lines 113–121): becomes worker continuation covering **apply and review**. Naming
  adds `review-{id}`; the Continuation bullets add the review prompt's content rules (re-compute the
  diff, re-read `plan.md`, full review of the current state, complete findings set, obligations 1
  and 3, no context files); Release covers both workers and both deferred reaps; the Scope guard
  bullet ("Review workers are never named, never resumed, and never delivered into — item 4's
  fresh-worker rule is reviewer-independence design and is untouched (pag2)") is replaced by the new
  scope (apply: full lane; review: both lanes; loop only; manual `/fab-continue` always fresh;
  headless non-resumable).
- Paragraph "**Per-cycle rework choreography (stated once, f071)**" (line 111): item 4 is now a
  resume-first re-review.
- "**Light-lane execution loci**" (line 109): wherever it says review is a fresh worker.
- Rework-option bullets (lines 218–220): "dispatches a fresh review agent for re-review" ×3 —
  these describe the manual `/fab-continue` rework menu; check which path each sentence describes.
  If manual, "fresh" stays true (say so only if needed); if it describes the driver loop, fix.
- Design Decision "**Apply-Worker Continuation Spans the Native and Pane Arms, With a Mandatory
  Fresh Fallback**" (lines 477–481): rewrite so review continuation is part of the decision (retitle
  to cover both workers). Remove "review workers are excluded — they stay fresh every cycle" from
  **Decision**, remove "Reviewer independence is a separate design property, so apply reuse must not
  touch it" from **Why**, and remove "Reusing the review worker too (destroys the
  reviewer-independence the fresh-worker rule exists for)" from **Rejected**. Record the trade-off
  in **Why**: a continued reviewer is not independent of its own earlier verdict; accepted for speed
  and simplicity (user decision 2026-12-03; re-reviews measured at a 6.3 min median vs 5.1 min for
  first reviews although the rework delta is small); mitigated by the forced full re-review of the
  current state. Add to **Rejected**: continuing the reviewer only for "fix code" and dispatching
  fresh for plan/requirements revisions (a branch on rework type; the user chose one simple rule).
  Add this change to the entry's attribution line in the file's existing style.
- Design Decision "**Review Never Runs Inline in Either Lane**" (lines 537–541): keep the decision
  (review stays **dispatched**, never inline — independence from the apply author). Change only the
  reuse claim: "stays a fresh dispatched worker" → stays a dispatched worker; the first review is
  fresh and re-reviews continue it. Keep **Rejected**: inline review in the light lane.
- Line 472 (the `_pipeline.md` extraction decision) restates the choreography — check for "fresh
  re-review" and fix.

### 12. Memory — `docs/memory/runtime/dispatch.md`

- § `fab dispatch reap` (line 591): "Every stage but apply is reaped immediately after its `done`
  result is read. The **apply** pane is not…" — review now joins apply as a deferred reap inside the
  rework loop (until review passes or the loop exhausts), gated on the arm the same way.
- Design Decision "**Stage-aware reap timing is wiring, not a Go guard change**" (lines 987–991):
  the **Decision** line says "apply after review passes, every other stage on done-read" — add
  review (deferred until review passes or the loop exhausts, when a rework loop is running). The
  decision itself (wiring, `DecideReap` untouched) is unchanged and is reinforced: a second deferred
  stage needed no Go change.
- Line 295 (pane stacking): "The apply pane outlives its `done` result until review passes, so the
  review worker always stacks under it…" stays true. Optionally note that the review pane now also
  outlives its `done` result across rework cycles, so a rework cycle opens no new pane on the
  continuation path. Only add this if it reads as present-truth, not narration.
- Line 25 and any other sentence that says only apply is continued/deferred — sweep.

### 13. Specs — `docs/specs/harness-adapters.md`, `docs/specs/skills.md`, `docs/specs/glossary.md`

- `harness-adapters.md` lines ~100–111: "Scope is **apply inside the rework loop only** — review
  workers are deliberately never named or continued (reviewer independence)…" → apply and review
  inside the rework loop. Lines ~118–126: "**apply-only scope** (review workers are never resumed,
  reviewer independence intact)" → both. Lines ~358–366 (reap moment "is **stage-aware**: for every
  stage except **apply**…") → apply and review. Line 35 mentions stage-aware reap timing — check.
  This spec has dated amendment notes in places; follow the file's existing convention for recording
  an amendment (user decision 2026-12-03).
- `skills.md`: line 73 ("Worker continuation (apply rework only)"), line 115 ("ALWAYS a fresh
  dispatched worker, both lanes"), line 117 ("fresh review each cycle"), line 532 ("review (fresh
  dispatched worker in both lanes)"), line 548 ("fresh context, in BOTH lanes"), line 550 ("spawn
  fresh sub-agent for re-review"), line 598 ("Re-review via fresh…"), line 805 ("runs in a fresh
  context"). Keep "dispatched in both lanes" and "separate context from the applying agent" (true);
  fix every claim that a **re-review** is a fresh worker in the driver loop. Line 805 is in the
  `/fab-continue` section — a manual review is still fresh; leave if it describes that path.
- `glossary.md` line 34, entry **Worker continuation**: "Reusing the **apply** worker across
  auto-rework cycles…" and "Review workers are never continued" → covers apply and review workers;
  add `review-{id}` and the review continuation's re-review-in-full rule; keep headless
  non-resumable.
- `architecture.md` and `stage-models.md`: no hit at intake time for a fresh-review claim; re-grep
  and leave if still clean.

### 14. User-facing docs — `README.md` and `docs/site/workflows.md`

Both state that each re-review uses a fresh sub-agent, which becomes false:

- `README.md` line 383: "`/fab-fff` and `/fab-ff` auto-loop between apply and review (up to 3
  cycles) - each re-review uses a fresh sub-agent."
- `docs/site/workflows.md` line 81: "…spawns a fresh sub-agent, up to 3 cycles) before escalating
  to you:".

Make the minimal wording fix in each (the reviewer is a separate sub-agent; re-reviews continue it).
Constitution § Toolkit Standards requires checking README.md and docs/site/ changes against the
governing standard first: run `shll standards readme-extraction` and confirm the one-sentence edits
do not disturb the structure it governs.

### Non-goals

- **No Go change.** `fab dispatch deliver` already accepts the review stage. If unsure, verify with
  a test dispatch record; do not edit `src/go/`.
- **No change to the cycle-count choreography** (items 1, 2, 3, 5; the `finish apply` re-entry; the
  `iterations` counter).
- **No `fab-adopt.md` change beyond what it inherits from the loop.** `/fab-adopt` consumes the
  Auto-Rework Loop and the preamble's naming rule, so it inherits review continuation without an
  edit. Read its Step 3 and error rows to confirm nothing contradicts; fix only a contradiction.
- **No hydrate change** (P2), no `_preamble.md` restructuring (L1), no cleanup of the Go citations
  in the cycle-count invariant (C1), no prose trimming beyond what these edits need (S1).
- **No migration**: nothing in user data (`.status.yaml`, config, archive layout) changes.

### Verification

- `go test ./...` under `src/go/fab-kit` and `src/go/fab` for the guards that read `src/kit/skills`
  (`src/go/fab-kit/internal/skills_test.go`, `src/go/fab/cmd/fab/fab_help_test.go`,
  `src/go/fab/internal/resolve/resolve_test.go`, the deployed-content citation guard under
  `src/go/fab-kit/cmd/fab/`). No Go source changes, so these only confirm the prose edits broke no
  guard.
- Repo-wide grep after the edits, expecting no stale claim outside historical files
  (`log.md`, `log.seed.md`, `src/kit/migrations/`, `docs/findings/`, `docs/specs/findings/`,
  `fab/changes/`, `fab/plans/`):

  ```bash
  git grep -n -i -E "fresh re-?review|never (named|continued|resumed)|never reuse a prior review|reviewer.independen|apply-only scope|fresh (review|sub-?agent)" -- src/kit docs/specs docs/memory docs/site README.md
  ```

  Every remaining hit must be true as written (e.g. "the first review is a fresh dispatch", "manual
  `/fab-continue` dispatches fresh").
- `fab docs-index --check` (or the repo's usual index check) if any memory file's description line
  changed.

## Affected Memory

- `pipeline/execution-skills`: (modify) Worker continuation now covers the review worker (naming `review-{id}`, review continuation prompt rules, release and deferred reap, scope in both lanes); Design Decision on continuation rewritten with review included and the reviewer-independence trade-off recorded; "Review Never Runs Inline" keeps the dispatch rule and drops the always-fresh claim
- `runtime/dispatch`: (modify) Reap timing: review joins apply as a deferred reap inside the rework loop; "Stage-aware reap timing is wiring" decision updated to name both deferred stages

## Impact

- **Skill sources** (`src/kit/skills/`): `_pipeline.md` (Step 2, § Light Lane, Auto-Rework Loop
  item 4, § Worker release, Shared Error Handling row), `_preamble.md` (§ Worker Continuation,
  § Pane-arm continuation, § CLI-Adapter Dispatch step 1 pane bullet / step 3 reap table and gate
  paragraph / pane-mode bullet), `fab-continue.md` (one clause in Review Behavior), `_review.md`
  (one line), `_cli-fab-pane.md` (two wording fixes).
- **Docs**: `docs/memory/pipeline/execution-skills.md`, `docs/memory/runtime/dispatch.md`,
  `docs/specs/harness-adapters.md`, `docs/specs/skills.md`, `docs/specs/glossary.md`, `README.md`,
  `docs/site/workflows.md`.
- **Go**: none. **Migrations**: none. **Config / `.status.yaml` schema**: none.
- **Runtime behaviour**: `/fab-ff`, `/fab-fff` and autonomous `/fab-adopt` re-reviews reuse the
  review worker in both lanes. Manual `/fab-continue` is unchanged.
- **Pane arm**: during a rework run the review pane now stays on screen between cycles (stacked
  under the apply pane in the full lane) instead of being reaped and re-opened each cycle. On the
  continuation path a rework cycle opens no new pane. On a fresh fallback while the other pane is
  alive, `fab dispatch open` places the new pane by its existing rules (stack under the last
  recorded pane, demote to a manual window below the geometry floor) — existing behaviour, no
  change needed, but it is the case to keep in mind when wording the fallback.
- **This repo's own pipeline** keeps using the pinned released kit (`fab/.fab-version`), so the new
  behaviour is not exercised by fab-kit's own runs until a release and `fab-kit upgrade-repo`
  (the plan's U1, the user's action after P2).
- **Sequencing**: P2 (hydrate in the apply worker) rewrites the same `_preamble.md` and
  `_pipeline.md` sections next, and L1 later moves them into a `_dispatch` helper. Keep the P1 text
  structured so each worker's rules are separable (apply vs review), which is what P2 extends.

## Open Questions

None. The plan's Decisions settle the design, and the remaining choices are recorded as assumptions
below.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | The review worker is always continued across rework cycles, whatever rework action was chosen; fresh dispatch only when unreachable | Plan § Decisions, user decision 2026-12-03, restated in the P1 Brief | S:95 R:80 A:95 D:95 |
| 2 | Certain | No Go change: `fab dispatch deliver <change> review --prompt-file …` already works | Plan § Current state says so; confirmed at HEAD that `dispatch_deliver.go` has no stage check (guards: headless record, dead pane, missing prompt file, mid-stage worker) | S:90 R:85 A:95 D:95 |
| 3 | Certain | Native handle is `review-{id}` (4-char change ID), named at Step 2 in both lanes; pane continuation prompt file is `.fab-dispatch/{id}/review-continuation.md` | Both names are given verbatim in the P1 Brief and mirror `apply-{id}` / `apply-continuation.md` | S:95 R:90 A:95 D:95 |
| 4 | Certain | Manual `/fab-continue` review re-runs keep dispatching fresh; one clause in Review Behavior says so | P1 Brief states it; separate invocations hold no handle | S:95 R:90 A:95 D:95 |
| 5 | Certain | Design Decision "Review Never Runs Inline in Either Lane" is kept; only its always-fresh claim changes | Plan § Current state: "keep: review stays dispatched; only its reuse changes" | S:90 R:85 A:90 D:90 |
| 6 | Certain | The memory trade-off entry records: a continued reviewer is not independent of its own earlier verdict; accepted for speed and simplicity, user decision 2026-12-03; "Reusing the review worker too" leaves Rejected | P1 Brief gives this wording | S:95 R:90 A:95 D:95 |
| 7 | Confident | A manual `/fab-continue` review pane is still reaped at done-read (pass or fail); only a sequencer running the rework loop defers the review reap | The Brief says "reap when review passes or the loop exhausts"; a manual invocation has no loop and never continues its reviewer, so deferring would leave a pane nothing reaps. One obvious reading, easy to reword | S:65 R:80 A:80 D:75 |
| 8 | Confident | The review continuation prompt carries the re-review instructions only (re-compute diff, re-read `plan.md` and sequencer-edited files, full review, complete findings set, obligations 1 and 3, block contract); it carries no list of "what was fixed" for the reviewer to tick off | The Brief enumerates the content rules and the Decision says earlier findings are context, not a checklist; a fix list would push the reviewer toward check-off. Prose only, easily revised | S:70 R:85 A:75 D:70 |
| 9 | Certain | `docs/memory/runtime/dispatch.md` is updated although the P1 Brief names only `execution-skills.md` | It documents reap timing as apply-only, which P1 changes; plan rule 5 and `code-quality.md` § Sibling Sweeps put the memory file documenting the behaviour in the sweep class even when unlisted | S:65 R:85 A:85 D:80 |
| 10 | Confident | `README.md` and `docs/site/workflows.md` each get a one-sentence fix ("each re-review uses a fresh sub-agent" becomes false), after checking `shll standards readme-extraction` | Not named in the Brief, but leaving a false user-facing claim is a documentation-accuracy must-fix under this repo's review rules; trivially reversible | S:55 R:90 A:80 D:75 |
| 11 | Certain | `docs/specs/glossary.md` (Worker continuation entry) is updated alongside `harness-adapters.md` and `skills.md` | Brief names two specs "wherever they say review is always fresh"; plan rule 5 lists `glossary.md` in the aggregate sweep and its entry says "Review workers are never continued" | S:70 R:90 A:90 D:85 |
| 12 | Confident | `_cli-fab-pane.md` gets two wording fixes (deliver's "still-live apply pane", reap's "deferred apply reap") with no signature change | The CLI reference would otherwise describe continuation and deferred reap as apply-only; wording-only, no Go change so plan rule 7 is not triggered | S:60 R:90 A:80 D:75 |
| 13 | Certain | `fab-adopt.md` is not edited; it inherits review continuation through `_pipeline.md` § Auto-Rework Loop and the preamble's naming rule (which already lists `/fab-adopt` as a partial consumer) | Brief non-goal: "fab-adopt changes beyond what it inherits from the loop"; apply confirms nothing in its Step 3 contradicts | S:75 R:85 A:80 D:80 |
| 14 | Certain | The deferred review reap is gated on the arm exactly like the apply reap: only when the review launch landed on pane (`.fab-dispatch/{id}/review.yaml` exists with a `pane:`); the gate is stated once for both deferred reaps | Brief: "gated on the arm exactly like the apply reap"; a missing record is a real `reap` error on the native arm. Stating it once follows owner-or-pointer | S:85 R:80 A:90 D:85 |
| 15 | Certain | The cycle-count invariant blockquote and its `status.go` citations are left untouched | Brief non-goal (cycle-count choreography); the citations are C1 item 2's to fix, and C1 runs after P2 | S:80 R:90 A:85 D:85 |

15 assumptions (11 certain, 4 confident, 0 tentative, 0 unresolved).
