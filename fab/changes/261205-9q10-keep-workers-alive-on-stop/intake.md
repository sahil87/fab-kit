# Intake: Keep Dispatch Workers Alive on Pipeline Stop

**Change**: 261205-9q10-keep-workers-alive-on-stop
**Created**: 2026-12-05

## Origin

Conversational — started in `/fab-discuss`. The user shared a screenshot from a hexokit run (change `xnz4`, `261204-xnz4-switch-mask-byte-lift-socket-prob…`). The `/fab-fff` sequencer had exhausted the auto-rework loop after a failed review. It then deliberately **left both worker panes open** (`%100` apply, `%109` review), going against the § Stop procedure. Its reason: "They hold the cycle 4 context and reusing them avoids the pane-startup deaths." It then asked the user whether to run one more apply + re-review cycle.

User's words:

> The agent is right — we shouldn't be closing the apply and review workers unless the review passes (lest we want to reuse them). We don't close the apply worker anyway because we reuse it for hydrate. But the review worker — that was getting closed on failed 3rd review.

Decisions from the discussion:
- The agent pointed out that the current rule releases **both** workers on a stop, not only review. The user accepted widening the change to cover both. Apply is kept for hydrate only on the pass path.
- The new rule releases workers **only on success milestones**. Every kind of stop leaves them alive.
- Two follow-ups were explicitly ruled out of scope (see What Changes § Out of scope). The user said "yes proceed" to the scoped change.

## Why

**Problem.** `_pipeline.md` § Auto-Rework Loop **Worker release** currently says: "On exhaustion or a final stop, release both before returning." § Stop and the final-stop rule at `_pipeline.md:83` both route through that release. `_dispatch.md` § CLI-Adapter Dispatch step 3's reap-timing table encodes the same timing. Apply waits until "hydrate is done or the run stops or escalates for good". Review waits until "review passes, the loop exhausts, or the run stops for good". So when the loop exhausts, the sequencer runs `fab dispatch reap` on both panes, or retires both native handles, just as the user is most likely to want one more cycle.

**Consequence of not fixing.**
1. **Lost context.** The apply and review workers hold several cycles of findings, fixes and reasoning. A fresh worker rebuilds that from disk only partially.
2. **Pane-startup fragility.** Fresh pane launches fail often. Codex workers dying about 16s after launch is a known pattern, sometimes several in a row, as are update-prompt parks. Every forced fresh launch is another chance to fail.
3. **The documented procedure works against what agents and users actually want.** The xnz4 sequencer had to break the procedure to do the sensible thing.

**Why this approach.** Every success path already closes the workers. The paths a stop leads to already close leftover workers too, so no new reaper is needed:
- When a manual `/fab-continue` review passes, it takes "any deferred review reap still due" (`fab-continue.md:134`).
- When hydrate finishes, the deferred apply reap is taken (`_dispatch.md` step 3; manual `/fab-continue` also takes a still-due apply reap before launching hydrate fresh).
- The **existing-record check** (`_dispatch.md` § CLI-Adapter Dispatch) reaps any `done`/`failed`/`orphaned` record before **any** fresh launch for that stage. A kept-alive pane can never be orphaned by a replacement launch.

So the only change is to stop closing workers on stop. Alternative considered and rejected: keep only the review worker alive. Apply suffers the same context loss and startup risk, and the user agreed to cover both.

## What Changes

### 1. `src/kit/skills/_pipeline.md` — Worker release (≈ line 195)

Current:

> **Worker release.** After `finish review`, release the review worker in both lanes before the review-pass PR boundary. Release the apply worker after `finish hydrate` if one was dispatched. On exhaustion or a final stop, release both before returning. Retire native handles by ceasing to message them. For panes, follow `_dispatch.md` § CLI-Adapter Dispatch step 3 for deferred reaps, the shared-pane rule, and the arm gate. On replay, use the record check for any release still due even if the lane changed.

Change: replace "On exhaustion or a final stop, release both before returning." with a rule that a stop of any kind (rework exhaustion, scope escalation, or any other final stop) releases **neither** worker. Both stay alive, pane or native, so a same-session, user-authorized extra cycle or a human can reuse them. State briefly that later success milestones and the existing-record check take the still-due reaps. Keep the rest of the paragraph (success milestones, native retire, pane pointer, replay).

### 2. `src/kit/skills/_pipeline.md` — final-stop rule (≈ line 83)

Current:

> On a final stop after apply or review has been dispatched, follow **Worker release** before reporting the stop.

Change: invert it. On a final stop after apply or review has been dispatched, leave the workers alive per **Worker release** and report the stop. Optionally name the live pane IDs in the stop report so the user knows they exist. A good default is the plan agent's choice, but naming them is consistent with the xnz4 agent's report ("I left both worker panes open (%100 apply, %109 review)").

### 3. `src/kit/skills/_pipeline.md` — § Stop (≈ line 218)

Current:

> On exhaustion or an escalation that needs scope beyond the intake, run `fab status fail <change> review` without a reset. The review rests at `failed`. Follow **Worker release** and stop with the count of cycles actually completed and the per-cycle summary:

Change: "Follow **Worker release**" becomes "leave both workers alive (per **Worker release**)". The stop summary block may gain a line naming the live workers, for example `Workers kept: apply %100, review %109`. The plan decides the exact format. Keep it consistent with item 2.

### 4. `src/kit/skills/_dispatch.md` — § CLI-Adapter Dispatch step 3 reap-timing table (≈ lines 119–124)

Current rows:

```
| apply | Defer until **hydrate is done** or the run stops or escalates for good |
| review, sequencer with an auto-rework loop | Defer until **review passes**, the loop exhausts, or the run stops for good |
```

Target rows:

```
| apply | Defer until **hydrate is done** |
| review, sequencer with an auto-rework loop | Defer until **review passes** |
```

Add one sentence near the table saying that a stop never takes a deferred reap and leaves the pane alive. The still-due reap is taken later by the success milestone (review pass, including manual `/fab-continue`'s pass; hydrate done) or by the existing-record check before any fresh launch for that stage. The "every other stage" and manual-`/fab-continue`-review rows (immediate reap at done-read) stay unchanged.

Also check the **Shared pane** paragraph ("Never reap the apply record while hydrate occupies the pane, including during takeover or a stop with hydrate still running"). It stays true, so keep it. Simplify the "or a stop" clause only if it becomes redundant.

### 5. Sibling sweep — memory and specs

Update every restatement of the old stop-release rule:

- `docs/memory/pipeline/execution-skills.md:136` (**Release** bullet): "On exhaustion or a final stop, release both subject to the shared-pane rule." → workers stay alive on any stop.
- `docs/memory/pipeline/execution-skills.md:140` (**Review stop state**): "the sequencer runs `fab status fail <change> review`, releases the workers, and leaves review `failed`…" → keeps the workers alive.
- `docs/memory/runtime/dispatch.md:606`: "It defers the apply reap until hydrate is done or the run stops or escalates for good. Auto-rework review panes stay available until review passes, the loop exhausts, or the run stops for good." → defer until hydrate done / review passes only. A stop leaves panes alive.
- `docs/memory/runtime/dispatch.md:608` (**Shared-pane rule**): "including on takeover or a final stop". Still true; adjust wording only if needed.
- `docs/specs/harness-adapters.md:369–373`: "defers reap until hydrate finishes or the run stops for good" and "defers review reap until review passes, the loop exhausts, or the run stops for good". Specs are human-curated (Constitution VI). This is a minimal factual correction of reap timing, matching how prior changes kept this paragraph in sync.

Before finishing apply, grep repo-wide for `stops for good`, `final stop`, `release both`, `releases the workers`, `loop exhausts` and `escalates for good`, and update every occurrence in the class (code-quality.md § Sibling Sweeps). Also check `src/kit/skills/fab-adopt.md` (lines ~111, ~116 reference **Worker release**). Only its pass and hydrate releases are named, so it likely needs no change, but verify. Also check `docs/specs/skills.md` and `docs/specs/glossary.md` for restatements.

### Out of scope (explicitly deferred)

- **Cross-session continuation of live pane workers.** `_dispatch.md:80` (Scope guard: "Manual `/fab-continue` names and continues no worker") and the Fallback rule (sequencer restart/resume = unreachable) stay as they are. After this change, a kept-alive worker is reused only by (a) the same sequencer session continuing at the user's request, or (b) a human. Letting a later `/fab-continue` or resumed sequencer continue a live pane through its dispatch record is a separate follow-up.
- **Archive/clean killing leftover panes.** `fab dispatch clean` and `fab change archive` leave live workers running (`_cli-fab-pane.md` § clean). An abandoned change may leave its panes open; that is accepted as visible and user-closable.
- No Go code change. `fab dispatch reap` and its guard (`DecideReap`) stay as they are. This is purely a sequencer-timing (skill prose) change.

## Affected Memory

- `pipeline/execution-skills`: (modify) Release bullet and Review stop state — workers are kept alive on exhaustion, escalation, and any final stop; released only on review pass (review) and hydrate done (apply)
- `runtime/dispatch`: (modify) deferred-reap timing paragraph — apply defers until hydrate done, auto-rework review until review passes; a stop takes no deferred reap

## Impact

- **Skill files (canonical sources)**: `src/kit/skills/_pipeline.md` (Behavior final-stop rule, Auto-Rework Loop Worker release, § Stop), `src/kit/skills/_dispatch.md` (CLI-Adapter Dispatch step 3 table and surrounding prose). These are shared by `/fab-ff`, `/fab-fff` and `/fab-adopt`, so all three drivers change behavior together.
- **Docs**: two memory files, one spec (`harness-adapters.md`).
- **No CLI/Go change**, so the CLI-reference and Go-test rules don't apply. No migration (no user-data restructuring).
- **Runtime effect**: after a stopped run, apply and review panes stay open in the worker column until a later success milestone or fresh launch reaps them, or the user closes them.

## Open Questions

- Should the stop report name the live worker panes (for example `Workers kept: apply %100, review %109`)? Defaulted to yes, with the plan choosing the format. See Assumptions #5.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Release workers only on success milestones: review on review pass, apply on hydrate done | Discussed — user: "we shouldn't be closing the apply and review workers unless the review passes" | S:95 R:85 A:90 D:90 |
| 2 | Certain | Cover both apply and review workers, not review only | Discussed — agent noted the current rule releases both on stop; user said "yes proceed" to the scoped change covering both | S:85 R:85 A:85 D:85 |
| 3 | Certain | Every stop kind (rework exhaustion, scope escalation, other final stop) keeps workers alive | Discussed — proposed rule "release only on success milestones; any stop leaves both alive", accepted by user | S:80 R:85 A:85 D:80 |
| 4 | Certain | No new reaper; rely on existing pass/hydrate reaps and the existing-record check | Verified in code: fab-continue.md:134, _dispatch.md step 3, existing-record check reaps done records before any fresh launch | S:80 R:90 A:95 D:90 |
| 5 | Confident | Stop report names the kept-alive worker panes | Mirrors the xnz4 agent's report; low-cost, easily changed; exact format left to plan | S:55 R:90 A:70 D:70 |
| 6 | Certain | Cross-session pane continuation (Scope guard _dispatch.md:80) is out of scope | Discussed — agent recommended a separate follow-up; user proceeded with the scoped change | S:85 R:90 A:90 D:90 |
| 7 | Certain | Archive/clean killing leftover panes is out of scope | Discussed — accepted as visible and user-closable | S:80 R:90 A:85 D:85 |
| 8 | Confident | Apply the minimal factual reap-timing correction to docs/specs/harness-adapters.md | Spec is human-curated (Constitution VI), but this paragraph restates reap timing and has been kept in sync by prior changes; correction only, no new design content | S:60 R:85 A:70 D:75 |
| 9 | Certain | Native arm too — keep named handles, don't retire on stop | Rule is arm-neutral; user's principle applies equally; same-session continuation works on native handles | S:70 R:90 A:85 D:85 |

9 assumptions (7 certain, 2 confident, 0 tentative, 0 unresolved).
