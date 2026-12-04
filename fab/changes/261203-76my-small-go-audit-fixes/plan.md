# Plan: Small Go Fixes Surfaced by the Skill Audit (Plan Step G1)

**Change**: 261203-76my-small-go-audit-fixes
**Intake**: `intake.md`

## Requirements

### CLI: `fab pane open`

#### R1: `--cli` help placeholder
The `--cli` flag of `fab pane open` MUST render in `--help` with the value placeholder `string`.
Its usage text MUST NOT contain a backquoted word (pflag lifts the first backquoted word out as
the placeholder name).

- **GIVEN** a binary built from this change
- **WHEN** `fab pane open --help` is run
- **THEN** the flags block contains `--cli string` followed by
  `CLI whose gig start command is spawned (required)`
- **AND** it does not contain `--cli start`

#### R2: `--provider` alias removed
`fab pane open` MUST NOT register a `--provider` flag. `--cli` MUST remain required, and a
missing `--cli` MUST produce the error text `required flag(s) "cli" not set`. The shared alias
helper (`addCLIFlag` / `resolveCLIFlag` in `src/go/fab/cmd/fab/cli_flag.go`) MUST be deleted, as
`fab pane open` is its only user.

- **GIVEN** a binary built from this change
- **WHEN** `fab pane open --provider kimi` is run
- **THEN** the command fails as an unknown-flag usage error and spawns nothing
- **AND** no `--provider is deprecated` line is printed

- **GIVEN** the same binary
- **WHEN** `fab pane open` is run with no `--cli`
- **THEN** the error contains `required flag(s) "cli" not set`

#### R3: `--json` output carries no `provider` key
`fab pane open --json` MUST emit a single JSON object with exactly the keys `pane`, `cli` and
`server` (`server` is `null` for the default socket). The command's `Long` help text MUST describe
that shape with no mention of a deprecated duplicate key.

- **GIVEN** a reachable (stubbed) tmux and a CLI gig can start
- **WHEN** `fab pane open --cli <name> --json` is run
- **THEN** the decoded object's key set is exactly `{pane, cli, server}`

### CLI: `fab change new`

#### R4: The caller names the creating skill
`fab change new` MUST accept `--skill <name>`. The value MUST be used as both the intake-stage
start driver (recorded as `.status.yaml` `stage_metrics.intake.driver`) and the command name of
the command-log entry written when `--log-args` is non-empty. An omitted or empty `--skill` MUST
behave as `fab-new`. The name is free-form (no validation beyond empty → default). The default
MUST be a single named constant, not a repeated literal. `--skill` without `--log-args` MUST still
set the driver and MUST NOT write a command-log entry.

- **GIVEN** an initialized fab repo
- **WHEN** `fab change new --slug my-feature --skill fab-draft --log-args "x"` is run
- **THEN** the new change's `.history.jsonl` has a command entry with `"cmd":"fab-draft"` and
  `"args":"x"`
- **AND** its `.status.yaml` has `stage_metrics.intake.driver: fab-draft`

- **GIVEN** an initialized fab repo
- **WHEN** `fab change new --slug my-feature --log-args "x"` is run (no `--skill`)
- **THEN** the command entry has `"cmd":"fab-new"` and the intake driver is `fab-new`

- **GIVEN** an initialized fab repo
- **WHEN** `fab change new --slug my-feature --skill fab-draft` is run (no `--log-args`)
- **THEN** no command entry is logged and the intake driver is `fab-draft`

- **GIVEN** an initialized fab repo
- **WHEN** `--skill ""` is passed
- **THEN** the result is identical to omitting the flag

### Skills: create-intake call sites and CLI references

#### R5: The create-intake procedure passes the invoking skill's name
`src/kit/skills/_intake.md` Step 3 MUST list `--skill <name>` among the `fab change new` flags and
own the statement of which name each consumer passes. `fab-new.md`, `fab-draft.md` and
`fab-proceed.md` MUST each bind their own name where they invoke the procedure (`fab-new`,
`fab-draft`, `fab-proceed`); for `fab-proceed.md` the binding MUST be in the instruction that
composes the dispatched subagent's prompt. Each edit MUST be one bullet or one clause. The
`_intake.md` sentence that `{questioning-mode}` is the only behavioral fork MUST stay true and
unreworded.

- **GIVEN** an agent running `/fab-draft` from the deployed skills
- **WHEN** it reaches the Create-Intake Procedure's Step 3
- **THEN** the skill text tells it to run `fab change new … --skill fab-draft`

- **GIVEN** `/fab-proceed` dispatching the Create-Intake Procedure
- **WHEN** the subagent prompt is composed
- **THEN** the prompt instruction names `--skill fab-proceed`

#### R6: CLI references match the binary
`src/kit/skills/_cli-fab.md` § fab change MUST document `--skill <name>` on the `new` row (what it
names, default `fab-new`). `src/kit/skills/_cli-fab-pane.md` § fab pane open MUST state the
`--json` shape as `{"pane","cli","server"}` and MUST NOT mention `--provider` or a `provider` key.
No file under `src/kit/**` or `src/go/**` may still say "one minor release" about this flag or
key. No edit may cite `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*` from
`src/kit/**` (Constitution V).

- **GIVEN** the change is applied
- **WHEN** `grep -rn -- "--provider\|one minor release" src/kit/skills src/go/fab/cmd/fab` is run
- **THEN** no hit refers to the `fab pane open` flag or its JSON key

#### R7: Aggregate specs agree
`docs/specs/skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md` and
`stage-models.md` MUST be swept for `--provider`, a JSON `"provider"` key on `fab pane open`,
`--log-args`, and statements of the flags `fab change new` is called with; a sentence is edited
only where this change makes it inaccurate.

- **GIVEN** the change is applied
- **WHEN** the five specs are grepped for those terms
- **THEN** no remaining statement contradicts R2–R5

### Non-Goals

- The descent reason string `pane unavailable: no interactive_command`
  (`src/go/fab/internal/dispatch/pane_mode.go`) and every doc and test that quotes it — an output
  contract; the plan says leave alone unless the user asks.
- `/fab-adopt` — it keeps calling `fab change new --slug {slug}` and so keeps the `fab-new`
  default. Named in the PR body as a one-clause follow-up (`--skill fab-adopt`).
- The retired config keys `providers` / `clis`, the `FAB_PROVIDERS` env prefix, and the
  `fab config upgrade` prose about them — a different surface with its own lifetime.
- `docs/memory/**` edits during apply — the three affected memory files (`pipeline/planning-skills`,
  `runtime/pane-commands`, `runtime/clis-and-profiles`) are rewritten at hydrate.
- A migration — nothing in user data is restructured.

### Design Decisions

#### `fab change new --skill` names both the intake driver and the logged command

**Decision**: One flag, `--skill <name>` (default `fab-new`), replaces both hardcoded `"fab-new"`
literals in `change.New`: the intake-stage start driver and the command-log entry's `cmd`.
**Why**: Both are the same record of "which skill created this change"; fixing only the log entry
would leave `.status.yaml` and `.history.jsonl` disagreeing for every `/fab-draft` and
`/fab-proceed` creation. A default keeps `/fab-adopt` and scripts unchanged.
**Rejected**: A log-only flag (`--log-cmd`) — leaves the driver wrong. Inferring the skill inside
the binary — the binary cannot know which skill invoked it.
*Introduced by*: 261203-76my-small-go-audit-fixes

#### `--provider` and the JSON `provider` key are removed, not re-promised

**Decision**: Delete the hidden `--provider` alias of `fab pane open --cli` and the duplicate
`provider` key in `fab pane open --json`, with the helper file that implemented the alias.
**Why**: They were kept "for one minor release" from 2.31.0 and that window closed at 2.32.0.
`fab pane open` is the alias's only user; no caller exists in `src/kit/**` or in the sibling
toolkit checkouts (hexokit, gig, shll, wt, hop, idea, tu). Removing them makes the docs true by
deleting the surface rather than by weakening the promise.
**Rejected**: Keeping both and deleting the "one minor release" wording — leaves a deprecated
surface with no removal date and no known consumer.
*Introduced by*: 261203-76my-small-go-audit-fixes

### Deprecated Requirements

#### `--provider` is a hidden deprecated alias of `fab pane open --cli`
**Reason**: Deprecation window (one minor release from 2.31.0) has lapsed; no known consumer.
**Migration**: Pass `--cli <name>`.

#### `fab pane open --json` duplicates `cli` as `provider`
**Reason**: Same deprecation window.
**Migration**: Read the `cli` key.

## Tasks

### Phase 1: Setup

- [x] T001 Run `shll standards` and read the entries governing CLI flags and help output (`shll standards <name>`); note in the apply result any constraint that bears on T002–T004 (flag naming, help text, removal of a hidden flag). If `shll` is unavailable, say so and proceed. Build a source binary to a scratch path (`cd src/go && go build -o <scratch>/fab ./fab/cmd/fab`) for the doc-versus-binary checks in T009 — the `fab` on PATH is the pinned 2.32.2 <!-- R1 -->

### Phase 2: Core Implementation

- [x] T002 `src/go/fab/cmd/fab/pane_open.go`: reword the `--cli` usage string to `CLI whose gig start command is spawned (required)` (no backquoted word). Add a regression test in `src/go/fab/cmd/fab/pane_open_test.go` asserting the `cli` flag's placeholder is `string` (via `pflag.UnquoteUsage` on the flag, or the rendered flag usages), not `start` <!-- R1 --> <!-- rework: cycle 1 — the placeholder test must also fail when ANY backquoted word is in the --cli usage: assert the raw flag.Usage contains no backtick, in addition to the rendered placeholder being `string` -->
- [x] T003 Remove the provider alias: delete `src/go/fab/cmd/fab/cli_flag.go`; in `src/go/fab/cmd/fab/pane_open.go` register `--cli` with a plain `StringVar` and `cmd.MarkFlagRequired("cli")` (drop the `provider` variable, the hand-written required error and the comment explaining why `MarkFlagRequired` could not be used), drop the `Provider` field from `paneOpenJSON` and its assignment, and drop the "(plus a deprecated duplicate "provider" key for one minor release)" parenthesis from `Long`. Replace `src/go/fab/cmd/fab/pane_open_provider_alias_test.go` with tests that `--provider` is rejected as an unknown flag, that a missing `--cli` errors with `required flag(s) "cli" not set`, and that `--json` output decodes to exactly the keys `pane`, `cli`, `server` (reuse `runPaneCmd`, `paneOpenStubTmux`, `agentGigRepo`; fold into `pane_open_test.go` if that reads better and delete the alias test file) <!-- R2 --> <!-- R3 --> <!-- rework: cycle 2 — `MarkFlagRequired` makes a missing `--cli` (and the removed `--provider`) a usage error that exits 2, but the `fab pane open` Long help still lists only exit codes 0, 1 and 3: add exit 2 (usage error) to that help text, and to the exit-code statement in `src/kit/skills/_cli-fab-pane.md` § open if it enumerates them -->
- [x] T004 `src/go/fab/internal/change/change.go` + `src/go/fab/cmd/fab/change.go`: add `--skill <name>` to `fab change new`; thread it into `change.New` so it replaces both `"fab-new"` literals (intake `status.Start` driver and `log.Command` cmd), with empty → a named default constant. Reword the `--log-args` flag description (it says "logman") to describe the text recorded with the command-log entry. Update the existing `New(…)` call sites in `src/go/fab/internal/change/change_test.go` and add the four cases of R4 (skill + log-args, default + log-args, skill without log-args, empty skill), asserting on `.history.jsonl` and `.status.yaml` `stage_metrics.intake.driver` <!-- R4 --> <!-- rework: cycle 1 — (a) a free-form skill name must survive as a string in .status.yaml: `--skill null` / `true` / `123` currently decode as YAML null/bool/int because the driver scalar in src/go/fab/internal/statusfile/statusfile.go has no explicit string tag; encode it as a YAML string (existing plain values such as `driver: fab-new` must stay byte-identical) and add a round-trip test with YAML-like names; (b) exercise `fab change new` through Cobra (in src/go/fab/cmd/fab/) with omitted, explicitly empty, and named --skill and assert the written .status.yaml driver and .history.jsonl cmd, so a wrong flag default or a dropped argument in cmd/fab/change.go is caught --> <!-- rework: cycle 2 — the `!!str` tag alone still writes YAML-1.1-ambiguous names plain: `--skill on` and `--skill 0x10000000000000000` are read back as a bool / an int by a YAML 1.1 reader (PyYAML safe_load). Write the driver double-quoted whenever it is not an obviously safe plain word, and plain otherwise so ordinary names (`fab-new`, `fab-fff`, `git-pr`) stay byte-identical; add an on-disk regression test that asserts the written bytes for ambiguous names (`on`, `yes`, `null`, `true`, `123`, `0x10000000000000000`, `1e3`, `~`) are quoted and for ordinary names are unchanged -->

### Phase 3: Integration & Edge Cases

- [x] T005 [P] `src/kit/skills/_cli-fab.md` § fab change: the `new` row's Usage becomes `new --slug <slug> [--change-id <4char>] [--skill <name>] [--log-args <desc>]` and its Purpose says `--skill` names the creating skill for the intake driver and the command-log entry (default `fab-new`). Keep the "router dispatching workspace commands (…)" sentence elsewhere in the file byte-intact <!-- R6 -->
- [x] T006 [P] `src/kit/skills/_cli-fab-pane.md` § fab pane open: `--json` emits `{"pane","cli","server"}`; delete the `provider` duplicate-key clause and the `--provider` alias sentence. Change nothing else in that paragraph <!-- R6 -->
- [x] T007 [P] Skill prose, one bullet/clause each: `src/kit/skills/_intake.md` Step 3 (add the `--skill <name>` bullet stating the name each consumer passes — `fab-new`, `fab-draft`, `fab-proceed` for its create-new dispatch — and make the "command logging (when `--log-args` is provided)" sentence say the entry is logged under that name); `src/kit/skills/fab-new.md` § Steps 0–9 (`--skill fab-new`); `src/kit/skills/fab-draft.md` § Steps 0–9 (`--skill fab-draft`); `src/kit/skills/fab-proceed.md` § Create-Intake Dispatch step 3 (the subagent prompt instruction names `--skill fab-proceed`). Do not touch `.agents/skills/` or `.claude/skills/` <!-- R5 -->
- [x] T008 Sweep `docs/specs/skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md` (and `git grep` the rest of `docs/specs/*.md` excluding `findings/`) for `--provider`, `"provider"`, `log-args`, `fab change new` flag lists; edit only sentences this change makes inaccurate, and report the sweep result (files touched or "no edit needed") <!-- R7 -->

### Phase 4: Polish

- [x] T009 Verify: `gofmt -l` clean on touched Go files; `go vet` and `go test` for `./fab/cmd/fab/...`, `./fab/internal/change/...`, `./fab-kit/cmd/fab/...` (under `src/go`), then the full `go test ./...`; with the T001 source binary confirm `fab pane open --help` shows `--cli string` and no `provider`, and `fab change new --help` lists `--skill`; `grep -rn -- "--provider\|one minor release" src/kit/skills src/go/fab/cmd/fab` returns nothing about the pane-open flag or key <!-- R1 --> <!-- R6 -->

## Execution Order

- T003 edits the same `addCLIFlag(…)` line T002 rewords — do T002 first, then T003 carries the reworded string onto the plain `StringVar`.
- T005–T007 are independent of each other; T006 depends on T003's outcome, T005/T007 on T004's flag name.
- T009 runs last.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `fab pane open --help` from a source-built binary shows `--cli string`, and a test pins the placeholder
- [x] A-002 R2: `fab pane open` registers no `--provider` flag; `cli_flag.go` is gone and nothing references `addCLIFlag`/`resolveCLIFlag`
- [x] A-003 R3: `paneOpenJSON` has no `Provider` field and the `Long` text describes `{"pane","cli","server"}` only
- [x] A-004 R4: `fab change new --skill <name>` exists, feeds both the intake driver and the logged command name, and defaults to `fab-new` through one named constant
- [x] A-005 R5: `_intake.md` Step 3 carries the `--skill` bullet and `fab-new.md`, `fab-draft.md`, `fab-proceed.md` each bind their own name
- [x] A-006 R6: `_cli-fab.md` documents `--skill` on the `new` row and `_cli-fab-pane.md` § fab pane open states the three-key JSON shape with no provider mention
- [x] A-007 R7: the five aggregate specs were swept and contain no statement contradicting the new behaviour

### Behavioral Correctness

- [x] A-008 R4: with no `--skill`, `fab change new` records `fab-new` exactly as before (driver and command entry), pinned by a test
- [x] A-009 R2: a missing `--cli` still errors with `required flag(s) "cli" not set`

### Removal Verification

- [x] A-010 R2: `--provider` is rejected as an unknown flag, with no deprecation warning path left in the code; the alias test file is removed or replaced
- [x] A-011 R3: no `provider` key appears in `fab pane open --json` output, pinned by a test on the exact key set
- [x] A-012 R6: no file under `src/kit/**` or `src/go/fab/cmd/fab` says "one minor release" about the pane-open flag or key

### Scenario Coverage

- [x] A-013 R4: tests cover skill + log-args, default + log-args, skill without log-args (no entry logged, driver set), and empty skill
- [x] A-014 R1: the placeholder test fails if a backquoted word is reintroduced into the `--cli` usage string

### Edge Cases & Error Handling

- [x] A-015 R4: `--skill ""` behaves exactly as an omitted flag
- [x] A-016 R5: the `_intake.md` sentence that `{questioning-mode}` is the only behavioral fork is unchanged

### Code Quality

- [x] A-017 Pattern consistency: new Go code and tests follow the naming, helper usage and error style of the surrounding files (`runPaneCmd`, `paneOpenStubTmux`, the existing `change_test.go` fixtures)
- [x] A-018 No unnecessary duplication: existing test helpers and cobra's `MarkFlagRequired` are reused rather than re-implemented
- [x] A-019 No magic strings: the default skill name is one named constant
- [x] A-020 Canonical source only: no edit under `.agents/skills/` or `.claude/skills/`
- [x] A-021 CLI change ships reference + tests: every changed command signature is reflected in `_cli-fab.md` / `_cli-fab-pane.md` and covered by a test
- [x] A-022 Owner-or-pointer: the which-name-each-consumer-passes rule is stated once (`_intake.md`); call sites bind a value and do not restate the rule
- [x] A-023 No fab-kit-only citation: no `src/kit/**` edit cites `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*`; the citation guard test in `src/go/fab-kit/cmd/fab/` passes
- [x] A-024 Sibling sweep: the twin create-intake call sites (`fab-new` ↔ `fab-draft` ↔ `fab-proceed`) and the aggregate specs were swept up front

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`
- PR body must state: (1) `--provider` and the JSON `provider` key were **removed** (breaking for any external caller; none found) and why; (2) `/fab-adopt` still records `fab-new` and could pass `--skill fab-adopt` as a follow-up; (3) `fab-proceed.md` got a one-clause edit beyond the Brief's named files because a dispatched subagent cannot infer its dispatcher's name; (4) the `no interactive_command` reason string was left alone as the plan directs.
- Hydrate (review cycle 1 should-fix): besides the three Affected Memory files, `docs/memory/pipeline/change-lifecycle.md` (the passage on command events, near line 132) and `docs/memory/pipeline/preflight.md` (near line 69) describe command events as coming only from a direct `fab log command` call; state that creation has its own writer — `fab change new --log-args` logs the first command event under the `--skill` name.
- C1 runs in parallel and edits `_intake.md`, `fab-draft.md`, `fab-new.md`, `_cli-fab.md`, `_cli-fab-pane.md`; this change's edits to those files are line-local so the later of the two rebases cleanly.

## Deletion Candidates

- None. The change already removes the `--provider` helper, its dedicated tests, and the duplicate JSON field.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The `--provider` alias and the JSON `provider` key are removed (intake option A) | The plan defers the choice to apply. No caller in `src/kit/**` or the sibling toolkit checkouts, `fab pane open` is the only user, and the promised window closed at 2.32.0. Reversible by restoring one small file before release | S:70 R:60 A:65 D:60 |
| 2 | Confident | `--cli` becomes required through cobra's `MarkFlagRequired("cli")` | The hand-written check existed only to tolerate the alias; cobra emits the same `required flag(s) "cli" not set` text, and `pr_meta.go` / `pr_sync.go` already use `MarkFlagRequired` | S:65 R:90 A:85 D:80 |
| 3 | Confident | The flag is named `--skill`, is free-form, and an empty value means the default | Matches `fab log command "<skill>"` vocabulary; `fab log command` and `fab status start … [driver]` validate nothing today | S:60 R:75 A:75 D:65 |
| 4 | Confident | `fab-proceed`'s create-new dispatch records `fab-proceed`, not `fab-new` | It is the skill the user invoked; the `_intake` procedure is shared, so the dispatcher's name is the only truthful one | S:55 R:85 A:70 D:65 |
| 5 | Certain | Memory files are edited at hydrate, not apply | Pipeline contract: hydrate owns `docs/memory/` | S:90 R:90 A:95 D:95 |
| 6 | Confident | The `--log-args` flag description is reworded while the function is open | "logman" names a retired tool; a help-text-only change on a flag this change already touches | S:55 R:95 A:80 D:75 |

6 assumptions (1 certain, 5 confident, 0 tentative).
