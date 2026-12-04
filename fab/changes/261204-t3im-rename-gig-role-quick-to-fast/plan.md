# Plan: Rename gig role `quick` → `fast`

**Change**: 261204-t3im-rename-gig-role-quick-to-fast
**Intake**: `intake.md`

## Requirements

### Runtime: gig role set and stage map

#### R1: `fast` is the fourth gig role fab uses
fab SHALL use exactly the gig roles `session`, `worker`, `review` and `fast`. The Go constant MUST be `agent.GigRoleFast = "fast"` (replacing `GigRoleQuick`), keeping its meaning ("ship and other near-mechanical work"). No identifier, constant or string naming the role `quick` SHALL remain in fab's Go source.

- **GIVEN** the fab-go source tree
- **WHEN** `grep -rnw quick src/go` runs
- **THEN** it reports no gig-role use of `quick` (only English-word uses such as `Quick change:` in `fab_help.go`)

#### R2: `ship` maps to `fast`
The fixed stage → gig-role map SHALL map `ship` to `fast`; all other stages keep their roles (`intake`→`session`; `apply`/`hydrate`/`review-pr`→`worker`; `review`→`review`).

- **GIVEN** a recording fake gig
- **WHEN** `fab dispatch resolve ship -o yaml` runs
- **THEN** gig was asked `who fast` and the document reports `kind: stage`, `role: fast`

#### R3: `fast` is a valid selector; `quick` is not
`fab dispatch resolve fast` SHALL resolve with `kind: role`. `fab dispatch resolve quick` SHALL exit 2 as an unknown selector, with no alias, remap, or tailored message. No code path, comment or help text SHALL describe `fast` as a retired fab role alias; the retired-alias list becomes `default, operator, doing`.

- **GIVEN** fab-go built from this change
- **WHEN** `fab dispatch resolve fast` runs
- **THEN** it resolves via `gig who fast`
- **AND** `fab dispatch resolve quick` exits 2 naming the valid selectors (`roles: fast, review, session, worker`)

#### R4: Help text and `fab pane open --role` name `fast`
`fab dispatch resolve --help` SHALL list the roles as `session, worker, review, fast` and the map as `ship → fast`, and SHALL NOT list `fast` among retired selectors. `fab pane open --role` flag help and its example SHALL use `fast`.

- **GIVEN** fab-go built from this change
- **WHEN** a user reads `fab dispatch resolve --help` and `fab pane open --help`
- **THEN** both name `fast` as the role and neither names `quick`

#### R5: setup check / doctor resolves `fast`
`fab setup check` (setupcheck `gigResolvedCLIs`) SHALL ask gig for `session`, `worker`, `review` and `fast`.

- **GIVEN** a recording fake gig
- **WHEN** `fab setup check` runs
- **THEN** gig is asked `who fast` and never `who quick`

### Kit skills and docs

#### R6: Kit skills resolve and document `fast`
`fab-proceed.md` SHALL resolve `fab dispatch resolve fast -o yaml` for `/fab-switch` and `/git-branch`; `_cli-fab-pane.md` SHALL show `` `ship` | `fast` `` and list `fast` among the `kind: role` roles; `_cli-fab-lifecycle.md` SHALL list `fast` in the setup-check roster. English-word "quick" in other skills stays.

- **GIVEN** `src/kit/skills/`
- **WHEN** `grep -rnw quick src/kit/skills` runs
- **THEN** only the English-word uses remain (`fab-help.md` "a quick summary", `fab-status.md` "a quick orientation")

#### R7: Specs and README name `fast`
`docs/specs/stage-models.md` (vocabulary, stage table, role lists, prefix-step resolve, former-names sentence without `fast`), `docs/specs/glossary.md`, `docs/specs/architecture.md`, the `docs/specs/index.md` manual block and `README.md` SHALL name the role `fast`. The stage-models drift guard (`TestStageRoleTableMatchesSpec`) MUST pass.

- **GIVEN** the updated spec
- **WHEN** `go test ./internal/agent/` runs
- **THEN** `TestStageRoleTableMatchesSpec` passes with `ship | fast`

### Non-Goals

- No alias, deprecated spelling, migration file, VERSION bump or release — the user mandated a clean cut released together with gig and hexokit.
- Historical artifacts (`fab/changes/**`, memory `log.md` files, configupgrade advert-digest comments about "operator/fast fills") are not edited — they describe past states.
- Memory files (`docs/memory/**`) are updated at hydrate, not apply.

### Design Decisions

#### Clean rename with no special-casing for `quick`
**Decision**: `quick` becomes an ordinary unknown selector (exit 2 via the existing "unknown selector" usage error); it is not added to any retired list.
**Why**: The three repos release together; any alias or retired-name mention is transition code the user explicitly excluded.
**Rejected**: Accepting `quick` as an alias of `fast` (keeps two names alive); a tailored "renamed to fast" error (a deprecated spelling by another name).
*Introduced by*: 261204-t3im-rename-gig-role-quick-to-fast

## Tasks

### Phase 2: Core Implementation

- [x] T001 Rename the role in Go source: `GigRoleQuick`→`GigRoleFast = "fast"` and `ship`→`GigRoleFast` in `src/go/fab/internal/agent/gigroles.go` (drop `fast` from the `GigRole` retired-alias comment); `src/go/fab/internal/setupcheck/setupcheck.go` role loop; `src/go/fab/cmd/fab/dispatch_resolve.go` Long help (roles list, `ship → fast`, retired list without `fast`); `src/go/fab/cmd/fab/pane_open.go` example + `--role` flag help <!-- R1 R2 R3 R4 R5 -->
- [x] T002 Update every Go test: role lists/expectations `quick`→`fast` and rejected-selector lists `fast`→`quick` in `internal/agent/gigroles_test.go`, `cmd/fab/dispatch_resolve_test.go`, `cmd/fab/dispatch_gig_test.go`, `cmd/fab/dispatch_start_test.go`, `cmd/fab/noproject_config_test.go`, `cmd/fab/pane_open_gig_test.go`, `cmd/fab/setup_test.go`, `cmd/fab/gig_helpers_test.go`, `internal/setupcheck/setupcheck_test.go` (all under `src/go/fab/`) <!-- R1 R2 R3 R5 -->
- [x] T003 [P] Update kit skills: `src/kit/skills/fab-proceed.md` prefix-step table, `src/kit/skills/_cli-fab-pane.md` stage table + `kind: role` sentence, `src/kit/skills/_cli-fab-lifecycle.md` setup-check roster <!-- R6 -->
- [x] T004 [P] Update specs + README: `docs/specs/stage-models.md`, `docs/specs/glossary.md`, `docs/specs/architecture.md`, `docs/specs/index.md` (manual block), `README.md` <!-- R7 --> <!-- rework: cycle 1 — glossary Role row still mapped ship→quick; fixed, and the "former six roles" sentence made explicitly historical -->

### Phase 3: Integration & Edge Cases

- [x] T005 Verify: `grep -rnw quick src/go src/kit docs/specs README.md` leaves only English-word uses; `go vet ./... && go test ./...` in `src/go/fab` passes; `go test ./...` in `src/go/fab-kit` passes <!-- R1 R3 R6 R7 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `agent.GigRoleFast == "fast"` exists and `GigRoleQuick` no longer exists anywhere in `src/go`
- [x] A-002 R2: `gigStageRoles["ship"] == "fast"`; other stage mappings unchanged
- [x] A-003 R3: `agent.GigRole("fast")` returns `("fast","role",true)`; `agent.GigRole("quick")` returns `ok == false`
- [x] A-004 R4: `dispatch_resolve.go` Long help lists `session, worker, review, fast`, `ship → fast`, and the retired list `default, operator, doing` only; `pane_open.go` example and flag help use `fast`
- [x] A-005 R5: setupcheck's role loop uses `agent.GigRoleFast`
- [x] A-006 R6: the three kit skills name `fast` as the role and no kit skill names `quick` as a role
- [x] A-007 R7: stage-models spec, glossary, architecture, specs index manual block and README name `fast`

### Behavioral Correctness

- [x] A-008 R3: no code, comment or help text describes `fast` as a retired/refused selector

### Scenario Coverage

- [x] A-009 R2: `dispatch_resolve_test.go` / `dispatch_gig_test.go` pin `ship → fast` against a recording fake gig
- [x] A-010 R3: tests pin `quick` (and `default`, `operator`, `doing`) exiting 2 / not a selector
- [x] A-011 R7: `TestStageRoleTableMatchesSpec` passes

### Edge Cases & Error Handling

- [x] A-012 R3: `fab dispatch resolve quick` usage error lists `roles: fast, review, session, worker`

### Code Quality

- [x] A-013 Pattern consistency: renamed constant follows the `GigRole*` naming of its siblings; comment alignment preserved (gofmt clean)
- [x] A-014 No unnecessary duplication: role lists derive from the constants/`SelectorHelp`; no new helpers introduced
- [x] A-015 Readability: help text keeps the existing ~80-col wrapping
- [x] A-016 Canonical source only: no edits under `.agents/skills/` or `.claude/skills/`
- [x] A-017 CLI ⇒ docs + tests: changed help text is mirrored in `_cli-fab-pane.md` / `_cli-fab-lifecycle.md` and tests were updated
- [x] A-018 No migration needed: no user data restructured (fab persists no role names)
- [x] A-019 Deployed content cites no fab-kit-only paths (no new citations added to `src/kit/**`)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant (pure rename; the old `GigRoleQuick` constant was renamed in place, not left behind)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Group the rename into 5 tasks (Go source, Go tests, kit skills, specs/README, verify) → light lane | Each group is one focused mechanical sweep; the intake enumerates every site | S:85 R:90 A:90 D:85 |
| 2 | Confident | Memory updates deferred to hydrate, not apply | Pipeline convention: hydrate owns `docs/memory/` writes | S:80 R:90 A:90 D:80 |

2 assumptions (1 certain, 1 confident, 0 tentative).
