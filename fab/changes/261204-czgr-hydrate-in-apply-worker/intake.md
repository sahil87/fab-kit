# Intake: Hydrate Runs in the Apply Worker

**Change**: 261204-czgr-hydrate-in-apply-worker
**Created**: 2026-12-04

## Origin

> Execute step P2 (Hydrate runs in the apply worker (incl. `fab dispatch open --reuse-pane`)) of the plan at /home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole plan first (Decisions and Rules bind you), then implement only the P2 Brief.

One-shot `/fab-new`, no prior conversation. The plan (`fab/plans/sahil/26-12-03-skill-optimization.md`, also present in this worktree) is the source of every decision below; its **Decisions** table and **Rules for the operator** bind this change. This is step **P2**. It builds on **P1** (`261203-2izi-continue-review-worker-across-rework`), which made review-worker continuation part of the auto-rework loop and merged to `main` as #724 on 2026-12-04. This branch was then moved onto `main` (`0b9452fb`), so the base branch is `main`.

Plan decisions that bind this change (quoted or closely paraphrased from the plan's Decisions table):

- **Hydrate always runs in the apply worker.** Full lane: the sequencer hands hydrate to the still-live apply worker (native `apply-{id}`, or the apply pane). Light lane is unchanged (already inline). A fresh hydrate worker is dispatched only when the apply worker is unreachable. User decision, 2026-12-03. Evidence: ≤5-task hydrate fell from a 3.1 to a 1.2 min median after it moved inline in the light lane; full-lane fresh-worker hydrate has a 5.6 min median. The author knows the rationale that Design Decisions need. apply and hydrate map to the same gig role (`worker`), so no profile is lost.
- **Continuation is an optimization, never correctness.** Every unreachable case (session restarted, pane reaped or dead, send or delivery fails, headless arm) falls back to a fresh dispatch with the full dispatch-prompt obligations. Keeps Constitution III.
- **Continuation prompts force a re-read.** A continued apply worker doing hydrate re-reads `plan.md` from disk (the reviewer and the sequencer edit it).
- **Pane lifetimes.** The apply pane lives until hydrate is done; the review pane lives until review passes or the loop exhausts.
- **Owner-or-pointer holds.** Every rule moved or trimmed keeps exactly one owner (`fab/project/code-quality.md` § Anti-Patterns).
- **Deployed content cites no fab-kit-only path.** No `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*` citation in `src/kit/**` (Constitution V).
- **fab runs no mutating git operation.** Not touched by this change; do not add any.

Plan rules that apply: edit `src/kit/skills/`, never `.claude/skills/` or `.agents/skills/` (rule 5); sweep the memory file and the aggregate specs up front (rule 5); a Go change ships tests and updates the owning CLI reference, here `_cli-fab-pane.md` (rule 7); merge mode is `cherry-pick-ladder` (rule 3). P2 has no user gate.

## Why

1. **Problem.** In the `/fab-ff`/`/fab-fff` full lane, hydrate is dispatched to a fresh worker. That worker starts cold: it re-reads the always-load layer, `intake.md`, `plan.md`, the affected memory files and the diff before it writes anything. The apply worker that just finished already holds all of that, plus the reasoning behind the implementation that memory Design Decisions are supposed to record. Full-lane hydrate has a 5.6 minute median (`/fab-ff` + `/fab-fff` runs, >5 tasks, since 2026-08-10).
2. **Consequence of not fixing it.** Every full-lane run keeps paying one cold start for hydrate, and the hydrate author keeps reconstructing rationale from artifacts instead of knowing it.
3. **Why this approach.** Hydrate in the author's context is already proven in the light lane (3.1 → 1.2 min median after it moved inline). The apply worker is already kept alive across rework cycles (apply continuation), so the reuse mechanism exists on both resumable arms. The native arm needs only a SendMessage. The pane arm needs one small Go addition, because dispatch records are keyed per stage: there is no `hydrate` record for the apply pane, so `fab dispatch status`/`wait`/`reap` on `hydrate` would find nothing. `fab dispatch open --reuse-pane` writes that record without spawning anything, after which the existing verbs work unchanged.

## What Changes

Baseline note: the plan's line refs are against `a6baa207`. P1 has since shifted them. The refs below were re-verified on 2026-12-04 against the P1 branch tip (`e4a16584`), whose tree is identical to `main` at `0b9452fb`; re-verify again before editing. The deployed copies under `.agents/skills/` come from the pinned 2.32.2 kit and predate P1, so read `src/kit/skills/*.md`, not the deployed copies, for the current text.

### 1. Go: `fab dispatch open <change> <stage> --reuse-pane <from-stage>`

Files: `src/go/fab/cmd/fab/dispatch_open.go` (flag + wiring), `src/go/fab/internal/dispatch` (pure decision, following the `DecideReap` precedent in `internal/dispatch/reap.go`), tests alongside.

New signature: `fab dispatch open <change> <stage> [--server <name>] [--reuse-pane <from-stage>]`.

Behaviour with `--reuse-pane <from-stage>`:

- It **spawns nothing**: no gig query, no mode ladder, no tmux split or window. Today `open` goes through `runDispatchLaunch` (`dispatch_start.go`), which asks gig and launches a pane; the reuse path must not, so it is a separate short path, not a branch deep inside the launch function.
- It loads `.fab-dispatch/{id}/{from-stage}.yaml` and **refuses unless** that record is a **pane** record (`pane:` present), its derived state is **`done`** (`{from-stage}-result.yaml` present) **and** its pane is **alive, identity-checked by `pane_pid`** (the shared `paneWorkerAlive` helper in `dispatch_status.go`; `DerivePaneState` reports `done` on result presence alone, so the liveness check is a separate condition).
- On success it writes `.fab-dispatch/{id}/{stage}.yaml` carrying the **same `pane`, `window`, `server` and `pane_pid`** as the source record, with **`delivered` unset**, and persists the stdin prompt as `{stage}-prompt.md`. It clears a completed prior attempt's stale `{stage}.exit`, `{stage}-result.yaml` and `{stage}.log`, exactly as `open` does today (last-attempt-only).
- **Refuse-if-running on the target**: an existing `{stage}` record that is still running (the existing `priorRunning` rule) is refused, as on plain `open`.
- Every refusal exits non-zero, writes nothing, and **names the fallback**: plain `fab dispatch open <change> <stage>` without the flag.
- After it, the normal `deliver` → `wait` → reap sequence works on `<stage>` with no further Go change: `deliver` passes its mid-stage guard because `delivered` is unset and there is no `{stage}-result.yaml`; `status`/`wait` derive `running` from the shared live pane; `reap` on `<stage>` kills the pane once `{stage}-result.yaml` exists.

Refusal cases and required tests (from the brief): **happy path**, **headless source**, **missing source**, **source not done**, **dead or aliased pane**, **target record already running**. The package already has real-tmux tests isolated by a scrubbed environment plus a verified private socket (`dispatch_open_test.go` and siblings); follow that pattern for the pane cases and table-test the pure decision.

Docs in the same change (Constitution Additional Constraints, plan rule 7): `src/kit/skills/_cli-fab-pane.md` § open (signature in the heading, a `--reuse-pane` bullet, the refusals, the output form) and the command's `--help` (`Long` and `Example` in `dispatch_open.go`). Check the change against the toolkit standards that govern CLI surface and help output (`shll standards`) before finishing, per the constitution's Toolkit Standards article.

Illustrative use (exact output wording is decided in apply and documented in `_cli-fab-pane.md`):

```sh
# apply ran in pane %17 and is done; hand hydrate to the same pane
fab dispatch open czgr hydrate --reuse-pane apply < .fab-dispatch/czgr/hydrate-handoff.md
# → opened czgr/hydrate (pane %17, reusing czgr/apply)
fab dispatch deliver czgr hydrate
fab dispatch wait czgr hydrate --timeout 300
fab dispatch reap czgr hydrate
```

### 2. Reap: one pane, two records

After reuse, `apply.yaml` and `hydrate.yaml` name the same pane. Verified behaviour of the existing Go guard (`runDispatchReap` + `DecideReap`, unchanged by this change):

- `fab dispatch reap <change> apply` **while hydrate is still running in the pane would kill it mid-hydrate**: the apply record is a pane record whose state is `done` (its result file persists), so all three guard conditions hold. This is the hazard the brief names ("the apply record must not be reaped separately").
- `fab dispatch reap <change> apply` **after** the hydrate record was reaped already prints `pane … is already gone; nothing to reap` and exits 0, because the identity-checked liveness probe fails. No Go change is needed for that.

Resolution of the plan's open decision ("skip the apply reap, or have `reap` on the apply record report `already dead`; prefer whichever leaves `DecideReap` untouched"): **both halves hold with `DecideReap` untouched.** The skill owns the *when*: it never calls reap on apply while hydrate occupies the pane, it reaps the **hydrate** record at hydrate's done-read, and that reap satisfies apply's deferred reap. A later `reap` on apply (for example a Worker-release replay on resume) is a harmless already-gone no-op.

`_preamble.md` § CLI-Adapter Dispatch step 3 (reap table at ~lines 394–405) is the owner and changes as follows:

- The **apply** row moves from "Defer until **review passes** or the run stops or escalates past apply for good" to "Defer until **hydrate is done** or the run stops or escalates for good". When hydrate reused the apply pane, reaping the hydrate record at its done-read satisfies the apply reap; do not reap apply separately while hydrate is in the pane.
- The **review** rows are unchanged (P1).
- The "either deferred reap" paragraph (~line 405) keeps the arm gate (call reap only when that stage's launch landed on the pane arm, or `.fab-dispatch/{id}/<stage>.yaml` exists with `pane:`). Its "whichever sequencer next advances the change past review takes any deferred reap still due" sentence must be restated for the two different release moments: review's due reap is taken on advancing past review; apply's due reap is taken when hydrate finishes, or before a sequencer that will not continue the apply worker launches hydrate fresh (manual `/fab-continue`).
- The **Existing-record check** (~lines 377–386) needs a look for the shared-pane case: a `hydrate` record left `running` with `delivered: false` after a successful `--reuse-pane` but a failed `deliver` blocks a fresh `fab dispatch open` (refuse-if-running), and the row's `fab dispatch kill <change> hydrate` kills the shared pane. That is the correct outcome (the apply worker is being abandoned for a fresh hydrate worker), but the prose should make the fallback sequence explicit so the sequencer does not stall. See Open Questions and assumption 9.

### 3. Skill wiring: `_pipeline.md`

- **Step 3: Hydrate** (~line 224), FULL lane: resume-first. Reach the apply worker by the arm apply landed on:
  - **Native arm** (the handle `apply-{id}` exists in this sequencer session): SendMessage the Hydrate Behavior instruction to `apply-{id}`.
  - **Pane arm** (apply's launch landed on pane, or `.fab-dispatch/{id}/apply.yaml` exists with `pane:`): `fab dispatch open <change> hydrate --reuse-pane apply` with the hand-off prompt on stdin, then `fab dispatch deliver <change> hydrate`, then the ordinary `wait`/done-read/reap of § CLI-Adapter Dispatch steps 2–3 on `hydrate`.
  - **Otherwise, and on every unreachable case** (no handle after a session restart, send error, `--reuse-pane` refusal, delivery failure, headless apply, no apply worker at all): run the Stage Dispatch Procedure for `hydrate` in a fresh worker, exactly today's text.
  - LIGHT lane: unchanged (inline).
  - A `--reuse-pane` refusal or a failed continuation send is the **unreachable signal**, not a pipeline failure: say so explicitly, because `_preamble.md`'s standing Failure rule ("any fab command that exits non-zero → STOP") defers only to explicit per-command handling.
- **Worker release** (~line 197): the review worker is released when review passes, the loop exhausts, or the run stops for good (unchanged). The **apply worker is released after hydrate finishes**, or when the run stops for good (including exhaustion and any stop between review pass and hydrate). The pass path at Step 2 and Auto-Rework Loop item 5 therefore releases only the review worker.
- **Resumability / Boundary replay** (~line 137): on resume with `progress.review: done` and hydrate not done, the replay releases the review worker only; the apply pane stays for Step 3 (the pane arm's reuse is record-based, so it works across sequencer sessions; the native handle does not survive and falls back to fresh). With hydrate `done`, the replay releases apply too.
- **Light Lane** (~lines 163–165): the "Inline" and "Rework" bullets stay true. Check that no sentence says full-lane hydrate always dispatches a fresh worker.
- **Stage Dispatch Procedure** (~lines 94–102) and the frontmatter `description`: adjust any wording that says hydrate is always a fresh dispatch.
- **Auto-Rework Loop** item 3 says `/fab-adopt` "always runs this FULL branch"; Step 3 needs the matching statement (see § 6).

### 4. Skill wiring: `_preamble.md` § Worker Continuation (~lines 331–362)

P1 already generalized this section to apply and review. Extend it:

- **Scope guard** (~line 353): apply's continuation now covers its rework cycles **and hydrate** (full lane of an auto-rework-capable driver). The sentence "Hydrate and every other dispatched stage use a fresh worker" changes: hydrate runs in the continued apply worker when it is reachable and falls back to a fresh worker otherwise; ship and review-pr still always dispatch fresh. Manual `/fab-continue` still names and continues no worker. The headless arm stays non-resumable.
- **Continuation prompt, new "Hydrate (in the apply worker)" rule** alongside the existing Apply and Review rules (~lines 339–341): instruct the worker to run `/fab-continue` Hydrate Behavior for the change; to **re-read `plan.md` and every memory file it will edit from disk** (the reviewer and the sequencer edited `plan.md`; memory may have moved since apply read it); carry § Dispatch-Prompt Obligations 1 and 3 (a `hydrate` result — the returned result on native, `.fab-dispatch/{id}/hydrate-result.yaml` on pane — and the terminal `fab status refresh <change>`) and re-state the block contract (results only, no `fab status` transition command).
- **Profile fixity** (~line 352): hydrate inherits the apply worker's model and effort; `fab dispatch resolve hydrate -o yaml` runs and is surfaced only on a fresh hydrate dispatch. State that apply and hydrate map to the same gig role (`worker`), so nothing changes in practice.
- **Fallback table**: the existing rows already cover the native cases; a fresh hydrate fallback is not named (nothing continues after hydrate).
- **Pane-arm continuation** (~lines 355–362): add the hydrate mechanism. It differs from the apply/review mechanism in exactly one step: the record. Apply/review continuation delivers into the stage's own record with `--prompt-file`; hydrate first creates its record with `fab dispatch open <change> hydrate --reuse-pane apply`, then delivers with no `--prompt-file` (the pointer names `hydrate-prompt.md`, which `--reuse-pane` persisted). Any refusal or failed delivery means fresh dispatch.
- **The pane readiness gate** (~line 445 onward): the judgment-round carve-out applies to a pane that "holds no stage context". A reused pane holds the apply worker's context, so the carve-out does **not** apply: no raw `send-keys` into it; a reused pane that does not accept delivery is unreachable and falls back to fresh. Add that one sentence where the carve-out is defined.

### 5. `fab-continue.md` Hydrate Behavior blockquote (~line 200)

Add a clause: in the `/fab-ff`/`/fab-fff` **full lane** the block may run in the **continued apply worker** rather than a fresh sub-agent (`_preamble.md` § Worker Continuation owns the mechanics). The block contract is the same either way: no `fab status` transition command, completion status returned, the sequencer runs `finish`. Manual `/fab-continue` hydrate keeps dispatching fresh (it has no continued worker); check the Normal Flow rows and the reap sentence for manual takeover so they agree with § 2 (a manual run takes a still-due apply reap before launching its fresh hydrate worker — today's behaviour, kept).

### 6. `fab-adopt.md` (inherits; fix contradictions only)

`fab-adopt.md` Step 4 (~line 123, "Hydrate (dispatched, verbatim)") reuses `_pipeline.md` Step 3, so it inherits the change. Adoption marks apply `skipped`, so an apply worker exists only if a rework cycle dispatched one (Auto-Rework Loop item 3, which adoption always runs as the FULL branch). With no apply worker, Step 3's resume-first falls straight through to a fresh dispatch. Fix the heading or sentence only if it now contradicts that (for example "verbatim … Stage Dispatch Procedure" implying always-fresh). No other `fab-adopt` change.

### 7. Sibling sweep (do this up front, per `fab/project/code-quality.md` § Sibling Sweeps)

Grep the old claims repo-wide and fix every occurrence in the class: "until review passes" / "review passes" as the apply reap moment; "Hydrate and every other dispatched stage use a fresh worker"; "always dispatch fresh"; `open <change> <stage> [--server <name>]` signatures. Known locations:

- `src/kit/skills/`: `_preamble.md`, `_pipeline.md`, `fab-continue.md`, `fab-adopt.md`, `_cli-fab-pane.md` (§ open, § reap's pointer to the timing owner, § deliver if it enumerates who calls it), twin drivers `fab-ff.md` ↔ `fab-fff.md` (check for a hydrate-always-dispatched claim; none found on a first grep), `fab-incognito.md` only if its catalogue restates this.
- `docs/specs/`: `harness-adapters.md` (continuation scope at ~lines 97–112, apply reap timing at ~lines 361–362, and add a dated "Amended by" note following the P1 note at ~line 46), `stage-models.md` (~lines 264–267, only if it states hydrate always dispatches), `glossary.md` (**Worker continuation** row, ~line 34), `skills.md` and `architecture.md` wherever they restate hydrate dispatch or reap timing.
- `docs/memory/`: see Affected Memory.

### Non-goals

- Light-lane changes (hydrate is already inline there).
- `fab-adopt` changes beyond what it inherits and any contradiction fix.
- Any change to `DecideReap` or the reap Go guard.
- A hydrate result-schema change, a new config knob, a `.status.yaml` change, or a migration (the dispatch record schema is unchanged; a `hydrate` record written by `--reuse-pane` uses existing fields).
- Naming or continuing a worker in manual `/fab-continue`.
- The L1 move of dispatch machinery out of `_preamble.md` (a later plan step; this change edits the sections where they are today).

## Affected Memory

- `pipeline/execution-skills`: (modify) worker-continuation scope now includes hydrate in the apply worker (Overview, the Shared Pipeline Bracket's continuation and **Release** bullets at ~line 116, the light-lane section's contrast with the full lane, Hydrate Behavior at ~line 229, `/fab-adopt` at ~line 260); rewrite the Design Decision "Worker Continuation Has a Mandatory Fresh Fallback" (~line 474) to present truth including hydrate, with the user decision (2026-12-03) and the light-lane evidence in **Why**; update the frontmatter `description`
- `runtime/dispatch`: (modify) new `--reuse-pane` flag under the `fab dispatch open` requirement (~line 158) and the state-layout requirement (~line 51: two records may name one pane); reap timing in the `fab dispatch reap` requirement (~line 593); rewrite the Design Decision "Stage-aware reap timing is wiring, not a Go guard change" (~line 991) to the new apply release moment and the one-pane-two-records rule; the row-floor text (~line 297 and the decision "The row floor is sized for a worker stacked under the held-open apply pane", ~line 779) says the apply pane outlives its result "until review passes" — it now lives until hydrate is done, and hydrate no longer opens a pane of its own when it reuses

## Impact

- **Go**: `src/go/fab/cmd/fab/dispatch_open.go`, a new pure decision in `src/go/fab/internal/dispatch/`, tests in `dispatch_open_test.go` and the `internal/dispatch` test files. Possibly a small shared helper extraction from `runDispatchLaunch` (prompt persistence, stale-file clearing) if it avoids duplication. `help_dump_test.go`/`fab_help_test.go` may pin help output; run them.
- **Skills** (`src/kit/skills/`): `_preamble.md`, `_pipeline.md`, `fab-continue.md`, `fab-adopt.md`, `_cli-fab-pane.md`.
- **Specs**: `docs/specs/harness-adapters.md`, `docs/specs/glossary.md`, `docs/specs/stage-models.md` (conditional), `docs/specs/skills.md` and `architecture.md` (sweep).
- **Memory**: the two files above, hydrated at the hydrate stage.
- **Behaviour**: `/fab-ff`, `/fab-fff` full lane and `/fab-adopt` after a rework cycle. Pane users see the apply pane stay open through hydrate and one fewer worker pane per run.
- **Tests to run**: `go test ./...` scoped first to `src/go/fab/cmd/fab` and `src/go/fab/internal/dispatch`; the kit-content guards in `src/go/fab-kit/cmd/fab/` (deployed-content path citations) after the skill edits.
- **Release note for the user (plan step U1, not this change)**: this repo's own pipeline uses the pinned kit, so it gets hydrate-in-apply only after a release and `fab-kit upgrade-repo`.
- **Ordering**: base branch is `main` (P1 is merged); later plan steps C1 and L1 edit the same sections and depend on this change.

## Open Questions

- After a successful `--reuse-pane` whose `deliver` then fails, the `hydrate` record reads `running` over the still-live shared pane and blocks a fresh `open`. Is the existing-record check's kill row enough as written, or should the fallback prose name the sequence (kill the `hydrate` dispatch, which ends the abandoned apply worker, then launch fresh)? Assumed: name it explicitly (assumption 9).
- Should `--reuse-pane` reject combination with `--server`? Assumed yes: the socket comes from the source record (assumption 11).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the plan's P2 Brief only; plan Decisions and operator Rules bind | The user's instruction says so verbatim | S:95 R:85 A:95 D:95 |
| 2 | Certain | Full lane only; light lane and manual `/fab-continue` keep their current hydrate locus (inline, fresh dispatch) | Plan Decisions table and P2 non-goals; P1's scope guard already says manual `/fab-continue` continues no worker | S:90 R:85 A:90 D:90 |
| 3 | Certain | Go adds `fab dispatch open <change> <stage> --reuse-pane <from-stage>`: spawns nothing, refuses unless the source is a pane record in state `done` with an identity-checked live pane, copies `pane`/`window`/`server`/`pane_pid`, leaves `delivered` unset, persists the stdin prompt | Specified in the P2 Brief | S:95 R:70 A:90 D:90 |
| 4 | Certain | Go change ships the six named tests plus `_cli-fab-pane.md` § open and `--help` updates in the same change | P2 Brief, plan rule 7, Constitution Additional Constraints | S:95 R:85 A:95 D:95 |
| 5 | Confident | Open decision resolved: the skill never reaps apply while hydrate occupies the pane and reaps the hydrate record instead; a later `reap` on apply already reports already-gone and exits 0; `DecideReap` is untouched | Verified by reading `runDispatchReap`: apply's record stays `done`, so an early apply reap would kill the pane, and a late one hits the identity-checked already-gone path. The plan prefers the option that leaves the Go guard untouched | S:75 R:75 A:85 D:75 |
| 6 | Confident | Apply's deferred reap moves to "hydrate done, or the run stops for good"; Worker release at review pass releases only the review worker; boundary replay with review `done` and hydrate pending keeps the apply pane | P2 Brief plus the plan's pane-lifetime decision; the replay consequence follows from them | S:80 R:75 A:80 D:75 |
| 7 | Confident | The pane-arm hand-off prompt (stdin of `--reuse-pane`, persisted as `hydrate-prompt.md`) is a full hydrate dispatch prompt with a short continuation preamble, so the recovery policy's automatic `fab dispatch restart` of an orphaned hydrate stays correct for a cold worker. The native SendMessage carries obligations 1 and 3 only, as the brief says | `restart` re-delivers the persisted prompt to a brand-new worker; a continuation-only prompt would leave that worker without the standard context files. Reversible prose choice | S:55 R:80 A:70 D:60 |
| 8 | Confident | The reuse sequence is `open --reuse-pane` → `deliver` with no separate `ready` loop and no judgment rounds; a reused pane that will not accept delivery is unreachable and falls back to fresh | Apply/review continuation already delivers without a gate loop, and `deliver` runs the readiness probe inline. The carve-out for raw `send-keys` covers only a pane with no stage context | S:60 R:80 A:75 D:65 |
| 9 | Confident | Fallback after a reuse that reached the pane but failed delivery is spelled out: kill the `hydrate` dispatch (ending the abandoned apply worker), then run the ordinary fresh dispatch | Refuse-if-running would otherwise block the fresh `open`; the existing-record check already implies the kill but does not name this case | S:55 R:80 A:70 D:60 |
| 10 | Certain | A `--reuse-pane` refusal or failed continuation send is treated as the unreachable signal, exempt from the standing Failure rule, and stated explicitly | Plan decision "continuation is an optimization, never correctness"; the Failure rule defers to explicit per-command handling | S:75 R:85 A:85 D:80 |
| 11 | Confident | `--reuse-pane` is mutually exclusive with `--server`; `<from-stage>` must be a known stage different from `<stage>`; no gig-role equality check in Go | The socket comes from the source record; the role pairing (apply → hydrate, both `worker`) is skill policy, and the brief asks for a generic verb | S:50 R:80 A:70 D:60 |
| 12 | Confident | The reused record's `spawn_cmd` is carried from the source record and `started_at` is the reuse time; the output line follows `opened <id>/<stage> (pane %N, reusing <id>/<from-stage>)`; exact wording decided in apply and documented | `spawn_cmd` describes the worker in the pane, which is the source's; fields the brief leaves open, cheap to change | S:45 R:85 A:70 D:60 |
| 13 | Confident | Manual `/fab-continue` hydrate takes a still-due apply reap before launching its fresh worker (today's behaviour), since it will not continue the apply worker | Current memory and preamble text already assign manual takeover the due reap before hydrate; only the ff/fff timing moves | S:60 R:80 A:75 D:65 |
| 14 | Certain | No migration, no config knob, no `.status.yaml` or record-schema change | The `hydrate` record uses existing fields; nothing in user data is restructured (`fab/project/context.md` § Migrations) | S:85 R:85 A:90 D:90 |
| 15 | Certain | `fab-adopt.md` gets at most a wording fix; with apply skipped and no rework cycle there is no apply worker and Step 3 dispatches fresh | P2 non-goal says inherit and fix contradictions only | S:80 R:85 A:80 D:80 |

15 assumptions (7 certain, 8 confident, 0 tentative, 0 unresolved).
