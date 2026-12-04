# Plan: Split `_cli-fab.md` by consumer

**Change**: 261204-c0z4-split-cli-fab-by-consumer
**Intake**: `intake.md`

## Requirements

### Kit skills: CLI reference file layout

#### R1: Four-file split with verbatim moves
`src/kit/skills/_cli-fab.md` SHALL be split into four files by consumer: `_cli-fab.md` (core), `_cli-fab-lifecycle.md`, `_cli-fab-pr.md`, `_cli-fab-docs.md`, with sections assigned exactly per the intake §1 map (core: Calling Convention intro + `fab -h`/`--version` paragraph, Exit-Code Convention, `<change>` Argument, Commands covered in `_preamble`, `fab change`, `fab status` incl. `stage_hooks`, `fab score`, `fab preflight`, `fab log`, `fab resolve`, Common Error Messages; lifecycle: Workspace Command Exit Semantics with its bullets and auto-download paragraph, `upgrade-repo` Version Resolution, `fab config`, `fab doctor`, `fab migrations-status`, `fab kit-path`, `fab setup`; pr: `fab impact`, `fab pr-meta`, `fab pr-sync`; docs: `fab docs-index`). Moved section bodies MUST be byte-identical to their source text, except intra-reference fixes required by R4. Each new file MUST carry frontmatter of the same shape as `_cli-fab.md` (`name`, `description`, `user-invocable: false`, `disable-model-invocation: true`, `metadata.internal: true`), an H1, a one-paragraph scope header, and a `## Contents` list.

- **GIVEN** the pre-change `_cli-fab.md`
- **WHEN** the split is applied
- **THEN** every `##`/`###` section of the original exists in exactly one destination file (or is replaced per R3)
- **AND** concatenating the moved bodies reproduces the original section text

#### R2: Core header, routing table and Go-parsed router sentence
The core `_cli-fab.md` MUST keep the `## Calling Convention` intro paragraph (beginning "`fab <command> <subcommand> [args...]`. `fab` is a router dispatching workspace commands (`init`, `upgrade-repo`, `sync`, `update`, `doctor`, `migrations-status`)") byte-identical. Its header MUST NOT claim it is loaded via `helpers: [_cli-fab]`; it SHALL say it is reached by `§` pointers, with `_preamble.md` § Common fab Commands carrying the headline. It SHALL carry a routing table naming each family file and the commands it owns (lifecycle, pr, docs, pane), keep the sentence that agents are gig's, and point at `_cli-fab-lifecycle.md` for workspace-command exit semantics and `upgrade-repo` version resolution. The string `fab agent` MUST NOT appear in any `src/kit/skills` file.

- **GIVEN** the Go tests `clifab_doc_test.go` and `lifecycle_collision_test.go`
- **WHEN** they parse `src/kit/skills/_cli-fab.md`
- **THEN** they find the same router allowlist and pass

#### R3: Commands no skill runs
`fab shell-init`, `fab skill`, `fab fab-help` and `fab help-dump` SHALL each be reduced to one table row in core, each true against the source-built `--help` and ending in "see `fab <cmd> --help`". `fab batch` SHALL be reduced to a short entry that keeps the call form, the agent invocation `fab batch archive --quiet --yes`, and the refusals/guards (launch path needs `$TMUX` then `wt`; non-TTY stdin without `--yes` refuses; `--dry-run` with `--yes` is a usage conflict; an empty archivable set is an exit-0 no-op; explicitly named targets skip the prompt).

- **GIVEN** an agent needing `fab batch archive` non-interactively
- **WHEN** it reads core's batch entry
- **THEN** it learns to pass `--quiet --yes` and what refuses

### Kit skills: pointers and catalogues

#### R4: Every pointer resolves to the owning file
Every `src/kit/**` pointer into a moved section SHALL name the new owning file: docs-index pointers (`docs-distill-memory`, `docs-hydrate-memory`, `docs-hydrate-specs`, `docs-reorg-memory`, `docs-reorg-specs`, `fab-continue`) → `_cli-fab-docs.md` § fab docs-index; pr-meta/pr-sync pointers (`git-pr`, `_pipeline`) → `_cli-fab-pr.md`. Bare "`_cli-fab` version-skew fallback" mentions referring to docs-index SHALL name `_cli-fab-docs`. Pointers into sections that stay in core SHALL remain valid. § references inside moved text that target a section now in a different file SHALL be qualified with that file name.

- **GIVEN** any `src/kit/**` file
- **WHEN** a `_cli-fab*` `§ X` pointer is followed
- **THEN** file X's owner contains a `## X` heading

#### R5: Preamble, allow-list and catalogues
`_preamble.md` § Common fab Commands SHALL name the core file plus the family files as the full reference. The closed `helpers:` allow-list in `_preamble.md` § Skill Helper Declaration SHALL add `_cli-fab-lifecycle`, `_cli-fab-pr`, `_cli-fab-docs`. `fab-incognito.md`'s lazy-load catalogue SHALL list all seven CLI reference partials. `internal-skill-optimize.md`'s "700+ line `_cli-fab.md`" example SHALL be made neutral. No skill SHALL gain a `helpers:` declaration for a CLI partial.

- **GIVEN** a skill author reading the allow-list
- **WHEN** they look for the docs-index reference
- **THEN** `_cli-fab-docs` is an allowed value

### Project governance

#### R6: Constitution amendment and rule restatements
`fab/project/constitution.md` Additional Constraints CLI bullet SHALL name all five owning partials with their families (core, lifecycle, pr, docs, pane) consistent with R2's routing table. Version SHALL be 1.9.0 with Last Amended 2026-12-04, and a dated HTML comment `2026-12-04 (261204-c0z4)` SHALL record the split, the user's 2026-12-03 approval, and the minor bump. `fab/project/code-quality.md` and `fab/project/code-review.md` restatements SHALL carry the same owner list.

- **GIVEN** a Go change to `fab pr-sync`
- **WHEN** an agent checks which reference to update
- **THEN** the constitution, code-quality and code-review all name `_cli-fab-pr.md`

### Docs: memory and specs sweep

#### R7: Memory and aggregate specs reflect the split
Pointers in `docs/memory/` and `docs/specs/` into moved sections SHALL be retargeted (docs-index → `_cli-fab-docs.md`; config → `_cli-fab-lifecycle.md`; `fab skill` → core one-liner), file listings and allow-list counts in `docs/specs/skills.md` and `docs/memory/_shared/context-loading.md` SHALL include the three new partials, and `docs/memory/distribution/kit-architecture.md`'s Design Decision "The CLI Reference Is Split by Command Family" SHALL be left for hydrate to rewrite (hydrate owns memory Design Decisions). Historical files (`log.md`, `log.seed.md`, `findings/`, `srad-scoring-rationale-v1-to-v2.md`) SHALL NOT be edited.

- **GIVEN** `git grep "_cli-fab[^-].*§ fab docs-index" docs/specs docs/memory` excluding historical files
- **WHEN** run after apply
- **THEN** it returns nothing

### Non-Goals

- Rewording, trimming or de-narrating moved text, including `internal/…` citations (step S2)
- Adding `helpers:` declarations for CLI partials
- Any Go source change; editing `.agents/skills/` or `.claude/skills/`

### Design Decisions

#### The CLI Reference Is Split by Consumer
**Decision**: Five partials — `_cli-fab.md` core (pipeline core: change/status/score/preflight/log/resolve + one-liners for commands no skill runs), `_cli-fab-lifecycle.md` (`/fab-setup`'s workspace commands and config), `_cli-fab-pr.md` (the PR path), `_cli-fab-docs.md` (the docs skills), `_cli-fab-pane.md` (dispatch).
**Why**: Consumers reach CLI references by `§` pointer, which loads the whole file; the 99 KB file cost every docs/PR pointer 26 KB of config prose and more. Splitting by consumer makes each pointer load only its family.
**Rejected**: Two files by command family (the whole-file-read cost stayed); section-addressable reads inside one file (the helper model is file-based); declaring family helpers in `helpers:` (adds unconditional loads).
*Introduced by*: 261204-c0z4-split-cli-fab-by-consumer

## Tasks

### Phase 1: Setup

- [x] T001 Create `src/kit/skills/_cli-fab-docs.md` (frontmatter, H1, scope header, Contents) and move `## fab docs-index` into it verbatim <!-- R1 -->
- [x] T002 Create `src/kit/skills/_cli-fab-pr.md` and move `## fab impact`, `## fab pr-meta`, `## fab pr-sync` into it verbatim <!-- R1 -->
- [x] T003 Create `src/kit/skills/_cli-fab-lifecycle.md` and move Workspace Command Exit Semantics (table, `--shim`/`--project`/`--skip-brew-update` bullets, auto-download paragraph), `upgrade-repo` Version Resolution, `## fab config`, `## fab doctor`, `## fab migrations-status`, `## fab kit-path`, `## fab setup` into it verbatim <!-- R1 -->

### Phase 2: Core Implementation

- [x] T004 Rewrite the remainder of `src/kit/skills/_cli-fab.md`: remove moved sections, fix the header claim, add the routing table and the lifecycle pointer in Calling Convention, keep the router paragraph byte-identical, update `## Contents` <!-- R2 -->
- [x] T005 In `src/kit/skills/_cli-fab.md`, replace `## fab shell-init`, `## fab skill`, `## fab fab-help`, `## fab help-dump` with one-row-each table entries and `## fab batch` with the short entry (verify each against a source-built `fab … --help`) <!-- R3 -->
- [x] T006 Qualify § references inside the moved text of all four files whose target now lives in another file <!-- R4 -->

### Phase 3: Integration & Edge Cases

- [x] T007 Retarget pointers in `src/kit/skills/docs-distill-memory.md`, `docs-hydrate-memory.md`, `docs-hydrate-specs.md`, `docs-reorg-memory.md`, `docs-reorg-specs.md`, `fab-continue.md`, `git-pr.md`, `_pipeline.md`; re-grep all of `src/kit/` for `_cli-fab` pointers into moved sections <!-- R4 -->
- [x] T008 Update `src/kit/skills/_preamble.md` (Common fab Commands reference sentence, helper allow-list), `fab-incognito.md` (seven partials), `internal-skill-optimize.md` (neutral example) <!-- R5 -->
- [x] T009 Amend `fab/project/constitution.md` (CLI bullet, version 1.9.0, Last Amended 2026-12-04, dated comment) and update `fab/project/code-quality.md`, `fab/project/code-review.md` <!-- R6 -->
- [x] T010 Sweep `docs/specs/` (`skills.md` allow-list counts/lists and docs-index pointers, `config.md`, `templates.md`, `architecture.md`, `glossary.md`) and `docs/memory/` pointers (excluding `log.md`, `log.seed.md`, `findings/`; leave `kit-architecture.md`'s Design Decision rewrite to hydrate) <!-- R7 -->

### Phase 4: Polish

- [x] T011 Verify: run Go tests `cd src/go/fab-kit && go test ./cmd/fab/...` and `cd src/go/fab && go test ./cmd/fab/ -run 'Collision|Retired|Lifecycle|TestNoTopLevelCommandCollidesWithRouterAllowlist|TestNoKitSkillMentionsFabAgent'`; grep for `fab agent` in `src/kit/skills`; measure bytes of the four files and record them in `## Notes` <!-- R2 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `_cli-fab-docs.md`, `_cli-fab-pr.md`, `_cli-fab-lifecycle.md` exist with correct frontmatter, H1, scope header and Contents, holding exactly their assigned sections
- [x] A-002 R1: Every original `_cli-fab.md` section exists in exactly one file (or is reduced per R3); moved bodies are unchanged except § qualifications
- [x] A-003 R2: The router paragraph is byte-identical in `_cli-fab.md`; the header no longer claims `helpers: [_cli-fab]` loading; a routing table names every family file
- [x] A-004 R3: Core carries one row each for shell-init, skill, fab-help, help-dump, and a short batch entry with the agent form and refusals
- [x] A-005 R4: No `src/kit/**` pointer targets a section absent from the named file
- [x] A-006 R5: Allow-list includes the three new partials; incognito lists seven partials; internal-skill-optimize example neutral
- [x] A-007 R6: Constitution names five owners, version 1.9.0, Last Amended 2026-12-04, dated comment present; code-quality and code-review match
- [x] A-008 R7: No non-historical `docs/` pointer targets `_cli-fab.md` § fab docs-index / § fab config / § fab pr-*; specs allow-list counts updated

### Scenario Coverage

- [x] A-009 R2: Go tests reading `_cli-fab.md` pass (`clifab_doc_test.go`, `lifecycle_collision_test.go`, `config_retired_test.go`, deployed-content guard)

### Edge Cases & Error Handling

- [x] A-010 R4: Intra-file § references inside moved text (e.g. workspace table → `fab migrations-status`; pr-sync consumers; Exit-Code Convention → docs-index) still resolve
- [x] A-011 R2: No `fab agent` string anywhere in `src/kit/skills`

### Code Quality

- [x] A-012 Pattern consistency: new partials follow `_cli-fab-pane.md`'s frontmatter/header/Contents shape
- [x] A-013 No unnecessary duplication: no rule is stated in two CLI files; each moved rule has one owner and others point
- [x] A-014 Canonical source only: no edit under `.agents/skills/` or `.claude/skills/`
- [x] A-015 Deployed content cites no new fab-kit-only path

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- Measured CLI reference sizes after the split are `_cli-fab.md` (31,119 bytes), `_cli-fab-lifecycle.md` (42,698 bytes), `_cli-fab-pr.md` (9,628 bytes), `_cli-fab-docs.md` (8,249 bytes).
- The short `fab batch` entry preserves the archive consent and TTY guards omitted from source-built help, including the `--quiet --yes` form.
- `/fab-help` invokes `fab fab-help`. The core reference keeps its compact row and the CLI ownership rules name the command explicitly.
- Verified moved section bodies and the router paragraph against HEAD, checked kit pointers, and ran both T011 Go test commands.

## Deletion Candidates

None. Each moved section has one owner, and the original copies have been removed.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Memory Design Decision rewrite in `kit-architecture.md` is hydrate's job, not apply's | Hydrate owns `docs/memory/`; apply only fixes pointers in docs | S:80 R:90 A:85 D:80 |
| 2 | Confident | Specs pointer sweep happens at apply (Rule 5 "up front") | Plan Rule 5 asks for aggregate spec sweeps up front | S:75 R:85 A:80 D:70 |
| 3 | Confident | § references inside moved text are qualified with the target file name rather than rewritten | Smallest edit that keeps pointers valid; S2 rewords | S:70 R:90 A:80 D:70 |

3 assumptions (1 certain, 2 confident, 0 tentative).
