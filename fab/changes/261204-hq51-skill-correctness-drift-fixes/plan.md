# Plan: Skill Correctness Fixes (Drift, Dead Code, Contradictions)

**Change**: 261204-hq51-skill-correctness-drift-fixes
**Intake**: `intake.md`

> **Read `intake.md` § What Changes before starting any task.** Each requirement below is the
> contract; the intake item with the same number (`R7` ↔ intake `#7`) carries the exact strings,
> verified evidence and sweep targets. Requirement numbers R1–R32 equal the intake's item numbers.
> Line numbers are HEAD refs taken at intake time and shift as a file is edited — locate by text.
> All skill paths are under `src/kit/skills/`. Never edit `.claude/skills/` or `.agents/skills/`.

## Requirements

### Dead or unsupported surfaces

#### R1: No phase sub-state writes in `/git-pr-review`
`git-pr-review.md` MUST NOT instruct any direct `.status.yaml` write. § Phase Sub-State Tracking and
every step reference that depended on it SHALL be removed.

- **GIVEN** `git-pr-review.md` after the change
- **WHEN** it is searched for `yq`, `stage_metrics`, `Phase Sub-State` and `.phase`
- **THEN** there is no match and no step refers to a phase update

#### R20: No legacy `spec.md` / `CHK-NNN` notes in `_generation.md`
The "Legacy `spec.md` ingestion (one-release back-compat)" bullet and the `CHK-NNN` migration clause
SHALL be removed; the statement that new plans use `R#`, `T{NNN}`, `A-{NNN}` MUST remain.

- **GIVEN** `_generation.md` § Plan Generation Procedure
- **WHEN** it is searched for `spec.md` and `CHK-`
- **THEN** there is no match, and the ID-format sentence is still present

#### R21: `/fab-clarify` is interactive-only
The `[AUTO-MODE]` Skill Invocation Protocol and Auto Mode SHALL be removed from `fab-clarify.md`,
and the pointer section, its Contents entry and the "Auto Mode" example SHALL be removed from
`_preamble.md`. No remaining skill text MAY refer to a second clarify mode. The heading name
"Suggest Mode" MUST survive where `_preamble.md` § Bulk Confirm points at it.

- **GIVEN** `src/kit/skills/` after the change
- **WHEN** it is searched for `AUTO-MODE`, `Auto Mode`, `auto mode`, `both modes`, `two modes`
- **THEN** there is no match that describes a clarify mode
- **AND** `_preamble.md` § Bulk Confirm still resolves to a heading in `fab-clarify.md`

#### R25: No stale size figures in `fab-incognito.md`
The byte figures ("roughly 120 KB", "~834 KB", "~36 KB") SHALL be removed while the load-on-demand
reasoning stays.

- **GIVEN** `fab-incognito.md`
- **WHEN** it is searched for `KB`
- **THEN** there is no match, and the lazy-load rule for skill bodies and CLI references is intact

### Doc-versus-binary drift

#### R2: Cycle-count invariant cites no Go internals
`_pipeline.md` § Auto-Rework Loop MUST keep the five behavioural facts listed in intake #2 and MUST
NOT name a Go file, line number, package or test.

- **GIVEN** `_pipeline.md`
- **WHEN** it is searched for `status.go`, `prmeta.go`, `internal/status`, `TestStageMetrics`
- **THEN** there is no match
- **AND** the text still states: one review `→ active` re-entry per cycle via item 3's
  `finish apply`, every cycle; never `reset review`; `reset apply` preserves the counter;
  initial fail + 2 rework cycles renders "3 cycles"

#### R3: No `tool-default` / `.model` guidance in `fab config`
`_cli-fab.md` MUST NOT document the `tool-default` value or a `.model`-specific refusal; the
empty-value refusal SHALL name only `fab config unset`.

- **GIVEN** `_cli-fab.md` § fab config set / unset
- **WHEN** it is searched for `tool-default`
- **THEN** there is no match

#### R4: No `clis:`-era leftovers in `fab config`
The phrases "opaque CLI names remain supported through quoted YAML mapping keys", "CLI names resolve
CLI-neutrally" and "(including project-fence-demoted CLI machinery)" SHALL be removed.

- **GIVEN** `_cli-fab.md`
- **WHEN** it is searched for `opaque CLI`, `CLI-neutrally`, `fence-demoted`
- **THEN** there is no match

#### R5: "Full schema coverage" names every skill-consumed key
The list in `_cli-fab.md` SHALL include `consolidate.detectors` and `docs_index.roots`.

- **GIVEN** `fab config explain` lists both keys
- **WHEN** a reader checks the "Full schema coverage" paragraph
- **THEN** both keys appear in it

#### R6: Workspace and logs flags are documented
`_cli-fab.md` SHALL document `fab sync --shim`, `fab sync --project` and
`fab update --skip-brew-update` with the meanings `--help` prints; `_cli-fab-pane.md` § logs SHALL
state that `--tail 0` prints all lines. The "router dispatching workspace commands (…)" sentence
MUST stay byte-identical.

- **GIVEN** `fab sync --help`, `fab update --help`, `fab dispatch logs --help`
- **WHEN** each flag is looked up in the CLI references
- **THEN** each is present with a matching description
- **AND** `go test` for `clifab_doc_test.go` and `lifecycle_collision_test.go` passes

#### R7: `gig clis` is the list command
`_cli-agents.md` MUST NOT name `gig clis ls`.

- **GIVEN** `gig clis --help` shows `show` as the only subcommand
- **WHEN** `_cli-agents.md` is searched for `gig clis ls`
- **THEN** there is no match and the sentence names `gig clis`

#### R8: agy/kimi prompt delivery matches gig
The agy "stdin delivery" and kimi "Headless" rows SHALL say that gig's definition carries a bare
`run` argv with `prompt: flag:-p`, and that fab supplies the prompt as `-p "$(cat)"` in its own
wrap. They MUST NOT say gig's built-in `run` is a nested `sh -c`. The observed quirk (`-p` takes an
argument and ignores stdin) MUST stay.

- **GIVEN** `gig clis show agy` and `gig clis show kimi`
- **WHEN** the two rows are compared with that output and with the command
  `fab dispatch resolve` composes for those CLIs
- **THEN** the rows describe what the tools print

#### R16: Confidence line has no `cover`
The `/fab-new` output block's confidence line SHALL read
`Confidence: {score} / 5.0 ({N} decisions)` wherever the block lives after R17.

- **GIVEN** `src/kit/skills/`
- **WHEN** it is searched for `cover: {cover}`
- **THEN** there is no match

#### R23: `/fab-status` glyphs and context note are true
The active glyph SHALL be `⏳`. The "matches" note SHALL be limited to the glyphs the binary's
progress line prints (active, ready, failed, skipped) and MUST NOT cite a Go symbol. The Context
Loading section SHALL declare the skill's own override instead of citing a preamble exemption.

- **GIVEN** `fab status progress-line` output for a change with an active stage
- **WHEN** it is compared with the glyph table in `fab-status.md`
- **THEN** the active glyph is the same (`⏳`)
- **AND** `fab-status.md` does not say `_preamble.md` exempts it

#### R32: Pane-dispatch logs hint is quoted as the binary prints it
`_cli-fab-pane.md` § logs SHALL show the hint with backticks around the `fab pane capture …`
command, not single quotes.

- **GIVEN** the message `fab dispatch logs` prints for a pane dispatch
- **WHEN** it is compared with the quoted message in `_cli-fab-pane.md`
- **THEN** the quoting matches

### Dangling or wrong pointers

#### R9: Change types are enumerated where the pointer says
`_cli-fab.md` § fab status `set-change-type` SHALL list `feat`, `fix`, `refactor`, `docs`, `test`,
`ci`, `chore`, and `_preamble.md` § Gate Threshold SHALL point there.

- **GIVEN** the sentence "The seven change-type names are enumerated in …" in `_preamble.md`
- **WHEN** a reader follows it
- **THEN** the target section lists all seven names

#### R10: Deferred-row gate effect points at its owner
`fab-proceed.md` SHALL cite `_srad.md` § Critical Rule (promptless-dispatch carve-out) for the
statement that deferred Unresolved rows penalize the gate.

- **GIVEN** `fab-proceed.md` § Create-Intake Dispatch item 5
- **WHEN** a reader follows the citation
- **THEN** the target states how a deferred row affects the gate

#### R15: First-run adoption is described in `_cli-fab` § fab docs-index
<!-- revised in rework cycle 1: the first-run guarantee is qualified; exit 2 is possible on any run -->
One sentence (or two) SHALL be added there saying that a first run over a hand-written index imports
its rows, descriptions, custom sections and prose into the manual block as the seed, so a
hand-written index is not by itself a loss and such a run normally reports benign drift (exit 1). The
text MUST NOT say that exit 2 cannot occur on a first run or that it arises "only" later: a loss is
reported on any run, the first included (for example a hand-written row whose target is missing and
matches a `superseded` glob is dropped, not imported), so consumers honor exit 2 every time. The six
pointing skills stay unchanged.

- **GIVEN** any of the six pointers listed in intake #15
- **WHEN** a reader follows it
- **THEN** `_cli-fab` § fab docs-index states the first-run import behaviour
- **AND** nothing in it, or in `docs-reorg-memory.md` / `docs-hydrate-memory.md`, tells a consumer
  it may skip the exit-2 guard on a first run or on a tree that has never been generated

#### R22: `_srad` consumers are not enumerated by hand
`_srad.md` (header and Artifact Markers table) and `_preamble.md` § SRAD Autonomy Framework SHALL
refer to "skills that declare `_srad` in their `helpers:` list" and MUST NOT list skill names.

- **GIVEN** a skill that declares `_srad` but was missing from the old list (e.g. `fab-adopt`)
- **WHEN** the three passages are read
- **THEN** none of them excludes it

#### R27: `docs-distill-memory.md` cites no host constitution article
Both "Constitution III" mentions SHALL become "a fab-kit design principle".

- **GIVEN** `docs-distill-memory.md`
- **WHEN** it is searched for `Constitution III`
- **THEN** there is no match

#### R28: `internal-consistency-check.md` names the Agent tool
The spawn instruction SHALL name the Agent tool with `subagent_type: Explore` and ask for a very
thorough search in the prompt wording; it MUST NOT name a "Task tool" or a `thoroughness:` parameter.

- **GIVEN** `internal-consistency-check.md` Step 1
- **WHEN** it is searched for `Task tool` and `thoroughness:`
- **THEN** there is no match

### Contradictions

#### R11: The Skill-tool rule allows a terminal hand-off
`_preamble.md` § Subagent Dispatch SHALL state that sub-skills are never run through the Skill tool
except as a terminal hand-off (the last action of a skill, e.g. `/fab-proceed` → `/fab-fff`).

- **GIVEN** `fab-proceed.md` § Terminal hand-off invokes `/fab-fff` through the Skill tool
- **WHEN** it is read against `_preamble.md` § Subagent Dispatch
- **THEN** the two do not contradict

#### R12: `/fab-adopt` resolves ship before dispatching it
`fab-adopt.md` Step 5 SHALL run `fab dispatch resolve ship -o yaml`, surface the result and branch on
`dispatch:` presence, by pointer to `_preamble.md`, before dispatching `/git-pr {name}`.

- **GIVEN** `_preamble.md` § Per-Stage Model Resolution requires resolution before every
  post-intake dispatched stage
- **WHEN** `fab-adopt.md` Step 5 is read
- **THEN** the resolve step is present before the dispatch

#### R29: `/code-dedupe` and `/code-reorg` agree on command logging
`code-dedupe.md` § Command Logging and its Contents entry SHALL be removed, so neither twin logs.

- **GIVEN** `code-dedupe.md` and `code-reorg.md`
- **WHEN** both are searched for `fab log command`
- **THEN** neither matches

#### R30: One "Intake not found" string in `_pipeline.md`
Pre-flight and § Shared Error Handling SHALL carry the same message, or the table row SHALL point at
the prerequisite instead of restating it.

- **GIVEN** `_pipeline.md`
- **WHEN** it is searched for `Intake not found`
- **THEN** every occurrence is the same string

#### R31: `/fab-adopt` empty-diff row names the selected base
The Error Handling row SHALL read `No diff against {base_branch} — nothing to adopt.` with a
condition that says "selected base", matching Step 0.

- **GIVEN** `fab-adopt.md` Step 0 item 4 and the Error Handling table
- **WHEN** the two empty-diff messages are compared
- **THEN** they are identical

### Stale framing and wording

#### R14: The reorg/backfill path is exit-2 loss remediation
`docs-reorg-memory.md` and `docs-hydrate-memory.md` MUST NOT describe the path as a "pre-fab-kit
tree" compatibility migration. The detection call, loss categories, approval gate, remediation order,
defer-regen backfill dispatch and decline-means-no-mutation rule MUST be unchanged. The "Older-binary
fallback" blockquote MUST be left in place.

- **GIVEN** a hand-written `docs/memory` tree on its first `fab docs-index` run (tier 1)
- **WHEN** `/docs-reorg-memory` Step 1 is read
- **THEN** it does not claim that a hand-written tree as such trips exit 2
- **AND** it does not limit exit 2 to already-generated indexes (R15) — the remediation applies to
  whatever losses the check reports, on any run
- **AND** on exit 2 the same three-step remediation runs, only on approval

#### R24: `fab-discuss.md` lists real artifacts
"(intake, spec, plan)" SHALL become "(intake, plan)".

- **GIVEN** `fab-discuss.md`
- **WHEN** it is searched for `intake, spec`
- **THEN** there is no match

#### R26: No retired "operator" wording at the three sites
`fab-new.md` and `git-branch.md` SHALL say "a previously recorded value" (git-branch keeps
"or `--base`-set"); `git-pr.md` Step 3a-ter SHALL not say "an operator spawn".

- **GIVEN** `fab-new.md`, `git-branch.md`, `git-pr.md`
- **WHEN** they are searched for `operator`
- **THEN** there is no match

### Ownership and tool grants

#### R13: `/docs-hydrate-specs` does not hand-edit a generated index
<!-- revised in rework cycle 1: index maintenance is confined to the new-file branch, and regeneration is guarded by the check -->
Index maintenance SHALL happen only for a **no-target gap** (a new spec file was created); an approved
insertion into an existing spec file MUST NOT touch any index. In that new-file branch: when
`docs/specs` is a configured `docs_index.roots` entry, the skill SHALL first consult
`fab docs-index docs/specs --check` and follow the exit table in `_cli-fab` § fab docs-index (by
pointer) — on exit 2 it MUST refuse to regenerate and surface the reported losses instead of writing —
and otherwise regenerate with `fab docs-index docs/specs`; for an unconfigured root it SHALL add the
row by hand as before. Context Loading SHALL read `fab/project/config.yaml` when present; the skill
MUST still run without it. `docs/specs/skills.md`'s `/docs-hydrate-specs` flow MUST show the same
shape.

- **GIVEN** a repo whose `docs_index.roots` includes `docs/specs` and a clean or benign-drift check
- **WHEN** the user approves a new-spec-file gap
- **THEN** the skill creates the file and runs `fab docs-index docs/specs`, editing no index row
- **AND GIVEN** the check exits 2 (an unrelated row would be lost) **THEN** the skill does not
  regenerate and reports the loss
- **AND GIVEN** an approved insertion into an existing spec **THEN** no index step runs on either
  kind of root
- **AND GIVEN** no config or no specs root and a new file **THEN** the row is added by hand as before

#### R17: `_intake.md` owns what `/fab-new` and `/fab-draft` share
Pre-flight, Arguments, the shared Output block and the shared Error Handling rows SHALL live in
`_intake.md`. `fab-new.md` SHALL keep only Step -1, the procedure call, Steps 10–11, its output tail
and its three activation/git error rows; `fab-draft.md` SHALL keep only its purpose, the procedure
call, the stop-at-ready rules and its output/error deltas, and MUST NOT point at `fab-new.md`. The
moved sections MUST be scoped so the `promptless-defer` consumer (`/fab-proceed`) neither prompts for
a description nor prints the interactive output block. The "Create-Intake Procedure (Steps 0–9)"
heading and step numbers MUST be unchanged.

- **GIVEN** an agent running `/fab-draft` that has loaded only `_preamble`, `_generation`, `_srad`,
  `_intake` and `fab-draft.md`
- **WHEN** it needs the output format or an error row
- **THEN** it finds it without opening `fab-new.md`
- **AND GIVEN** `/fab-proceed`'s create-intake subagent **THEN** `_intake.md` tells it to skip the
  interactive-only sections

#### R18: `/git-pr` type rung 3 defers to the binary's inference
Step 0b rung 3 SHALL run `fab status refresh {name}` and then re-evaluate rung 2, instead of its own
keyword match. The ladder MUST keep four rungs with their numbers, and the resolution-source value
Step 3c consumes MUST keep working.

- **GIVEN** a change whose intake reads as a docs change and whose `.status.yaml` has no
  `change_type` yet
- **WHEN** Step 0b runs
- **THEN** rung 3 refreshes and the type comes from `.status.yaml` (`docs`), not a fallback `feat`

#### R19: `/git-pr` and `/git-pr-review` are allowed to run `fab`
Both frontmatters SHALL include `Bash(fab:*)`; `git-pr-review.md` keeps `Bash(command:*)`.

- **GIVEN** the two frontmatter `allowed-tools` lines
- **WHEN** they are read
- **THEN** `git-pr.md` has `Bash(git:*), Bash(fab:*), Bash(gh:*)` and `git-pr-review.md` has the
  same plus `Bash(command:*)`

### Sweep and verification

#### R33: Aggregate specs state the same facts
`docs/specs/` passages that restate a fact changed above SHALL be updated in this change: the
`/fab-clarify` flow and `[AUTO-MODE]` glossary entry, `docs/specs/srad.md` "suggest and auto modes"
and the hand-written `_srad` consumer list, `docs/specs/hooks.md` and `templates.md` phase/reviewer
sub-state, `/fab-status` glyphs, the `/git-pr` type ladder (`skills.md`, `change-types.md`),
`/fab-new`/`/fab-draft`/`_intake` ownership, `/docs-hydrate-specs` index handling, "pre-fab-kit"
wording, and any statement that `/code-dedupe` logs its invocation. `docs/specs/srad-v1.md`,
`docs/specs/findings/**` and generated index files MUST NOT be edited. `docs/memory/**` is hydrate's
and is not edited during apply.

- **GIVEN** each old claim listed in intake § What Changes sweep notes
- **WHEN** `docs/specs` is grepped for it (excluding `srad-v1.md` and `findings/`)
- **THEN** no occurrence still states the old behaviour

#### R34: Nothing else changes
No `.go` file, deployed skill copy or migration SHALL be touched; `git-pr.md` step numbers MUST be
unchanged; both Go modules' tests MUST pass.

- **GIVEN** the finished diff
- **WHEN** `git diff --name-only` is listed and `go test ./...` runs in `src/go/fab` and
  `src/go/fab-kit`
- **THEN** every path is under `src/kit/skills/`, `docs/specs/` or `fab/changes/…`, and tests pass

### Non-Goals

- Moving dispatch machinery out of `_preamble.md`, splitting `_generation.md` or `_cli-fab.md`, and
  the prose sweeps — later plan steps (L1–L3, S1–S4)
- Deleting older-binary / version-skew fallbacks in the docs skills — S4
- Other "operator" occurrences in the CLI references — S2
- Any Go change, including the small fixes the audit found — G1
- A migration — no user data is restructured

### Design Decisions

#### Delete the dormant clarify Auto Mode
**Decision**: Remove the `[AUTO-MODE]` Skill Invocation Protocol and `/fab-clarify` Auto Mode outright; `/fab-clarify` is interactive-only.
**Why**: Nothing invokes the prefix, so the mode is unreachable text that every reader of `fab-clarify.md` pays for and that can drift unobserved.
**Rejected**: Keeping a dormant machine-readable mode for future use (the earlier choice) — it preserved a contract with no caller and no test.
*Introduced by*: 261204-hq51-skill-correctness-drift-fixes

#### `_intake.md` owns the shared intake-skill sections
**Decision**: Pre-flight, Arguments, the shared Output block and the shared error rows live in `_intake.md`, scoped to its interactive consumers; `fab-new.md` and `fab-draft.md` keep only their tails.
**Why**: `/fab-draft` never loads `fab-new.md`, so pointing at it was a dead reference; `_intake.md` is the one file both skills load.
**Rejected**: Copying the sections into `fab-draft.md` (two owners, drift); pointing `fab-draft.md` at `fab-new.md` (a file it does not load).
*Introduced by*: 261204-hq51-skill-correctness-drift-fixes

#### Read-only sweep skills do not log their invocation
**Decision**: `/code-dedupe` drops its `fab log command` call, matching `/code-reorg`.
**Why**: Neither skill operates on a change, so the call could only append a sweep to an unrelated active change's history; no other read-only sweep skill logs.
**Rejected**: Adding the call to `/code-reorg` — it widens a surface that records nothing useful.
*Introduced by*: 261204-hq51-skill-correctness-drift-fixes

#### `/git-pr` defers intake-based type inference to `fab status refresh`
**Decision**: Step 0b rung 3 runs `fab status refresh` and re-reads `change_type` rather than matching keywords itself.
**Why**: The binary's inference already covers `docs`, `test`, `ci` and `chore`; the skill's two-way copy disagreed with it.
**Rejected**: Extending the skill's keyword table to match — a second copy of a rule the binary owns.
*Introduced by*: 261204-hq51-skill-correctness-drift-fixes

### Deprecated Requirements

#### `/fab-clarify` Auto Mode and the `[AUTO-MODE]` prefix protocol
**Reason**: No caller; unreachable.
**Migration**: N/A

#### `/git-pr-review` phase sub-state tracking (`stage_metrics."review-pr".phase` / `.reviewer`)
**Reason**: The binary's status struct has no such fields, so the values never survived a status write.
**Migration**: N/A

#### `/code-dedupe` command logging
**Reason**: Twin skill does not log; the call recorded nothing tied to a change.
**Migration**: N/A

#### Legacy `spec.md` ingestion at plan generation
**Reason**: One-release back-compat whose release has passed.
**Migration**: N/A

## Tasks

### Phase 1: Setup

- [x] T001 Read `intake.md` § What Changes in full; confirm `fab --version` equals `src/kit/VERSION` (else build `go build -o <scratch>/fab ./src/go/fab/cmd/fab` and use it for binary checks); capture `fab sync --help`, `fab update --help`, `fab dispatch logs --help`, `gig clis --help`, `gig clis show agy`, `gig clis show kimi`, `fab config explain` key list for later comparison <!-- R34 -->

### Phase 2: Core Implementation

Pipeline core (`_preamble.md`, `_pipeline.md`, `_srad.md`, `_generation.md`):

- [x] T002 `_pipeline.md` § Auto-Rework Loop: rewrite the Cycle-count invariant and Baseline convention blockquotes and items 1 and 3 to keep the five facts of intake #2 with no Go file, line, package or test name <!-- R2 -->
- [x] T003 `_pipeline.md`: make the Pre-flight and § Shared Error Handling "Intake not found" messages one string (the Pre-flight form) <!-- R30 -->
- [x] T004 `_preamble.md` § Subagent Dispatch: add the terminal hand-off exception to the "never the Skill tool" rule (one clause, naming `/fab-proceed` → `/fab-fff`) <!-- R11 -->
- [x] T005 `fab-clarify.md`: delete § Skill Invocation Protocol and § Auto Mode, their Contents entries and every two-mode reference; `_preamble.md`: delete § Skill Invocation Protocol (pointer) and its Contents entry, replace the "Auto Mode" example in the dispatch pattern, drop "in both modes" under § Confidence Scoring Invocation; `_srad.md` Artifact Markers: "`/fab-clarify`" without "(suggest + auto modes)". Keep a "Suggest Mode" heading that `_preamble.md` § Bulk Confirm resolves to <!-- R21 -->
- [x] T006 `_srad.md` header blockquote and Artifact Markers "Placed by" cell, and `_preamble.md` § SRAD Autonomy Framework (pointer): replace the six-skill lists with "skills that declare `_srad` in their `helpers:` list" <!-- R22 -->
- [x] T007 `_generation.md` § Plan Generation Procedure: delete the legacy `spec.md` ingestion bullet and the `CHK-NNN` clause; keep the ID-format sentence <!-- R20 -->

CLI references (`_cli-fab.md`, `_cli-fab-pane.md`, `_cli-agents.md`):

- [x] T008 `_cli-fab.md` § fab config: delete the two `tool-default` / `.model` sentences so the empty-value refusal names only `fab config unset` <!-- R3 -->
- [x] T009 `_cli-fab.md` § fab config: delete the three `clis:`-era phrases <!-- R4 -->
- [x] T010 `_cli-fab.md` "Full schema coverage": add `consolidate.detectors` and `docs_index.roots` after checking `fab config explain` <!-- R5 -->
- [x] T011 `_cli-fab.md` workspace commands: document `fab sync --shim`, `fab sync --project`, `fab update --skip-brew-update` (keep the router sentence byte-identical); `_cli-fab-pane.md` § logs: state `--tail 0` = all lines <!-- R6 -->
- [x] T012 `_cli-fab.md` § fab status `set-change-type` row: list the seven type names; `_preamble.md` § Gate Threshold: retarget the "enumerated in" sentence there <!-- R9 -->
- [x] T013 `_cli-fab.md` § fab docs-index: add the first-run seed-import sentence near the manual-block paragraph; confirm the six pointers in intake #15 now resolve and need no edit <!-- R15 -->
- [x] T014 `_cli-fab-pane.md` § logs: quote the pane-dispatch hint with backticks as the binary prints it (check the `server` variant in the same paragraph) <!-- R32 -->
- [x] T015 `_cli-agents.md`: `gig clis ls` → `gig clis` <!-- R7 -->
- [x] T016 `_cli-agents.md` agy "stdin delivery" and kimi "Headless" rows: rewrite per `gig clis show` and the command `fab dispatch resolve` composes <!-- R8 -->

Intake and status skills:

- [x] T017 Move Pre-flight, Arguments, the shared Output block and the shared Error Handling rows from `fab-new.md` into `_intake.md` (scoped to interactive consumers; update its frontmatter description, header blockquote and Contents); trim `fab-new.md` to Step -1, the procedure call, Steps 10–11, output tail, three activation/git error rows and Key Properties; trim `fab-draft.md` to its tail with no pointer at `fab-new.md`; check `fab-proceed.md` pointers into `_intake.md` and `fab-new.md` still resolve <!-- R17 -->
- [x] T018 In the Output block moved by T017: `Confidence: {score} / 5.0 ({N} decisions)` <!-- R16 -->
- [x] T019 `fab-proceed.md` § Create-Intake Dispatch item 5: retarget the deferred-row citation to `_srad.md` § Critical Rule (promptless-dispatch carve-out) <!-- R10 -->
- [x] T020 `fab-status.md`: active glyph `⏳`; scope the "matches" note to active/ready/failed/skipped without naming a Go symbol; reword Context Loading to declare the skill's own override <!-- R23 -->
- [x] T021 [P] `fab-discuss.md`: "(intake, spec, plan)" → "(intake, plan)" <!-- R24 -->
- [x] T022 [P] `fab-incognito.md`: remove the byte figures at the process-helpers and lazy-loads bullets (and the ready-signal block if it has one) <!-- R25 -->
- [x] T023 `fab-adopt.md` Step 5: add the `fab dispatch resolve ship -o yaml` step before the dispatch, by pointer to `_preamble.md` <!-- R12 -->
- [x] T024 `fab-adopt.md` Error Handling: align the empty-diff row to `{base_branch}` / "selected base" <!-- R31 -->

Git skills:

- [x] T025 `git-pr-review.md`: delete § Phase Sub-State Tracking, its Contents entry if any, and any step text that updates a phase <!-- R1 -->
- [x] T026 `git-pr.md` and `git-pr-review.md` frontmatter: add `Bash(fab:*)` in the position `git-branch.md` uses <!-- R19 -->
- [x] T027 `git-pr.md` Step 0b: rung 3 becomes "run `fab status refresh {name}`, then re-evaluate rung 2"; read Step 3c and keep the resolution-source value it consumes working; do not renumber anything <!-- R18 -->
- [x] T028 `fab-new.md` Step 11 and `git-branch.md` Step 4 "Record the base" bullets, and `git-pr.md` Step 3a-ter: remove the "operator" wording per intake #26 <!-- R26 -->

Docs, code and internal skills:

- [x] T029 `docs-hydrate-specs.md`: configured/unconfigured index branch at the **yes** step (mirror `docs-reorg-specs.md` Step 5), Context Loading reads config when present, Key Properties row updated, Error Handling unchanged <!-- R13 -->
- [x] T030 `docs-reorg-memory.md` (Steps 1, 3, 5, Output, Key Properties) and `docs-hydrate-memory.md` (mode list, arguments, Backfill mode): reframe "pre-fab-kit tree compatibility" as exit-2 loss remediation with the mechanism unchanged; leave the Older-binary fallback blockquote; sweep every referrer of any label renamed <!-- R14 -->
- [x] T031 [P] `docs-distill-memory.md`: both "Constitution III" → "a fab-kit design principle" <!-- R27 -->
- [x] T032 [P] `internal-consistency-check.md`: Agent tool wording <!-- R28 -->
- [x] T033 [P] `code-dedupe.md`: delete § Command Logging and its Contents entry <!-- R29 -->

### Phase 3: Integration & Edge Cases

- [x] T034 Sweep `docs/specs/` (excluding `srad-v1.md`, `findings/`, generated index blocks) for every old claim changed above and update each passage: `skills.md`, `glossary.md`, `srad.md`, `hooks.md`, `templates.md`, `change-types.md`, plus `architecture.md` / `harness-adapters.md` / `stage-models.md` if a grep hits <!-- R33 --> <!-- rework: cycle 2 — docs/specs/config.md ~719–724 still says hand-managed navigation "does not trip tier 2" and that only "subsequent" loss is guarded; qualify to match the revised R15 / `_cli-fab` § fab docs-index (seed import normally gives benign drift; a reported loss takes precedence on any run, first included; a manual-block row whose target disappears is also a loss) -->
- [x] T035 Run the zero-match greps from intake § Verification over `src/kit/skills/`; run `go test ./...` in `src/go/fab` and `src/go/fab-kit`; confirm `git diff --name-only` touches only `src/kit/skills/`, `docs/specs/` and this change folder; list in `plan.md` `## Notes` any sentence kept because its load-bearing status was unclear (for the PR body) <!-- R34 -->

### Rework cycle 1 (review findings — requirements R13, R14, R15 revised above)

- [x] T036 `docs-hydrate-specs.md` Step 6 **yes** handler (and any Output/Key Properties text that restates it): confine every index action to the no-target (new file) branch; in the configured-root case consult `fab docs-index docs/specs --check` first and follow `_cli-fab` § fab docs-index's exit table by pointer (exit 2 → refuse to regenerate, surface the losses), then regenerate; unconfigured root → hand-add the row. Mirror the same shape in `docs/specs/skills.md` `/docs-hydrate-specs` flow (~lines 1154–1165) so an edit to an existing spec reaches no index step <!-- R13 -->
- [x] T037 `_cli-fab.md` § fab docs-index first-run sentence (~line 708): qualify per the revised R15 — keep the seed-import statement and "normally benign drift (exit 1)"; remove any "only later"/"reserved for later runs" claim; say a loss is reported on any run including the first, with the missing-target-under-a-`superseded`-glob example; keep it to one or two sentences and cite no Go path <!-- R15 -->
- [x] T038 `docs-reorg-memory.md` Step 1 (~line 70) and any other passage in it or in `docs-hydrate-memory.md` that ties exit 2 to "an already-generated index" or to runs "after adoption": reword so the remediation applies to whatever losses the check reports on any run <!-- R14 -->
- [x] T039 `docs/specs/srad.md` ~line 242: `/fab-clarify` recomputes confidence after its (interactive) session — no "both modes"; ~line 334: describe planning-consumer membership by the `_srad` frontmatter declaration instead of an exhaustive list that omits `/fab-adopt`, keeping the skill-specific examples. Re-grep `docs/specs` (excluding `srad-v1.md`, `findings/`) for `both modes`, `auto mode`, `two modes` <!-- R33 -->
- [x] T040 `docs/specs/stage-models.md` ~line 233: distinguish gig's `result.command.run` argv + `prompt:` mode from the shell command fab composes for the headless rung (`dispatch.command`, e.g. `kimi -p "$(cat)"`), agreeing with `_cli-agents.md` and R8. Re-grep `docs/specs` for other statements that the headless `dispatch.command` is gig's own run line <!-- R33 -->
- [x] T041 `_intake.md` Output section (~line 163): replace the blockquote that restates summary placement / omit-when-zero / artifact persistence with a pointer to `_srad.md` § Assumptions Summary Block; keep the output template itself <!-- R17 -->
- [x] T042 `_cli-fab.md` workspace table (~lines 65–68): the `sync` row must not say skills are "always" deployed now that `--project` (project sync scripts only) is documented — qualify it; the `--skip-brew-update` note must match the binary (an up-to-date install returns after `brew info`, before `brew upgrade`). Check both against `fab sync --help` / `fab update --help` and the behaviour, citing no Go path <!-- R6 --> <!-- rework: cycle 2 — grammar at `_cli-fab.md` ~65: "full sync and `--shim` check … and removes" → "and remove" (plural subject) -->
- [x] T043 Re-run the zero-match greps and `go test ./...` in both Go modules after T036–T042 <!-- R34 -->

## Execution Order

- T017 blocks T018 (the confidence line moves with the Output block)
- T005, T006 and T012 all edit `_preamble.md` and `_srad.md` — run in order, re-locating text after each
- T008–T013 all edit `_cli-fab.md` — run in order
- T027 and T028 both edit `git-pr.md`; T017 and T028 both edit `fab-new.md`
- T034 and T035 run last

## Acceptance

### Functional Completeness

- [x] A-001 R1: `git-pr-review.md` contains no `yq`, `stage_metrics`, phase-tracking section or phase step
- [x] A-002 R2: `_pipeline.md` keeps the five cycle-count facts and names no Go file, line, package or test
- [x] A-003 R3: `_cli-fab.md` has no `tool-default` text; the empty-value refusal names only `fab config unset`
- [x] A-004 R4: the three `clis:`-era phrases are gone from `_cli-fab.md`
- [x] A-005 R5: "Full schema coverage" lists `consolidate.detectors` and `docs_index.roots`
- [x] A-006 R6: `--shim`, `--project` (sync), `--skip-brew-update` and `--tail 0` are documented with the meanings `--help` gives
- [x] A-007 R7: `_cli-agents.md` names `gig clis`, not `gig clis ls`
- [x] A-008 R8: the agy and kimi rows match `gig clis show` and fab's composed command, and keep the `-p`-takes-an-argument quirk
- [x] A-009 R9: the seven type names are listed under `_cli-fab.md` § fab status `set-change-type` and the preamble points there
- [x] A-010 R10: `fab-proceed.md` cites `_srad.md` § Critical Rule for the deferred-row gate effect
- [x] A-011 R11: `_preamble.md` § Subagent Dispatch carries the terminal hand-off exception
- [x] A-012 R12: `fab-adopt.md` Step 5 resolves ship before dispatching
- [x] A-013 R13: `docs-hydrate-specs.md` regenerates a configured specs index and hand-adds a row only for an unconfigured root; config is read when present and not required
- [x] A-014 R14: neither docs skill describes the path as a pre-fab-kit compatibility migration
- [x] A-015 R15: `_cli-fab` § fab docs-index describes first-run seed import and when exit 2 arises
- [x] A-016 R16: no `cover: {cover}` anywhere in `src/kit/skills/`
- [x] A-017 R17: `_intake.md` holds Pre-flight, Arguments, shared Output and shared error rows; `fab-draft.md` does not point at `fab-new.md`
- [x] A-018 R18: Step 0b rung 3 runs `fab status refresh` then rung 2
- [x] A-019 R19: both frontmatters include `Bash(fab:*)`
- [x] A-020 R20: `_generation.md` has no `spec.md` ingestion bullet or `CHK-` clause
- [x] A-021 R21: no clarify second mode or `[AUTO-MODE]` text remains in `src/kit/skills/`
- [x] A-022 R22: no hand-written `_srad` consumer list remains in `_srad.md` or `_preamble.md`
- [x] A-023 R23: `fab-status.md` shows `⏳` for active and declares its own context override
- [x] A-024 R24: `fab-discuss.md` reads "(intake, plan)"
- [x] A-025 R25: `fab-incognito.md` has no byte figures
- [x] A-026 R26: no "operator" wording in `fab-new.md`, `git-branch.md`, `git-pr.md`
- [x] A-027 R27: no "Constitution III" in `docs-distill-memory.md`
- [x] A-028 R28: `internal-consistency-check.md` names the Agent tool and no `thoroughness:` parameter
- [x] A-029 R29: neither `code-dedupe.md` nor `code-reorg.md` calls `fab log command`
- [x] A-030 R30: a single "Intake not found" string in `_pipeline.md`
- [x] A-031 R31: `fab-adopt.md`'s two empty-diff messages are identical
- [x] A-032 R32: the logs hint in `_cli-fab-pane.md` uses backticks as the binary does
- [x] A-033 R33: no `docs/specs` passage (outside `srad-v1.md`, `findings/`) still states a behaviour this change removed or corrected
- [x] A-034 R34: the diff touches only `src/kit/skills/`, `docs/specs/` and the change folder; no `.go` file, deployed copy or migration

### Behavioral Correctness

- [x] A-035 R14: the detection call, `losses[]` categories, approval gate, strict remediation order, defer-regen backfill dispatch and decline-means-no-mutation rule in `docs-reorg-memory.md` are unchanged in substance
- [x] A-036 R17: `/fab-new` and `/fab-draft` produce the same checks, prompts, output and error handling as before, reachable from files each skill loads
- [x] A-037 R18: the resolution-source value Step 3c consumes is still produced for a rung-3 resolution
- [x] A-038 R23: the glyph table's done (`✓`) and pending (`○`) rows remain; only the active glyph and the "matches" note changed

### Removal Verification

- [x] A-039 R21: `fab-clarify.md` Contents has no entry for a deleted section, and no other skill points at § Skill Invocation Protocol or § Auto Mode
- [x] A-040 R1: no other skill or CLI reference describes `review-pr` `phase`/`reviewer` sub-state
- [x] A-041 R29: `code-dedupe.md` Contents has no Command Logging entry
- [x] A-042 R20: no other skill refers to legacy `spec.md` ingestion at plan generation

### Scenario Coverage

- [x] A-043 R6: `go test` for the tests that parse `_cli-fab.md` (`clifab_doc_test.go`, `lifecycle_collision_test.go`, `config_retired_test.go`) passes
- [x] A-044 R34: `go test ./...` passes in `src/go/fab` and `src/go/fab-kit` (including `kit_portability_test.go`)
- [x] A-045 R15: each of the six pointers in intake #15 resolves to text that states the claimed behaviour

### Edge Cases & Error Handling

- [x] A-046 R17: `_intake.md` tells a `promptless-defer` consumer to skip the description prompt and the interactive output block, so `/fab-proceed`'s create-intake dispatch is unchanged
- [x] A-047 R18: `git-pr.md` step and rung numbers are unchanged, and `_pipeline.md` § PR Boundary Procedure's references into `git-pr.md` still resolve
- [x] A-048 R6: the "router dispatching workspace commands (…)" sentence in `_cli-fab.md` is byte-identical to before
- [x] A-049 R21: `_preamble.md` § Bulk Confirm's pointer to `fab-clarify.md` (Step 2, Suggest Mode) still resolves
- [x] A-050 R14: the "Older-binary fallback" blockquote in `docs-reorg-memory.md` is still present

- [x] A-058 R13: an approved insertion into an existing spec reaches no index step in `docs-hydrate-specs.md` or in `docs/specs/skills.md`'s flow
- [x] A-059 R13: in the configured-root new-file branch the skill consults `fab docs-index docs/specs --check` and refuses to regenerate on exit 2
- [x] A-060 R15: no skill text says exit 2 cannot occur on a first run or is limited to already-generated indexes

### Code Quality

- [x] A-051 Pattern consistency: edited passages follow the wording, table and heading style of the surrounding skill text
- [x] A-052 No unnecessary duplication: no rule is restated where a pointer to its owner would do
- [x] A-053 Owner-or-pointer: every rule moved or trimmed has exactly one owner; no passage both states an owned rule and points at its owner
- [x] A-054 No fab-kit-only paths: no `src/kit/**` file cites `src/go/*`, `docs/specs/*`, `docs/memory/*` (outside host convention paths) or `docs/site/*` as an authority
- [x] A-055 Canonical source only: nothing under `.claude/skills/` or `.agents/skills/` is edited
- [x] A-056 Sibling sweep: twin classes were updated together (`fab-new.md` Step 11 ↔ `git-branch.md` Step 4; `code-dedupe.md` ↔ `code-reorg.md`; `fab-ff.md` ↔ `fab-fff.md` checked for stale strings)
- [x] A-057 CommonMark: edited markdown renders (tables intact, nested backticks use a longer fence, every `## Contents` list matches the file's headings)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- Rework cycle 1 revised R13, R14 and R15. Where `intake.md` #15 says exit 2 "arises only afterwards", the revised R15 supersedes it — hydrate must record the qualified statement (a loss is reported on any run, the first included).
- Memory (`docs/memory/**`) is written at hydrate, not apply. Hydrate targets and what each must say are in `intake.md` § Affected Memory; add `memory-docs/hydrate-specs` and `memory-docs/specs-index` to that sweep for R13.

## Deletion Candidates

- `src/kit/skills/fab-new.md:140` — The shared template in `src/kit/skills/_intake.md:143` gives the insertion point for caller-specific lines. The repeated placement phrase could be dropped while retaining the activation, branch, and next-step instructions.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Requirement numbers R1–R32 mirror the intake's item numbers; R33 (specs sweep) and R34 (verification) are added | Keeps the R → T → A chain readable against the intake and the source plan | S:85 R:95 A:90 D:85 |
| 2 | Certain | `docs/specs/` edits happen in apply; `docs/memory/` edits happen in hydrate | Hydrate is the stage that writes memory; the sibling-sweep rule puts aggregate specs in apply | S:80 R:90 A:90 D:85 |
| 3 | Confident | #30 uses the Pre-flight string `Intake not found. Run /fab-new to create the intake first.` in both places | Intake names it as the form to keep; the alternative (a pointer row) is also allowed by R30 | S:75 R:95 A:80 D:70 |
| 4 | Confident | #17 scopes the moved sections with an "interactive consumers only" note rather than a second parameter | `{questioning-mode}` is documented as the only behavioural fork; a scope note changes no behaviour | S:65 R:85 A:75 D:60 |
| 5 | Confident | #18 keeps the `intake` resolution-source label for a rung-3 result unless Step 3c shows it is unused | Avoids changing what Step 3c prints; decided for certain by reading Step 3c in T027 | S:70 R:90 A:75 D:65 |
| 6 | Confident | #14 renames the report heading to `## Loss remediation (fab docs-index --check exit 2)` and keeps "compatibility" only where renaming would ripple into other files | Intake gives this heading as the example; minimises cross-file churn | S:60 R:90 A:70 D:55 |
| 7 | Confident | #6 documents `fab update --skip-brew-update` beside the workspace exit-semantics table, adding an `update` row if none exists | The table already has `upgrade-repo` and `sync` rows; `update` is in the router sentence | S:65 R:95 A:75 D:65 |

7 assumptions (2 certain, 5 confident, 0 tentative).
