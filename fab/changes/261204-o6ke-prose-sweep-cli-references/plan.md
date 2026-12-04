# Plan: Prose sweep: CLI references

**Change**: 261204-o6ke-prose-sweep-cli-references
**Intake**: `intake.md`

## Requirements

### CLI references: content rule

#### R1: Caller-facing contract only
Each of the seven files `src/kit/skills/_cli-fab.md`, `_cli-fab-lifecycle.md`, `_cli-fab-pr.md`, `_cli-fab-docs.md`, `_cli-fab-pane.md`, `_cli-agents.md` and `_cli-external.md` SHALL keep the caller-facing contract: signatures and argument forms, exit codes and tiers, output forms (fields, exact marker/error/refusal strings), refusals, and ordering gotchas. Each file SHALL drop flag descriptions that a source-built `--help` prints with the same meaning, explanations of how Go implements a behaviour, and second or later restatements of a rule owned elsewhere (replaced by a pointer to the owner). A sentence whose load-bearing status is uncertain MUST be kept and recorded in `plan.md` `## Notes` for the PR body. The change MUST NOT alter any behaviour.

- **GIVEN** a section that restates the flag list `fab dispatch wait --help` already prints
- **WHEN** the section is swept
- **THEN** the restated flag descriptions are removed, and the exit codes, states and timing contract stay

- **GIVEN** a sentence whose deletion might lose a caller-relevant gotcha
- **WHEN** the agent is unsure
- **THEN** the sentence is kept and listed under `## Notes` → "Kept (uncertain)"

#### R2: No fab-kit-only citations and no history narration
The seven files MUST NOT cite `internal/…` packages, `*.go` files, `file.go:NNN` line refs or `src/go/…` paths (Constitution V); the behaviour each citation described SHALL be kept in prose. The files MUST NOT carry history narration: change IDs (`YYMMDD-xxxx`), PR/issue numbers (`#NNN`), version-history phrasing ("removed in 2.14.0", "since …", "for one minor release" when describing past), audit references ("finding F49"), probe dates ("probed live on …", "verified 2026-…"), "legacy `{has_fab}`", and retired "operator" wording. Each fragment SHALL be rewritten as present-tense truth or deleted.

- **GIVEN** the finished files
- **WHEN** `grep -nE 'internal/|[a-z_]+\.go\b|src/go' src/kit/skills/_cli-*.md` runs
- **THEN** it prints nothing
- **AND** `grep -nE '\b2[56][01][0-9]{3}-[a-z0-9]{4}\b|#[0-9]{3}\b' src/kit/skills/_cli-*.md` prints nothing

#### R3: Guards and pointers survive
The `_cli-fab.md` § Calling Convention router paragraph (starting "`fab <command> <subcommand> [args...]`. `fab` is a router dispatching workspace commands …") MUST stay byte-identical. The string `fab agent` MUST NOT appear in `src/kit/skills`. Every `§` pointer from any `src/kit/**` file into the seven files MUST resolve to an existing heading that still says what the pointer claims; a merged or renamed heading SHALL be retargeted in every pointing file in this change. Each file's `## Contents` list SHALL match its headings. The `fab memory-index` alias pointer in `_cli-fab-docs.md` MUST be left untouched (S4 owns it).

- **GIVEN** the sweep is complete
- **WHEN** `go test` runs `clifab_doc_test.go`, `lifecycle_collision_test.go`, `config_retired_test.go` and `kit_portability_test.go`
- **THEN** all pass with no Go change

- **GIVEN** `_dispatch.md` points at `_cli-fab-pane.md` § reap
- **WHEN** the pane file is swept
- **THEN** a `### reap` heading still exists and still documents the guard and no-op cases

#### R4: Do-not-cut list preserved
The following MUST survive in substance: `### stage_hooks` including the post-hook re-run trap; the `--or-none` token rules; the `fab dispatch status` state tables (five states and the pane arm's three-state subset); the mid-stage `deliver` refusal; `delivered` reported even when false; the archive soft-skip line; `## Common Error Messages`; the `_cli-agents.md` exec contract ("the owner statement — point here, never restate").

- **GIVEN** the sweep is complete
- **WHEN** a reviewer checks each item on the list
- **THEN** each is present with its original meaning

### CLI references: per-file sweeps

#### R5: `_cli-fab-lifecycle.md`
`## fab config` SHALL keep: cascade order (environment > system > project > defaults), empty values fall through, system outranks project, the `scope:` rule for `--system`, the value-domain table, `upgrade --check` exit semantics, retired keys deleted by `upgrade` (not parked). It SHALL drop: the JSON row-schema essay (keeping field names a caller parses), fence/anchor mechanics, the A/B/C key categories, and configupgrade internals. The retired-agent-keys notice SHALL have its single owner under § fab config; other files point at it. `## Workspace Command Exit Semantics` SHALL keep the caller contract and drop sync internals and retired "operator" wording. `## fab migrations-status` SHALL drop its JSON schema detail and point at `fab-setup.md` for parsing, keeping call form and exit codes.

- **GIVEN** a reader looking for the retired agent keys
- **WHEN** they grep the seven files
- **THEN** the full list appears once, under `_cli-fab-lifecycle.md` § fab config, and other mentions point there

#### R6: `_cli-fab.md` core
`## fab score` SHALL point at `_srad.md` for the composite formula and the 80/50/20 grade bands and SHALL keep the penalty curve, `score = clamp(5.0 − Σ penalty, 0, 5)`, the no-hard-fail / no-coverage-factor rules, and the flat 3.0 gate with `--check-gate` exit. `### fab batch` SHALL keep the agent form `fab batch archive --quiet --yes` and its refusals ($TMUX then `wt` for launch; non-TTY without `--yes` refuses; `--dry-run`/`--yes` mutually exclusive; empty set is a benign exit-0 no-op). The other sections follow R1.

- **GIVEN** an agent needs the score penalty curve
- **WHEN** it reads `_cli-fab.md` § fab score
- **THEN** it finds the curve and the gate, and a pointer to `_srad.md` for the composite and bands

#### R7: `_cli-fab-pr.md` and `_cli-fab-docs.md`
`## fab pr-meta` SHALL keep its call form, the required `--type`, the empty-stdout rule and the exact marker lines. `## fab pr-sync` SHALL keep its consumer pointer to `_pipeline.md` § PR Boundary Procedure. `## fab docs-index` SHALL keep the `--check` exit table, the JSON fields, the warning kinds including the sampling lower-bound rule, the manual/generated marker strings, and the first-run seed-import sentence.

- **GIVEN** `/git-pr` follows its pointer to `_cli-fab-pr.md` § fab pr-meta
- **WHEN** it builds the PR body
- **THEN** the required `--type` flag, empty-stdout rule and marker lines are all present

#### R8: `_cli-fab-pane.md`
The two-arm `ready` mechanics and the `deliver` sequence SHALL be stated once under `## fab pane`; `fab dispatch ready` and `fab dispatch deliver` SHALL add only their record gates and refusals. The restart-alias guard SHALL be stated once (others point at it). The file SHALL drop: placement internals beyond the caller-visible `dispatch.min_cols`/`min_rows` floor and window fallback; `setsid`/`SysProcAttr` detail (keeping the `$SHELL -i -c` wrap and `; exec $SHELL` fallback contract); wait's `DeriveState` internals; reap's "why in Go" passages; map's rk-delegation internals (keeping the identity-key contract and output fields); agent-state version history. It SHALL keep `fab dispatch resolve`'s output contract and `fab dispatch open --reuse-pane` refusals.

- **GIVEN** the restart-alias guard is described in several sections today
- **WHEN** the file is swept
- **THEN** exactly one section states the guard and the others point at it or no longer mention it

#### R9: `_cli-agents.md`
Each dictionary entry (`### claude`, `### codex`, `### agy`, `### kimi`) SHALL point at `gig clis show <cli>` for argv, prompt mode, fills and capabilities and SHALL keep only observed quirks (trust walls, kimi's box-rune echo, `-p` takes an argument, kimi rejects `--yolo` with `-p`, `codex exec` is a subcommand), plus the model-discovery recipe pointer. Version-verified claims that conflict with gig's own definitions SHALL be dropped. `### Codex MCP Bridge (recipe)` and the exec contract SHALL stay. Half A procedures follow R1.

- **GIVEN** an agent needs kimi's argv
- **WHEN** it reads `_cli-agents.md` § kimi
- **THEN** it is pointed at `gig clis show kimi` and finds only the kimi quirks inline

#### R10: `_cli-external.md`
The file SHALL keep the fab-owned content (the `rk notify` escalation send, the agent-messaging and pane peek/kill/process pointers, the `help-dump` contract, the binary gate, fab-specific tmux gotchas) and drop restated delegation rationale.

- **GIVEN** `_dispatch.md` points at `_cli-external.md` § Pipeline escalation send and § Delegation and binary gate
- **WHEN** the file is swept
- **THEN** both headings exist and own their content

### Specs and reporting

#### R11: Sibling sweep
Before apply finishes, the aggregate specs (`docs/specs/skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) SHALL be grepped for claims about the contents of the seven files that this change makes false; such claims SHALL be corrected. `docs/memory/` SHALL be grepped the same way; memory edits are hydrate's, so apply SHALL list each needed memory edit in `## Notes` (expected: `runtime/agent-primitives` dictionary Requirement and DD; `distribution/kit-architecture` CLI-reference DD).

- **GIVEN** `docs/memory/runtime/agent-primitives.md` says the dictionary records invocation grammar
- **WHEN** apply finishes
- **THEN** `## Notes` names that Requirement for hydrate to rewrite

#### R12: Measured report
`## Notes` SHALL record before/after bytes for each of the seven files against the intake targets, the "Kept (uncertain)" list, and any doc-vs-binary drift fixed, so ship can carry them into the PR body.

- **GIVEN** apply is complete
- **WHEN** a reviewer opens `plan.md` `## Notes`
- **THEN** a seven-row byte table, a kept-uncertain list and a drift-fix list are present (lists may say "none")

### Non-Goals

- Go code changes of any kind — the content guards must pass unchanged
- Moving text between files or splitting/merging files — L3 settled the layout
- Deleting the `fab memory-index` alias pointer and older-binary fallbacks — S4's scope
- Prose sweeps of non-`_cli-*` skills — S1/S3/S4; other skills change only to retarget a pointer to a renamed heading
- Editing `docs/memory/` — hydrate does it

### Design Decisions

#### CLI References Carry the Caller Contract, `--help` Owns Flag Descriptions
**Decision**: The `_cli-*` references document only what a caller acts on and `--help` does not reliably carry: signatures, exit codes, output forms, refusals and ordering gotchas. Flag descriptions are owned by `--help`; per-CLI invocation grammar is owned by `gig clis show <cli>`; Go internals and history are not documented in deployed skills.
**Why**: Pointer reads load whole files, so restated `--help` text and internals are paid for on every run and drift from the code. `--help` and gig's definitions are generated from the code and cannot drift.
**Rejected**: Generating references from `--help` (refusals, state tables and exit tiers are not in `--help`); rewriting from scratch (loses load-bearing detail in a prose-only step).
*Introduced by*: 261204-o6ke-prose-sweep-cli-references

## Tasks

### Phase 1: Setup

- [x] T001 Build `go build -o <scratch>/fab-go ./src/go/fab/cmd/fab` and `go build -o <scratch>/fab-kit ./src/go/fab-kit/cmd/fab-kit` into a scratch dir; dump `--help` for every command/subcommand documented in the seven files; record each file's current bytes in `## Notes` <!-- R12 -->
- [x] T002 Inventory every `§` pointer from `src/kit/**` into the seven files (`grep -rnE '_cli-(fab|fab-lifecycle|fab-pr|fab-docs|fab-pane|agents|external)(\.md)? §' src/kit`); treat each target heading as protected <!-- R3 -->

### Phase 2: Core Implementation

- [x] T003 [P] Sweep `src/kit/skills/_cli-fab-lifecycle.md`: § fab config keep/drop, retired-agent-keys single owner, Workspace Command Exit Semantics, migrations-status pointer to `fab-setup.md`, remaining sections per R1 <!-- R5 -->
- [x] T004 [P] Sweep `src/kit/skills/_cli-fab.md`: § fab score pointer to `_srad.md` + penalty curve/gate kept, § fab batch agent form and refusals, other sections per R1; router paragraph untouched <!-- R6 -->
- [x] T005 [P] Sweep `src/kit/skills/_cli-fab-pr.md` and `src/kit/skills/_cli-fab-docs.md` per R7; leave the `fab memory-index` alias pointer untouched <!-- R7 -->
- [x] T006 [P] Sweep `src/kit/skills/_cli-fab-pane.md`: `ready`/`deliver` once under `## fab pane`, restart-alias guard once, drop placement/`setsid`/`DeriveState`/reap-why-Go/map-rk/agent-state-history internals, keep resolve contract and `--reuse-pane` refusals <!-- R8 -->
- [x] T007 [P] Sweep `src/kit/skills/_cli-agents.md`: dictionary entries → `gig clis show <cli>` pointer + observed quirks; keep MCP bridge recipe and exec contract; Half A per R1 <!-- R9 -->
- [x] T008 [P] Sweep `src/kit/skills/_cli-external.md` per R10 <!-- R10 -->

### Phase 3: Integration & Edge Cases

- [x] T009 Cross-file narration/citation sweep over all seven files with the R2 greps plus a wider manual pass (version history, "operator", probe dates, finding refs); retired-keys mentions in `_cli-fab-pane.md`/`_cli-agents.md` point at `_cli-fab-lifecycle.md` § fab config <!-- R2 -->
- [x] T010 Check each do-not-cut item against the finished files <!-- R4 -->
- [x] T011 Re-verify every T002 pointer target and each file's `## Contents`; retarget any pointer to a renamed heading; confirm `grep -rn 'fab agent' src/kit/skills` is empty; run `go test ./cmd/fab/...` in `src/go/fab` and `src/go/fab-kit` (covers `clifab_doc_test.go`, `lifecycle_collision_test.go`, `config_retired_test.go`, `kit_portability_test.go`) <!-- R3 -->
- [x] T012 Grep `docs/specs/{skills,glossary,architecture,harness-adapters,stage-models}.md` and `docs/memory/` for claims about the seven files' contents made false by this change; fix specs; list needed memory edits in `## Notes` <!-- R11 -->

### Phase 4: Polish

- [x] T013 Final keep/drop audit: diff each file against HEAD and confirm every removed passage is a `--help` duplicate, Go internal, narration, or restatement with a surviving owner; restore anything else <!-- R1 -->
- [x] T014 Record in `## Notes`: seven-row before/after byte table vs targets, "Kept (uncertain)" list, doc-vs-binary drift fixes <!-- R12 -->

## Execution Order

- T001 and T002 precede Phase 2 (the `--help` dump and protected-heading list inform every sweep)
- T003–T008 are independent per file
- T009–T013 run after all Phase 2 tasks; T014 last

## Acceptance

### Functional Completeness

- [ ] A-001 R1: Each of the seven files carries the caller-facing contract and no longer restates `--help` flag descriptions or Go implementation detail
- [ ] A-002 R2: The two R2 greps print nothing, and no history narration or retired "operator" wording remains in the seven files
- [ ] A-003 R3: The router paragraph is byte-identical to HEAD; `fab agent` does not appear in `src/kit/skills`; the `fab memory-index` alias pointer is unchanged
- [ ] A-004 R4: Every do-not-cut item is present in substance
- [ ] A-005 R5: `_cli-fab-lifecycle.md` § fab config keeps the seven listed contract items and drops the four listed internals; the retired-agent-keys list appears once, there; migrations-status points at `fab-setup.md`
- [ ] A-006 R6: `_cli-fab.md` § fab score points at `_srad.md` for composite and bands and keeps the penalty curve and gate; § fab batch keeps the agent form and four refusals
- [ ] A-007 R7: pr-meta keeps call form, required `--type`, empty-stdout rule, marker lines; docs-index keeps the exit table, JSON fields, warning kinds incl. sampling lower bound, marker strings and seed-import sentence
- [ ] A-008 R8: `_cli-fab-pane.md` states `ready` two-arm mechanics and the `deliver` sequence once under `## fab pane` and the restart-alias guard once; listed internals are gone; resolve contract and `--reuse-pane` refusals remain
- [ ] A-009 R9: Each `_cli-agents.md` dictionary entry points at `gig clis show <cli>` and keeps only observed quirks; MCP bridge recipe and exec contract remain
- [ ] A-010 R10: `_cli-external.md` keeps its fab-owned sections and drops restated delegation rationale
- [ ] A-011 R11: No aggregate spec claims something about the seven files that is now false; `## Notes` lists the memory edits hydrate must make
- [ ] A-012 R12: `## Notes` carries the byte table, kept-uncertain list and drift-fix list

### Behavioral Correctness

- [ ] A-013 R1: No behaviour changes: no Go file, template, migration or non-`_cli-*` skill behaviour is altered (non-`_cli-*` skill edits, if any, are pointer retargets only)

### Scenario Coverage

- [ ] A-014 R3: The four Go content guards pass (`clifab_doc_test.go`, `lifecycle_collision_test.go`, `config_retired_test.go`, `kit_portability_test.go`)
- [ ] A-015 R3: Every `§` pointer from `src/kit/**` into the seven files resolves to a heading that owns the claimed content; every `## Contents` list matches its file's headings

### Edge Cases & Error Handling

- [ ] A-016 R1: Factual claims kept (exit codes, refusal strings, output fields) are true against the source-built binary; any drift found was fixed and listed

### Code Quality

- [ ] A-017 Pattern consistency: Swept sections keep the files' existing heading, table and code-block conventions
- [ ] A-018 No unnecessary duplication: Each rule touched has exactly one owner; other sites point at it
- [ ] A-019 Stating an owned rule AND pointing at its owner: no swept site both restates a rule and points at its owner
- [ ] A-020 Citing fab-kit-only paths from deployed content: no `src/go/*`, `docs/memory/*`, `docs/specs/*`, `docs/site/*` or `internal/…` citation remains in the seven files
- [ ] A-021 Editing deployed skills directly: only `src/kit/skills/` was edited, never `.agents/skills/` or `.claude/skills/`

## Notes

### Help baseline and pointer inventory

Built the workflow and lifecycle binaries from their Go module roots because the repository root has no `go.mod`. Captured 105 `--help` outputs in `/tmp/fab-o6ke.sbeJC5/help/`. The pointer inventory is in `/tmp/fab-o6ke.sbeJC5/pointers-before.txt` and `/tmp/fab-o6ke.sbeJC5/pointers-wrapped.txt`. Re-verified 76 directly named section references in the final tree, including code-spanned and wrapped references. All original headings remain, every Contents list follows its headings, and the router paragraph, docs-index seed-import text, and alias fallback match HEAD.

### Byte report

| Reference | Before (B) | After (B) | Directional target |
|-----------|-----------:|----------:|--------------------|
| `_cli-agents.md` | 34,961 | 11,080 | ≈22,000 B |
| `_cli-external.md` | 8,153 | 3,831 | ≈5,000 B |
| `_cli-fab-docs.md` | 8,249 | 6,040 | Shared family target |
| `_cli-fab-lifecycle.md` | 42,698 | 14,921 | Shared family target, config section ≈20,000 B |
| `_cli-fab-pane.md` | 72,667 | 28,393 | ≈30,000 B |
| `_cli-fab-pr.md` | 9,628 | 4,386 | Shared family target |
| `_cli-fab.md` | 31,119 | 21,058 | Shared family target |

Seven-file total went from **207,475 B** to **89,709 B**, a **56.8%** reduction. The four core/lifecycle/PR/docs references total **46,405 B** against the approximate 38,000 B family target. The config section accounts for **7,571 B**. The remaining family text preserves parser fields, stage and output contracts, compatibility paths, and refusals.

### Kept (uncertain)

- `_cli-fab-pane.md` — kept the manual-window dimensions and failed-geometry fallback because callers may use them to interpret a worker's placement. Kept the launch-timeout caveat about a headless kill reaching the wrapper's process group because it affects recovery.
- `_cli-agents.md` — kept the agy exact-path trust pre-seeding detail and the portable skill discovery note for agy and kimi. Neither needed a fresh interactive probe in this prose-only change.
- `_cli-fab-lifecycle.md` — kept legacy system-file reads and move behavior, including handling when both files exist, because a caller may still have either config layout.

### Doc-vs-binary drift fixes

- `fab pr-meta` renders five pipeline stages (intake through ship). `fab pr-sync` refuses detached HEAD and a branch that does not match the change before it edits a PR. `fab impact` accepts a resolved base ref and uses the three-dot diff's merge base.
- `fab pane capture --json` also reports `pane` and `lines`. `fab pane process` recognizes Codex, agy, and kimi alongside the Claude names and checks the first two command-line tokens. `fab pane map` prints the no-panes line even with `--json`.
- `fab dispatch restart --pane --timeout 0` is refused even with a zero timeout. `fab dispatch reap` can report a pane-kill failure, and `fab dispatch clean --orphans` takes precedence over a positional change. `fab score` always reads intake, including with a different `--stage` spelling.
- The dictionary delegates argv, capabilities, and fills to the definitions dumped by `gig clis show` for all four CLIs. Current `rk mux send` clears copy mode before delivering. For live environment discovery, current HexoKit exposes `rk url` and its documented pane/session queries. The hosted bundle fallback uses the canonical skill pages. [HexoKit skill](https://hexokit.com/docs/skill/) · [wt](https://hexokit.com/wt/skill/) · [idea](https://hexokit.com/idea/skill/) · [hop](https://hexokit.com/hop/skill/)

### Memory edits for hydrate

- `runtime/agent-primitives.md` — rewrite the CLI dictionary Requirement, codex discovery scenario, and “The CLI Dictionary Ships Discovery Recipes, Not Model Catalogs” Design Decision. `gig clis show <cli>` owns argv, prompt mode, model and effort fills, and capabilities. Half B carries observed quirks, model-discovery pointers, and the Codex MCP bridge recipe. Update the pre-send Requirement to reflect that current `rk mux send` clears copy mode before sending.
- `distribution/kit-architecture.md` — add the caller-contract rule to “The CLI Reference Is Split by Consumer”. The references carry signatures, exit codes, output forms, refusals, and ordering constraints. Flag descriptions belong to `--help`. Update the helper table's `_cli-agents` and `_cli-external` rows for gig ownership and the names and URLs of the gated hosted bundles.
- `runtime/pane-commands.md` — correct the process classification description to use the shipped CLI names and the first two command-line tokens. Align its machine-readable field list with the CLI reference.
- `runtime/dispatch.md` — route ready/deliver mechanics to the pane primitives, with the dispatch sections owning stage-record guards. Keep launch placement and shared-pane cleanup under dispatch.

The aggregate spec sweep updated the placement pointer in `docs/specs/harness-adapters.md`. The references in `skills.md`, `glossary.md`, `architecture.md`, and `stage-models.md` still resolve to the same contracts.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Memory edits are left to hydrate; apply records the needed edits in `## Notes` | Pipeline stage ownership: hydrate writes `docs/memory/` | S:90 R:90 A:95 D:90 |
| 2 | Certain | Aggregate specs are edited at apply only where a claim about the seven files is now false | Plan Rule 5 sibling sweep; specs are human-curated, so edits stay minimal | S:80 R:85 A:80 D:80 |
| 3 | Certain | `## Notes` is the carrier for the PR-body material (byte table, kept-uncertain list, drift fixes) | Plan Rule 6 asks for a PR-body note; plan.md is the durable artifact ship reads | S:75 R:90 A:80 D:80 |
| 4 | Certain | The per-file sweeps are independent and marked `[P]`; the apply worker may fan them out | Each task edits one file; cross-file rules are handled in Phase 3 | S:80 R:90 A:85 D:85 |

4 assumptions (4 certain, 0 confident, 0 tentative).
