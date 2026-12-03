# Intake: Small Go Fixes Surfaced by the Skill Audit (Plan Step G1)

**Change**: 261203-76my-small-go-audit-fixes
**Created**: 2026-12-03

## Origin

> Execute step G1 (Small Go fixes surfaced by the audit) of the plan at
> /home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole
> plan first (Decisions and Rules bind you), then implement only the G1 Brief.

One-shot `/fab-new` invocation, no prior conversation. The plan
(`fab/plans/sahil/26-12-03-skill-optimization.md`, in the repo) is the design source: it was
written 2026-12-03 after an audit of all 39 files in `src/kit/skills/`, in which four sub-agents
checked every command, flag and config key against a binary built from source (v2.32.3). G1 is the
one step of that plan made of Go defects the audit found while doing the doc-versus-binary check.

The G1 Brief, verbatim from the plan:

> - `fab pane open --help` renders `--cli start` instead of `--cli string`: the flag description puts
>   `start` in backticks (`pane_open.go:52`). Reword.
> - `fab change new --log-args` always logs `"fab-new"` (`change.go:99`), so `/fab-draft` runs are
>   recorded as fab-new. Let the caller name the skill; update `fab-draft.md`/`_intake.md` to pass it.
> - **Decide in apply, surface in the PR**: `--provider` and the JSON `provider` key were kept "for
>   one minor release" from 2.31.0 and still ship in 2.32.3 (`cli_flag.go`, `pane_open.go:144`).
>   Remove them, or drop the "one minor release" wording.
> - **Leave alone unless the user asks**: the reason string `pane unavailable: no interactive_command`
>   (`internal/dispatch/pane_mode.go:149`) names a retired key, but it is an output contract.
> - Tests and `_cli-fab*.md` updates per rule 7.

Plan rules that bind this change (the apply agent MUST read the plan's **Decisions** and **Rules
for the operator** sections itself; these are the ones that bite here):

- **Rule 5**: edit `src/kit/skills/`, never `.claude/skills/` or `.agents/skills/`. A step that
  changes a skill's behaviour sweeps its memory file and the aggregate specs (`skills.md`,
  `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) up front.
- **Rule 7**: a Go change ships tests and updates the owning CLI reference (`_cli-fab.md` or
  `_cli-fab-pane.md`) in the same change.
- **Decision "Deployed content cites no fab-kit-only path"**: nothing written into `src/kit/**`
  may cite `src/go/*`, `docs/memory/*`, `docs/specs/*` or `docs/site/*` (Constitution V).
- **Decision "Owner-or-pointer holds"**: a rule added to a skill file has exactly one owner.
- **Steps table**: G1 depends on nothing and runs in parallel with C1, P1 and P2. C1 edits
  `_intake.md`, `fab-draft.md`, `fab-new.md`, `_cli-fab.md` and `_cli-fab-pane.md` too (C1 items
  16, 17, 3–6, 32), so G1's skill-prose edits must stay small and line-local; whichever of the two
  merges second rebases.
- **Merge mode** is `cherry-pick-ladder`: a PR is created and merged after the user's review.

## Why

The audit compared the skill docs against the binary, and three of the mismatches it found are the
binary's fault, not the docs':

1. **`fab pane open --help` prints a wrong placeholder.** The flags block reads
   `--cli start     CLI whose gig start command is spawned (required)`. The value placeholder
   should be `string`. Cobra/pflag take the first backquoted word in a flag's usage text as the
   placeholder name (`pflag.UnquoteUsage`), and the usage string is
   ``"CLI whose gig `start` command is spawned (required)"``, so `start` was lifted out as the
   placeholder. A reader of `--help` is told the flag takes a value called "start". This is the
   shll toolkit's help surface, which the constitution's Toolkit Standards article governs.

2. **`/fab-draft` runs are recorded as `/fab-new` runs.** `change.New`
   (`src/go/fab/internal/change/change.go`) hardcodes the string `"fab-new"` twice: as the driver
   of the intake stage start (line 94, which lands in `.status.yaml`
   `stage_metrics.intake.driver`) and as the logged command name (line 99, which lands in
   `.history.jsonl` as `{"event":"command","cmd":"fab-new",…}` when `--log-args` is given).
   `/fab-draft` and `/fab-proceed`'s create-new dispatch both reach `fab change new` through the
   shared `_intake` Create-Intake Procedure, so every change they create carries a history that
   says `/fab-new` created it. Anything that reads those records to learn how changes are started
   (the plan itself derives stage timings from the 536 `.status.yaml` files under `fab/changes/`,
   and `/internal-retrospect` reads history) cannot tell the three entry points apart.

3. **A deprecation window that was promised and never closed.** Kit 2.31.0 renamed the CLI-tool
   selector `--provider` → `--cli` and kept `--provider` as a hidden alias, plus a duplicate
   `provider` key in `fab pane open --json`, "for one minor release". 2.32.x shipped with both
   still present, and the help text, the CLI reference and two memory files still say "for one
   minor release". Either the surface goes, or the promise does; today the docs state something
   the release history has already made false.

If left alone: the help line keeps misleading, draft/proceed creations stay indistinguishable from
`/fab-new` in the record, and the stale "one minor release" wording survives into the S2 prose
sweep, which is told to trust the CLI references as the caller-facing contract.

These are bundled as one small change (plan size **S**) rather than three because each is a few
lines of Go with a test and a CLI-reference line, and the plan's rule 7 wants Go, tests and the
reference to land together.

## What Changes

Verify against a **source-built** binary, not the `fab` on PATH: `fab/.fab-version` pins this
repo's own `fab` to 2.32.2, so `fab … --help` in a checkout reflects the pin, not `src/`. Build
with `go build -o <scratch>/fab ./src/go/fab/cmd/fab` (run from `src/go` or with the module path
that works in this repo) and use that binary for every doc-versus-binary check.

Before touching flags or help text, check the change against the toolkit standards governing the
CLI surface and help output (Constitution § Toolkit Standards): run `shll standards`, then
`shll standards <name>` for the entries that cover CLI flags/help. If `shll` is unavailable, the
canonical source is the `sahil87/shll` repository's `docs/site/standards/` tree.

### 1. `fab pane open --help`: `--cli` placeholder

File: `src/go/fab/cmd/fab/pane_open.go`, the `addCLIFlag(…)` call (baseline line 52):

```go
addCLIFlag(cmd, &cli, &provider, "CLI whose gig `start` command is spawned (required)")
```

Reword the usage string so it contains no backquoted word, e.g.:

```go
"CLI whose gig start command is spawned (required)"
```

Current output (source-equivalent, from the pinned binary):

```
Flags:
      --cli start     CLI whose gig start command is spawned (required)
```

Required output:

```
Flags:
      --cli string    CLI whose gig start command is spawned (required)
```

Test: add a regression test in `src/go/fab/cmd/fab/` (next to `pane_open_test.go`) that renders
the `fab pane open` flag usages and asserts the `--cli` line carries the `string` placeholder and
not `start`. Asserting through `pflag.UnquoteUsage(flag)` on the `cli` flag (name must be
`string`) or through the rendered `cmd.Flags().FlagUsages()` text are both acceptable; prefer the
one that matches how neighbouring tests in that package inspect help output
(`examples_test.go`, `help_dump_test.go` walk the command tree).

The long description of the same command already mentions `` `fab pane ready` `` and
`` `fab pane deliver` `` in backticks; that is `Long` text, not a flag usage string, and is not
affected.

### 2. `fab change new`: the caller names the skill

**Go.** Add a flag to `fab change new`:

```
fab change new --slug <slug> [--change-id <4char>] [--skill <name>] [--log-args <desc>]
```

- `--skill <name>`: the skill creating the change. Default `fab-new` (an omitted or empty value
  behaves exactly as today, so `/fab-adopt`, which calls `fab change new --slug {slug}` with no
  logging flags, and any script are unaffected).
- The value feeds **both** hardcoded sites in `change.New`: the intake-stage start driver
  (`status.Start(statusFile, statusPath, fabRoot, "intake", <skill>, "", "")`, recorded as
  `stage_metrics.intake.driver`) and the logged command name
  (`log.Command(fabRoot, <skill>, folderName, logArgs)`, still only when `--log-args` is
  non-empty).
- No validation of the name beyond empty → default: `fab log command <cmd>` and
  `fab status start … [driver]` both accept a free-form string today, and this flag is the same
  value arriving by a different door.
- Replace the two `"fab-new"` literals with one named constant for the default
  (`fab/project/code-quality.md`: no magic strings).

Files: `src/go/fab/cmd/fab/change.go` (`changeNewCmd`, flag registration and the `change.New`
call) and `src/go/fab/internal/change/change.go` (`New` signature and the two call sites inside
it). `change.New` currently takes four positional strings
(`fabRoot, slug, changeID, logArgs`); adding a fifth positional string is acceptable, an options
struct is acceptable. Pick whichever keeps the eight existing `New(…)` call sites in
`change_test.go` readable.

The existing flag description `"Description for logman (optional)"` on `--log-args` names a
retired tool; reword it to say what it does (the text recorded with the command-log entry) while
the function is open.

Tests (`src/go/fab/internal/change/change_test.go`, and `change_exec_test.go` in
`src/go/fab/cmd/fab/` if it exercises `change new` end to end):

| Case | Expect |
|------|--------|
| `--skill fab-draft --log-args "x"` | `.history.jsonl` first command entry has `"cmd":"fab-draft"` and `"args":"x"`; `.status.yaml` `stage_metrics.intake.driver` is `fab-draft` |
| no `--skill`, `--log-args "x"` | `"cmd":"fab-new"`; driver `fab-new` (today's behaviour, pinned) |
| `--skill fab-draft`, no `--log-args` | no command entry logged; driver `fab-draft` |
| `--skill ""` | same as omitted |

**CLI reference.** `src/kit/skills/_cli-fab.md` § fab change, the `new` row (baseline line 98):

```
| `new` | `new --slug <slug> [--change-id <4char>] [--log-args <desc>]` | Create new change — `<slug>` must be 2-6 lowercase kebab-case words |
```

becomes a row that carries `[--skill <name>]` and says in its Purpose cell that `--skill` names
the creating skill for the intake driver and the command-log entry, default `fab-new`.

**Skill prose.** The `fab change new` call is made in exactly one place for the three
create-intake consumers: `src/kit/skills/_intake.md` Step 3 ("Run `fab change new` with
appropriate flags"). Add one bullet to that flag list:

```
- `--skill <name>` — the skill running this procedure: `fab-new`, `fab-draft`, or `fab-proceed`
  (its create-new dispatch)
```

and extend the sentence after the list so "command logging (when `--log-args` is provided)" says
the entry is logged under that skill's name.

Each call site then binds the value where it already binds `{questioning-mode}`:

- `src/kit/skills/fab-draft.md` § Steps 0–9: add that the procedure's Step 3 passes
  `--skill fab-draft`.
- `src/kit/skills/fab-new.md` § Steps 0–9: `--skill fab-new` (explicit, so the three call sites
  read the same way; the default would also produce it).
- `src/kit/skills/fab-proceed.md` § Create-Intake Dispatch step 3 (the subagent prompt): the
  dispatched subagent passes `--skill fab-proceed`. A dispatched subagent only knows what its
  prompt tells it, so this one must be stated in the prompt instruction, not left to inference.

`_intake.md`'s header says `{questioning-mode}` "is the only behavioral fork". That stays true:
the skill name changes what is recorded, not what the procedure does. Do not reword that sentence
into a second fork; if the header table is touched at all, it is to add the name each consumer
passes.

Keep these edits to one clause or one bullet each. C1 (running in parallel) moves `fab-draft.md`'s
Pre-flight/Arguments/Output into `_intake.md` and edits `fab-new.md`'s Output block; a small,
line-local G1 edit rebases cleanly either way.

`/fab-adopt` is **not** changed: it creates its change with `fab change new --slug {slug}` and so
keeps recording `fab-new` as its intake driver. That is the same class of defect, but the Brief
names only `fab-draft.md`/`_intake.md`, and `fab-adopt.md` is being edited by P2 and C1. Name it in
the PR body as a one-clause follow-up (`--skill fab-adopt`) the new flag makes possible.

### 3. `--provider` and the JSON `provider` key: decide in apply, surface in the PR

The plan leaves this decision to apply and requires the PR body to state which way it went and
why. The two options, with everything apply needs to choose:

**Surface as it stands (baseline `a6baa207` / HEAD `f33af1fb`):**

- `src/go/fab/cmd/fab/cli_flag.go` (whole file, 45 lines): `addCLIFlag` registers `--cli` plus a
  hidden `--provider` (`MarkHidden`); `resolveCLIFlag` merges them, prints
  `fab: warning: --provider is deprecated, use --cli` on stderr when the alias is used, and
  returns a usage error `--cli "a" and --provider "b" conflict — …` when both are given with
  different values. Its header comment says the alias stays "for one minor release".
- `fab pane open` is the **only** command that calls `addCLIFlag`/`resolveCLIFlag`.
- `src/go/fab/cmd/fab/pane_open.go`: the `Long` text says `--json` emits
  `{"pane","cli","server"}` "(plus a deprecated duplicate "provider" key for one minor
  release)"; `paneOpenJSON` has `Provider string \`json:"provider"\`` (baseline line 144) filled
  with the same value as `CLI`; `--cli` is required by a hand-written
  `required flag(s) "cli" not set` error because cobra's `MarkFlagRequired` would reject a script
  still passing the alias (comment at lines 56–57).
- `src/go/fab/cmd/fab/pane_open_provider_alias_test.go`: `TestPaneOpenProviderFlagAlias` pins the
  alias (same resolution error as `--cli`, the deprecation line, the neither-flag error, the
  conflict error). The file ends with an orphaned section comment
  `// --- fab config set / unset with the deprecated keys ---` with nothing under it.
- Docs that describe it: `src/kit/skills/_cli-fab-pane.md` § fab pane open (baseline line 77:
  "`--json` instead emits `{"pane","cli","provider","server"}` — `provider` is a deprecated
  duplicate of `cli` for one minor release — … `--provider <name>` remains a hidden deprecated
  alias of `--cli` …"); `docs/memory/runtime/pane-commands.md` (lines 108 and 112);
  `docs/memory/runtime/clis-and-profiles.md` (line 115).

**Evidence gathered at intake:**

- No caller in `src/kit/**` passes `--provider` or reads the JSON `provider` key.
- A grep of the sibling toolkit checkouts (`hexokit`, `gig`, `shll`, `wt`, `hop`, `idea`, `tu`)
  for `pane open … --provider` found nothing.
- The window was defined as one minor release from 2.31.0. 2.32.0 through 2.32.3 have shipped, so
  the promise is already one minor release overdue.
- The unrelated uses of the word "provider" are **not** in scope and stay: the retired config
  keys `providers` (`internal/config/retired.go`, `internal/configupgrade/*`), the
  `FAB_PROVIDERS` env prefix (`internal/gig/legacy.go`), and the migration prose in
  `docs/memory/distribution/migrations.md`. Those are `fab config upgrade` deleting old user
  data, a different surface with its own lifetime.

**Option A — remove (intake's recommended default).** Delete `cli_flag.go`; register `--cli` as a
plain `StringVar` on `fab pane open` and require it with cobra's `MarkFlagRequired("cli")` (drop
the hand-written error and the comment explaining why `MarkFlagRequired` could not be used — keep
the observable error text `required flag(s) "cli" not set`, which is cobra's own wording); drop
the `Provider` field from `paneOpenJSON` and its assignment; drop the "(plus a deprecated
duplicate …)" parenthesis from `Long`. Replace `pane_open_provider_alias_test.go` with a test that
`--provider` is now rejected as an unknown flag and that `--json` output has exactly the keys
`pane`, `cli`, `server`. Update the three doc sites to state present truth with no mention of the
alias or the duplicate key. The PR body calls this out as a breaking CLI removal (hidden flag +
JSON key) so the release notes carry it.

**Option B — keep, drop the promise.** Leave the Go behaviour alone; reword the `cli_flag.go`
header comment, the `Long` text, `_cli-fab-pane.md:77` and the two memory lines so none of them
says "for one minor release" (they say the alias/key is deprecated, with no removal date). Tests
unchanged.

Choose A unless apply finds a live consumer of either spelling that the intake greps missed (for
example in a released tool this repo does not vendor); in that case choose B and name the
consumer in the PR. Whichever option is taken, no file may still say "one minor release" about
this flag or key when the change is done.

### 4. Left alone: `pane unavailable: no interactive_command`

`src/go/fab/internal/dispatch/pane_mode.go:149` emits the descent reason
`pane unavailable: no interactive_command`. `interactive_command` is a retired config key, so the
string names something that no longer exists, but it is an output contract: `_preamble.md`
§ CLI-Adapter Dispatch lists it among the exact reason strings, tests pin it
(`internal/dispatch/dispatch_test.go`, `cmd/fab/dispatch_start_test.go`), and
`internal/setupcheck/probes.go` documents it. The plan says leave it alone unless the user asks.
The user has not asked. Do not change it, and do not reword the docs that quote it.

### 5. Docs that move with the Go (rule 7 and rule 5)

| File | Change |
|------|--------|
| `src/kit/skills/_cli-fab.md` § fab change | `new` row: `[--skill <name>]` and its meaning (section 2) |
| `src/kit/skills/_cli-fab-pane.md` § fab pane open | Provider wording per the option chosen (section 3). Nothing to change for the `--cli` placeholder: the reference never printed the flags block |
| `src/kit/skills/_intake.md`, `fab-draft.md`, `fab-new.md`, `fab-proceed.md` | Pass `--skill` (section 2) |
| `docs/specs/skills.md` | Sweep the `/fab-new`, `/fab-draft` and `/fab-proceed` sections and the `_intake` flow skeleton (the `fab change new [--change-id]` flow line near baseline line 95) for a statement of the flags passed or of who the change is recorded as; update only what the new flag makes inaccurate |
| `docs/specs/glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md` | Grep for `--provider`, `"provider"`, `log-args`, `driver: fab-new`. `architecture.md:176` shows `driver: fab-new` in a `.status.yaml` example for a `/fab-new`-created change; that stays correct |

Deployed copies under `.agents/skills/` and `.claude/skills/` are regenerated by `fab sync` and
are never edited by hand.

No migration: nothing in user data (`config.yaml`, `.status.yaml`, archive layout) is
restructured. Existing changes keep whatever driver/command name they were created with.

## Affected Memory

- `pipeline/planning-skills`: (modify) `fab change new` gains `--skill`; the two passages that say
  the command does "status integration (`start intake fab-new`; command logging via
  `--log-args`)" (§ slug/folder paragraph and § Change Initialization step 2) state that the
  driver and logged command name are the calling skill's, default `fab-new`; `/fab-draft` and
  `/fab-proceed`'s create-new dispatch are recorded under their own names
- `runtime/pane-commands`: (modify) § `fab pane open` — the `--provider` alias sentence and the
  `--json` output sentence (`provider` duplicate key, "kept for one minor release") rewritten to
  present truth for whichever option section 3 lands on
- `runtime/clis-and-profiles`: (modify) the "`--provider` is the hidden deprecated spelling of
  `--cli`" clause in the launch-composition paragraph — removed under option A, kept without a
  removal date under option B

## Impact

- **Go** (`src/go/fab`): `cmd/fab/pane_open.go`, `cmd/fab/change.go`,
  `internal/change/change.go`; under option A also `cmd/fab/cli_flag.go` (deleted) and
  `cmd/fab/pane_open_provider_alias_test.go` (replaced). Tests: `internal/change/change_test.go`,
  a new or extended pane-open help test, `cmd/fab/change_exec_test.go` if it covers `change new`.
- **Guard tests that read skill prose and must stay green**: `src/go/fab-kit/cmd/fab/` (the
  deployed-content citation guard and `clifab_doc_test.go`, which parses the "router dispatching
  workspace commands (…)" sentence in `_cli-fab.md`), `src/go/fab/cmd/fab/lifecycle_collision_test.go`,
  `config_retired_test.go` (fails if the string "fab agent" appears anywhere in `src/kit/skills`),
  and the help/example walkers (`examples_test.go`, `help_dump_test.go`) — a new flag on
  `fab change new` changes the help dump.
- **CLI surface**: one new optional flag (`fab change new --skill`), one corrected help
  placeholder, and under option A one removed hidden flag and one removed JSON key on
  `fab pane open`. The removal is the only breaking part and must be called out in the PR body.
- **Skills**: `_intake.md`, `fab-draft.md`, `fab-new.md`, `fab-proceed.md` (one clause/bullet
  each), `_cli-fab.md`, `_cli-fab-pane.md`.
- **Records**: from this change on, `.status.yaml` `stage_metrics.intake.driver` and the first
  `.history.jsonl` command entry say `fab-draft` / `fab-proceed` for changes those skills create.
  Nothing in Go reads the driver back (it is written by `status.Start` and serialized by
  `statusfile`), so no reader breaks.
- **Version skew**: this repo's own skills run against the pinned 2.32.2 binary until the user
  releases and runs `fab-kit upgrade-repo` (plan step U1 covers a later release). A deployed
  `_intake.md` only ever ships alongside the binary of the same kit version, so a skill that
  passes `--skill` is never paired with a binary that lacks the flag.
- **Test scope**: run `go test` for `./fab/cmd/fab/...`, `./fab/internal/change/...` and
  `./fab-kit/cmd/fab/...` first (under `src/go`), then widen to the full suite before finishing,
  since a flag change touches the tree-walking help tests.

## Open Questions

- None for the user. One decision is deliberately deferred to apply by the plan: remove
  `--provider` and the JSON `provider` key (option A, recommended) or keep them and drop the "one
  minor release" wording (option B). The PR body must state the choice and the reason.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the G1 Brief only; the plan's Decisions and Rules bind (source edits in `src/kit/skills/`, Go ships tests plus the owning CLI reference, no fab-kit-only path cited from `src/kit/**`) | Stated by the user's prompt and the plan's rules 5 and 7 | S:95 R:85 A:95 D:95 |
| 2 | Certain | The `--cli` help fix is a rewording of the flag usage string to contain no backquoted word, giving the `string` placeholder; a regression test pins the rendered placeholder | The Brief says "Reword"; pflag's first-backquoted-word rule is the cause and the pinned binary's `--help` shows `--cli start` | S:90 R:95 A:95 D:90 |
| 3 | Confident | The caller names the skill through a new `fab change new --skill <name>` flag, default `fab-new`, unvalidated free-form like `fab log command <cmd>` | The Brief says "let the caller name the skill" without naming a flag; `--skill` matches the `fab log command "<skill>"` vocabulary and a default keeps `/fab-adopt` and scripts unchanged. A flag name is cheap to change before release | S:60 R:75 A:75 D:65 |
| 4 | Confident | The named skill feeds both hardcoded `"fab-new"` sites in `change.New`: the intake start driver (`stage_metrics.intake.driver`) and the logged command name | The Brief's stated defect is that `/fab-draft` runs "are recorded as fab-new"; the driver is the same wrong record five lines above the log call, and nothing in Go reads it back. Fixing one and not the other would leave the two records disagreeing | S:60 R:80 A:70 D:65 |
| 5 | Confident | `_intake.md` Step 3 owns the `--skill` bullet; `fab-new.md`, `fab-draft.md` and `fab-proceed.md` each bind their own name in one clause (`fab-proceed` in its subagent prompt) | `_intake.md` is the single place the three consumers call `fab change new`; the Brief names `fab-draft.md`/`_intake.md`, and a dispatched subagent cannot infer its dispatcher's name. Edits kept line-local because C1 edits the same files in parallel | S:65 R:85 A:80 D:70 |
| 6 | Confident | `/fab-adopt` is not changed; it keeps the `fab-new` default and the PR body names `--skill fab-adopt` as a possible follow-up | "Implement only the G1 Brief"; the Brief names `fab-draft.md`/`_intake.md`, and `fab-adopt.md` is under edit by P2 and C1 | S:70 R:90 A:70 D:65 |
| 7 | Confident | The `--provider` / JSON `provider` decision is made in apply with removal (option A) as the default; option B only if apply finds a live consumer. The PR body states the choice | The plan fixes "decide in apply, surface in the PR". Intake greps found no caller in `src/kit/**` or the sibling toolkit repos, `fab pane open` is the alias's only user, and the one-minor-release window lapsed at 2.32.0 | S:70 R:60 A:60 D:55 |
| 8 | Certain | The descent reason string `pane unavailable: no interactive_command` and every doc quoting it are untouched | The Brief says leave alone unless the user asks; the user has not asked | S:95 R:90 A:95 D:95 |
| 9 | Certain | No migration ships; existing changes keep their recorded driver and command name | Nothing in user data is restructured (context.md § Migrations applies only to restructuring) | S:85 R:85 A:90 D:90 |
| 10 | Certain | Change type is `fix` | Three defects in existing behaviour; no new capability beyond the flag that corrects a wrong record | S:85 R:95 A:90 D:85 |
| 11 | Confident | Affected memory is `pipeline/planning-skills`, `runtime/pane-commands` and `runtime/clis-and-profiles`; specs are swept by grep and edited only where the change makes a sentence inaccurate | These are the only memory files a repo-wide grep finds for `--log-args`, `start intake fab-new`, `--provider` and the JSON `provider` key (excluding `log.md` and the retired-config-key prose, which is a different surface) | S:70 R:85 A:80 D:75 |
| 12 | Certain | Doc-versus-binary checks use a binary built from `src/`, not the `fab` on PATH | The plan's Current state section: `fab/.fab-version` pins the repo's own `fab` to 2.32.2 | S:90 R:95 A:95 D:95 |

12 assumptions (6 certain, 6 confident, 0 tentative, 0 unresolved).
