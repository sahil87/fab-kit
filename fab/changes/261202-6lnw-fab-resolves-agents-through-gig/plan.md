# Plan: fab resolves and starts agents through gig

**Change**: 261202-6lnw-fab-resolves-agents-through-gig
**Intake**: `intake.md`

## Requirements

### Runtime: gig client

#### R1: One gig client, CLI + JSON only
fab SHALL call gig only through a single internal package (`src/go/fab/internal/gig`), invoking the `gig` binary found on `PATH` and parsing its `--json` envelope (`{schema, result, sources, warnings}` / `{schema, error}`). It MUST NOT link gig code or read `~/.config/gig/`. `Who(dir, role, overrides)` runs `gig who <role> [--preset P] [--cli C] [--model M] [--effort E] --json` with `cmd.Dir = dir`. An override is forwarded only when its flag was supplied (an explicitly empty value is forwarded as `--model=`). `CLIShow(dir, name)` runs `gig clis show <name> --json`. A non-zero gig exit SHALL become a fab error carrying gig's `error.message` (falling back to stderr text). A `schema` other than `1`, or unparseable stdout, SHALL be an error naming the gig version problem. gig's stderr warnings and `warnings[]` SHALL be passed through to fab's stderr.

- **GIVEN** a fake `gig` on `PATH` that exits 1 with `{"schema":1,"error":{"code":"operational","message":"unknown CLI \"nope\" (known: agy, claude, codex, kimi)"}}`
- **WHEN** `fab agent review --cli nope -o yaml` runs
- **THEN** fab exits non-zero and its stderr contains `unknown CLI "nope"`

- **GIVEN** a fake gig that prints `warning: role "x" is not registered; resolving it as a worker` on stderr
- **WHEN** fab resolves role `x`
- **THEN** that warning appears on fab's stderr

#### R2: gig missing → Claude fallback, one notice
When `gig` is not on `PATH`, every role SHALL resolve to a built-in fallback answer: `cli: claude`, empty model and effort, `start: [claude, --permission-mode, bypassPermissions, -n, <basename of dir>]`, `run: [claude, -p, --permission-mode, bypassPermissions]`, `prompt: stdin`, `can: {run: true, native: true, resume: false}`, `skill_prefix: "/"`, `preset: ""`. Exactly one notice per process SHALL be printed on stderr: `fab: gig is not installed; every agent role falls back to Claude Code with its default model (install gig to choose agents per role)`.

- **GIVEN** `PATH` without `gig`
- **WHEN** one fab process resolves two roles (e.g. a dispatch that resolves twice, or a test calling the resolver twice in-process)
- **THEN** both resolve to the fallback and the notice appears exactly once

### Runtime: roles

#### R3: Stage → gig role map and one-release aliases
The fixed stage→role map SHALL be `intake→session`, `apply→worker`, `review-pr→worker`, `review→review`, `hydrate→worker`, `ship→quick`. Selectors SHALL resolve role-alias first, then stage, then pass through as a gig role name. The aliases SHALL be `default→session`, `operator→session`, `doing→worker`, `fast→quick`, `hydrate→worker`. `review`, `session`, `worker` and `quick` pass through unchanged. A bare `fab agent` (no selector) SHALL resolve `session`. Unknown names pass through to gig, which warns and resolves them as a worker. The `-o yaml` `role:` key SHALL report the gig role, and `selector:` what was typed.

- **GIVEN** a recording fake gig
- **WHEN** `fab agent <x> -o yaml` runs for each of `intake apply review-pr review hydrate ship default operator doing fast`
- **THEN** gig was asked for `session worker worker review worker quick session session worker quick` respectively

### Runtime: fab agent

#### R4: `fab agent` exec and headless exec delegate to gig
`fab agent [selector] [flags] [-- args]` with no print sink SHALL `syscall.Exec` (via the existing `execAgent` seam) `gig start <role> [--preset P] [--cli C] [--model M] [--effort E] [-- args…]`, with cwd = `--repo` if given. With `--headless` and no print sink, it SHALL exec `gig run <role> …` with stdin inherited (previously a usage error). When gig is missing, it SHALL exec the fallback `start` / `run` argv directly, with passthrough args appended, after the one notice.

- **GIVEN** a stubbed `execAgent` and a fake gig on `PATH`
- **WHEN** `fab agent worker --model m1 -- --foo` runs
- **THEN** the exec'd argv is the gig binary path + `start worker --model m1 -- --foo`

- **GIVEN** the same stub
- **WHEN** `fab agent ship --headless` runs
- **THEN** the exec'd argv is `gig run quick`

#### R5: Print sinks built from gig's answer
`--print` SHALL print the shell-quoted `result.command.start` (or `run` with `--headless`) on one line. `result.env` is rendered as `NAME="$REF"` prefixes, and passthrough args are appended shell-quoted. `-o yaml` SHALL keep fab 2.31.1's key set and order (`selector, kind, role, cli, provider, model, effort, command, model_alias, template, fill_mode, source{cli,provider,model,effort}, preset?, dispatch?{rung,command,reason?}, skill_prefix`) with these values:
- `cli`/`provider`, `model`, `effort` come from gig.
- `command` is the print line.
- `model_alias` follows the existing `HasNativeModel`/`ModelAlias` rule.
- `template` is the unsubstituted argv from `gig clis show <cli> --json` (`start` or `run`), shell-joined, or empty if that call fails.
- `fill_mode: template`.
- `source.<field>` is the first `sources[]` layer whose `set` names that field (`cli`, `model`, `effort`), and is empty when none does.
- `preset` is `result.preset` (omitempty).
- `dispatch` comes from the unchanged `dispatch.mode` ladder (R7).
- `skill_prefix` is last.

`-t/--template` SHALL print the `clis show` template line. The `--model`/`--effort` + `--template` rejection and the one-sink rules stay.

- **GIVEN** a canned envelope for `session` (claude, opus, high)
- **WHEN** `fab agent -o yaml` runs
- **THEN** the document's top-level keys appear in exactly the 2.31.1 order, `command` is the quoted gig `start` argv, and `skill_prefix` is `/`

#### R6: Flags with changed meaning
- `--cli C` with no selector SHALL resolve as `gig who session --cli C`.
- `--preset P` SHALL be forwarded verbatim to gig (`none` is no longer special). The existing `--preset` + bare `--cli` usage error is dropped, since the bare form now resolves a role.
- `--workers <cli>` SHALL be accepted as a no-op that prints a notice that it has no effect and that `gig preset` replaces it. It no longer sets `FAB_AGENT_WORKERS`.
- `--repo PATH` SHALL set the cwd of every gig call and of the exec.

- **GIVEN** a recording fake gig
- **WHEN** `fab agent --cli codex -o yaml` runs
- **THEN** gig was asked `who session --cli codex --json`

### Runtime: dispatch

#### R7: Dispatch ladder inputs and launch commands come from gig
`fab dispatch start|restart|open` (via `runDispatchLaunch`) and the `-o yaml` / `fab resolve-agent` `dispatch` projection SHALL obtain one gig answer per launch for `role(stage)`, with cwd = repo root. They SHALL feed the unchanged `dispatch.SelectMode` ladder with:
- pane-capable = `len(command.start) > 0`
- headless-capable = `can.run`
- native = `dispatch.NativeAvailabilityFor(can.native, agent.HasNativeModel(model))`

The pane command SHALL be the shell-quoted `start` argv with env prefixes, wrapped exactly as today. The headless command SHALL be the shell-quoted `run` argv with env prefixes plus prompt delivery by `prompt` mode:
- `stdin`: nothing added; the existing wrapper redirects the prompt file into stdin.
- `argument`: append `"$(cat)"`.
- `flag:<n>`: append `<n> "$(cat)"`.

The native rung stays refused by `fab dispatch start` as today. `dispatch.*` config is untouched. Capability errors (`noDispatchCapabilityError`, `missingCommandError`) SHALL stop naming `clis.<cli>.…` config keys and instead point at the gig CLI definition (e.g. `gig clis show <cli>`).

- **GIVEN** a fake gig whose `worker` answer is codex with `can.native: false`, `can.run: true`, `prompt: stdin`
- **WHEN** `fab dispatch start <change> apply` runs under `dispatch.mode: headless`
- **THEN** the recorded `spawn_cmd` is the quoted codex `run` argv and the worker reads the prompt from stdin

- **GIVEN** a fake gig whose `review` answer is claude/opus/high with `can.native: true`
- **WHEN** `fab agent review -o yaml` runs under `dispatch.mode: native`
- **THEN** there is no `dispatch:` key and `model_alias: opus`, `effort: high`

- **GIVEN** a definition with `prompt: flag:-p`
- **WHEN** headless dispatch composes the command
- **THEN** it ends with `-p "$(cat)"`

#### R8: `fab resolve-agent` and `fab pane open --cli` through gig
`fab resolve-agent <stage|role>` SHALL compose its frozen line protocol (`model=`, `effort=`, `provider=`, `dispatch=`) from the same gig-backed resolution, and `--alias` is unchanged. `fab pane open --cli C [role]` SHALL resolve via `gig who <role> --cli C --json` and launch the quoted `start` argv.

- **GIVEN** a canned `worker` answer
- **WHEN** `fab resolve-agent apply` runs
- **THEN** `model=`/`effort=`/`provider=` echo the envelope's values

### Runtime: batch

#### R9: `fab batch new|switch` worker sessions through gig
`defaultRoleSpawnCommand` SHALL resolve `session` via gig with cwd = the target worktree, and compose the quoted `start` argv with env prefixes. The existing tmux wrap and the `; exec $SHELL` fallback stay. The returned CLI is `result.cli`, or `claude` when falling back.

- **GIVEN** a recording fake gig
- **WHEN** `fab batch new` spawns a worker for a worktree at `<wt>`
- **THEN** gig was called with cwd `<wt>` and role `session`

### Runtime: presets and models

#### R10: `fab agent presets` / `fab agent models` delegate
`fab agent presets [--json]` SHALL print `fab: agent presets now live in gig — use \`gig preset ls\`` on stderr, then run `gig preset ls [--json]` with stdout, stderr and the exit code passed through. `fab agent models [cli] [--json]` SHALL do the same with `fab: model discovery now lives in gig — use \`gig models\`` and `gig models [cli] [--json]`. `--repo` sets the cwd. When gig is missing, both SHALL say gig is not installed and exit non-zero.

- **GIVEN** a fake gig that prints `{"schema":1,"result":[]}` for `preset ls --json`
- **WHEN** `fab agent presets --json` runs
- **THEN** stdout is exactly gig's output, stderr carries the pointer notice, and the exit code is gig's

### Configuration: old agent keys

#### R11: Old agent keys are ignored with one notice
No resolution or launch path SHALL read `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset`, `agent_presets`, `clis`, or the `FAB_AGENT_*` environment variables (incl. `FAB_AGENT_PRESET`), and `FAB_AGENT_PRESET` is NOT forwarded to gig. When any of them is present in the project config, the system config (`~/.fab-kit/config.yaml`) or the environment, fab SHALL print once per process on stderr: `fab: agent.*, agent_presets and clis in <where> are ignored — gig now chooses agents; use \`gig preset\` to set them`, where `<where>` names the source(s). It is not an error. `fab config` parsing, registry, `explain` and the reference fence are unchanged (F2).

- **GIVEN** a project config with `agent: {workers: codex}` and `FAB_AGENT_PRESET=codex-review` in env, and a fake gig answering claude
- **WHEN** `fab agent apply -o yaml` runs
- **THEN** `cli: claude` (gig's answer), gig received no `--preset`, the notice appears once, and the exit is 0

#### R12: Doctor dispatch probe via gig
`setupcheck.ProbeDispatchMode` SHALL resolve the `worker` role via gig (fallback when missing) to feed its ladder probe. `configuredCLIRoles` SHALL stop deriving from the old keys: CLIs referenced by gig roles are reported from gig answers, or the check is narrowed to what gig resolves. `internal/configref` (`fab config explain`) is left for F2.

- **GIVEN** a fake gig whose `worker` CLI has `can.run: false` and an empty `start`
- **WHEN** the dispatch probe runs
- **THEN** it reports no reachable rung (Fail), as it did for the old empty-commands case

### Process: tests first and docs

#### R13: Tests committed first
The failing tests for R1–R12 SHALL be committed before any implementation, in their own commit whose message starts with `test:` (plan Rule 5). Implementation follows in later commits. Tests use a fake `gig` script on a temporary `PATH` that records argv, cwd and stdin and returns canned envelopes. `$HOME` points at a temp dir, and no test touches the real `~/.config/gig/` or `~/.fab-kit/` (plan Rule 6).

- **GIVEN** the branch history
- **WHEN** reviewing commits
- **THEN** a `test:` commit containing the new or retargeted tests precedes every implementation commit

#### R14: Docs move with the code
- `src/kit/skills/_cli-fab.md` (§ fab agent, § fab resolve-agent), `_cli-agents.md`, and `_cli-fab-pane.md` (dispatch capability errors) SHALL describe gig-backed resolution, the aliases, `--headless` exec, the notices and the delegations. They MUST NOT cite fab-kit-only paths (Constitution V).
- `fab-continue.md` / `fab-proceed.md` / `_pipeline.md` / `_preamble.md` references to fab's old role names or old config overrides (`agent.workers`, `agent.profiles`) SHALL be updated to gig vocabulary (`gig preset`).
- `docs/site/skill.md`, `README.md` and the help-dump expectations SHALL match the new surface.
- `docs/specs/*` is NOT edited (F2; Constitution VI).

- **GIVEN** the changed command surface
- **WHEN** `go test ./...` runs in `src/go/fab`
- **THEN** help-dump and kit-path guard tests pass

### Non-Goals

- Deleting the old config keys, their registry rows, the reference fence entries, `internal/agent`'s resolver, `defaults.yaml`'s `clis`/`agent_presets` blocks, the aliases or `-o yaml` belongs to **F2**.
- Any migration of user config: the plan's Decision is "Migration: None" for F1.
- Rewriting `docs/specs/stage-models.md`, `config.md` or `harness-adapters.md`, which is F2's and human-curated.
- Changing `dispatch.*` behavior, the dispatch state layout, or pane readiness and delivery.
- Running agents through the user's interactive shell inside gig (gig's G3 decision). fab keeps its own `$SHELL -i -c` wrap for panes.

### Design Decisions

#### fab composes gig's argv for pane/headless/batch launches
**Decision**: Resolve once with `gig who --json` and shell-quote `command.start`/`run` (env-prefixed, prompt delivered per `prompt` mode) inside fab's existing launch wraps.
**Why**: One resolution per launch feeds both the dispatch ladder and the command, and the Brief says "launches the returned command".
**Rejected**: Running `gig start`/`gig run` as the worker command, which resolves twice and can disagree with the ladder's decision.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

#### `fab agent` exec delegates to `gig start` / `gig run`
**Decision**: The interactive exec path replaces fab's process with `gig start <role>`, and `--headless` exec uses `gig run <role>`.
**Why**: The Brief names it. Starting an agent by hand gets exactly gig's behavior (env refs, process replacement) in that place.
**Rejected**: Exec'ing a fab-composed `sh -c` string, which duplicates gig's start semantics.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

#### `operator` aliased to `session` for one release
**Decision**: Add `operator→session` alongside the Brief's four aliases.
**Why**: hexokit resolves its operator via `fab agent operator -o yaml` until H1. The session depth matches today's semantics and H1's mapping.
**Rejected**: Passing `operator` through to gig, where it would resolve as a worker with a warning.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

## Tasks

### Phase 1: Tests first (one `test:` commit, before any implementation)

- [x] T001 Add a fake-gig test helper in `src/go/fab/cmd/fab/testhelpers_test.go` (and a mirrored helper in `src/go/fab/internal/gig/` tests). The helper writes an executable `gig` script into a temp dir and prepends it to `PATH` via `t.Setenv`. The script records argv, cwd and stdin per call to a log file and prints a canned envelope chosen by the role or subcommand (a small `case` on argv). It also provides a "gig missing" helper (PATH without gig) and sets `HOME` to a temp dir <!-- R13 -->
- [x] T002 [P] Write failing unit tests for the new `src/go/fab/internal/gig` package (`gig_test.go`): envelope parse; `Who` argv/flag forwarding incl. explicit-empty `--model=`; cwd; exit-1 error carrying `error.message`; schema≠1 error; warnings passthrough; `CLIShow`; fallback answer when missing; the once-only missing notice; prompt-mode command composition (stdin/argument/flag:); env prefix rendering; argv shell-quoting <!-- R1 R2 R7 -->
- [x] T003 [P] Write failing tests in `src/go/fab/internal/agent` for the new stage→gig-role map and the alias table (`default/operator→session`, `doing/hydrate→worker`, `fast→quick`; stages per R3). Retarget `stagemodels_doc_test.go` to guard the Go map only (the spec table is F2's) <!-- R3 -->
- [x] T004 [P] Write failing `cmd/fab` tests for `fab agent`, each with a fake gig:
  - exec → `gig start <role>` argv (stub `execAgent`), `--headless` exec → `gig run`, and the gig-missing fallback argv + one notice;
  - `--print`, `-o yaml` key order (2.31.1 order golden) and values from the envelope, `-t` via `clis show`;
  - bare `--cli` → `who session --cli`, `--preset` forwarded, `--workers` no-op notice, `--repo` cwd;
  - alias and stage role mapping;
  - gig exit 1 → fab error with gig's message;
  - old keys + `FAB_AGENT_PRESET` ignored with one notice.

  Retarget or replace the existing old-key tests in `agent_test.go`, `agent_surface_test.go`, `agent_passthrough_test.go`, `launcher_prompt_test.go` and `resolve_agent_test.go` that assert config-driven resolution <!-- R3 R4 R5 R6 R11 -->
- [x] T005 [P] Write failing `cmd/fab` tests for `fab dispatch start` (`dispatch_start_test.go` and the restart/open tests that go through `runDispatchLaunch`). Cover the mapped role per stage; the headless `spawn_cmd` = quoted `run` argv per prompt mode; the pane command = quoted `start`; the ladder fed from `can.native`/`can.run`/`start`; reworded capability errors; and native `-o yaml` carrying `model_alias`/`effort` with no `dispatch:` <!-- R7 -->
- [x] T006 [P] Write failing tests for `fab resolve-agent` lines from gig, `fab pane open --cli` via gig (`pane_open_test.go`), `fab batch new/switch` session resolution with cwd = worktree (`batch_new_test.go`, `batch_switch_test.go`), `fab agent presets|models` delegation (`agent_presets_test.go`, `agent_models_test.go`: notice, stdout/exit passthrough, gig-missing error), and the setupcheck dispatch probe via gig (`internal/setupcheck` tests) <!-- R8 R9 R10 R12 -->
- [x] T007 Run `go test ./...` in `src/go/fab` and confirm the new tests fail for the right reasons: compile failures in the not-yet-existing `internal/gig` package are acceptable, and should be kept minimal by stubbing exported symbols only if unavoidable. Then commit ONLY the test files with a message starting `test:` (e.g. `test: fab resolves and starts agents through gig (F1)`) <!-- R13 -->

### Phase 2: Core implementation

- [x] T008 Create `src/go/fab/internal/gig/gig.go`. It holds the envelope types (`Answer{Role, Registered, Preset, CLI, Model, Effort, Command{Start, Run []string; Prompt string}, Env map[string]string, Can{Run bool; Effort []string; Resume, Native bool}, SkillPrefix}`, `Source{Layer, Name, Detail, Path, Set map[string]string}`), `Who`, `CLIShow`, `Passthrough(dir, args, stdin, stdout, stderr) (exitCode, error)` for delegation, `Missing()` / the fallback answer with a `sync.Once` notice, and the error mapping. Use `exec.LookPath("gig")` with a package-level seam for tests <!-- R1 R2 -->
- [x] T009 Add command-composition helpers in `internal/gig` (or `internal/spawn` if it fits better): `ShellJoin(argv)` (each element through `shellquote.Single` when it needs quoting), `EnvPrefix(env)` → `NAME="$REF" …`, `StartLine(a, passthrough)`, and `RunLine(a)` with the prompt-mode suffix (`stdin`: none; `argument`: ` "$(cat)"`; `flag:<n>`: ` <n> "$(cat)"`) <!-- R5 R7 -->
- [x] T010 Replace the stage→role map in `src/go/fab/internal/agent/agent.go` with the gig role map and add the alias table plus a `GigRoleFor(selector string) (role, kind string)` helper (alias → stage → passthrough, empty → `session`). Keep the old resolver functions compiling for unconverted F2-owned callers (`configref`) <!-- R3 -->
- [x] T011 Rewrite `composeAgentResolution` (`src/go/fab/cmd/fab/resolution.go`) to build `agent.Resolution` from a gig `Answer`: the source mapping from `sources[]`, `template` via `CLIShow`, `fill_mode: template`, `model_alias` rule, and the `dispatch` projection from the ladder with gig capability inputs. Remove its dependency on `config.Config` for resolution (it still needs `dispatch.mode` from config) <!-- R5 R7 -->
- [x] T012 Rewrite `cmd/fab/agent.go`. Exec goes to `gig start`/`gig run` (fallback argv when missing); `--headless` exec is now allowed; print/yaml/template come from the new composer; bare `--cli` → session; `--preset` is forwarded; `--workers` becomes a no-op notice (update `workers.go`); `--repo` → cwd. Update the `Use`/`Short`/flag help text <!-- R4 R5 R6 -->
- [x] T013 Convert `cmd/fab/dispatch_start.go` `runDispatchLaunch`, `validatePane`, `modeCommand` and `missingCommandError`, plus `resolve_agent.go`'s `noDispatchCapabilityError`, to gig answers and reworded errors. The pane command is the quoted `start` + env inside the existing wrap, and headless is the `RunLine` <!-- R7 -->
- [x] T014 [P] Convert `cmd/fab/resolve_agent.go` (line protocol from the gig-backed resolution) and `cmd/fab/pane_open.go` (`--cli` via `gig who <role> --cli`) <!-- R8 -->
- [x] T015 [P] Convert `cmd/fab/batch.go` `defaultRoleSpawnCommand` (and its callers in `batch_new.go`/`batch_switch.go` to pass the worktree dir) to `gig who session` with cwd = worktree <!-- R9 -->
- [x] T016 [P] Convert `cmd/fab/agent_presets.go` and `cmd/fab/agent_models.go` to the notice + `gig preset ls` / `gig models` passthrough (`--repo` as cwd; the gig-missing error). Update their `Short`/`Long` <!-- R10 -->

### Phase 3: Integration & edge cases

- [x] T017 Implement the old-keys notice. Detect `agent`, `agent_presets` or `clis` in the raw project and system config layers (reuse `config.LoadLayers`/`LoadLayersNoProject`) and any `FAB_AGENT_*` env var, then print the once-per-process notice from every resolution entry point. Make sure no resolution path reads those values (grep `agent.ResolveRole`, `agent.Resolve(`, `ResolveCLI` callers outside `configref`) <!-- R11 --> <!-- rework: FAB_AGENT prefix also matches FAB_AGENTS — match FAB_AGENT_ + test -->
- [x] T018 Convert `internal/setupcheck` (`ProbeDispatchMode`, `configuredCLIRoles`) and `internal/spawn.Command` (retire or reroute any launch-path use) to gig <!-- R12 --> <!-- rework: ProbeCLIs roster misses gig-only CLIs; drop leftover adapter in probes.go -->
- [x] T019 Run `go test ./...` and `go vet ./...` in `src/go/fab` (and `src/go/fab-kit` if touched) until green. Commit the implementation (message `feat: …`), separate from the `test:` commit <!-- R1 R2 R3 R4 R5 R6 R7 R8 R9 R10 R11 R12 --> <!-- rework: remove unused exitCodeError.ExitCode / identity workingDir; clis show only for -o yaml/-t; env-value validation; leading = quoting; re-run tests -->

### Phase 4: Docs

- [x] T020 Update `src/kit/skills/_cli-fab.md` § fab agent / § fab resolve-agent / the `fab agent presets|models` rows, `_cli-agents.md` (spawn recipes, model discovery → `gig models`, pins → `gig preset`), `_cli-fab-pane.md` (dispatch capability error text), and any `_preamble.md` / `_pipeline.md` / `fab-continue.md` / `fab-proceed.md` / `fab-fff.md` / `fab-ff.md` text that names the old config overrides (`agent.workers`, `agent.profiles.<role>.cli`, `clis.<p>`) or old role names as the way to move a stage. Sweep the whole sibling class with grep. No fab-kit-only paths <!-- R14 --> <!-- rework: stale _cli-fab.md claims at ~465/482/688/692/695; garbled fab-setup.md:130 delegation note -->
- [x] T021 Update `docs/site/skill.md`, `README.md` mentions, and the help-dump expectations (`cmd/fab/help_dump_test.go` / fixtures) to the new surface. Re-run `go test ./...`. Commit as `docs: …` <!-- R14 -->

## Execution Order

- T001 blocks T002–T006. T007 must land (commit) before any Phase 2 task.
- T008–T009 block T011–T018. T010 blocks T011–T015.
- T020–T021 after T019.

## Acceptance

### Functional Completeness

- [x] A-001 R1: `internal/gig` is the only code that executes `gig`. It forwards supplied overrides, sets cwd, maps exit-1 to an error with gig's message, rejects schema≠1, and passes warnings through
- [x] A-002 R2: With gig missing, every role resolves to the Claude fallback (no model/effort flags) and the notice prints exactly once per process
- [x] A-003 R3: The stages map to `session/worker/worker/review/worker/quick` and the five aliases map as specified. Bare `fab agent` resolves `session`
- [x] A-004 R4: `fab agent` execs `gig start <role> …` and `fab agent --headless` execs `gig run <role> …`, with flags and `-- args` forwarded
- [x] A-005 R5: `-o yaml` keeps the 2.31.1 key set and order with gig-sourced values. `--print` and `-t` work from gig's answer and `clis show`
- [x] A-006 R6: Bare `--cli` resolves `session`, `--preset` is forwarded, `--workers` is a no-op with a notice, and `--repo` sets the cwd
- [x] A-007 R7: Dispatch launches the quoted gig `start` (pane) or `run` + prompt-mode suffix (headless). The ladder inputs come from `start`/`can.run`/`can.native`. `dispatch.*` is unchanged
- [x] A-008 R8: `fab resolve-agent` lines and `fab pane open --cli` resolve through gig
- [x] A-009 R9: `fab batch` worker sessions resolve `session` via gig with cwd = worktree
- [x] A-010 R10: `fab agent presets|models` print the pointer notice and pass gig's stdout and exit code through, and error when gig is missing
- [x] A-011 R11: Old agent keys and `FAB_AGENT_*` env never influence resolution. One notice, exit 0
- [x] A-012 R12: The doctor dispatch probe resolves `worker` via gig

### Behavioral Correctness

- [x] A-013 R7: A CLI with `can.native: false` takes the pane or headless rung, and with `can.native: true` plus an aliasable model, `-o yaml` has no `dispatch:` key
- [x] A-014 R4: `fab agent --headless` without a print sink no longer errors. It execs `gig run`

### Scenario Coverage

- [x] A-015 R13: A `test:` commit containing the new/retargeted tests precedes the implementation commit(s) on the branch
- [x] A-016 R13: Every Brief "Behavior to test" item has a test (stage→role launch, native arm, yaml shape, gig missing + one notice, old keys + one notice, gig exit 1)

### Edge Cases & Error Handling

- [x] A-017 R1: A gig answer with an empty `{effort}` already dropped (gig's job) composes without stray flags, and argv elements with spaces or `$` are quoted safely
- [x] A-018 R7: `prompt: argument` and `prompt: flag:-p` headless commands deliver the prompt file's contents as one argument
- [x] A-019 R10: `fab agent models` with gig missing exits non-zero with an install hint and no panic

### Code Quality

- [x] A-020 Pattern consistency: New code follows the naming and structural patterns of the surrounding `cmd/fab` and `internal/*` code (cobra RunE shape, the `execAgent` seam, `shellquote`)
- [x] A-021 No unnecessary duplication: Shell quoting reuses `internal/shellquote`, and the ladder reuses `dispatch.SelectMode`/`NativeAvailabilityFor`
- [x] A-022 Readability: No god functions. `runDispatchLaunch` and `resolveAgentInvocation` stay decomposed
- [x] A-023 No magic strings: Role names, alias table, notice texts and gig subcommand names are named constants
- [x] A-024 CLI ⇒ docs + tests: `_cli-fab.md`/`_cli-fab-pane.md` describe the changed `fab agent` / dispatch surface, and the tests cover it
- [x] A-025 Canonical source only: Kit edits are under `src/kit/skills/`, never `.agents/` or `.claude/`
- [x] A-026 Deployed content cites no fab-kit-only paths (the Go guard passes)

## Notes

- **F2 note**: `src/go/fab/cmd/fab/pane_process.go` `agentBinaryNames` still derives agent binaries from the legacy CLI table (`agent.CLINames`/`ResolveCLI`); it goes with the legacy resolver in F2.

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/go/fab/internal/agentmodels/` (whole package) — `fab agent models` now delegates to `gig models`; no non-test importer remains
- `src/go/fab/internal/spawn/spawn.go` `Command` / `DefaultSpawnCommand` — zero non-test callers (marked deprecated in this change)
- `src/go/fab/internal/spawn/spawn.go` `WithProfile` — zero non-test callers; gig substitutes placeholders now (only doc comments in `internal/agent` and `internal/config` still name it)
- `src/go/fab/internal/agent/agent.go` `Resolve`, `RoleForName`, `IsRoleName`, `RoleForStage` — no caller left outside tests; the remaining resolver (`ResolveRole`, `ResolveCLI`, `CLINames`) is reached only from `configref`, `config_validate`, `pane_process.go` and the doctor roster, all F2-owned
- `src/go/fab/cmd/fab/resolution.go` `appendPassthrough` — duplicates the passthrough-quoting loop in `internal/gig/compose.go` `line`; only `-t` uses it

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | The fake gig is a POSIX `sh` script on a temp `PATH` with a `case` on argv. Tests set `HOME` to a temp dir | Plan Rule 6 + the Brief's "fake gig on PATH that records its arguments"; matches existing exec-based test helpers | S:80 R:85 A:80 D:75 |
| 2 | Confident | The `test:` commit may contain tests that fail to compile against the not-yet-existing `internal/gig`. "Failing" includes compile failure | Rule 5 requires tests before code. Go cannot run tests for symbols that do not exist yet | S:65 R:85 A:70 D:65 |
| 3 | Confident | `--preset` + bare `--cli` is no longer a usage error | The bare form now resolves `session`, so a preset applies | S:70 R:85 A:75 D:70 |
| 4 | Confident | `source.<field>` = the first `sources[]` layer whose `set` contains the field. `source.provider` duplicates `source.cli` | gig's sources are ordered by precedence, and the first setter wins | S:70 R:85 A:80 D:70 |
| 5 | Confident | `internal/agent`'s old resolver stays compiled for `configref` (F2 deletes it). Only launch and resolve paths move | Intake Q4: `fab config explain` waits for F2 | S:80 R:85 A:80 D:80 |
| 6 | Tentative | `configuredCLIRoles` reports the CLIs gig resolves for the four shipped roles, not old-key roles | The doctor should describe what will actually launch, and old keys are ignored | S:50 R:85 A:60 D:55 |
| 7 | Confident | The fake gig and PATH scrubbing live in one shared package, `internal/gig/gigtest` (imported by `cmd/fab`, `internal/gig` and `internal/setupcheck` tests), instead of mirrored helpers in each package | One helper, no duplicated script (A-021); the plan's "mirrored helper" intent (every package that can reach gig is isolated) is kept via each package's `TestMain` | S:70 R:90 A:80 D:70 |
| 8 | Confident | Every test package that can reach gig runs under `gigtest.Main`, which replaces each PATH dir holding a `gig` with a symlink shadow; tests start with gig absent and opt in with `gigtest.Install` | Rule 2 (no test may call the real gig, which is installed on this machine) | S:75 R:90 A:80 D:70 |
| 9 | Confident | The legacy resolver stays compiled for F2: `agent.stageRoles`/`Resolve`/`ResolveRole`/`RoleForStage`, `spawn.Command` (marked deprecated), `internal/agentmodels`, the config preset loader. The stage-models doc drift guard keeps covering the legacy tables the unchanged spec still describes; the new gig stage→role map has its own Go-only guard (`gigroles_test.go`) | Intake Q4/Assumption 24: the spec text is F2's; deleting dead code is F2's | S:70 R:85 A:75 D:65 |
| 10 | Confident | Delegated `fab agent presets|models` carry gig's exit code through a typed `exitCodeError`, which `run()` maps to the process exit code without printing another line | gig already printed its own stderr; a plain `ERROR:` line would duplicate it, and `os.Exit` inside the handler cannot be tested in-process | S:70 R:85 A:80 D:70 |
| 11 | Confident | Passthrough arguments stay single-quoted one token each in every print sink (`'-p' 'two words'`), including for `fab agent` exec when gig is missing | That is the existing, documented passthrough contract; only gig's own argv uses quote-when-needed | S:75 R:85 A:80 D:75 |
| 12 | Confident | `-t` and `-o yaml`'s `template` shell-join keeps `{model}`-style placeholders unquoted (`TemplateLine`); an unfetchable definition leaves `template` empty for yaml and is an error for `-t`; with gig missing the fallback argv is its own template | The old template output was unquoted (`oracle tui -m {model}`); quoting every placeholder would read badly and is never executed | S:65 R:90 A:75 D:65 |
| 13 | Confident | `fab batch` resolves `session` per worktree after `wt create`, with cwd = that worktree; a path that is not a directory (a stubbed `wt` in tests) resolves from the current directory. A gig failure is reported per item like a tmux failure | R9 requires cwd = the worktree; `wt` guarantees it exists in real use | S:70 R:85 A:75 D:65 |
| 14 | Confident | The legacy-key notice reads the project and system config files' raw top-level keys (no preset machinery) and treats any `FAB_AGENT*`, `FAB_CLIS*` or `FAB_PROVIDERS*` variable as the environment source | Detection must not depend on, or be perturbed by, the loader that F2 deletes; a raw read is silent | S:70 R:85 A:75 D:65 |
| 15 | Confident | A bare `fab agent` reports `selector: session` (the gig role it asked for) and a bare `--cli` reports an empty selector with `kind: cli`, `role: session` | "selector: what was typed", the bare form types nothing; old bare-cli output also had an empty selector | S:65 R:85 A:75 D:65 |
| 16 | Confident | gig's `warnings[]` print as `warning: …` only when its stderr did not already carry the text | gig prints each warning on stderr itself, so passing both through would duplicate it | S:70 R:90 A:80 D:70 |
| 17 | Tentative | The `fab setup` wizard and `fab config set agent.*` still write the retired keys (F2 owns them); `fab config` loading still emits its "unknown agent preset" warning for a stale `FAB_AGENT_PRESET` | The plan scopes the config schema, registry and loader to F2 (Non-Goals) | S:55 R:80 A:60 D:55 |
| 18 | Tentative | `fab pane open --role` keeps its default `default` (an alias of `session`) and runs gig in the pane's directory (`-c`, else cwd) | Keeps the flag surface; the pane's directory is where the agent runs, so gig's `{dir}` should name it | S:60 R:85 A:70 D:60 |
| 19 | Confident | The doctor roster adds a CLI only gig defines (from the answer's `start`/`run`/`can`) and keeps fab's legacy table for the rest; the Info finding says "inert until a gig role resolves to it" | Review rework: a gig-only CLI a role resolves to must have its missing binary flagged; the legacy table itself is F2's | S:75 R:85 A:80 D:70 |
| 20 | Confident | `gig clis show` runs only when the template is needed (`-o yaml`, `-t`); `--print`, `resolve-agent` and dispatch spawn one gig process | Review rework (nice-to-have 7) | S:80 R:90 A:85 D:80 |
| 21 | Confident | gig env values must be `$NAME` references and names shell identifiers: `Who` refuses an answer that breaks that; `EnvPrefix` single-quotes (never expands) a non-reference as defense in depth | Review rework (8): a non-reference would be expanded by a shell | S:70 R:90 A:80 D:70 |
| 22 | Confident | With gig missing, supplied `--cli/--model/--effort/--preset` print one "ignoring …" line per process | Review rework (10): silent drops hide a misconfiguration | S:75 R:90 A:80 D:75 |
| 23 | Confident | The legacy env prefix is `FAB_AGENT_` (not `FAB_AGENT`), so the unrelated `FAB_AGENTS` stays silent | Review rework (3) | S:85 R:90 A:85 D:85 |

23 assumptions (0 certain, 20 confident, 3 tentative).
