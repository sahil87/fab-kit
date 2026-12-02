# Plan: Remove fab's agent config; move fab's machine config to ~/.config/fab-kit/

**Change**: 261202-8ixj-remove-fab-agent-config
**Intake**: `intake.md`

## Requirements

### Dispatch: the `fab dispatch resolve` query

#### R1: `fab dispatch resolve <stage|role> [-o yaml]` replaces `fab agent <stage> -o yaml`
fab SHALL provide `fab dispatch resolve <selector>`, a pure query (no side effects, no `.fab-dispatch/` state, no change argument). The selector is one of the six pipeline stages (mapped through the fixed stage→gig-role map: `intake`→`session`, `apply`/`review-pr`/`hydrate`→`worker`, `review`→`review`, `ship`→`quick`) or one of gig's four shipped roles (`session`, `worker`, `review`, `quick`, passed through as itself). Any other selector — including the retired aliases `default`, `operator`, `doing`, `fast` — MUST exit 2 naming the valid stages and roles. `--cli`, `--model` and `--effort` MUST be forwarded to `gig who` only when supplied (cobra `Flag.Changed`, so `--model=` clears). `-o yaml` selects the structured document; any other `-o` value is a usage error (exit 2).

- **GIVEN** a fake gig that answers `gig who worker --json`
- **WHEN** `fab dispatch resolve apply -o yaml` runs
- **THEN** the fake records `who worker …` and the output document has `selector: apply`, `kind: stage`, `role: worker`
- **AND** `fab dispatch resolve doing` exits 2 naming the valid stages and roles

#### R2: The `-o yaml` document shape
The document SHALL carry, in this fixed key order and byte-stable for the same gig answer: `selector`, `kind` (`stage`|`role`), `role`, `result` (gig's `result` object VERBATIM, same keys gig emits), `model_alias` (the native Agent-tool alias for a Claude model, else `""`), and `dispatch` (`rung`, `command`, `reason` omitted when no descent) which MUST be ABSENT exactly when the native rung resolves. The human form (no `-o`) SHALL print one `key: value` line per field (`selector`, `role`, `cli`, `model`, `effort`, `model_alias`, `rung`, plus `command`/`reason` when the rung is not native).

- **GIVEN** a gig answer with `can.native: true` and model `claude-sonnet-5-5`
- **WHEN** `fab dispatch resolve apply -o yaml` runs
- **THEN** `dispatch:` is absent and `model_alias: sonnet`

#### R3: The rung comes from the existing ladder fed by gig's capabilities
`dispatch` SHALL come from the existing `dispatchResolutionFor` ladder: `dispatch.mode` preference, `$TMUX`, pane-capable when `result.command.start` is non-empty, headless-capable when `result.can.run`, native when `result.can.native` and the model has a native alias. `command` is gig's start line (pane) or run line (headless), shell-quoted with env prefixes exactly as `gig.StartLine` / `gig.RunLine`. A CLI with no reachable rung MUST exit 1 with the `noDispatchCapabilityError` text pointing at `gig clis show <cli>`.

- **GIVEN** a CLI answer with `can.native: false`, `can.run: true`, a start command
- **WHEN** `$TMUX` is set, `dispatch.mode: pane`
- **THEN** `dispatch.rung: pane` and `command` is the start line
- **AND** without `$TMUX` it descends to `rung: headless` with the run line and a `reason`

#### R4: gig missing and gig errors
With gig not on `PATH`, `result` SHALL be F1's built-in Claude Code fallback answer (no model, no effort, `can.native: true`) and exactly one notice goes to stderr per process. A gig error (exit 1) MUST surface as fab's error carrying gig's message.

- **GIVEN** no gig on `PATH`
- **WHEN** `fab dispatch resolve review -o yaml` runs
- **THEN** it succeeds with the fallback answer and one stderr notice

#### R5: Runs outside a fab project
`fab dispatch resolve` SHALL run outside a fab project the way `fab agent` did: `dispatch.mode` degrades to the project-free cascade (env > system > built-in) via `loadRepoConfig`.

### Removed surface

#### R6: `fab agent` and `fab resolve-agent` exit 2 with a pointer
`fab agent` with any arguments (`presets`, `models`, `apply -o yaml`, `-- --resume`, …) MUST exit 2 and print one stderr message pointing at gig (`gig start [role]`, `gig run [role]`, `gig preset ls`, `gig models`, `fab dispatch resolve <stage>`). `fab resolve-agent …` MUST exit 2 pointing at `fab dispatch resolve <stage>` / `gig who <role>`. Both SHALL be hidden stub commands with flag parsing disabled, absent from `fab --help` and the help dump.

- **GIVEN** any argv after `fab agent`
- **WHEN** the command runs
- **THEN** exit status is 2 and stderr contains `gig start`

#### R7: Launcher code and flags are deleted
`cmd/fab/agent.go`, `agent_presets.go`, `agent_models.go`, `resolve_agent.go`, the `-t/--template`, `--workers`, `--preset`, `--repo`, `--headless` surfaces, `noteWorkersFlagIfSet`, `execGig`/`execAgent`, the `agent.Resolution.Lines` protocol and the tests asserting only removed behavior MUST be removed.

### Config: removed keys and resolver

#### R8: Agent registry rows, defaults, and config fields are deleted
The `agent.session`, `agent.workers`, `agent.preset`, `agent.profiles`, `clis` and `agent_presets` registry rows (with explain prose and their reference-fence block) MUST be deleted; `fab config set agent.workers codex` and `fab config explain agent_presets` MUST fail as unknown keys. `defaults.yaml` keeps only `dispatch:`; the dispatch-defaults push into `internal/config` MUST survive. The role resolver (`internal/agent/agent.go` resolution), `internal/config/preset.go`, the provider→cli machinery in `deprecated.go`, the `Agent`/`AgentPresets`/`CLIs` config fields, the `FAB_AGENT_*`/`FAB_CLIS`/`FAB_PROVIDERS` env layer, `internal/agentmodels`, the role aliases (`gigRoleAliases`), the setup wizard's agent questions, `internal/spawn`'s role resolution, and scope entries for removed keys MUST be deleted. The model-alias helpers and `skill_prompt.go` MUST stay.

- **GIVEN** a build after this change
- **WHEN** `fab config set agent.workers codex` runs
- **THEN** it fails through the existing unknown-key path

#### R9: The legacy-key notice stays, retargeted
If a config file carries a retired key, or a `FAB_AGENT_*` / `FAB_CLIS` / `FAB_PROVIDERS` variable is set, fab SHALL say once per process that it is ignored, that `gig preset` replaces it, and that `fab config upgrade` (or `/fab-setup migrations`) deletes it. fab with only `dispatch.*` left in its machine config MUST print no legacy notice.

### Migration and machine-config move

#### R10: `fab config upgrade` deletes retired keys
`internal/configupgrade` SHALL hold a fixed retired-keys list (`agent`, `agent_presets`, `clis`, `providers`). On every upgrade of a file (project, `--system`, `--all`) each live retired key MUST be DELETED with its value block and leading comment lines (not parked below the fence), one report line per key, atomically, byte-stable and idempotent (second run prints nothing, bytes identical); commented scaffold lines are untouched; the managed fence is regenerated without the agent block. A file with none of the keys MUST be unchanged; other keys and comments MUST be byte-preserved.

- **GIVEN** a config with `agent:`, `agent_presets:`, `clis:`, `providers:`
- **WHEN** `fab config upgrade` runs twice
- **THEN** run 1 reports four `removed retired key` lines and the keys are gone; run 2 reports nothing and leaves identical bytes

#### R11: Kit migration `2.31.2-to-2.32.0`
`src/kit/migrations/2.31.2-to-2.32.0.md` SHALL have Summary, Pre-check, Changes (`fab config upgrade --all`) and Verification sections as the intake specifies.

#### R12: Machine config path `~/.config/fab-kit/config.yaml`
The system config path MUST be `filepath.Join($HOME, ".config", "fab-kit", "config.yaml")` (no `$XDG_CONFIG_HOME`; pinned by a test); `~/.fab-kit/versions/` does not move. Read cascade for one release: new present ⇒ read new only (say once, if old also present, that the old is ignored); new absent and old present ⇒ read old and say once to run `fab config upgrade --system`; neither ⇒ none. `fab config show --origin|--json` report the path actually read. `fab config upgrade --system|--all` moves old→new (mkdir 0755; rename with copy+remove fallback), then reconciles in place; with both present it reconciles only the new file, leaves the old untouched, reports it; a second run prints no move line. `fab config set|unset --system` and the wizard's system tier write the new path, moving first when only the old exists; `fab config init --system` refuses when only the old exists and points at `fab config upgrade --system`. <!-- clarified: review re-pass — init refuses rather than move-then-scaffold (scaffolding after a move finds the file present; --force would overwrite moved settings) --> Unset `$HOME` makes system-targeted commands fail with `fab: $HOME is not set; cannot locate ~/.config/fab-kit/config.yaml`, while the read cascade stays fail-open.

- **GIVEN** only `~/.fab-kit/config.yaml` exists
- **WHEN** `fab config upgrade --system` runs
- **THEN** the file is at `~/.config/fab-kit/config.yaml`, reconciled, and `~/.fab-kit/config.yaml` is gone

- **GIVEN** both files exist
- **WHEN** `fab config upgrade --system` runs
- **THEN** only the new file is reconciled and the old file's bytes are unchanged

### Skills and docs

#### R13: Every skill, spec and doc moves to `fab dispatch resolve`
The eight kit skill files (`_cli-agents.md`, `_cli-fab-pane.md`, `_cli-fab.md`, `_pipeline.md`, `_preamble.md`, `fab-continue.md`, `fab-fff.md`, `fab-proceed.md`) MUST call `fab dispatch resolve <stage> -o yaml` surfacing `result.cli`, `result.model`, `model_alias`, `result.effort` and `dispatch:` presence; `grep -rn "fab agent" src/kit/skills/` MUST return nothing, enforced by a Go test. `fab dispatch start`/`restart` error strings point at `fab dispatch resolve`. `_cli-fab-pane.md` gains `### fab dispatch resolve`; `_cli-fab.md` loses `fab agent` and `fab resolve-agent`. `docs/specs/config.md`, `stage-models.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`, `skills.md`, `operator.md`, `index.md`, `docs/site/skill.md` (+ the synced `cmd/fab/skill.md`), `README.md`, the help-dump goldens and this repo's config reference fence are updated where they state current behavior. Historical migrations and archived changes stay as they are. `docs/memory/` is left to hydrate.

### Non-Goals
- Importing existing fab agent settings into gig — plan Non-goal.
- `dispatch.*`, `fab batch`, `fab pane open --cli/--provider`, `stage_hooks`, and the `internal/gig` client beyond what the deletions require.
- Installing, restarting, or editing the real home config (Rule 10).
- Hydrating `docs/memory/` — the later hydrate stage owns it.

### Design Decisions

#### Migration logic lives in `fab config upgrade`
**Decision**: The retired-key deletion and machine-file move are Go code in `internal/configupgrade`; the markdown migration runs `fab config upgrade --all` and verifies.
**Why**: Markdown migrations cannot be unit-tested in Go, and the Brief requires Go tests for the all-keys / no-keys / twice / both-locations cases.
**Rejected**: A markdown-only yq/mv migration (untested); a new `fab config migrate` verb (a command for one migration).
*Introduced by*: 261202-8ixj-remove-fab-agent-config

#### New machine file wins; old left alone
**Decision**: With both machine files present the loader reads only the new one and notes the old is ignored; upgrade never merges or deletes the old.
**Why**: Merging comment-bearing, fenced YAML is fragile and refusing blocks the user.
**Rejected**: Merge-then-delete; refuse-and-ask.
*Introduced by*: 261202-8ixj-remove-fab-agent-config

#### Fixed agent-process names after the `clis:` table goes
**Decision**: `fab pane process` identifies live agents by a fixed set matching gig's shipped CLIs (`claude`, `claude-code`, `codex`, `agy`, `kimi`).
**Why**: The `clis:` table that extended the roster is deleted; gig user definitions are outside fab's reach without a gig call on a hot path.
**Rejected**: Calling `gig clis --json` per process probe (latency, new failure mode).
*Introduced by*: 261202-8ixj-remove-fab-agent-config

### Deprecated Requirements

#### `fab agent` launcher / `fab agent -o yaml` / `fab agent presets|models` / `fab resolve-agent`
**Reason**: gig owns agent choice and launch; the one live query moves to `fab dispatch resolve`.
**Migration**: `gig start|run [role]`, `gig preset ls`, `gig models`, `fab dispatch resolve <stage>`.

#### `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset`, `agent_presets`, `clis`, `providers`
**Reason**: gig's presets replace them.
**Migration**: `fab config upgrade` deletes them; re-create preferences with `gig preset`.

#### Machine config at `~/.fab-kit/config.yaml`
**Reason**: Toolkit config-home standard.
**Migration**: `fab config upgrade --system` moves it to `~/.config/fab-kit/config.yaml`; one-release read fallback.

## Tasks

### Phase 1: Tests first (own commit, message `test:`)

- [x] T001 Write failing Go tests for `fab dispatch resolve` (each stage via fake gig, native/pane/headless rungs, role selectors, alias/unknown → 2, flag forwarding only when supplied, gig error, gig missing) in `src/go/fab/cmd/fab/dispatch_resolve_test.go` <!-- R1 R2 R3 R4 R5 -->
- [x] T002 [P] Write failing tests for the removed commands (`fab agent`, `agent apply -o yaml`, `agent presets --json`, `agent models`, `agent -- --resume`, `resolve-agent apply`) in `src/go/fab/cmd/fab/removed_agent_test.go` <!-- R6 -->
- [x] T003 [P] Write failing migration tests (all old keys, none, twice, project+machine via `--all`) in `src/go/fab/cmd/fab/config_retired_upgrade_test.go` (plus unit tests in `internal/configupgrade/retired_internal_test.go`) <!-- R10 -->
- [x] T004 [P] Write failing machine-file tests (path pin vs `XDG_CONFIG_HOME`, loader cascade table, move, both-present, unset `$HOME`, dispatch-only no notice) in `src/go/fab/internal/config/systempath_test.go` and `src/go/fab/cmd/fab/config_machinefile_test.go` <!-- R9 R12 -->
- [x] T005 [P] Write failing tests: retired registry rows are unknown keys (`src/go/fab/cmd/fab/config_retired_test.go`) and no `src/kit/skills/` file mentions `fab agent` (`TestNoKitSkillMentionsFabAgent`, also in `config_retired_test.go`) <!-- R8 R13 -->
- [x] T006 Commit the tests alone as `test: …` <!-- R1 -->

### Phase 2: Core implementation

- [x] T007 Add `fab dispatch resolve` (`cmd/fab/dispatch_resolve.go`), slim `cmd/fab/resolution.go`, drop `gigRoleAliases`, make `GigRole` stage-or-shipped-role only (`internal/agent/gigroles.go`) <!-- R1 R2 R3 R4 R5 --> <!-- rework: GigRole must let a stage name win (review → kind: stage per intake §1 / _cli-fab-pane.md / stage-models.md); revert the feat-commit edit to TestDispatchResolve_EachStageAsksGigForItsMappedRole -->
- [x] T008 Replace `fab agent` / `fab resolve-agent` with hidden exit-2 stubs; delete `agent.go`, `agent_presets.go`, `agent_models.go`, `resolve_agent.go`, `agent.Resolution`, their tests; update `dispatch_start.go`/`dispatch_restart.go` error text <!-- R6 R7 -->
- [x] T009 Delete the resolver in `internal/agent/agent.go` (keep model-alias helpers + dispatch-defaults init push), `internal/config/preset.go`, provider→cli machinery in `deprecated.go`, `internal/agentmodels/`, `internal/spawn` role resolution / template fill, config fields/getters/env layer, registry rows in `internal/configref` and `configscope`, `defaults.yaml` blocks <!-- R8 -->
- [x] T010 Clean `cmd/fab/config.go`, `config_show_json.go`, `config_validate.go`, `workers.go`, `setup.go`, `setup_wizard.go`, `pane_process.go`, `pane_open.go`, `internal/setupcheck/*` of the removed keys; drop wizard agent questions <!-- R8 -->
- [x] T011 Retarget `internal/gig/legacy.go` notice (points at `fab config upgrade`), new-path probe <!-- R9 --> <!-- rework: notice should name `fab config upgrade --all` (or --system) when the machine file carries the key -->
- [x] T012 Add the retired-keys deletion to `internal/configupgrade` (report lines, atomic, idempotent, fence regenerated) <!-- R10 --> <!-- rework: one canonical retired-key list (e.g. internal/config) shared by configupgrade and gig/legacy.go, or a test asserting equality -->
- [x] T013 Move the machine config: `systemConfigPath` → `~/.config/fab-kit/config.yaml`, read cascade + once-notices, upgrade `--system/--all` move, system writers move-then-write, unset-`$HOME` error, headers/help strings <!-- R12 --> <!-- rework: align documented unset-$HOME message (_cli-fab.md:415) with the real `ERROR: $HOME is not set; …` output -->
- [x] T014 Add `src/kit/migrations/2.31.2-to-2.32.0.md` <!-- R11 -->

### Phase 3: Skills and docs

- [x] T015 [P] Move the eight kit skills to `fab dispatch resolve`; add `### fab dispatch resolve` to `_cli-fab-pane.md`; remove `fab agent`/`fab resolve-agent` from `_cli-fab.md`; drop `clis:`/`agent.*` prose from `_preamble.md` <!-- R13 --> <!-- rework: dispatch resolve `result` is the schema-1 keys fab knows — say so instead of VERBATIM in the code comment and _cli-fab-pane.md -->
- [x] T016 [P] Update `docs/specs/config.md`, `stage-models.md` (rewrite), `glossary.md`, `architecture.md`, `harness-adapters.md`, `skills.md`, `operator.md`, `index.md` <!-- R13 -->
- [x] T017 [P] Update `docs/site/skill.md` + `src/go/fab/cmd/fab/skill.md`, `README.md`, help-dump / examples goldens, and regenerate this repo's `fab/project/config.yaml` reference fence <!-- R13 -->

### Phase 4: Verify

- [x] T018 Sibling sweep greps (`fab agent`, `resolve-agent`, `agent.session`, `agent.workers`, `agent_presets`, `clis:`, `~/.fab-kit/config.yaml`) and `go build ./... && go vet ./... && go test ./...` in `src/go/fab` and `src/go/fab-kit` <!-- R7 R8 R13 --> <!-- rework: sweep missed _cli-fab-pane.md:359 (~/.fab-kit/config.yaml) and the 'including `fab agent`' clause in fab/project/constitution.md:33, code-quality.md:19, code-review.md:51 (wording-only constitution edit, dated governance comment, no version bump) -->

## Execution Order

- T001–T005 precede T006; T006 precedes every Phase 2 task (tests committed first, alone).
- T007 precedes T008; T009 precedes T010; T012 precedes T013 (upgrade engine hosts the move).
- Phase 3 is independent of Phase 2 Go work except the final T018 sweep.

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `fab dispatch resolve` accepts the six stages and four shipped roles and maps each to the documented gig role
- [ ] A-002 R2: the `-o yaml` document has the specified keys in the specified order, with gig's `result` verbatim and `dispatch` absent iff native
- [ ] A-003 R3: pane / headless / native rungs and the no-capability error behave per the ladder
- [ ] A-004 R6: `fab agent …` and `fab resolve-agent …` exit 2 with a gig pointer and are hidden
- [ ] A-005 R8: the six registry rows, defaults blocks, resolver code, agentmodels and role aliases are gone
- [ ] A-006 R10: `fab config upgrade` deletes the four retired keys with one report line each
- [ ] A-007 R12: the machine config lives at `~/.config/fab-kit/config.yaml` with the one-release read fallback and move
- [ ] A-008 R13: skills, specs, docs and goldens point at `fab dispatch resolve`; the skills guard test passes

### Behavioral Correctness

- [ ] A-009 R9: the legacy-key notice fires once per process and points at `fab config upgrade`; dispatch-only machine config prints nothing
- [ ] A-010 R12: both machine files present ⇒ new read/reconciled, old untouched and reported

### Removal Verification

- [ ] A-011 R7: no dead launcher code, flags, `noteWorkersFlagIfSet`, `Resolution.Lines`, or tests of removed behavior remain
- [ ] A-012 R8: `fab config set agent.workers codex` and `fab config explain agent_presets` fail as unknown keys

### Scenario Coverage

- [ ] A-013 R10: upgrade run twice is byte-identical the second time; no-key file unchanged
- [ ] A-014 R12: `XDG_CONFIG_HOME` set does not move the path; unset `$HOME` on a system write is an actionable error
- [ ] A-015 R4: gig missing gives the fallback plus exactly one notice; a gig error carries gig's message

### Edge Cases & Error Handling

- [ ] A-016 R1: `--model=` explicitly clears and reaches gig; unset flags are not forwarded
- [ ] A-017 R5: `fab dispatch resolve` works outside a fab project

### Code Quality

- [ ] A-018 Pattern consistency: New code follows naming and structural patterns of surrounding code
- [ ] A-019 No unnecessary duplication: Existing utilities (`dispatchResolutionFor`, gig client, atomicfile) reused
- [ ] A-020 Changing a CLI command without updating the CLI reference + tests: `_cli-fab.md` and `_cli-fab-pane.md` and tests updated
- [ ] A-021 Editing deployed skills directly: only `src/kit/` edited, never `.agents/skills/` or `.claude/skills/`
- [ ] A-022 Restructuring user data without a migration: the config key removal and file move ship as a `src/kit/migrations/` file

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- Acceptance items are review-owned; the apply worker leaves them for the review stage.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Intake design and its Assumptions 1–21 carry over unchanged | The intake is the full design | S:95 R:75 A:95 D:95 |
| 2 | Confident | `fab pane process` agent roster becomes a fixed set (`claude`, `claude-code`, `codex`, `agy`, `kimi`) | The `clis:` table that extended it is deleted; calling gig per probe adds latency and a failure mode | S:70 R:75 A:75 D:70 |
| 3 | Confident | `internal/spawn`'s `Command`, `DefaultSpawnCommand`, `WithProfile`, `IsTemplate` and `resolveTemplate` are deleted; only `WithInteractiveShell`/`WithShellFallback` stay | Nothing live calls them after the `-t/--template` surface and role resolution go (intake: "delete it if nothing live calls it") | S:70 R:80 A:80 D:75 |
| 4 | Confident | The `fab dispatch resolve` stage→role map keeps living in `internal/agent/gigroles.go` | The intake names that file as the existing map's home | S:75 R:85 A:85 D:80 |
| 5 | Certain | Acceptance items are review-owned; apply leaves them unchecked | Template and fab-continue Apply Behavior: apply ignores `## Acceptance` | S:90 R:90 A:90 D:90 |

5 assumptions (2 certain, 3 confident, 0 tentative).
