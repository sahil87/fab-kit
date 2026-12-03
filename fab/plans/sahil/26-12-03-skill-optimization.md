# Skill optimization: worker reuse, lighter loads, leaner prose

> Plan doc, written 2026-12-03 after a `/fab-discuss` audit of all 39 files in `src/kit/skills/`
> (~700 KB). Four parallel Opus sub-agents read every file in full and checked each command, flag
> and config key against a binary built from source (v2.32.3). Stage timings come from the 536
> `.status.yaml` files under `fab/changes/`. Written to be executed by the operator; each step is
> one fab change started from its **Brief** below.
>
> **Baseline**: commit `a6baa207` (v2.32.3). Line refs are baseline refs. Re-verify them against
> HEAD before editing: earlier steps shift lines in `_preamble.md`, `_pipeline.md` and
> `fab-continue.md`.

**Problem.** Three things make the pipeline slower and more expensive than it needs to be:

1. **Workers start cold more often than they need to.** Every re-review dispatches a fresh
   reviewer, and every full-lane hydrate dispatches a fresh worker. Each one re-reads the
   always-load layer, the change artifacts and the diff before doing any work.
2. **Every skill loads text it never uses.** `_preamble.md` (54 KB) is loaded by every skill and
   every dispatched worker, yet 33.6 KB of it is stage-dispatch machinery that only the five
   pipeline drivers use. A dispatched worker loads about 99 KB of skill text; about 42 KB is
   needed. `_cli-fab.md` (97 KB) is read whole whenever an agent follows a "see `_cli-fab` § X"
   pointer to use 2–6 KB of it.
3. **The prose has drifted and repeated itself.** The same rule is stated in up to six places,
   about 90 history fragments survive in the CLI references, and the audit found 13
   doc-versus-binary drift items plus a dozen dead or contradictory instructions.

Target: roughly 700 KB → 450 KB of skill text, with a dispatched worker loading ~42 KB instead of
~99 KB, and no contract lost.

---

## Decisions (binding for every step)

| Decision | Choice | Why |
|---|---|---|
| **Review worker is always continued** | Across rework cycles the sequencer re-uses the same review worker (native handle `review-{id}`, or the still-live review pane). No exception by rework type: "fix code", "revise plan" and "revise requirements" all continue the reviewer. A fresh reviewer is dispatched only when the old one is unreachable | User decision (2026-12-03): keep the rule simple. Re-reviews currently cost as much as first reviews (median 6.3 vs 5.1 min, >5-task changes since 2026-08-10) although the rework delta is small |
| **Hydrate always runs in the apply worker** | Full lane: the sequencer hands hydrate to the still-live apply worker (native `apply-{id}`, or the apply pane). Light lane is unchanged (already inline). A fresh hydrate worker is dispatched only when the apply worker is unreachable | User decision (2026-12-03). Hydrate in the author's context already works in the light lane: ≤5-task hydrate fell from a 3.1 to a 1.2 min median after it moved inline. The author knows the rationale Design Decisions need. apply and hydrate map to the same gig role (`worker`), so no profile is lost |
| Continuation is an optimization, never correctness | Every unreachable case (session restarted, pane reaped or dead, send or delivery fails, headless arm) falls back to a fresh dispatch with the full dispatch-prompt obligations | Same rule apply continuation already has (`_preamble.md` § Worker Continuation). Keeps Constitution III |
| Continuation prompts force a re-read | A continued reviewer re-computes the diff and re-reads `plan.md` from disk and reviews the **current** state, treating its own earlier findings as context, not a checklist. A continued apply worker doing hydrate re-reads `plan.md` (the reviewer edits it) | A continued worker's in-context copies are stale by the time the next message arrives |
| Pane lifetimes | The apply pane lives until hydrate is done; the review pane lives until review passes or the loop exhausts | Follows from the two decisions above |
| Owner-or-pointer holds | Every rule moved or trimmed keeps exactly one owner; everything else points at it (`fab/project/code-quality.md` § Anti-Patterns) | The drift mechanism this plan exists to remove |
| Deployed content cites no fab-kit-only path | No `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*` citation in `src/kit/**` (Constitution V) | About 20 `internal/…` and `status.go:NNN` citations exist today |
| Load-structure first, prose second | Steps that change what is loaded (L*) land before the prose sweeps (S*) | Largest saving per unit of risk: mostly moving text, not rewriting it |
| **fab runs no mutating git operation** | Checkout, branch create/rename, commit, rebase and push stay in skill prose, run by the agent. `fab` may read git state (refs, merge-base) | User decision (2026-12-03). Rules out moving branch creation (former B2) and rebase/push (former B4) into the binary |
| Keep `git-pr.md` step numbers | Shorten the content of Steps 0, 0b, 1, 2, 3a, 3a-bis, 3a-ter, 3b, 3c, 3d, 4b, 4c; never renumber them | `_pipeline.md` § PR Boundary Procedure points into them by number |

---

## Current state (verified 2026-12-03)

- **fab-kit** at v2.32.3 (`a6baa207`). `fab/.fab-version` pins the repo's own `fab` to a released
  version (2.32.2 since #717), so plain `fab … --help` in a checkout reflects the pin, not `src/`.
  For doc-vs-binary checks, build from source (`go build -o <scratch>/fab ./src/go/fab/cmd/fab`)
  and use that binary.
- **Stage timings** (medians, `/fab-ff` + `/fab-fff` runs, >5 tasks, since 2026-08-10):

  | Stage | Median |
  |---|---|
  | First review | 5.1 min |
  | Re-review after rework | 6.3 min |
  | Rework apply before apply continuation shipped | 5.7 min |
  | Rework apply after | 3.7 min |
  | Hydrate (fresh worker) | 5.6 min |
  | Hydrate inline, ≤5-task changes (before → after light lane) | 3.1 → 1.2 min |

  32% of full-lane runs rework (22 of 69), averaging 0.46 extra cycles per run.
- **Dispatch records are keyed per stage**: `.fab-dispatch/{id}/{stage}.yaml` holds `pane`,
  `window`, `server`, `pane_pid`, `delivered`. `fab dispatch deliver <change> <stage>
  [--prompt-file]` is **not** stage-restricted in Go; it refuses only a headless record, a dead
  pane, a missing prompt file, and a delivered worker with no result (mid-stage). So a review
  continuation needs no Go change. Hydrate-in-apply-pane does (see P2): there is no hydrate record
  for the apply pane, so `status`/`wait`/`reap` on `hydrate` would find nothing.
- **Reap** (`internal/dispatch/reap.go` `DecideReap`) acts only on a pane record in state `done`
  with `dispatch.reap_done: true`. A missing record is a real error, not a no-op.
- **Load map** (bytes): `_preamble` 54,149 · `_cli-fab` 97,400 · `_cli-fab-pane` 73,759 ·
  `_cli-agents` 34,876 · `fab-continue` 34,026 · `_pipeline` 26,747 · `_generation` 15,073 ·
  `_review` 11,822 · `_srad` 10,899. No skill declares any `_cli-*` helper in `helpers:`.
- **Memory that the pane-reuse decisions reverse** (must be rewritten, not appended to):
  `docs/memory/pipeline/execution-skills.md` Design Decisions "Apply-Worker Continuation Spans the
  Native and Pane Arms…" (its **Rejected**: "Reusing the review worker too") and "Review Never
  Runs Inline in Either Lane" (keep: review stays dispatched; only its reuse changes);
  `docs/memory/runtime/dispatch.md` "Stage-aware reap timing is wiring, not a Go guard change".

---

## Rules for the operator executing this plan

1. Each step except U1 is one fab change, started with `/fab-new` in fab-kit using the step's
   **Brief** as the description. Spawn with this plan's path
   (`fab/plans/sahil/26-12-03-skill-optimization.md`) so the agent can read the Decisions, Current
   state and its Brief.
2. Steps marked **user gate** stop and ask before apply. Everything else proceeds when its
   dependencies are merged.
3. Merge mode: `cherry-pick-ladder` (PRs created, merged after the user's review).
4. Steps that edit the same files run in order, never in parallel. The order is the **Steps and
   dependencies** table, top to bottom, except where the "Parallel with" column says otherwise.
5. Every step edits `src/kit/skills/`, never `.claude/skills/` or `.agents/skills/`. Every step
   that changes a skill's behaviour sweeps its memory file and the aggregate specs (`skills.md`,
   `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) up front
   (`fab/project/code-quality.md` § Sibling Sweeps).
6. Prose-only steps (L*, S*, C1) must not change behaviour. If an agent finds a sentence it is
   unsure is load-bearing, it keeps it and notes it in the PR body.
7. A Go change ships tests and updates the owning CLI reference (`_cli-fab.md` or
   `_cli-fab-pane.md`) in the same change.
8. U1 is the user's. The operator reminds the user once and does not do it.

---

## Steps and dependencies

| ID | Step | Depends on | Parallel with | Size | Gate |
|---|---|---|---|---|---|
| **P1** | Continue the review worker across rework cycles | — | — | M | — |
| **P2** | Hydrate runs in the apply worker (incl. `fab dispatch open --reuse-pane`) | P1 | — | M | — |
| **C1** | Correctness fixes (drift, dead code, contradictions) | P2 | G1 | M | — |
| **G1** | Small Go fixes surfaced by the audit | — | C1, P1, P2 | S | — |
| **L1** | Move dispatch machinery out of `_preamble.md` into a new `_dispatch` helper; fix helper declarations | C1 | — | M | — |
| **L2** | Split `_generation.md` by consumer | L1 | — | S | — |
| **L3** | Split `_cli-fab.md` by consumer (constitution amendment, approved 2026-12-03) | L1 | L2 | M | — |
| **O1** | Teach `/internal-skill-optimize` the signals this audit used | — | anything | S | — |
| **S1** | Prose sweep: pipeline core | L2, O1 | — | M | — |
| **S2** | Prose sweep: CLI references | L3, O1 | S3, S4 | L | — |
| **S3** | Prose sweep: intake and git skills | L1, O1 | S2, S4 | M | — |
| **S4** | Prose sweep: docs, code and internal skills | L1, O1 | S2, S3 | M | — |
| **B1** | `fab resolve --base-branch` | — | S* (rebases after) | S | — |
| **B3** | `fab change archive`/`restore` print their own report | — | — | S | — |
| **R1** | Remove the ship-time Copilot review request from `/git-pr` | — | P1, P2, C1 | S | — |
| **U1** | Release fab-kit with P2, then `fab-kit upgrade-repo` in fab-kit (bumps `fab/.fab-version`) so this repo's own runs use the new pipeline | P2 merged | — | XS | **user action** |

P1 and P2 come first because they are what the user asked for and they rewrite the same sections
(`_preamble.md` § Worker Continuation, `_pipeline.md` § Auto-Rework Loop and Step 3) that L1 later
moves. Moving text before rewriting it would make both steps harder to review. B* steps are
independent of the prose work; each one deletes the prose it replaces, so if an S* step is in
flight on the same file, the later of the two rebases.

---

## Briefs

### P1 — Continue the review worker across rework cycles

Make the auto-rework loop reuse its review worker the way it already reuses its apply worker.

- `_pipeline.md` § Auto-Rework Loop item 4 ("Fresh re-review … Never reuse a prior review worker's
  context", ~line 190): replace with a resume-first re-review, mirroring item 3. Native: name the
  first review worker `review-{id}` at Step 2 dispatch (both lanes; review is dispatched in both)
  and continue it with SendMessage. Pane: deliver a continuation prompt into the still-live review
  pane with `fab dispatch deliver <change> review --prompt-file .fab-dispatch/{id}/review-continuation.md`.
  Fall back to a fresh dispatch on any unreachable case. Always continue, whatever rework action
  item 2 chose.
- `_preamble.md` § Worker Continuation (~lines 331–359): widen the scope guard ("Review workers
  are never named and never continued", ~line 350) to cover review. Add the review continuation
  prompt's content rules: re-compute the diff against the base, re-read `plan.md` and any file the
  sequencer edited, review the current state in full (every `_review.md` check, not only the
  previous findings), return a complete findings set. It carries Dispatch-Prompt Obligations 1 and
  3 and the block contract; it does not re-carry the standard context files. Profile fixity applies.
- `_preamble.md` § CLI-Adapter Dispatch step 3 reap table (~line 382): review joins apply as a
  deferred reap. Reap the review pane when review passes or the loop exhausts, gated on the arm
  exactly like the apply reap (only when review landed on the pane arm).
- `_pipeline.md` § Light Lane bullet "Dispatched" (~line 162) and § Worker release (~line 193):
  continuation now applies to review in **both** lanes (the light lane has a dispatched reviewer);
  release the review worker at the same moments.
- `fab-continue.md`: manual `/fab-continue` review re-runs are separate invocations; they keep
  dispatching fresh. Say so in one clause where Review Behavior describes dispatch, so the two
  paths do not look inconsistent.
- `_review.md`: add one line under Review Agent Dispatch that a continued reviewer re-runs the
  whole procedure on the current diff.
- Memory: rewrite `docs/memory/pipeline/execution-skills.md` Design Decision "Apply-Worker
  Continuation Spans the Native and Pane Arms…" so review continuation is part of the decision and
  "Reusing the review worker too" leaves **Rejected**; record the trade-off (a continued reviewer
  is not independent of its own earlier verdict; accepted for speed and simplicity, user decision
  2026-12-03). Update `docs/specs/harness-adapters.md` and `docs/specs/skills.md` wherever they say
  review is always fresh.
- Non-goals: any Go change (`deliver` already accepts the review stage; verify with a test
  dispatch record if unsure); changing the cycle-count choreography; `fab-adopt` changes beyond
  what it inherits from the loop.

### P2 — Hydrate runs in the apply worker

Full lane only: hand hydrate to the apply worker instead of dispatching a fresh one.

- **Go** (`src/go/fab/cmd/fab/dispatch_open.go` + `internal/dispatch`): add
  `fab dispatch open <change> <stage> --reuse-pane <from-stage>`. It reads `<from-stage>`'s record,
  refuses unless that record is a pane record in state `done` whose pane is alive
  (identity-checked by `pane_pid`), then writes a `<stage>` record carrying the same `pane`,
  `window`, `server`, `pane_pid`, with `delivered` unset, and persists the stdin prompt as
  `{stage}-prompt.md`. It spawns nothing. After it, the normal `ready` → `deliver` → `wait` → reap
  sequence works on `<stage>` unchanged. Refusals name the fallback (`fab dispatch open` without
  the flag). Tests: happy path, headless source, missing source, source not done, dead or aliased
  pane, target record already running. Update `_cli-fab-pane.md` § open and `--help`.
- **Reap**: once hydrate has taken over the pane, the apply record must not be reaped separately.
  Define it in `_preamble.md` § CLI-Adapter Dispatch step 3: the deferred apply reap moves from
  "review passes" to "hydrate done", and is satisfied by reaping the hydrate record when the pane
  was reused. Decide in apply whether `reap` on the apply record afterwards should report
  `already dead` (exit 0) or be skipped by the skill; prefer the one that keeps `reap`'s Go guard
  untouched.
- **Native arm**: hydrate sends the Hydrate Behavior instruction to `apply-{id}` with SendMessage.
  The message carries obligations 1 and 3, the block contract, and "re-read `plan.md` and the
  memory files you will edit from disk".
- `_pipeline.md` Step 3 (~line 220) FULL lane: resume-first, as above; fresh dispatch as fallback.
  `_pipeline.md` § Worker release (~line 193): the apply worker is released after hydrate, not
  after review passes. `_preamble.md` § Worker Continuation scope guard: apply's continuation now
  covers its rework cycles **and** hydrate. Profile fixity: hydrate inherits the apply worker's
  profile (same gig role, so nothing changes in practice; say so).
- `fab-continue.md` Hydrate Behavior blockquote (~line 200): note that in the `/fab-ff`/`/fab-fff`
  full lane the block may run in the continued apply worker.
- Memory and specs: `docs/memory/pipeline/execution-skills.md` (continuation decision, light-lane
  section), `docs/memory/runtime/dispatch.md` (new flag; reap-timing decision),
  `docs/specs/harness-adapters.md`, `docs/specs/stage-models.md` if it states hydrate always
  dispatches.
- Non-goals: light-lane changes; `fab-adopt` (it dispatches hydrate through the same Step 3, so it
  inherits the change; check its prose and fix anything that contradicts it).

### C1 — Correctness fixes

One change, no restructuring. Each item names where the truth is.

| # | Where (baseline) | Defect | Fix |
|---|---|---|---|
| 1 | `git-pr-review.md:210-224` | Phase Sub-State Tracking writes `stage_metrics."review-pr".phase`/`reviewer` with `yq`; `StageMetric` (`internal/status/statusfile.go:81`) has no such fields, so the next `fab status` write erases them. `yq` is not in the skill's `allowed-tools` | Delete the section |
| 2 | `_pipeline.md:181-189` | Cycle-count invariant pins `status.go:627`, `status.go:646–660`, `prmeta.go reviewCell`; the increment is now at `status.go:665`, and citing `src/go` from deployed content breaks Constitution V | Keep the rule only: one review `→ active` re-entry per cycle, via item 3's `finish apply`; never `reset review`; this is what makes `fab pr-meta` count cycles |
| 3 | `_cli-fab.md:395` | Documents `tool-default` and `.model` keys; neither exists in Go (`grep -r tool-default src/go` is empty) | Delete; the empty-value refusal names only `unset` (`config.go:1003-1006`) |
| 4 | `_cli-fab.md:395, 410, 451` | `clis:`-era leftovers: "opaque CLI names … quoted YAML mapping keys", "CLI names resolve CLI-neutrally", "project-fence-demoted CLI machinery" | Delete |
| 5 | `_cli-fab.md:302` | "Full schema coverage" omits `consolidate.detectors` and `docs_index.roots` | Add them |
| 6 | `_cli-fab.md` (fab-kit commands) | Undocumented flags: `fab sync --shim`, `fab sync --project`, `fab update --skip-brew-update`; `fab dispatch logs --tail 0` means all | Document |
| 7 | `_cli-agents.md:158` | `gig clis ls` does not exist (`gig clis` lists) | Fix |
| 8 | `_cli-agents.md:198, 217` | agy/kimi described as nesting `sh -c '… -p "$(cat)"'`; gig ships `prompt: flag:-p` and fab adds `-p "$(cat)"` in its own wrap | Fix to match `gig clis show agy|kimi` |
| 9 | `_preamble.md:541` | "The seven change-type names are enumerated in `_cli-fab.md` § fab score" — they are not | List them (feat, fix, refactor, docs, test, ci, chore) under `_cli-fab.md` § fab status `set-change-type` and retarget the pointer |
| 10 | `fab-proceed.md:176` | Cites `_preamble.md` § Confidence Scoring for deferred-Unresolved gate penalties; that section never says it (only `_cli-fab.md:211` does) | Retarget |
| 11 | `_preamble.md:275` vs `fab-proceed.md:207` | Preamble says sub-skills are "never" run through the Skill tool; fab-proceed deliberately hands off to `/fab-fff` that way | Add "except a terminal hand-off" to the preamble rule |
| 12 | `fab-adopt.md:117` | Dispatches ship without `fab dispatch resolve ship`, contradicting `_preamble.md:329` | Add the resolve step (or point at the self-managed-stage dispatch rule) |
| 13 | `docs-hydrate-specs.md:63` | Hand-adds a row to `docs/specs/index.md`; when `docs/specs` is a `docs_index.roots` entry that index is generated | Use `docs-reorg-specs` Step 5's configured/unconfigured branch; read config in Context Loading |
| 14 | `docs-reorg-memory.md:70-92,134-149,223-237`; `docs-hydrate-memory.md:31,195-223` | "Pre-fab-kit tree" compatibility path is stale: the binary now seed-imports a hand-written index on first run (`memoryindex/adoption.go`, `TestDocsIndexAdoption`), which is tier 1, not exit 2 | Reframe as exit-2 remediation (losses after adoption) |
| 15 | Six pointers: `docs-hydrate-memory.md:39,197`, `docs-reorg-memory.md:78`, `docs-distill-memory.md:209`, `fab-continue.md:221`, `docs-reorg-specs.md` rule 1 | Send readers to `_cli-fab` § fab docs-index for first-run adoption semantics, which it never describes | Add one sentence on first-run seed import to `_cli-fab` § fab docs-index |
| 16 | `fab-new.md:168` | Output shows `cover: {cover}`; coverage was dropped from scoring (`score.go:64,444`) | Drop it |
| 17 | `fab-draft.md:51-56` | Points at fab-new's Output block and error table, which fab-draft never loads | Move Pre-flight, Arguments, Output and shared error rows into `_intake.md` as owner; fab-new and fab-draft keep only their tails |
| 18 | `git-pr.md:67` (Step 0b rung 3) | Weaker copy of Go `artifact.InferChangeType` (no docs/test/ci/chore rungs) | Replace with "run `fab status refresh {name}`, then rung 2" |
| 19 | `git-pr.md`, `git-pr-review.md` frontmatter | Run `fab …` but `allowed-tools` lists only `Bash(git:*)`, `Bash(gh:*)` | Add `Bash(fab:*)` (git-branch already has it) |
| 20 | `_generation.md:92-96, 61-62` | "One-release" legacy `spec.md` ingestion from 1.10.0, and the `CHK-NNN` legacy note | Delete |
| 21 | `fab-clarify.md:186-211`; `_preamble.md:267-269` | `[AUTO-MODE]` protocol and Auto Mode have no caller (grep finds only these two files) | Delete both and the preamble pointer |
| 22 | `_srad.md:11-13, 96`; `_preamble.md:525` | Hand-written `_srad` consumer list misses fab-adopt, fab-incognito, code-dedupe, code-reorg | "skills that declare `_srad` in `helpers:`" |
| 23 | `fab-status.md` | Glyph table shows active as `●`; Go `ProgressLine` uses `⏳` while the skill claims to match Go. Line 28 cites a `_preamble` exemption that is not there | Align with Go; fix the citation |
| 24 | `fab-discuss.md:36` | "(intake, spec, plan)" | "(intake, plan)" |
| 25 | `fab-incognito.md` | Stale sizes ("~834 KB … ~36 KB always-load layer") | Drop the numbers |
| 26 | `git-pr.md:217`, `fab-new.md:125`, `git-branch.md:118` | "operator spawn", "operator-set value": `fab operator` was removed (#703) | "a previously recorded value" |
| 27 | `docs-distill-memory.md:176, 318` | "(idempotency — Constitution III)" points at the host repo's constitution | "a fab-kit design principle", as the siblings already say |
| 28 | `internal-consistency-check.md:25` | "Task tool … thoroughness:" | "Agent tool"; thoroughness is prompt wording |
| 29 | `code-dedupe.md:72-78` vs `code-reorg.md` | dedupe logs its invocation; reorg does not | Pick one, apply to both |
| 30 | `_pipeline.md:75` vs `:235` | Two different "Intake not found" messages | One string |
| 31 | `fab-adopt.md:171-175` vs Step 0 `:74` | Error rows say `{default_branch}`, Step 0 says `{base_branch}` | Align |
| 32 | `_cli-fab-pane.md:336` | Logs hint quoted with `'…'`; source prints backticks (`dispatch_logs.go:54`) | Match source |

### G1 — Small Go fixes

- `fab pane open --help` renders `--cli start` instead of `--cli string`: the flag description puts
  `start` in backticks (`pane_open.go:52`). Reword.
- `fab change new --log-args` always logs `"fab-new"` (`change.go:99`), so `/fab-draft` runs are
  recorded as fab-new. Let the caller name the skill; update `fab-draft.md`/`_intake.md` to pass it.
- **Decide in apply, surface in the PR**: `--provider` and the JSON `provider` key were kept "for
  one minor release" from 2.31.0 and still ship in 2.32.3 (`cli_flag.go`, `pane_open.go:144`).
  Remove them, or drop the "one minor release" wording.
- **Leave alone unless the user asks**: the reason string `pane unavailable: no interactive_command`
  (`internal/dispatch/pane_mode.go:149`) names a retired key, but it is an output contract.
- Tests and `_cli-fab*.md` updates per rule 7.

### L1 — `_dispatch` helper; helper declarations

- Create `src/kit/skills/_dispatch.md` from `_preamble.md` lines ~272–520 (Subagent Dispatch,
  Standard Subagent Context, Per-Stage Model Resolution, Worker Continuation, CLI-Adapter Dispatch,
  the pane readiness gate, Dispatch-Prompt Obligations) plus the rk section (~171–189), whose only
  user is the dispatch escalation path. Add `_dispatch` to the `helpers:` allow-list
  (`_preamble.md` § Skill Helper Declaration, ~line 119; the list is closed).
- Keep in `_preamble.md` a ~1.5 KB core that non-driver dispatchers need (fab-proceed's prefix
  steps): dispatch with the Agent tool, `general-purpose`; the five standard context files;
  `model_alias` → the Agent tool `model` parameter; effort as a prompt line; and the rk detection
  rule (`command -v rk` gate, fail silently).
- Declarations: `fab-ff`, `fab-fff`, `fab-adopt` add `_dispatch`. `fab-continue` reads it at the
  point of use (post-intake dispatch), like `_generation`/`_review`. Workers get their obligations
  in the prompt and load nothing extra.
- Drop `_review` from `fab-ff`, `fab-fff`, `fab-adopt` `helpers:` (review is dispatched in both
  lanes and the worker reads `_review.md` itself; fab-adopt only passes `mode: diff-only`).
- Make `_srad` stage-conditional in `fab-continue.md` (intake regeneration and Plan Generation
  only).
- In the moved text, collapse the restatements of `_cli-fab-pane.md` (descent ladder and reason
  strings ~`_preamble.md:372,424`; wait tick and exit 0; pane-reachable states; reap's Go guard;
  no GC; `restart --pane/--headless`) into pointers, and state the per-stage dispatch steps once
  (they appear at `_preamble.md:327,372`, `_pipeline.md:96-100`, `fab-continue.md:69-73`,
  `fab-fff.md:62`). Add one "self-managed stage dispatch (ship/review-pr)" section that
  `fab-fff.md:62-65`, `fab-continue.md:75,85-87` and `fab-adopt.md:117` point at.
- Measure and report bytes loaded for: a non-driver skill, `/fab-ff`, a dispatched worker. Target:
  preamble ~16 KB, worker ~42 KB.
- Specs/memory: `docs/specs/skills.md` § Skill Helpers, `docs/memory/_shared/` context-loading
  convention.
- Non-goals: rewording rules beyond what the move needs (S1 does that).

### L2 — Split `_generation.md` by consumer

Sections today: Intake Generation ~1.5 KB, Plan Generation ~6.9 KB, from-diff procedures ~5.3 KB.
fab-new/fab-draft need only intake; fab-ff/fab-fff and fab-continue apply entry need only plan;
fab-adopt needs only from-diff. Split into three helpers (or point-of-use section reads — pick
whichever keeps the closed `helpers:` list smallest and say why). Update the allow-list,
declarations, `fab-incognito`'s catalogue, and `docs/specs/skills.md`.

### L3 — Split `_cli-fab.md` by consumer

**Amendment approved by the user (2026-12-03).** The constitution's Additional Constraints name
`_cli-fab.md` (core) and `_cli-fab-pane.md` as the owners of command signatures. Amend that
constraint in this change to name the new files (minor version bump; dated HTML comment like the
existing ones).

- Proposed split: `_cli-fab.md` core (~18 KB: calling convention, exit codes, `<change>`, change,
  status, score, preflight, log, resolve, error messages) · `_cli-fab-docs.md` (~3 KB, docs-index)
  · `_cli-fab-pr.md` (~3 KB, pr-meta, pr-sync, impact) · `_cli-fab-lifecycle.md` (~8 KB, workspace
  commands, config, doctor, migrations-status, setup, kit-path). `batch`, `shell-init`, `skill`,
  `help-dump`, `fab-help` become one line each with "see `--help`" (no skill runs them).
- Keep the "router dispatching workspace commands (…)" sentence (`_cli-fab.md:44`) intact: Go tests
  parse it (`src/go/fab-kit/cmd/fab/clifab_doc_test.go`,
  `src/go/fab/cmd/fab/lifecycle_collision_test.go`). `config_retired_test.go` fails if "fab agent"
  appears anywhere in `src/kit/skills`.
- Retarget every "see `_cli-fab` § X" pointer (git-pr, git-pr-review, `_pipeline`, docs-*,
  `_preamble`). Fix the header claim "Loaded selectively via a skill's `helpers: [_cli-fab]`" (no
  skill does that).
- Update `fab/project/code-quality.md` and `fab/project/code-review.md` restatements of the
  ownership rule.

### O1 — Teach `/internal-skill-optimize` the audit's signals

Add four signals to `src/kit/skills/internal-skill-optimize.md`, each with a one-line test:
the same rule repeated within one file; Key Properties tables whose rows restate the body; dangling
pointers (a "§ X" target that does not say what is claimed); unreachable version-skew fallbacks
(deployed skills are never newer than the pinned binary). Also make the cross-skill comparison
available outside batch mode. State its own "content pass skips partials" rule once (it is
repeated ~6 times). Non-goal: running it over the corpus (S* do that).

### S1 — Prose sweep: pipeline core

Files: `_preamble.md`, `_dispatch.md`, `_pipeline.md`, `fab-continue.md`, `fab-ff.md`, `fab-fff.md`,
`fab-proceed.md`, `fab-adopt.md`, `_review.md`, `_generation*.md`. Run `/internal-skill-optimize`
on each, then:

- `fab-continue.md` Hydrate Behavior (~8.2 KB): the "≤500 chars, change-id-free" rule appears four
  times; step 5 duplicates `docs-hydrate-memory.md:129`. Make `templates/memory.md` the owner of
  the FKF writer rules (writers already read it) and point at it; see S4 for the shared self-check.
- `fab-continue.md`: "post-intake stages are dispatched / light lane is the exception / the block
  runs no `fab status`" is stated at ~34, 61, 75, 100, 122, 176-178, 200, 222. State once in Normal
  Flow Step 1. Drop the dead "Path A"/"Paths B/C/D" labels. Step 4's status-command list repeats
  the preamble. The legacy `tasks`/`spec` reset string appears twice; keep the error-table copy.
- `_review.md:55-69`: the default-branch chain runs twice (empty vs vanished base); one branch
  covers both (or B1's command). Drop "owned by the sequencer, restated here" — `_review.md` is the
  owner of the pass/fail rule and the triage tiers (also stated at `_pipeline.md:179`,
  `fab-continue.md:194`).
- `change_type` "carried because preflight does not emit it" appears four times; the dispatch
  procedure owns it.
- `_preamble.md`: Confidence Scoring (~529-553) → two-line pointer at `_cli-fab` § fab score;
  Context Loading :54 config-knob list, :62 "Section 2 above" (it is below), :78-82, §4 duplicating
  fab-continue's Pattern Extraction; `_naming`/`_cli-rk` "not allowed" list; Worktree Directory
  naming (owned by `wt`); history tail at :219.
- `_pipeline.md`: Shared Error Handling restates the steps; Light Lane "v1 is skill-prose only…",
  "today's bracket verbatim", "exactly as before"; :214 restates fab-continue's rework menu.
- `fab-ff.md:34-38`, `fab-fff.md:44-48,97-102`: bracket recaps and "no new recovery rules" rows.
- `fab-proceed.md:106` tail, `:135`, `:188`; `fab-adopt.md:28-30, 99, 192`; `_generation.md`
  rationale blockquotes (:56-62, 150-155, 181-184, 190-195, 215-220).
- Target: `_pipeline` ~21.5 KB, `fab-continue` ~25.5 KB, `fab-proceed` ~15.5 KB, `fab-adopt`
  ~10.3 KB, `_review` ~9.3 KB.

### S2 — Prose sweep: CLI references

Files: `_cli-fab*.md`, `_cli-fab-pane.md`, `_cli-agents.md`, `_cli-external.md`. Rule: keep the
caller-facing contract (signature, exit codes, output forms, refusals, ordering gotchas); drop what
`--help` already prints and how Go does it internally. Compare against a source-built `--help`
dump (see Current state).

- `fab config` section (26 KB): keep cascade order, empty-falls-through, system outranks project,
  scope rule, value-domain table, `upgrade --check` exit, retired keys deleted. Drop the JSON row
  schema essay, fence/anchor mechanics, A/B/C categories, `internal/configupgrade` detail. ~20 KB.
- `_cli-fab-pane.md`: state the two-arm `ready` mechanics and the `deliver` sequence once under
  `fab pane`; dispatch verbs add only their record gates. Restart-alias guard stated five times
  (:108, 254, 336, 343, 370) → once. Drop placement internals (:246-252), `setsid`/`SysProcAttr`,
  wait's `DeriveState`, reap's "why in Go" passages, map's rk delegation internals,
  agent-state version history (:30). Target ~30 KB.
- `_cli-fab.md` workspace exit semantics (:56-67): keep the caller contract, drop sync internals.
  docs-index: keep the `--check` exit table, JSON fields and warning kinds incl. the sampling
  lower-bound rule, the manual/generated marker strings. pr-meta: keep call form, required
  `--type`, empty-stdout rule, marker lines. batch: keep the agent form and refusals.
- `_cli-agents.md` CLI dictionary (:148-230, 11.6 KB): `gig clis show <cli>` owns argv, prompt
  mode, fills; keep only observed quirks (trust walls, kimi box-rune echo, `-p` takes an argument,
  kimi rejects `--yolo` with `-p`). Drop the version-verified claims that conflict with gig's own.
- Narration, all files (~90 fragments): change IDs, PR/issue numbers, "removed in 2.14.0",
  "since 260810-1lah", "legacy {has_fab}", "finding F49", "probed live on 2026-08-10"; retired
  "operator" wording (`_cli-fab-pane.md:3,252`, `_cli-fab.md:65,833`, `_cli-agents.md:3`).
  Retired-agent-keys notice repeated ~10× → once in `_cli-fab` § fab config.
- `internal/…` path citations (Constitution V): `_cli-fab.md` ~298, 311, 395, 435, 451, 458, 460,
  480, 515-520, 583, 601-604, 643, 844, 855; `_cli-fab-pane.md` 97, 116, 324. Keep the behaviour,
  drop the paths.
- Score section: the composite formula and bands are `_srad.md`'s; keep only the penalty curve and
  gate. migrations-status JSON schema is fab-setup's.
- Target: `_cli-fab` total ~38 KB, `_cli-fab-pane` ~30 KB, `_cli-agents` ~22 KB, `_cli-external`
  ~5 KB.
- Do **not** cut: stage_hooks (incl. the post-hook re-run trap), `--or-none` token rules, dispatch
  status state tables, the mid-stage refusal, `delivered` reported even when false, the archive
  soft-skip line, Common Error Messages, the exec contract at `_cli-agents.md:159`.

### S3 — Prose sweep: intake and git skills

Files: `_intake.md`, `_srad.md`, `fab-new.md`, `fab-draft.md`, `fab-clarify.md`, `fab-switch.md`,
`fab-status.md`, `fab-archive.md`, `fab-issue.md`, `fab-help.md`, `fab-discuss.md`,
`fab-incognito.md`, `fab-setup.md`, `git-branch.md`, `git-pr.md`, `git-pr-review.md`.

- Key Properties tables (13 in this slice): delete, keeping rows with unique facts (archive's
  "Leaves uncommitted changes?", fab-issue's "Prompts?", discuss/incognito's "Outputs `Next:`?" —
  fold into the body). Change `_preamble.md:215`'s "Output or Key Properties" to "Output".
- `git-pr.md` (29 KB → ~20 KB): 3a-bis numbered list restating its bash block and "Why here"
  rationale; 3a-ter/3b lease explained twice; 3c "legacy `{has_fab}`" and "degrades gracefully";
  3d restating `_cli-fab` § pr-sync; detached-HEAD check stated twice. Keep step numbers.
- Branch creation stays prose (no-mutating-git decision). `fab-new.md` Step 11 and `git-branch.md`
  Step 4 carry the same 6-case table (~5.6 KB each). Keep `git-branch.md` as owner and trim
  `fab-new`'s copy to the cases it can hit (it always creates a new change's branch), or keep both
  trimmed twins; pointing fab-new at git-branch.md costs more at runtime than the copy. Decide in
  apply and say why. Use B1's `fab resolve --base-branch` once it lands.
- `git-pr.md` 3a-ter/3b (rebase and push) stay prose. Trim, but keep load-bearing: capture the
  lease **before** `git fetch`; push with the explicit `--force-with-lease=<branch>:<oid>`, never
  the bare flag; the remote-divergence STOP; the conflict classification.
- `fab-new.md:107`, `git-branch.md:97`: maintainer HTML comments with change IDs.
- `fab-setup.md`: 1c/1d describe what `fab sync` prints (`scaffold.go:82` prints it itself);
  test_paths marker table repeats Go `detectTestPaths` (keep only JS/TS, .NET, "never bare
  `*test*`"); Next Steps Reference restates the state table; duplicated context loading.
- `fab-archive.md`, `fab-switch.md`: tables documenting what the binary already prints
  (`change.go:209-289`, `resolve.go:158-161`); `fab-switch.md:42` vs `:109` — use `fab change list`.
- `fab-discuss.md`, `fab-incognito.md`: replace hand stage derivation with
  `fab status current-stage`; incognito's "read-blind, not trace-free" stated three times.
- `_srad.md`: the removed Critical Rule denied three times (:40, 57, 80); autonomy table restates
  per-skill postures. `_intake.md`: header mode table repeats Step 8; Step 6 narrates Go's regex
  order. `fab-issue.md`: error rows copying the gate chain.
- "Never hand-merge a generated index" (`git-pr.md:209`, `git-pr-review.md:148`): one-line rule
  plus pointer at `$(fab kit-path)/reference/fkf.md` §5.
- Optional, flag in PR: the 251-byte micro-change line in four skill `description`s (always in the
  skill listing) could shorten to "Not for micro changes (see /fab-new)".

### S4 — Prose sweep: docs, code and internal skills

Files: `docs-hydrate-memory.md`, `docs-hydrate-specs.md`, `docs-reorg-memory.md`,
`docs-reorg-specs.md`, `docs-distill-memory.md`, `code-reorg.md`, `code-dedupe.md`,
`internal-consistency-check.md`, `internal-retrospect.md`, `internal-skill-optimize.md`.

- New helper `_memory-write.md` (~1.5 KB, add to the allow-list): post-write self-check,
  refuse-before-regen guard and its remediation pointer, regen and never hand-merge,
  stub-before-index. Consumers: the three memory skills via `helpers:`, `fab-continue` Hydrate
  Behavior by in-body read. FKF writer rules → `templates/memory.md` as owner (S1 points
  fab-continue at it too). Exit tiers stay in `_cli-fab`.
- `docs-distill-memory.md`: stop reading all of `reference/fkf.md` each run (24.5 KB) — drop the
  read or limit it to §3.2–§3.3; collapse the Step 0 / Context Loading / Step 6 repetition and the
  exclusion set stated five times; delete Key Properties.
- Older-binary fallbacks (`docs-reorg-memory.md:92,309-310`, `docs-distill-memory.md:126-130,297,299`)
  are unreachable because deployed skills come from the pinned binary's own `kit/`. Delete, along
  with the `memory-index` alias pointer in `_cli-fab`.
- `docs-reorg-memory.md`: compatibility path (after C1's reframe) roughly halves; Key Properties;
  Sub-Domain Addressing restating `_preamble` §3; split-file rules restated in Apply; "open
  single-sourcing seam audit" (fab-kit-internal).
- `docs-hydrate-memory.md`: generate mode re-states ingest Steps 3.5–4 (point instead); backfill's
  "body-preserving" stated four times; "`frontmatter.Field` semantics"; migration Change 4 pointer.
- `code-reorg.md`, `code-dedupe.md`: Key Properties (near-identical, internally repeated);
  dedupe's "Verified 2026-07-28", "mirrors the `rk` discipline" narration.
- Targets: distill ~21 KB, reorg-memory ~20 KB, hydrate-memory ~12.5 KB.
- Note: `reference/fkf.md` is a CI-guarded byte copy of `docs/site/fkf.md`; do not edit it here.

### B1 — `fab resolve --base-branch [<change>]`

A read-only query (allowed under the no-mutating-git decision). Expose the chain Go already has
(`impact.ResolveBaseRef`, `impact.go:123`): the recorded base if
its ref resolves, else `origin/HEAD` if it resolves, else `gh repo view` default branch, else
`main`/`master`. Prints the branch name. Replace the six copies of the 3-line probe
(`fab-new.md:130-133`, `git-branch.md:123-129`, `git-pr.md:84-87,92-98`, `_review.md:55-69`,
`fab-adopt.md:52`). Tests for each rung; `_cli-fab.md` § resolve.

### B3 — Archive and restore print their own report

`fab change archive`/`restore` print YAML today (`archive.go`), and `fab-archive.md` carries ~2.5 KB
of YAML-to-report tables. Add a human report (default for TTY or behind `--report`; decide in apply
and keep the YAML for scripts). Keep the dirty-tree disclosure in the skill, compressed to one
sentence.

### R1 — Remove the ship-time Copilot review request

**User decision (2026-12-03)**: fab issues no automated review request at all. Remove the feature,
not just its prose; requesting a review (or setting up a repository rule that does) is the user's
call, made outside fab.

- `src/kit/skills/git-pr.md`: delete Step 4b-bis (Request Copilot Review, ~lines 374–397), the
  Rules bullet "The Copilot review request (Step 4b-bis) is best-effort…" (~431), and the
  4b-bis clause in the Key Properties "Idempotent?" row (~455). Do **not** renumber 4c or any
  other step (`_pipeline.md` points into `git-pr.md` by step number). Check `fab-fff.md`,
  `fab-continue.md` and `_pipeline.md` for any sentence that says ship requests a review.
- `docs/memory/pipeline/execution-skills.md`: delete the "Copilot review request at ship —
  sub-step 4b-bis" paragraph (~line 73) and the Design Decision "Ship-Time Copilot Request Replaces
  the Repository-Setup Premise" (~441–445). Rewrite "`/git-pr-review` Never Requests a Review, Even
  Manually" (~435–439) to present truth: fab issues no review request anywhere; drop its claim that
  the ship-time request recovers the review-feedback share. Record the removal's reason (user
  decision 2026-12-03: fab should not decide when or by whom a PR is reviewed) in that entry's
  **Why**, and move "a fire-and-forget Copilot request at ship" to its **Rejected**.
- Sweep: `git grep -n -i copilot -- src/kit docs/specs docs/memory` (ignore `log.md`,
  `log.seed.md`, `src/kit/migrations/`, `docs/findings/`, `docs/specs/findings/` — historical).
  The glossary and overview mention Copilot only as an example reviewer whose comments
  `/git-pr-review` triages; that stays true and stays.
- Non-goals: `/git-pr-review` (it already never requests); migrations (nothing in user data
  changes).

### U1 — Release and upgrade this repo (user)

After P2 merges, the user releases fab-kit and runs `fab-kit upgrade-repo` in fab-kit, which
bumps `fab/.fab-version`, so fab-kit's own pipeline runs use review continuation and
hydrate-in-apply. The operator does not do this; it reminds the user once.

---

## Open decisions

| Step | Question |
|---|---|
| P2 | After hydrate reuses the apply pane: should the skill skip the apply reap, or should `reap` on the apply record report `already dead` and exit 0? Prefer whichever leaves `DecideReap` untouched |
| L2 | Three helpers vs point-of-use section reads for `_generation` |
| G1 | Remove `--provider` now, or drop the "one minor release" wording |
| B3 | Human report by default on a TTY, or only behind `--report` |
