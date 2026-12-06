# Intake: Evidence-Aware PR Workflow

**Change**: 261205-1556-evidence-aware-pr-workflow
**Created**: 2026-12-05

## Origin

> Make fab's PR workflow evidence-aware per the shll pr-evidence standard (read it with `shll standards pr-evidence`). This builds on fab-kit's own `just demo` recipe, which an earlier change added (see docs/memory/distribution/pr-evidence.md and fab/project/context.md). /git-pr (src/kit/skills/git-pr.md), and the PR Boundary Procedure / ship stage where they write the PR body, should ensure every PR body carries labeled Before/After evidence or a `No evidence: <reason>` line with the validation performed. When the host repo exposes the standard's shared interface (`just demo <name> [--before [<ref>]]`), pick the relevant demo(s) for the diff, run them with --before, paste the printed Markdown block, and run the printed `gh pr edit --attach` line when binary media was produced; when the repo has no recipe, fall back to the standard's by-hand rules or a `No evidence:` line, staying within git-pr's no-prompt contract. src/kit content deploys into other repos, so it must not cite fab-kit-only paths (Constitution V) — restate the standard's operative rules in the skill rather than pointing at fab-kit docs. Sweep the twin/sibling class (fab-ff ↔ fab-fff, _pipeline/_cli-fab-pr partials, docs/specs/skills.md, the pipeline memory files) per code-quality.md.

Interaction: `/fab-new` with a detailed one-shot description, followed by two interactive SRAD questions. The user chose:

1. **Timing — ship only.** The apply-exit open in `_pipeline.md` § PR Boundary Procedure leaves the evidence block out. `/git-pr` produces evidence at ship, after review rework is final. A standalone `/git-pr` that creates a PR includes the evidence at creation.
2. **No covering demo — hand-run, else name the gap.** When the diff changes observable behavior but no committed demo input exercises it, `/git-pr` produces a Before/After transcript by hand on an isolated rig if it can. Otherwise it writes an incomplete-evidence line that names the missing evidence. `/git-pr` never authors new demo input files, and plan generation is NOT changed to add demo-authoring tasks (that option was rejected as scope growth).

Source standard: the shll toolkit's **pr-evidence** standard (`shll standards pr-evidence`, verified 2026-12-05). Its operative rules are restated in § What Changes → "Operative rules to restate" below, because the deployed skill must carry them itself.

## Why

**Problem.** The pr-evidence standard binds every toolkit repo's pull requests, fab-kit included, and every repo that uses fab ships its PRs through `/git-pr`. Today `/git-pr` Step 3c assembles a body of only `## Meta` + `## Summary` + `## Changes`. Nothing in the fab PR workflow produces Before/After evidence or the `No evidence:` escape line. So every fab-shipped PR is non-conformant by default, and the author must remember to hand-edit evidence into the body after the fact. That is exactly the step an autonomous pipeline (`/fab-fff`, `/fab-adopt`) skips.

**Consequence if not fixed.** Reviewers keep receiving prose-only PR descriptions, which the standard calls out as its failure mode: the reviewer must trust the description or reproduce it by hand. Repos that already expose `just demo` (gig, hexokit, and fab-kit itself since 261205-zcjj) get no benefit from it in the fab pipeline. The standard says its interface is shared "so tooling can drive any toolkit repo the same way — for example a PR workflow that runs `just demo <name> --before` and pastes the block". `/git-pr` is that PR workflow.

**Why this approach.**
- **The agent owns evidence in `/git-pr`, not a new `fab` CLI command.** Choosing the relevant demo for a diff, judging whether a change is observable, and running a by-hand fallback all need judgment, which belongs in skill prose (Constitution I). The recipe already renders the Markdown block mechanically, so there is no deterministic rendering left for Go to own.
- **Ship-time only.** The draft PR opens at apply exit, before review, and review rework can still change behavior. Evidence produced then would be stale or wrong. Ship (`/git-pr`) runs on the final code. This was decided with the user.
- **Restate rather than point.** `src/kit/**` deploys into other repos where fab-kit's `docs/memory/` and `fab/project/context.md` content do not exist. Constitution V and the code-quality "fab-kit-only owners" exception therefore make the deployed skill the owner of the operative rules. The external standard may be named in prose (by name, or by the `shll standards pr-evidence` command), never by a bare relative path.

## What Changes

### 1. `src/kit/skills/git-pr.md` — new evidence step (the owner)

`git-pr.md` becomes the single deployed owner of the PR-evidence procedure. Every other kit file points at it.

#### 1a. Placement and when it runs

Add a new step, **Step 3b-bis: Produce Evidence**, between 3b (Push) and 3c (Create PR). That way, a body created in 3c can include the evidence, and an existing OPEN PR can be upserted in 3d. It runs on every path that ends with a PR:

| Path | Evidence behavior |
|------|-------------------|
| 3c creates a PR (`pr_state` is `none` or `CLOSED`) | Produce evidence and include the block in the creation body. Run any attach line after `gh pr create` succeeds. |
| OPEN PR exists and this invocation committed or pushed | Produce or refresh the evidence, and upsert the block (see 1e). |
| OPEN PR exists and there is nothing to do (the "already shipped" path) | Produce and upsert ONLY when the body has no evidence at all. When a fab evidence block is already present, leave it. This keeps re-runs idempotent (Constitution III). |
| PR body already carries author-provided evidence outside the fab markers (see 1e) | Skip production entirely. Print `  ✓ evidence — existing (author-provided)`. |

This step is **evidence-only**. It never commits, and it never writes files outside the gitignored output directory the recipe owns, plus temporary scratch directories. Demo inputs are never authored here.

#### 1b. Evidence decision ladder (first match wins)

The diff under consideration is the merge base with the PR target through HEAD:

```bash
merge_base=$(git merge-base HEAD "refs/remotes/origin/$base_branch" 2>/dev/null || git merge-base HEAD "$base_branch")
git diff --name-only "$merge_base"..HEAD
```

`$base_branch` comes from Step 1.

1. **Host mapping first.** If the host repo's `fab/project/context.md` or `fab/project/constitution.md` names a surface-to-evidence mapping (a table from "the diff changes…" to the demo or evidence), a set of unrecordable surfaces, or extra requirements, apply it. Host rules may tighten the standard, never loosen it. These are the only host files the skill names, and they are `fab/project/` paths, which Constitution V allows.
2. **No observable effect** → write `No evidence: <reason>` plus a `Validation:` line. Examples are docs-only changes, a pure refactor, a test-only change, or a change the host mapping classifies as prose-only.
3. **Observable only on a surface the host names as unrecordable** → write the same `No evidence:` label, with a reason that names that surface and a `Validation:` line describing how the behavior was verified instead.
4. **Observable, and the host exposes the shared recipe.** Detection: `command -v just >/dev/null && just --show demo >/dev/null 2>&1`. Then:
   - Select the relevant demo name(s). Use the host mapping first. Otherwise pick committed demo inputs whose names or contents exercise the changed surface. The recipe's input location is host-defined, and when the host mapping does not name it, the agent finds it from the recipe (`just --show demo`).
   - For each selected demo, run `just demo <name> --before "$merge_base"`. Pass the explicit merge-base SHA, not bare `--before`, so that stacked changes compare against `$base_branch`'s merge base deterministically. Capture stdout (the report) and stderr (diagnostics) separately.
   - Paste the printed PR-body Markdown block **verbatim** into the evidence block. Do not re-render, trim, or summarize it.
   - If the report printed a `gh pr edit --attach …` line (binary media was produced), run that exact line **after** the PR exists. That is after `gh pr create` in 3c, or immediately in the existing-PR path.
   - When the recipe reports a pass that could not run (for example `Before was not produced: …`), keep that text in the pasted block. When the recipe itself exits non-zero, write an incomplete-evidence line (see 1c) that names the missing After/Before.
5. **Observable, and no recipe exists, or no committed demo input exercises the change** → **hand-run** when feasible:
   - Isolated rig: a temporary `HOME` under a scratch directory, never the author's real config, state, daemons, or sessions. Use private ports and sockets, and fake executables for external CLIs the behavior would call.
   - Before: a detached temporary worktree at `$merge_base` (`git worktree add --detach <tmp> "$merge_base"`), built or run there. After: the working tree at HEAD. Run the same commands under the same conditions on both. Remove the temporary worktree afterward.
   - Transcript format: see 1d.
   - When the host has no recipe at all, add the line `` `just demo` is not yet available in this repo; evidence was produced by hand. ``, per the standard's Adoption rule.
   - If hand-running is not feasible, write an incomplete-evidence line naming exactly what is missing. Examples: the build needs a service the rig cannot fake, the change is a UI the agent cannot capture, or the merge base does not build.

The no-prompt contract holds throughout. No branch of the ladder asks the user anything, and every outcome is written into the body.

#### 1c. Operative rules to restate in the skill (from the standard)

The skill restates these rules itself, without pointing at fab-kit docs:

- **Observable** means anything a user, an agent, or a calling program can see: stdout, stderr, exit codes, help output, files a command writes, what a UI renders, and how an interaction behaves. A CLI output change always needs a text transcript, even in a UI-first repo.
- Label sections **Before** and **After**. Before runs the merge-base build, and After runs the PR build. Both run the same commands or scenario under comparable conditions: same inputs, rig setup, terminal or viewport size, and data. For a bug fix, Before shows the reproduction and After shows the fix. For a feature, Before shows the prior behavior or absence, and After shows the new behavior. Each section names what it was built from: a short SHA for Before, and the PR head or working tree for After.
- **Medium.** Text output gets a fenced transcript. A static visual change gets a screenshot. Behavior over time gets a short recording. A screenshot of terminal text never substitutes for a transcript.
- **Isolation and secrets.** Evidence comes from a throwaway isolated rig and MUST NOT contain credentials, tokens, or other secrets.
- **Attachments, not commits.** Images and video are uploaded with `gh pr create --attach` or `gh pr edit --attach` and are never committed. Transcripts are pasted as text.
- **Incomplete evidence.** If a required Before or After run could not be completed, the body says so and names the missing evidence. The body reports only evidence actually produced, and an unrun scenario is never described as passing. A missing tool the author could install is not a limitation, but in an autonomous no-prompt run, `/git-pr` names it as missing rather than installing software.
- `No evidence:` is the single escape label. A run that should have been possible but did not complete is NOT an escape. It is incomplete evidence.

The standard may be named in prose as "the shll toolkit's pr-evidence standard (`shll standards pr-evidence` when shll is installed)". The skill MUST NOT cite `docs/memory/distribution/pr-evidence.md`, `docs/demos/`, `scripts/demo.sh`, or any other fab-kit-only path.

#### 1d. Transcript shape (hand-run path)

````markdown
### Before (`a1b2c3d`, merge base)

```console
$ tool frobnicate --dry-run
error: unknown command "frobnicate"
[exit 2]
```

### After (PR head `e4f5a6b`)

```console
$ tool frobnicate --dry-run
would frobnicate 3 items
[stderr]
warning: 1 item skipped (locked)
[exit 0]
```
````

Each command line is `$ <command>`, followed by stdout, then `[stderr]` and stderr when present, then `[exit N]`. The fence uses more backticks than the longest backtick run inside the transcript.

#### 1e. The evidence block, body order, and upsert

The block is fab-owned and marker-delimited, matching the existing `## Meta` marker convention:

```markdown
<!-- fab evidence:start -->
## Evidence

{one of: the recipe's pasted Markdown block(s) | hand-run Before/After sections | `No evidence: <reason>` + `Validation: <what was run>` | incomplete-evidence line(s) alongside whatever was produced}
<!-- fab evidence:end -->
```

`No evidence:` form:

```markdown
No evidence: skill-prose-only change; agent behavior is not capturable as a deterministic CLI transcript.

Validation: review passed (1 cycle); `go test ./src/go/fab-kit/cmd/fab/...` passed.
```

Incomplete-evidence form, worded so it is unmistakable and never reads as passing:

```markdown
**Incomplete evidence:** Before was not produced — the merge base (`a1b2c3d`) failed to build.
```

- **Creation body order (3c):** `{META}` → `## Summary` → `## Changes` → evidence block. The `✓ body` print gains an `evidence` token when the block is present: `  ✓ body  — meta + summary + changes + evidence`.
- **Upsert on an existing OPEN PR.** Read the body with `gh pr view --json body -q .body`.
  - If both markers are present, replace from the start marker through the end marker, inclusive.
  - If there are no markers and the body has **author-provided evidence**, leave the body untouched and skip production. Author-provided evidence means a `## Evidence` heading, labeled `Before`/`After` sections, or a line beginning `No evidence:`.
  - Otherwise, append the block at the end of the body.
  - Every other byte stays intact. Write the result through a temp file with `gh pr edit --body-file <tmp>`. Keep the temp file in a scratch directory, never in the repo.
- `fab pr-sync` already preserves every byte outside the Meta markers, so later Meta syncs never disturb the evidence block. No Go change is needed.
- **Refresh rule:** when an OPEN PR's fab block exists and this invocation committed or pushed, re-produce the evidence and replace the block. When nothing changed, leave the block (1a).

#### 1f. Validation line source

The `Validation:` line reports only what actually ran:
- With `{has_fab}`: the review outcome from the change's status or history, such as review passed with N cycles. Also include tests or commands the plan's `## Acceptance` records as run.
- Without `{has_fab}`: commands run in this session.
- If nothing is recorded: `Validation: none recorded`. Never invent tests.

#### 1g. Failure policy and prints

- **Evidence production never STOPs the ship.** A failed demo, a failed hand-run, or an infeasible rig becomes an incomplete-evidence line in the body, plus a `  ⚠ evidence — incomplete: <what is missing>` print.
- **A failed body write STOPs.** This is a `gh pr edit --body-file` failure on an existing PR, and it fails fast like the 3d `fab pr-sync` failure. Ship stays `active` for retry. A body-generation failure at creation still uses the existing `--fill` fallback.
- **A failed attach upload is a warning, not a stop.** When `gh pr edit --attach` exits non-zero, print `  ⚠ evidence — attachment upload failed: <gh stderr>` and continue. gh still applies the uploads that succeeded.
- New contract print literals, one per outcome:
  - `  ✓ evidence — just demo <name>[, <name>…] (before + after)`
  - `  ✓ evidence — by hand (before + after)`
  - `  ✓ evidence — No evidence: <reason>`
  - `  ✓ evidence — existing (author-provided)`
  - `  ⚠ evidence — incomplete: <missing>`
  - `  ✓ attach — <N> file(s)` (only when an attach line ran)

#### 1h. Frontmatter

`allowed-tools` gains `Bash(just:*)`, giving `Bash(git:*), Bash(fab:*), Bash(gh:*), Bash(just:*)`. The description should mention evidence, for example: "Autonomously commit, push, and create or finalize a draft GitHub PR with Before/After evidence — no prompts, no questions." Update the `## Rules` section so it states the evidence exception to fail-fast (1g).

### 2. `src/kit/skills/_pipeline.md` — PR Boundary Procedure

- **Apply-exit open, step 3.** Create the draft PR per `git-pr.md` Step 3c, **omitting the evidence block**, and do not run Step 3b-bis. Ship produces the evidence (`git-pr.md` Step 3b-bis).
- **Rules.** Add one bullet: PR evidence is ship-time only. No boundary (apply-exit open, review-pass, hydrate) runs demos or writes the evidence block, because review rework can still change behavior after apply exit. This is a pointer to the owner, not a restatement of the evidence rules.
- The review-pass and hydrate boundaries are unchanged. They do not touch the body beyond `fab pr-sync`, which preserves the evidence block.

### 3. `src/kit/skills/_cli-fab-pr.md` — sweep only

- `fab pr-sync` already states "Every other byte of the body stays intact". Verify that this still reads correctly once a fab evidence block exists, and optionally note that the evidence block is maintained by `git-pr.md` Step 3b-bis rather than by any `fab` command.
- Verify the `git-pr.md` Step 3c and 3d pointers still resolve after the step insertion. No CLI signature changes, so no Go or test changes.

### 4. Twin and sibling skills — sweep

- **`fab-ff.md` ↔ `fab-fff.md`:** neither restates PR-body content today. fab-ff's description and Purpose say the run "ends with an OPEN draft PR a later /git-pr finalizes". Make sure the wording stays truthful, which means that draft carries no evidence until `/git-pr` runs. Any wording added to one twin must be mirrored in the other. Keep both as pointers, with no restated evidence rules.
- **`fab-adopt.md`:** ships through `/git-pr`, which usually finds an OPEN PR with an author-written body. The 1e author-provided-evidence detection covers this. Verify that the adopt flow's description of its ship step (Step 3c create / Step 3d Meta sync) still reads correctly, and add a pointer to Step 3b-bis only if the step list is enumerated there.
- **`fab-continue.md`:** the ship stage delegates to `/git-pr`, and its PR-boundary pointer to `_pipeline.md` is unchanged. Verify only.

### 5. `docs/specs/skills.md`

- The `/git-pr` section's Purpose, Behavior list, Key properties, Flow tree, and Tools get these changes:
  - Add a `3b-bis Evidence` node to the Flow covering the ladder (host mapping → No evidence → `just demo <name> --before <merge-base>` → by-hand → incomplete) and the upsert or attach behavior.
  - Add `just` to Tools.
  - Add the `## Evidence` block to the body description in Behavior item 5.
  - Add the evidence lines to the Example output.
- `/fab-ff` and `/fab-fff` sections: the ship and finalize lines note that evidence lands at ship. Mirror the wording in both.
- `_pipeline` partial flow skeleton, if present under § Skill Helpers § Partial Flow Skeletons: the apply-exit open omits evidence.

### 6. Memory (hydrate)

- `docs/memory/pipeline/execution-skills.md`: the `/git-pr` evidence step (ladder, block, upsert, failure policy, prints) and the PR Boundary Procedure's ship-only evidence rule, with a Design Decision for ship-only timing and the hand-run-else-name-gap fallback.
- `docs/memory/distribution/pr-evidence.md`: § Evidence by change type gains a pointer stating that `/git-pr` consumes the recipe at ship (`just demo <name> --before <merge-base>`). fab-kit's own `fab/project/context.md` evidence table is the host mapping `/git-pr` reads in this repo.

### This change's own evidence

This change edits only skill prose and docs. Under fab-kit's evidence table, its own PR states `No evidence: skill-prose-only change…`. Validation is review plus the Go guard test for deployed-content citations, which lives under `src/go/fab-kit/cmd/fab/` and fails if deployed kit content cites fab-kit-only paths.

## Affected Memory

- `pipeline/execution-skills`: (modify) `/git-pr` Step 3b-bis evidence procedure (decision ladder, `just demo --before <merge-base>` invocation, by-hand rig fallback, `fab evidence` marker block, body order, upsert and author-evidence detection, failure policy, print literals, `Bash(just:*)`), plus the PR Boundary Procedure's ship-only evidence rule and the related design decisions
- `distribution/pr-evidence`: (modify) note that `/git-pr` drives the recipe at ship and reads the host evidence table from `fab/project/context.md`

## Impact

- **Kit skills (deployed):** `src/kit/skills/git-pr.md` (primary), `src/kit/skills/_pipeline.md`, sweep-verify `src/kit/skills/_cli-fab-pr.md`, `src/kit/skills/fab-ff.md`, `src/kit/skills/fab-fff.md`, `src/kit/skills/fab-adopt.md`, `src/kit/skills/fab-continue.md`.
- **Specs:** `docs/specs/skills.md` (`/git-pr`, `/fab-ff`, `/fab-fff`, `_pipeline` sections).
- **Memory:** `docs/memory/pipeline/execution-skills.md`, `docs/memory/distribution/pr-evidence.md`.
- **No Go changes, no CLI signature changes, no migration.** No user data is restructured, and `fab pr-sync` already preserves non-Meta bytes.
- **Guardrail:** the Go test in `src/go/fab-kit/cmd/fab/` that forbids fab-kit-only paths in deployed content must still pass. Run it scoped, with `go test ./src/go/fab-kit/cmd/fab/...` or the narrower test name.
- **Downstream repos:** every repo shipping through `/git-pr` starts getting an `## Evidence` block. Repos with `just demo` get recipe-driven evidence, and repos without it get by-hand or `No evidence:` evidence. Host repos may add a surface-to-evidence table to `fab/project/context.md` to steer demo selection.

## Open Questions

- Should the `fab/project/context.md` scaffold (`src/kit/scaffold/`) gain an optional, commented "PR evidence" section template, so host repos know where `/git-pr` looks for their mapping? Leaning no for this change. Apply may note it as a follow-up.
- Should hand-run evidence on a repo without `just demo` attempt builds at all, or only run already-installed binaries? The plan should define "feasible" concretely. Current intent: attempt when the host's `fab/project/context.md` names a build command or the repo has an obvious one, and otherwise name the gap.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Evidence is produced at ship only; the apply-exit open omits the evidence block | Asked — user chose "Ship only" over producing at both apply exit and ship | S:95 R:75 A:90 D:95 |
| 2 | Certain | No-covering-demo fallback: hand-run on an isolated rig when feasible, else an incomplete-evidence line; git-pr never authors demo inputs and plan generation is unchanged | Asked — user chose "Hand-run, else name gap" over apply-authored demo inputs and gap-only | S:95 R:75 A:90 D:95 |
| 3 | Certain | git-pr.md owns the evidence procedure and restates the standard's operative rules; no fab-kit-only paths in src/kit (standard named in prose) | User instruction + Constitution V + code-quality fab-kit-only-owner exception | S:95 R:80 A:95 D:95 |
| 4 | Certain | No Go/CLI change; evidence handling is agent-side skill prose | Demo selection and observability judgment need agent reasoning (Constitution I); recipe already renders the block; pr-sync already preserves non-Meta bytes | S:80 R:80 A:90 D:85 |
| 5 | Confident | New Step 3b-bis between Push and Create PR; evidence block appended after `## Changes` in creation body | Must run before 3c so the creation body includes it; mirrors existing step-suffix naming (3a-bis, 3a-ter) | S:70 R:85 A:80 D:70 |
| 6 | Confident | Marker-delimited `<!-- fab evidence:start/end -->` block, upserted via `gh pr edit --body-file`; author-provided evidence outside markers is left untouched and skips production | Mirrors the fab pr-meta marker convention; preserves human edits; protects /fab-adopt PRs with author-written evidence | S:65 R:80 A:75 D:65 |
| 7 | Confident | Recipe invoked as `just demo <name> --before "$merge_base"` with an explicit merge-base SHA against `$base_branch` | Standard allows `--before <ref>`; explicit SHA is deterministic for stacked changes regardless of each recipe's bare-`--before` resolution | S:70 R:85 A:80 D:70 |
| 8 | Confident | Recipe detection via `command -v just` + `just --show demo`; demo selection uses the host's fab/project/context.md or constitution mapping first, then committed demo inputs | Standard says each repo names its surface→evidence mapping in constitution/context; fab/project/ paths are citable from deployed content | S:70 R:85 A:75 D:70 |
| 9 | Confident | Evidence failures never STOP ship (become incomplete-evidence lines + ⚠ print); a failed body write STOPs; attach failure warns | Evidence is honest-reporting, not a ship gate; body write mirrors 3d pr-sync fail-fast; gh applies partial attachments | S:60 R:85 A:70 D:65 |
| 10 | Confident | Re-run idempotency: on an OPEN PR with nothing new pushed and a fab block present, leave it; refresh only when this invocation committed/pushed | Constitution III (idempotent re-runs); avoids re-running demos on a no-op ship | S:60 R:85 A:80 D:70 |
| 11 | Confident | `Validation:` line reports only recorded review outcome / acceptance-recorded tests / session commands, else `none recorded` | Standard: report only evidence actually produced, never describe unrun scenarios as passing | S:70 R:85 A:80 D:75 |
| 12 | Certain | Add `Bash(just:*)` to git-pr allowed-tools; mention evidence in the description | Recipe runs need `just`; description is the skill's discovery surface | S:65 R:90 A:85 D:80 |
| 13 | Certain | Sweep class: fab-ff/fab-fff (mirrored wording, pointers only), fab-adopt, fab-continue, _pipeline, _cli-fab-pr, docs/specs/skills.md, execution-skills.md, pr-evidence.md | User-listed sweep plus code-quality Sibling Sweeps; fab-adopt/fab-continue also ship via /git-pr | S:80 R:85 A:80 D:75 |
| 14 | Confident | Hand-run "feasible" = host names a build/run path or one is obvious and no unfakeable external service is required; otherwise name the gap | Plan must define it concretely; reasonable default, easily tuned at review | S:45 R:80 A:55 D:45 |
| 15 | Confident | Scaffold context.md template is NOT extended with a PR-evidence section in this change | Out of stated scope; could help host repos discover the mapping slot — noted as follow-up | S:40 R:85 A:55 D:50 |

15 assumptions (6 certain, 9 confident, 0 tentative, 0 unresolved).
