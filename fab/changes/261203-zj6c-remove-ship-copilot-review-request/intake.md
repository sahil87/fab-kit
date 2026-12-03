# Intake: Remove the Ship-Time Copilot Review Request

**Change**: 261203-zj6c-remove-ship-copilot-review-request
**Created**: 2026-12-03

## Origin

> Execute step R1 (Remove the ship-time Copilot review request from `/git-pr`) of the plan at
> `fab/plans/sahil/26-12-03-skill-optimization.md`. Read the whole plan first (Decisions and Rules
> bind you), then implement only the R1 Brief.

One-shot invocation of `/fab-new` with a plan step as the description. No prior conversation: every
decision below comes from the plan document, which the user wrote and reviewed (#718, #719).

The plan's R1 Brief opens with a binding decision:

> **User decision (2026-12-03)**: fab issues no automated review request at all. Remove the feature,
> not just its prose; requesting a review (or setting up a repository rule that does) is the user's
> call, made outside fab.

Plan constraints that bind this change:

- **Decisions table** — "Keep `git-pr.md` step numbers": never renumber the steps; `_pipeline.md`
  § PR Boundary Procedure points into them by number. "Owner-or-pointer holds." "Deployed content
  cites no fab-kit-only path" (Constitution V).
- **Rule 5** — edit `src/kit/skills/`, never `.claude/skills/` or `.agents/skills/`. A step that
  changes a skill's behaviour sweeps its memory file and the aggregate specs (`skills.md`,
  `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) up front
  (`fab/project/code-quality.md` § Sibling Sweeps).
- **Steps table** — R1 depends on nothing, has no user gate, and may run in parallel with P1, P2
  and C1. It is size S.
- **Rule 3** — merge mode is `cherry-pick-ladder`: a PR is created and the user merges it after
  review.

## Why

1. **The problem.** `/git-pr` Step 4b-bis requests a GitHub Copilot review on every shipped PR
   (`gh pr edit --add-reviewer copilot-pull-request-reviewer`). That makes fab decide *when* a PR
   is reviewed and *by whom*. The user's stated principle, already recorded in memory for the
   earlier retirement of the automatic `review-pr` stage, is that fab deciding when a review is
   requested "depends too much on the user's flow matching what we think". The ship-time request
   was added back on 2026-10-08 (change `261008-or8g`) as a narrow exception to that principle;
   the user has now withdrawn the exception.
2. **The consequence of leaving it.** Every repository that adopts fab gets a hard-coded reviewer
   identity and a hard-coded trigger point. A repository with no Copilot entitlement prints a
   warning on every ship; a repository that wants a different reviewer, or none, cannot say so.
   The step also costs about 1.8 KB of `git-pr.md` prose, loaded on every ship, and two `gh` probes per
   ship, which works against the plan's goal of leaner skills.
3. **Why removal, not a knob.** A config key or opt-in flag would keep fab in the business of
   requesting reviews and add a setting to maintain. The user decision is explicit: remove the
   feature. Anyone who wants an automatic Copilot review can add a GitHub ruleset
   (`copilot_code_review`) or request one by hand; both live outside fab.

## What Changes

Line numbers are for HEAD `f33af1fb` (the plan's baseline `a6baa207` plus two docs-only commits;
`git-pr.md` and the memory file are unchanged since baseline). Re-verify before editing.

### 1. `src/kit/skills/git-pr.md` — delete the feature

Three deletions, no other edit:

- **Step 4b-bis, whole section** (lines 374–399): from the heading `### Step 4b-bis: Request
  Copilot Review` through its closing sentence `This step is a request only — no polling, no
  waiting, no gate, no timeout budget, no config knob.` plus the blank line that follows. This
  removes the idempotence probe (`gh api repos/{owner}/{repo}/pulls/{number}/requested_reviewers`
  and `gh pr view {number} --json reviews`), the request command, the warning line
  `  ! copilot review request skipped (no entitlement or gh error)`, and the success line
  `  ✓ review — requested copilot-pull-request-reviewer`. After the deletion, `### Step 4b: Finish
  Ship Stage` is followed directly by `### Step 4c: Commit and Push Status Update`.
- **Rules bullet** (line 431): `- The Copilot review request (Step 4b-bis) is best-effort — never
  blocks shipping`.
- **Key Properties "Idempotent?" row** (line 455): drop only the clause `4b-bis (probe skips an
  already-requested/reviewed Copilot), `. The row becomes:

  ```markdown
  | Idempotent? | Yes — guarded no-op paths; see Steps 3a-bis (byte-stable memory), 3d (Meta sync — `fab pr-sync` no-ops on a current body), and 4a/4c (idempotent status + staged-diff guard) |
  ```

**Do not renumber** 4a, 4b, 4c or any other step. Step 4c's own text does not mention 4b-bis, so it
needs no edit. No `allowed-tools` change: the skill still uses `gh` elsewhere.

After the edit, `grep -n -i 'copilot\|4b-bis\|add-reviewer' src/kit/skills/git-pr.md` must print
nothing.

### 2. Other skills — verified clean, no edit expected

Checked at intake with `git grep -n -i -E '4b-bis|add-reviewer|copilot' -- src/kit`:

- `fab-fff.md`, `fab-ff.md`, `fab-continue.md`, `_pipeline.md`, `fab-adopt.md`, `_preamble.md`:
  no sentence says ship requests a review. Nothing to change.
- `git-pr-review.md` (lines 3, 9, 79) says the skill never requests a review and that "requesting
  one (or not) is the user's call, made outside fab". That is already present truth and stays
  byte-identical (non-goal).
- Remaining `Copilot` hits in `src/kit` are unrelated and stay: `_cli-agents.md:132,175` and
  `_cli-fab-pane.md:30` (harnesses that `rk agent setup` instruments);
  `docs-distill-memory.md:54,166` (a worked example about an old poll predicate).

Apply re-runs the grep to confirm nothing changed since intake.

### 3. `docs/memory/pipeline/execution-skills.md` — rewrite to present truth

Memory is present-truth prose: rewrite the affected passages; do not append a "removed in…" note.
Eight sites:

| Line | Passage | Edit |
|---|---|---|
| 57 | **PR review handling** — "It NEVER requests a review — the one automated request fab issues is `/git-pr`'s ship-time Copilot request (Step 4b-bis, see **PR shipping** above and *Ship-Time Copilot Request Replaces the Repository-Setup Premise* below); beyond that, requesting one (or not) is the user's call, made outside fab." | Replace with: "It NEVER requests a review, and neither does any other fab skill — requesting one (or not) is the user's call, made outside fab (see *fab Issues No Review Request* below)." |
| 65 | **PR shipping** — "Step 4 executes four sub-steps in order: 4a (…), 4b (…), 4b-bis (request a Copilot review — see below), 4c (…)" | "three sub-steps in order: 4a (…), 4b (…), 4c (…)"; delete the `4b-bis (…)` item. The following sentence ("All status mutations (4a, 4b) occur before the commit boundary (4c)…") stays |
| 73 | Paragraph **Copilot review request at ship — sub-step 4b-bis** | Delete the whole paragraph (and one of its surrounding blank lines) |
| 170 | **Single-agent dispatch** — "…and post-ship cross-vendor eyes come from the Copilot review `/git-pr` requests at ship (Step 4b-bis), triaged by a manual `/git-pr-review` run." | "…and post-ship review is whatever the user or the repository arranges outside fab, triaged by a manual `/git-pr-review` run." Touch only this clause; the rest of the sentence is out of scope |
| 435–439 | Design Decision **`/git-pr-review` Never Requests a Review, Even Manually** | Rewrite — full text below |
| 441–445 | Design Decision **Ship-Time Copilot Request Replaces the Repository-Setup Premise** | Delete the whole entry (heading, Decision, Why, Rejected, Introduced by) |
| 460 | Design Decision **Reviewer Diversity Lives Outside the Review Block**, Decision field — "post-ship cross-vendor eyes come from the Copilot review `/git-pr` requests at ship (Step 4b-bis — see *Ship-Time Copilot Request Replaces the Repository-Setup Premise*), triaged by a manual `/git-pr-review` run." | "post-ship review is whatever the user or the repository arranges outside fab (see *fab Issues No Review Request*), triaged by a manual `/git-pr-review` run." The closing sentence "No fab-side automated-reviewer toggle exists." stays |
| 463 | Same entry's provenance trailer | Append `; *Updated by*: 261203-zj6c-remove-ship-copilot-review-request (post-ship review is arranged outside fab — the ship-time Copilot request was removed)`. Existing trailer text stays as written (provenance is history) |

**Rewritten Design Decision** (replaces lines 435–439; the heading is retitled because the rule
now covers all of fab, not one skill):

```markdown
### fab Issues No Review Request
**Decision**: No fab skill requests a PR review. `/git-pr` ships a draft PR and stops; `/git-pr-review` carries no request path — no `gh pr edit --add-reviewer`, no poll, no timeout budget, no `review-gate-unavailable` reason, no `--tool` flag — and on a review-less PR it reports `No reviews on PR #{number}.` and exits with outcome `no-reviews` (a successful no-op). Requesting a review, or configuring a repository rule that requests one, is the user's call, made outside fab.
**Why**: fab should not decide when or by whom a PR is reviewed (user decision, 2026-12-03). fab deciding when a review is requested and how long to wait "depends too much on the user's flow matching what we think" (the user's stated principle); a request anywhere in the pipeline — on the triage skill or at ship — re-introduces that coupling and hard-codes a reviewer identity into every repository that adopts fab. The measured cost is accepted, not recovered: 42% (215/509) of merged PRs carried a review-feedback fix commit, so a repository that wants that signal arranges its own review.
**Rejected**: A fire-and-forget Copilot request at ship (`gh pr edit --add-reviewer copilot-pull-request-reviewer` after the ship stage finishes — no poll and no gate, but still fab choosing the reviewer and the moment; shipped briefly, then removed); retaining `--tool copilot` as an explicit opt-in request (keeps the 10-minute poll and its failure modes alive for a path the user did not ask for); keeping the review-pr stage automatic with a shorter poll window (converts waits into timeouts — the complexity being deleted).
*Introduced by*: 261007-4p4z-retire-review-pr-stage; *Updated by*: 261008-or8g-ship-copilot-request-drop-archive-nudge; *Updated by*: 261203-zj6c-remove-ship-copilot-review-request (the ship-time request removed — fab issues no review request anywhere)
```

The Brief's three requirements for this entry, all met by the text above: (a) present truth, "fab
issues no review request anywhere"; (b) the claim that the ship-time request recovers the
review-feedback share is gone; (c) the removal's reason is in **Why** and "a fire-and-forget
Copilot request at ship" is in **Rejected**.

After the edit, the only `copilot` hits left in this file are the unrelated Design Decision title
"Generic Review Skill Replaces Copilot-Specific Fix" (line 429), the Rejected item and trailers
above, and the pre-existing trailer on line 463. `grep -n '4b-bis' execution-skills.md` prints
nothing.

### 4. `docs/memory/_shared/configuration.md` — retarget one pointer

Line 246 cites "§ `/git-pr-review` Never Requests a Review". Retarget it to the new heading
"§ fab Issues No Review Request". The rest of the sentence ("Whether an automated reviewer (e.g.
Copilot) reviews a PR is the repository's own GitHub setting, which fab never reads") is already
true and stays.

### 5. Specs and other docs — verified clean, no edit expected

`git grep -n -i copilot -- docs/specs README.md docs/site` at intake:

- `docs/specs/glossary.md:47` and `docs/specs/overview.md:73` name Copilot only as an example of a
  reviewer whose comments `/git-pr-review` triages. Still true; stays.
- `docs/specs/hooks.md:30` lists Copilot as an instrumented harness. Unrelated; stays.
- `docs/specs/skills.md:1438` (git-pr Flow) reads "4a–4c: fab status add-pr + finish ship stage;
  commit + push". It never listed 4b-bis, so it is already correct.
- `architecture.md`, `harness-adapters.md`, `stage-models.md`, `README.md`, `docs/site/`: no hit.

### 6. Historical mentions — leave alone

Per the Brief: `log.md`, `log.seed.md`, `src/kit/migrations/`, `docs/findings/`,
`docs/specs/findings/`. Also left alone because they are provenance or unrelated history:
`docs/memory/_shared/context-loading.md:210` and `docs/memory/runtime/dispatch.md:1027`
(*Introduced by* / *Updated by* trailers naming past changes), `docs/memory/memory-docs/distill.md:86`
(poll-predicate example), and everything under `fab/changes/` and `fab/plans/`.

### 7. Verification

- The two greps named in sections 1 and 3 print nothing.
- `git grep -n -i -E '4b-bis|add-reviewer' -- src/kit docs/specs docs/memory ':!**/log.md' ':!**/log.seed.md'`
  prints only the rewritten Design Decision's own mention of `--add-reviewer`.
- `go test ./...` under `src/go/fab-kit` and `src/go/fab` (the kit-content guard tests parse
  `src/kit/skills`; none reference 4b-bis, so they are expected to pass unchanged).
- `fab docs-index docs/memory --check` after the memory edits. The `description:` frontmatter of
  `execution-skills.md` does not mention the ship-time request (checked at intake), so it needs no
  edit.

### Non-goals

- `/git-pr-review` (it already never requests a review).
- Migrations: nothing in user data changes (no config key, no `.status.yaml` field).
- Any Go change: the request lived only in skill prose.
- Renumbering or rewording any other `git-pr.md` step (S3 does the prose sweep later).
- Fixing other stale wording on the touched memory lines (for example line 170's
  `agent.profiles.review.cli` reference); those belong to other plan steps.

## Affected Memory

- `pipeline/execution-skills`: (modify) delete the ship-time Copilot request paragraph and its Design Decision; rewrite the "never requests a review" decision as "fab Issues No Review Request"; fix the four sentences that cite Step 4b-bis
- `_shared/configuration`: (modify) retarget one cross-reference to the retitled Design Decision

## Impact

- **Behaviour**: `/git-pr` (standalone and as the `ship` stage of `/fab-fff` and `/fab-continue`)
  no longer adds a reviewer to the PR and no longer prints the `✓ review — requested…` or
  `! copilot review request skipped…` line. Everything else about shipping is unchanged.
- **Files**: `src/kit/skills/git-pr.md`, `docs/memory/pipeline/execution-skills.md`,
  `docs/memory/_shared/configuration.md`, plus regenerated `docs/memory/**/log.md` /
  `index.md` if `fab docs-index` reports drift.
- **Deployed copies**: `.claude/skills/` and `.agents/skills/` are not edited; they pick up the
  change at the next release and `fab-kit upgrade-repo`. Until then the pinned kit (2.32.2)
  still carries the old Step 4b-bis. **When shipping this change, skip Step 4b-bis**: the user
  decision is already in force, so this PR must not get a fab-issued Copilot request.
- **Parallel plan steps**: C1 (items 18, 19, 26) and S3 also edit `git-pr.md`, in different
  sections. Whichever lands later rebases.
- **No** Go, config, migration, template or test change.

## Open Questions

None. The plan's R1 Brief and the user decision it records answer the scope questions.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Delete `git-pr.md` Step 4b-bis whole, its Rules bullet and its Key Properties clause; renumber nothing | Stated verbatim in the R1 Brief and the plan's "Keep `git-pr.md` step numbers" decision | S:95 R:90 A:95 D:95 |
| 2 | Certain | No replacement mechanism: no config knob, no opt-in flag, no ruleset setup by fab | User decision 2026-12-03: "fab issues no automated review request at all. Remove the feature" | S:95 R:85 A:90 D:95 |
| 3 | Certain | No migration and no Go change | Brief non-goal; the feature lives only in skill prose and writes no user data | S:90 R:90 A:95 D:95 |
| 4 | Certain | `/git-pr-review` stays byte-identical | Brief non-goal; its text is already present truth | S:95 R:95 A:95 D:95 |
| 5 | Certain | Memory sites the Brief does not list by line (execution-skills.md lines 57, 65, 170, 460, 463) are in scope | The Brief orders a `git grep -i copilot` sweep of `docs/memory`; all five state the removed behaviour | S:80 R:90 A:90 D:85 |
| 6 | Confident | Retitle the Design Decision to "fab Issues No Review Request" and retarget its two inbound references (execution-skills.md line 57, configuration.md line 246) | The Brief says rewrite it to "fab issues no review request anywhere" but does not name a heading; the old title names one skill and would understate the rule. Easy to revert | S:60 R:90 A:75 D:65 |
| 7 | Confident | Keep the 42% (215/509) measurement in **Why** as an accepted cost | The Brief removes only the claim that the ship-time request recovers that share; the figure itself is the trade-off a future reader needs | S:60 R:90 A:70 D:60 |
| 8 | Confident | "Reviewer Diversity" and "Single-agent dispatch" say post-ship review is "whatever the user or the repository arranges outside fab" | Follows from the user decision; wording is mine | S:65 R:90 A:80 D:70 |
| 9 | Certain | Historical mentions stay: logs, migrations, findings, provenance trailers, the poll-predicate example, glossary/overview's example reviewer | Brief's sweep exclusions, extended to trailers that only name past changes | S:85 R:95 A:90 D:85 |
| 10 | Confident | Change type `refactor` | Precedent: `261007-4p4z-retire-review-pr-stage`, the previous removal of a review-request path, was set to `refactor` explicitly | S:55 R:95 A:75 D:60 |

10 assumptions (6 certain, 4 confident, 0 tentative, 0 unresolved).
