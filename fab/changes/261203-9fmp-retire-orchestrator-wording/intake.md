# Intake: Retire the Word "Orchestrator" from fab

**Change**: 261203-9fmp-retire-orchestrator-wording
**Created**: 2026-12-03

## Origin

Conversational, from a `/fab-discuss` session held in the hexokit repo on 2026-12-03, third of three
linked changes:

1. **gig** shipped a fifth role named `orchestrator` ("who coordinates the work"; gig v0.3.0, change
   `261203-tuht-ship-orchestrator-role`). It follows the session's CLI with a lighter model.
2. **hexokit** points its operator chat at that role (change `261203-55cg-operator-chat-orchestrator-role`).
3. **fab-kit** (this change) stops using the word for anything else.

The user's instructions:

> Regarding the naming collision - clean it - reduce the use of the word orchestrator where we don't
> mean this orchestrator role.

> Yes - oprator chat only. Fab pipeline session - nothing special about them - the remain the role
> "sesion" like any other agent chat.

Asked whether fab-kit's 476 uses across 88 files should be cleaned too, the user picked "Add it as a
third change now", with "pipeline session" and "sequencer" offered as example replacement terms.

## Why

1. **The problem.** fab calls the agent session that runs `/fab-ff`, `/fab-fff` or `/fab-continue`
   "the orchestrator", and calls those skills "orchestrator skills". gig now ships a role named
   `orchestrator`, and fab resolves every stage's agent through gig. A reader who meets "the
   orchestrator" in a fab skill next to `fab dispatch resolve` output will reasonably conclude that
   fab's pipeline session runs on gig's `orchestrator` role. It does not: it is an ordinary agent chat
   on gig's `session` role, and fab uses only `session`, `worker`, `review` and `quick`.
2. **If we don't fix it.** The same word means two different things in one toolkit, in the documents
   agents read as instructions. The cost is wrong inferences about which model a pipeline session
   runs on, and a standing temptation to "fix" fab by pointing its sessions at the wrong role.
3. **Why this approach.** fab already has its own words for both things the term covers: **sequencer**
   (27 uses in `src/kit/skills/`, e.g. "the orchestrator (sequencer) owns all transitions") and
   **driver** (55 uses; `_pipeline.md` binds `{driver}` to `fab-ff` / `fab-fff`). Using the words the
   kit already defines is a smaller change than inventing a third.

## What Changes

This is a **wording-only** change. No behavior, command, flag, file name, JSON or YAML key, status
value, exit code or `.status.yaml` field changes. If any occurrence of the word turns out to be
machine-read (a key, a value compared in code, a test fixture of real output), leave it and report it
in the apply result instead of renaming it.

### 1. The term map

Replace the noun "orchestrator(s)" by what it means at each site:

| What it means there | Replace with | Example |
|---|---|---|
| The agent session that sequences a change's stages: dispatches stage workers, reads their results, and owns every `fab status` transition (`/fab-continue`, `/fab-ff`, `/fab-fff`, `/fab-adopt` contexts) | **sequencer** | "in this orchestrator's own context" → "in this sequencer's own context"; "the orchestrator owns all transitions" → "the sequencer owns all transitions"; "orchestrator session" → "sequencer session"; "the orchestrator (sequencer) owns" → "the sequencer owns" |
| `/fab-ff` and `/fab-fff` as a class of skill | **driver** / "driver skills" | "Orchestrator skills (`/fab-ff`, `/fab-fff`, …)" → "Driver skills (…)"; "an auto-rework-capable orchestrator (`/fab-ff`, `/fab-fff`, …)" → "an auto-rework-capable driver (…)" |
| `/fab-proceed` | "entry skill" / "entry point" | "the prefix-step orchestrator `/fab-proceed`" → "the prefix-step entry skill `/fab-proceed`"; its `description:` "Context-aware orchestrator — detects state, …" → "Context-aware entry point — detects state, …" |
| A tool outside fab that calls a fab command (hexokit, an operator) | **caller** / "calling tool" | "so an orchestrator is woken by a change" → "so the caller is woken by a change" |
| A Go function that coordinates steps (e.g. "the Sync orchestrator") | "coordinator" or the function's own name | comment-only |

Pick per occurrence by meaning, not by search-and-replace: most uses in skills are the first row;
`fab dispatch` help text and `_cli-fab-pane.md` are usually the first row too (the sequencer is who
runs those commands), and only genuinely external readers are "callers".

Section headings change with their text, and every cross-reference to a renamed heading is updated in
the same change: `_preamble.md` "## Subagent Dispatch (Orchestrator Skills)" becomes
"## Subagent Dispatch (Driver Skills)", including its Contents entry and any "§ Subagent Dispatch"
pointer that quotes the parenthetical.

### 2. What is left alone

- Verb and activity forms: "orchestrates", "orchestration" (e.g. `docs/specs/glossary.md` "Agent and
  worker orchestration", `docs/site/skill.md` "it orchestrates *you*").
- History and dated records: everything under `fab/changes/` (including `archive/`),
  `docs/memory/**/log.md` and `log.seed.md`, `docs/specs/findings/**`, `docs/findings/**`.
- Already-shipped migration instructions: `src/kit/migrations/**`.
- Identifiers quoted as data: change folder names and branch names such as
  `260325-kxw7-fab-proceed-orchestrator`, and product names.
- Any mention that really means gig's `orchestrator` role (none exists today; see § 3).

### 3. One sentence that states the fact

Where the kit documents the stage → gig role map (`src/kit/skills/_cli-fab-pane.md` § fab dispatch
resolve, mirrored where `docs/specs/stage-models.md` lists the roles), add one sentence: fab uses
gig's `session`, `worker`, `review` and `quick` roles; it does not use gig's `orchestrator` role, and
the session that sequences a pipeline is an ordinary `session`. No code changes with it:
`src/go/fab/internal/agent/gigroles.go` keeps its four constants.

### 4. Where the word lives today (live content only)

| Area | Files | Notes |
|---|---|---|
| Kit skills, `src/kit/skills/` | `_preamble.md` (16 uses), `_pipeline.md` (9), `fab-continue.md` (7), `_review.md` (6), `_cli-fab-pane.md` (6), `docs-reorg-memory.md` (3), `docs-hydrate-memory.md` (3), `fab-fff.md` (2), `_generation.md` (2), `git-pr-review.md`, `fab-proceed.md`, `fab-issue.md`, `fab-adopt.md`, `_cli-fab.md`, `_cli-agents.md` (1 each) | The canonical sources. Never edit `.agents/skills/` or `.claude/skills/` (deployed copies). `fab-proceed.md`'s frontmatter `description:` is user-visible in skill listings. |
| Go, `src/go/` | 44 uses. Five are help or generated-config strings: `cmd/fab/dispatch_open.go`, `dispatch_ready.go`, `dispatch_deliver.go`, `pr_sync.go`, `internal/configref/configref.go`. The rest are comments, including in `_test.go` files. | Help text is user-visible: keep `src/kit/skills/_cli-fab.md` / `_cli-fab-pane.md` consistent with it (Constitution: CLI changes update the owning reference partial), and update any help-dump expectation. `configref.go` text is what `fab config upgrade` writes into projects' `config.yaml` reference fences. |
| Specs, `docs/specs/` | `harness-adapters.md` (39), `skills.md` (10), `stage-models.md` (5), `glossary.md`, `overview.md`, `architecture.md` | Specs are human-curated; this edit is the user's own request, applied by hand per occurrence. `skills.md` lines that quote change names keep them. |
| Site and README | `docs/site/skill.md` (one noun use), `README.md` (the `/fab-proceed` row) | If `docs/site/skill.md` has an embedded copy guarded by a sync test, run the repo's sync step. Check the toolkit standards (`shll standards`) before editing help output, README or `docs/site/`. |
| Memory, `docs/memory/` (hydrate stage) | `pipeline/execution-skills` (47), `_shared/context-loading` (25), `runtime/dispatch` (21), `pipeline/planning-skills` (16), `runtime/agent-primitives` (7), `pipeline/clarify` (6), `pipeline/change-lifecycle` (5), `distribution/kit-architecture` (5), `pipeline/issue-linking`, `memory-docs/templates`, `memory-docs/hydrate`, `runtime/pane-commands`, `pipeline/schemas`, `distribution/distribution`, `distribution/setup`, `pipeline/hooks-may-enhance-never-own` | Wording only, same term map. |

### 5. Verification

- `grep -rIiE 'orchestrator' src/kit/skills src/go docs/specs docs/site README.md` returns only the
  sentence from § 3, quoted change names, and anything deliberately left per § 2 (each such remaining
  line is listed in the apply result).
- The repo's own gates pass (the Go test suite, and whatever lint or skill checks
  `fab/project/code-quality.md` names).
- No test expectation was changed other than expectations of the reworded help or config text.

### Non-Goals

- No renaming of commands, flags, files, config keys, status values, or the `{driver}` parameter.
- No change to which gig role any stage or prefix step resolves.
- No edits to deployed skill copies in this or any other repo; they update on the next fab-kit
  release and `fab sync`.
- No fab-kit release as part of this change.
- No rewriting of history (change folders, logs, findings, shipped migrations).

## Affected Memory

- `pipeline/execution-skills`: (modify) wording only: orchestrator → sequencer / driver per the term map
- `_shared/context-loading`: (modify) wording only
- `runtime/dispatch`: (modify) wording only; add the fact that fab does not use gig's `orchestrator` role
- `pipeline/planning-skills`: (modify) wording only
- `runtime/agent-primitives`: (modify) wording only
- `pipeline/clarify`: (modify) wording only
- `pipeline/change-lifecycle`: (modify) wording only
- `distribution/kit-architecture`: (modify) wording only
- `pipeline/issue-linking`: (modify) wording only
- `memory-docs/templates`: (modify) wording only
- `memory-docs/hydrate`: (modify) wording only
- `runtime/pane-commands`: (modify) wording only
- `pipeline/schemas`: (modify) wording only
- `distribution/distribution`: (modify) wording only
- `distribution/setup`: (modify) wording only
- `pipeline/hooks-may-enhance-never-own`: (modify) wording only

## Impact

- **Kit content**: 15 skill files under `src/kit/skills/` (prose, one heading, one frontmatter
  description).
- **Go**: comments in about 27 files and five user-visible strings (four command help texts and the
  generated `config.yaml` reference text). No logic.
- **Docs**: six spec files, `docs/site/skill.md`, `README.md`, 16 memory files.
- **Downstream**: projects see the new wording after the next fab-kit release and `fab sync`; the
  regenerated `config.yaml` reference fence changes by the reworded comment line only.
- **Risk**: cross-references to the renamed `_preamble.md` heading, and help text quoted in the CLI
  reference partials, must stay in step.

## Open Questions

None.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | fab-kit stops using the noun "orchestrator" for its pipeline session, its skills and its callers | Discussed — user: "reduce the use of the word orchestrator where we don't mean this orchestrator role", and chose "Add it as a third change now" for fab-kit | S:90 R:85 A:90 D:85 |
| 2 | Certain | fab's pipeline session stays on gig's `session` role; fab does not use gig's `orchestrator` role | Discussed — user: "Fab pipeline session - nothing special about them - the remain the role session" | S:95 R:85 A:95 D:95 |
| 3 | Confident | The session that sequences stages is called the "sequencer" | The kit already uses the word 27 times for exactly this, and the user was offered "sequencer" as an example replacement | S:60 R:85 A:80 D:70 |
| 4 | Confident | `/fab-ff` and `/fab-fff` as a class are "drivers" | `_pipeline.md` already names them so (`{driver}`, "Driver Framing", "both drivers") | S:55 R:85 A:85 D:75 |
| 5 | Confident | `/fab-proceed` is described as an "entry skill" / "entry point", not a driver | It is not a `{driver}` in `_pipeline.md`'s sense; it runs prefix steps and then delegates to `/fab-fff` | S:45 R:90 A:70 D:55 |
| 6 | Confident | External tools that call fab are "callers" | Plain word; matches gig's and hexokit's cleanup in the sibling changes | S:55 R:90 A:75 D:70 |
| 7 | Confident | Verb and activity forms ("orchestrates", "orchestration") stay | The instruction targets the noun used for other things; same rule as the hexokit change | S:50 R:90 A:70 D:60 |
| 8 | Confident | History, logs, dated findings and shipped migrations are not rewritten | They record what was said at the time; rewriting them is not a wording cleanup | S:55 R:85 A:80 D:75 |
| 9 | Confident | Specs under `docs/specs/` are edited although they are human-curated | The user asked for this cleanup; the rule against tooling overwriting specs is about generated content | S:55 R:85 A:70 D:65 |
| 10 | Confident | One sentence is added stating that fab does not use gig's `orchestrator` role | It records the user's decision where a reader looks up the stage → role map, and prevents the wrong inference this change exists to remove | S:50 R:90 A:75 D:65 |
| 11 | Certain | Nothing machine-read is renamed; an occurrence that turns out to be machine-read is left and reported | Wording-only change; the CLI and file formats are contracts | S:75 R:90 A:90 D:90 |
| 12 | Confident | No fab-kit release is cut by this change | Only gig's merge and release were authorized in the discussion | S:65 R:90 A:80 D:80 |

12 assumptions (3 certain, 9 confident, 0 tentative, 0 unresolved).
