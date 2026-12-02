---
type: memory
description: "How fab picks and starts agents — gig answers which CLI, model and effort play a role (session/worker/review/quick); the fixed stage→role map and one-release aliases, Claude fallback when gig is absent, `fab agent` exec/print/template/yaml, `resolve-agent` lines, dispatch-mode descent fed by gig capabilities, presets/models delegation, ignored legacy agent keys, and the inert legacy resolver pending removal."
---
# CLIs & Agent Profiles

**Domain**: runtime

## Overview

fab does not choose agents. It maps a stage (or a selector typed by a user) to one of four **gig roles** and asks the `gig` binary which agent CLI, model and effort play that role and how to start it. gig owns the CLI definitions, the role→agent assignment (presets), model discovery and the launch grammar; fab owns the stage→role map, the one-release aliases, the dispatch-mode ladder and the composition of launches from gig's answer.

**Vocabulary**:

| Term | Meaning |
|------|---------|
| **gig role** | one of `session` (agents a user talks to; intake), `worker` (execution: apply, review-pr, hydrate), `review` (the author/critic split), `quick` (near-mechanical work; ship) |
| **answer** | gig's `who <role> --json` result: `{role, preset, cli, model, effort, command{start, run, prompt}, env, can{run, native, resume, effort}, skill_prefix}` plus `sources[]` and `warnings[]` |
| **selector** | what a user types to `fab agent` / `fab resolve-agent`: a stage, a gig role, a one-release alias, or any other name (passed to gig) |
| **depth (Tier 1 / Tier 2)** | the agents a user talks to vs. the agents pipeline stages dispatch to. A pane worker is still Tier 2: the defining property is "owes a result artifact and owns no transitions" ([dispatch.md](/runtime/dispatch.md)); ship/review-pr workers are the single carve-out, self-managing their stage's transitions |

This file covers the gig client, roles, the `fab agent` / `fab resolve-agent` / `fab pane open` surfaces, the dispatch ladder inputs, the ignored legacy keys, and the legacy resolver that stays compiled until it is deleted. The dispatch-seam wiring is [_shared/context-loading.md](/_shared/context-loading.md) § Per-Stage Model Resolution. `docs/specs/stage-models.md` still describes the retired config-driven design and is human-curated.

## Requirements

### Requirement: One gig client, CLI + JSON only

fab SHALL reach gig only through `internal/gig`, invoking the `gig` binary on `PATH` and parsing its schema `1` `--json` envelope (`{schema, result, sources, warnings}` / `{schema, error}`). It never links gig code and never reads gig's files.

- `Who(dir, role, overrides)` runs `gig who <role> [--preset P] [--cli C] [--model M] [--effort E] --json` with the working directory set to `dir` (gig's `{dir}` and repo-file lookup follow it). An override is forwarded only when its flag was **supplied** (cobra `Flag.Changed`), so an explicitly empty `--model=` still reaches gig.
- `CLIShow(dir, name)` runs `gig clis show <name> --json`, returning the unsubstituted definition (`start`, `run`, `prompt`, `can`, `env`, `skill_prefix`). It is called only when the template is needed (`-o yaml`, `-t`); `--print`, `resolve-agent`, dispatch and batch spawn one gig process.
- A non-zero gig exit becomes a fab error carrying gig's `error.message` (else its stderr). A `schema` other than `1`, an unparseable stdout, or a result that does not match the schema is an error that names the version problem ("update gig or fab").
- gig's stderr and `warnings[]` are passed through to fab's stderr (a warning already present in gig's stderr is not printed twice).
- gig's `env` must map shell-identifier names to `$NAME` references; `Who` refuses any other answer, and the env renderer single-quotes (never expands) a non-reference as defense in depth.
- `Passthrough(dir, args, stdin, stdout, stderr)` runs a gig command wholesale and returns its exit code; it errors when gig is missing.
- The package's tests run under a shared fake `gig` on a temp `PATH` (`internal/gig/gigtest`: records argv, cwd and stdin, returns canned envelopes, shadows any real `gig`) with `$HOME` in a temp dir; no test touches `~/.config/gig/` or `~/.fab-kit/`.

#### Scenario: gig fails

- **GIVEN** a gig that exits 1 with `error.message` `unknown CLI "nope" (known: agy, claude, codex, kimi)`
- **WHEN** `fab agent review --cli nope -o yaml` runs
- **THEN** fab exits non-zero and its stderr contains `unknown CLI "nope"`

### Requirement: gig missing → Claude fallback, one notice

When `gig` is not on `PATH`, every role resolves to a built-in answer: `cli: claude`, empty model and effort, `start: [claude, --permission-mode, bypassPermissions, -n, <basename of dir>]`, `run: [claude, -p, --permission-mode, bypassPermissions]`, `prompt: stdin`, `can: {run: true, native: true, resume: false}`, `skill_prefix: "/"`, empty preset. One notice per process is printed on stderr: `fab: gig is not installed; every agent role falls back to Claude Code with its default model (install gig to choose agents per role)`. Supplied `--cli/--model/--effort/--preset` print one further "ignoring …" line per process. The `-t` template of the fallback is its own argv.

#### Scenario: two roles, one notice

- **GIVEN** `PATH` without `gig`
- **WHEN** one fab process resolves two roles
- **THEN** both resolve to the fallback and the notice appears exactly once

### Requirement: Fixed stage → gig role map and one-release aliases

The stage→role map is Go policy (`internal/agent/gigroles.go`), not user-overridable; the user's lever is `gig preset`, which changes what a role resolves to.

| Stage | gig role |
|-------|----------|
| `intake` | `session` |
| `apply` | `worker` |
| `review-pr` | `worker` |
| `hydrate` | `worker` |
| `review` | `review` |
| `ship` | `quick` |

A selector resolves **alias first, then gig role name, then stage, then passes through** to gig as a role name (gig warns and resolves an unregistered role as a worker). The aliases are `default`→`session`, `operator`→`session`, `doing`→`worker`, `hydrate`→`worker`, `fast`→`quick`; `session`, `worker`, `review` and `quick` pass through unchanged. An empty selector is `session`. The shared names `review` and `hydrate` report `kind: role`. The `-o yaml` `role:` key reports the gig role asked for and `selector:` what was typed (a bare `fab agent` reports `selector: session`; a bare `--cli` reports an empty selector with `kind: cli`, `role: session`).

#### Scenario: selector mapping

- **GIVEN** a recording fake gig
- **WHEN** `fab agent <x> -o yaml` runs for `intake apply review-pr review hydrate ship default operator doing fast`
- **THEN** gig was asked for `session worker worker review worker quick session session worker quick`

### Requirement: `fab agent [role|stage] [flags] [-- <agent-args>...]` — session launcher

`fab agent` resolves the selector's gig role and then starts or prints the agent. One output sink per invocation.

- **Default (exec)** replaces the process (through the `execAgent` seam) with `gig start <role> [--preset P] [--cli C] [--model M] [--effort E] [-- args…]`, cwd = `--repo` when given. `--headless` execs `gig run <role> …` with stdin inherited (the prompt comes from stdin). With gig missing it execs the fallback `start`/`run` argv through `/bin/sh -c`, passthrough appended, after the one notice. There is no TTY guard — the agent CLI reports its own no-TTY error.
- **`-p, --print`** prints the shell-quoted `command.start` (`run` with `--headless`) on one line: `NAME="$REF"` env prefixes, the quoted argv, then each passthrough argument **single-quoted, one token each** (`'-p' 'two words'`), so a token containing `$`, backticks or `;` stays inert when re-parsed by a shell. A resolved CLI with no command for the requested form is an error that points at `gig clis show <cli>`.
- **`-t, --template`** prints the CLI's unsubstituted `start` (or `run`) argv from `gig clis show`, shell-joined with `{model}`-style placeholders left bare, passthrough appended. It implies print; `--model`/`--effort` with `-t` is a usage error. An unfetchable definition is an error for `-t` (and leaves `template` empty for `-o yaml`).
- **`-o yaml`** prints the structured resolution (see the next requirement). It is mutually exclusive with `--print` and `-t`; `-t` with `--print` is tolerated.
- **`--cli C`** alone resolves `session` on that CLI (`gig who session --cli C`); with a selector it re-resolves that role on the CLI. `--provider` is the hidden deprecated spelling of `--cli` (stderr warning; conflicting values are a usage error).
- **`--model` / `--effort` / `--preset`** are forwarded to gig verbatim when supplied; `--preset none` is not special. A preset with a bare `--cli` is legal (the bare form resolves a role).
- **`--workers <cli>`** is accepted for one release and has no effect; it prints `fab: --workers has no effect — gig now chooses agents; use \`gig preset\` to set them`.
- **`--repo PATH`** sets the cwd of every gig call and of the exec.

#### Scenario: exec argv

- **GIVEN** a stubbed `execAgent` and a fake gig on `PATH`
- **WHEN** `fab agent worker --model m1 -- --foo` runs
- **THEN** the exec'd argv is the gig binary path + `start worker --model m1 -- --foo`
- **AND** `fab agent ship --headless` execs `gig run quick`

### Requirement: One resolution object, one composer, two projections

`internal/agent.Resolution` is the result shared by `fab resolve-agent` and `fab agent -o yaml`; `cmd/fab/resolution.go` owns the single composer that builds it from one gig answer. `Resolution.YAML()` renders `fab agent -o yaml`; `Resolution.Lines(alias)` renders `fab resolve-agent`.

`-o yaml` keeps the key set and order `selector, kind, role, cli, provider, model, effort, command, model_alias, template, fill_mode, source{cli, provider, model, effort}, preset?, dispatch?{rung, command, reason?}, skill_prefix`:

- `cli`/`provider`, `model`, `effort` come from gig; `provider` and `source.provider` duplicate the CLI value.
- `command` is the `--print` line.
- `model_alias` is the Agent-tool short alias for a Claude model (`agent.HasNativeModel`/`ModelAlias`: a versioned Claude ID maps to `opus`/`sonnet`/`haiku`/`fable`, a bare alias passes through) and empty otherwise; an empty alias on the native branch means an empty model.
- `template` is the `clis show` template line (empty if that call fails); `fill_mode` is `template`.
- `source.<field>` is the first `sources[].layer` whose `set` names that field (`cli`, `model`, `effort`), empty when none does.
- `preset` is gig's `result.preset` (omitted when empty).
- `dispatch` is the selected non-native rung (below), absent exactly for native; `reason` carries the descent causes joined with `; `.
- `skill_prefix` is gig's (`/` for claude, `$` for codex) and is last whether or not `dispatch` is present; the `resolve-agent` line protocol never carries it.

Only the YAML sink and `fab resolve-agent` derive dispatch, and they share the actionable no-capability error posture. `--print`, exec and `-t` never select a dispatch rung.

#### Scenario: key order

- **GIVEN** a canned `session` envelope (claude, opus, high)
- **WHEN** `fab agent -o yaml` runs
- **THEN** the top-level keys appear in the order above, `command` is the quoted gig `start` argv and `skill_prefix` is `/`

### Requirement: `fab resolve-agent <stage|role> [--alias] [--cli] [--model] [--effort]` — frozen line protocol

`fab resolve-agent` is a pure query kept for its byte-stable lines: `model=<id>` (always; empty = inherit the session model), `effort=<level>` (omitted when empty), `provider=<name>` (omitted when empty; the resolved CLI under the pre-2.31 word — no `cli=` line is added), `dispatch=<command>` (absent exactly when the ladder lands on native). Its argument is resolved like a `fab agent` selector and the lines echo gig's answer verbatim, with no validation against any CLI's accepted set. `--alias` maps only the `model=` line to the Agent-tool alias; `dispatch=` always embeds the resolved model. `--cli`/`--model`/`--effort` are forwarded to gig when supplied (`--cli` re-derives `dispatch=` from the named CLI's capabilities); they bind the native Agent-tool arm only, because `fab dispatch start` takes no override flags and re-resolves the stage itself. Skills consume `fab agent <stage|role> -o yaml`; `resolve-agent` is the compatibility surface.

### Requirement: `dispatch.mode` — preference-bounded descent over gig's capabilities

`dispatch.mode` (`pane`, `native`, `headless`; default `native`; scope `both`) is a **ceiling**: selection starts at that rung and moves only downward pane → native → headless. `dispatch.SelectMode` receives gig-derived inputs from one answer for `role(stage)` with cwd = repo root:

- **pane-capable** = `len(command.start) > 0` (and tmux reachable);
- **headless-capable** = `can.run`;
- **native** = `dispatch.NativeAvailabilityFor(can.native, agent.HasNativeModel(model))` — available when the CLI declares native **and** the model is empty or has a native Agent-tool alias; otherwise "no native capability" or "model has no native alias".

The first possible rung wins; selection fails only when no rung at or below the preference is possible. Descent causes are strings: `pane unavailable: no tmux`, `pane unavailable: tmux unreachable`, `pane unavailable: no interactive_command` (the text kept for "no start command"), `native unavailable`, `native unavailable: model has no native alias`. `fab agent -o yaml`, `fab resolve-agent`, `fab dispatch start|restart|open` and the `fab doctor` dispatch probe (`setupcheck.ProbeDispatchMode`, resolving `worker`) use the same predicate and selector. `fab dispatch start` still refuses the native rung. Capability errors (`noDispatchCapabilityError`, `missingCommandError`) name what the CLI's gig definition lacks and point at `gig clis show <cli>` — never `clis.<cli>.…` config keys; an alias-less model that removed native also names that cause and offers an alias, an empty model or `tool-default`.

#### Scenario: a non-native CLI descends

- **GIVEN** a gig `worker` answer for codex with `can.native: false`, `can.run: true`, `prompt: stdin`, and `dispatch.mode: native`
- **WHEN** `fab agent apply -o yaml` runs
- **THEN** `dispatch.rung: headless` carries the quoted codex `run` argv with `reason: native unavailable`

#### Scenario: native stays native

- **GIVEN** a `review` answer claude/opus/high with `can.native: true` under `dispatch.mode: native`
- **WHEN** `fab agent review -o yaml` runs
- **THEN** there is no `dispatch:` key, `model_alias: opus`, `effort: high`

### Requirement: Launch commands are composed from gig's argv

One gig answer per launch feeds both the ladder and the command. The pane command is the shell-quoted `start` argv with env prefixes, wrapped exactly as the existing pane launch wrap. The headless command is the quoted `run` argv with env prefixes plus prompt delivery by the answer's `prompt` mode: `stdin` adds nothing (the wrapper redirects the prompt file into stdin), `argument` appends `"$(cat)"`, `flag:<n>` appends `<n> "$(cat)"`. Quoting is `internal/shellquote` (gig's own argv quoted only where needed; passthrough always single-quoted). `{model}`-style placeholders never appear in a launch line — gig substitutes them. `fab pane open --cli C [--role R]` resolves `gig who <role> --cli C --json` in the pane's directory and launches the quoted `start` argv (`--role` defaults to the alias `default`). `fab batch new|switch` resolves `session` per worktree with cwd = that worktree and launches the quoted `start` argv inside the existing tmux wrap and `; exec $SHELL` fallback; the skill prompt uses gig's `skill_prefix` for the CLI that runs (`agent.SkillPromptWithPrefix`), so a gig-only CLI still gets its harness's prefix. A gig failure is reported per batch item like a tmux failure.

### Requirement: `fab agent presets` / `fab agent models` delegate to gig

`fab agent presets [--json]` prints `fab: agent presets now live in gig — use \`gig preset ls\`` on stderr, then runs `gig preset ls [--json]`; `fab agent models [cli] [--json]` prints `fab: model discovery now lives in gig — use \`gig models\`` and runs `gig models [cli] [--json]`. Stdout, stderr and the exit code are gig's (a typed `exitCodeError` carries a non-zero code to the process exit without a second error line); `--json` output is gig's schema-1 envelope, not a fab array. `--repo` sets the cwd. With gig missing both exit non-zero saying gig is not installed.

### Requirement: Retired agent keys are ignored with one notice

No resolution or launch path reads `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset`, `agent_presets`, `clis`, or the `FAB_AGENT_*`, `FAB_CLIS*` and `FAB_PROVIDERS*` environment variables, and `FAB_AGENT_PRESET` is not forwarded to gig. When any is present in the project config, the system config (`~/.fab-kit/config.yaml`) or the environment, every resolution entry point (`gigClientFor`) prints once per process: `fab: agent.*, agent_presets and clis in <where> are ignored — gig now chooses agents; use \`gig preset\` to set them`, where `<where>` names the source(s). The check reads only raw top-level key names, never the config loader, so it is silent and independent of the legacy resolver. The environment prefix is `FAB_AGENT_` (with the underscore), so the unrelated `FAB_AGENTS` (the `fab sync` target override) stays silent. The notice is not an error; exit status is unaffected.

#### Scenario: old keys do not steer

- **GIVEN** a project config with `agent: {workers: codex}`, `FAB_AGENT_PRESET=codex-review` in the environment, and a gig answering claude
- **WHEN** `fab agent apply -o yaml` runs
- **THEN** `cli: claude`, gig received no `--preset`, the notice appears once and the exit is 0

### Requirement: Legacy resolver and config schema stay compiled but inert

The pre-gig machinery has no effect on launch or resolution: the `agent.session`/`agent.workers`/`agent.profiles`/`agent.preset`/`agent_presets` keys, the `clis:` table with its per-role fills, the embedded `defaults.yaml`, the six-role fill precedence, `agent.tiers`/`providers`/`session_command`/`dispatch_command` read-time aliases, `internal/agentmodels` and `spawn.Command` (deprecated). `fab config` still parses, validates, shows and `set`s those keys, and `fab config explain` and the managed reference fence still describe them; `internal/agent`'s resolver (`ResolveRole`, `ResolveCLI`, `CLINames`, `Resolve`, `RoleForStage`) stays compiled for those callers. The config-schema authority is [_shared/configuration.md](/_shared/configuration.md). The `tool-default` model value, `agent.HasNativeModel`/`ModelAlias` and `agent.SkillPrefix` remain live: the first is a model string the ladder treats as empty, the others feed `model_alias` and skill prompts.

**Open items (owned by the follow-up that removes the legacy config)**:

- `cmd/fab/pane_process.go` `agentBinaryNames` and the doctor roster's capabilities still read the legacy `clis` table (the roster additionally lists a CLI only gig defines, from the answer's `start`/`run`/`can`, flagged "inert until a gig role resolves to it").
- The `fab setup` wizard (and `fab config set agent.*`) still ask for and write the retired keys; `fab config` loading still emits its "unknown agent preset" warning for a stale `FAB_AGENT_PRESET`.
- `internal/configref` / `fab config explain` and the `fab config upgrade` fence still describe the old keys.
- Deleting the legacy resolver, `defaults.yaml`'s `clis`/`agent_presets` blocks, `internal/agentmodels`, `spawn.Command`/`WithProfile`, the aliases and `-o yaml`'s `provider` duplicates.
- `docs/specs/stage-models.md`, `config.md` and `harness-adapters.md` still describe the retired design (human-curated).

## Design Decisions

### fab Composes gig's Argv for Pane, Headless and Batch Launches
**Decision**: Resolve once with `gig who --json` and shell-quote `command.start`/`run` (env-prefixed, prompt delivered per `prompt` mode) inside fab's existing launch wraps.
**Why**: One resolution per launch feeds both the dispatch ladder and the command; launching a different resolution than the ladder judged cannot happen.
**Rejected**: Running `gig start`/`gig run` as the worker command, which resolves twice and can disagree with the ladder's decision.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### `fab agent` Exec Delegates to `gig start` / `gig run`
**Decision**: The interactive exec path replaces fab's process with `gig start <role>`, and `--headless` exec uses `gig run <role>`.
**Why**: Starting an agent by hand gets exactly gig's behavior (env refs, process replacement) in that place.
**Rejected**: Exec'ing a fab-composed `sh -c` string, which duplicates gig's start semantics (it is only the missing-gig fallback).
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### `operator` Is Aliased to `session` for One Release
**Decision**: `operator→session` joins `default→session`, `doing→worker`, `hydrate→worker` and `fast→quick`.
**Why**: HexoKit resolves its operator through `fab agent operator -o yaml`; the session depth matches the old semantics.
**Rejected**: Passing `operator` through to gig, where it would resolve as a worker with a warning.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### The Stage → Role Map Is Fixed Go Policy
**Decision**: The stage→gig-role map lives in `internal/agent/gigroles.go` and has its own Go-only drift guard; users change what a role means with `gig preset`, never which stages belong to it.
**Why**: The taxonomy (which stage is a critic, which is mechanical) is fab's; the budget is gig's.
**Rejected**: A `stage_roles` config or per-stage escape hatch.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### Legacy Notice Reads Raw Keys, Not the Loader
**Decision**: The ignored-keys notice inspects the raw top-level key names of the project and system config files and the environment prefixes directly.
**Why**: Detection must not depend on, or be perturbed by, the loader and resolver the follow-up deletes; a raw read is silent and cannot fail.
**Rejected**: Reusing the preset-aware config loader (warns about stale presets, couples the notice to dead code).
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### `-o yaml` Keeps Its Shape; Values Come From gig
**Decision**: The structured document keeps the 2.31.1 key set and order (including the duplicated `provider` keys) with gig-sourced values, and skills keep branching on `dispatch:` key presence.
**Why**: Skills and HexoKit parse it; the key order is part of the contract until the follow-up drops the duplicates.
**Rejected**: Emitting gig's envelope directly (breaks every consumer).
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### Positional Stage-or-Role; `provider=` Line; No TTY Guard
**Decision**: `fab resolve-agent` accepts a stage or role positionally, keeps `provider=` (no `cli=` line) and aliases only `model=`; `dispatch=` embeds the resolved model verbatim. `fab agent` exec does not TTY-guard.
**Why**: The line protocol is byte-stable and the command is deprecated; the agent CLI already handles no-TTY.
**Rejected**: A `--role` flag; dual-emitting a `cli=` line; a TTY guard.
*Introduced by*: 260702-tykw-agent-providers-role-tiers

### Resolution Composition Lives Beside Both CLI Consumers
**Decision**: `internal/agent` owns `Resolution` and its projections; `cmd/fab/resolution.go` owns the single composer used by `fab resolve-agent` and `fab agent`.
**Why**: Both consumers share package `main`, giving one composition site without an import cycle.
**Rejected**: A separate `internal/resolution` package for two consumers.
*Introduced by*: 260901-mp8d-agent-resolution-struct-parity

### Structured YAML Shares the Resolver's Dispatch Failure Semantics
**Decision**: `fab agent -o yaml` derives dispatch for every addressing form and returns the same actionable no-capability error as `fab resolve-agent`; every other `fab agent` sink skips dispatch derivation.
**Why**: Structured consumers receive the same dispatch truth as the frozen line surface, including native absence versus an unreachable ladder.
**Rejected**: Omitting `dispatch` when selection fails; adding dispatch errors to `--print`, exec or `-t`.
*Introduced by*: 260901-mp8d-agent-resolution-struct-parity

### One Output Sink per Invocation on `fab agent`
**Decision**: `-o yaml` is mutually exclusive with `--print` and `-t`; `-t` with `--print` is tolerated (`-t` implies print).
**Why**: Silently preferring one sink would make output shape depend on flag order.
**Rejected**: Precedence ordering; `-o yaml -t` selecting two sinks (the document already carries the template).
*Introduced by*: 260901-77vz-fab-agent-surface-extension

### A Model Without a Native Alias Descends Instead of Erroring or Warning
**Decision**: A non-empty model with no Agent-tool alias removes the native rung; the ladder descends (headless for claude). An empty model keeps native and inherits the session model, and `tool-default` (empty before the predicate runs) keeps native too. One predicate (`agent.HasNativeModel`) serves every rung-selection site.
**Why**: The Agent tool's `model` parameter accepts only `opus`/`sonnet`/`haiku`/`fable`; resolving native for another model would silently run the worker on the session model.
**Rejected**: Erroring; warning; aliasing custom models.
*Introduced by*: 261117-3ms2-native-rung-descends-without-alias

### Native Availability Is a Reason-Carrying Value
**Decision**: `dispatch.SelectMode` takes a caller-computed `NativeAvailability` (the `TmuxAvailability` idiom); `dispatch.reason` exposes the skip list for any descent, and `resolve-agent`'s line protocol gains no line.
**Why**: Keeps the selector pure while the reason names the real cause.
**Rejected**: A second bool parameter; a new `resolve-agent` line.
*Introduced by*: 261117-3ms2-native-rung-descends-without-alias

### Overrides Bind the Native Arm Only
**Decision**: Invocation-time CLI/model/effort overrides on `fab agent <stage> -o yaml` and `fab resolve-agent` bind only the native Agent-tool arm; `fab dispatch start` re-resolves the stage itself and takes no override flags.
**Why**: Every dispatch site makes one structured resolution call and branches on `dispatch:`; a second override channel would need its own precedence and visibility contract. Moving a stage between native and CLI dispatch is a `gig preset` or `dispatch.mode` change.
**Rejected**: Plumbing the flags through `fab dispatch start`; per-stage override config keys.
*Introduced by*: 260805-j3cm-builtin-provider-templates-and-fill

### Exec Contract for CLIs
**Decision**: A CLI's `start` command must exec its binary, so the binary — not a wrapper shell — owns the pane's foreground. The contract is stated once in the CLI-authoring guidance (`_cli-agents.md`).
**Why**: The readiness gate's takeover precondition keys on the pane's foreground command; a wrapper CLI fails observably (`booting` with the shell prompt in the snippet).
**Rejected**: Time-bounding the precondition; comparing against `spawn_cmd`.
*Introduced by*: 260829-57mp-pane-readiness-agent-takeover

### `tool-default` Is a Reserved Value That Collapses After Precedence
**Decision**: The model value `tool-default` (`agent.ToolDefaultModel`) is an ordinary non-empty string until collapsed to empty once, after precedence, by `agent.EffectiveModel`; it is exempt from the native-rung descent.
**Why**: Following a tool's own default model must not mean pinning a slug that goes stale.
**Rejected**: Treating empty as a real value; a per-tool sentinel.
*Introduced by*: 261118-djnz-tool-default-model-token

## Consumers

- **The dispatch seam** (`/fab-ff`, `/fab-fff`, `/fab-proceed`, `/fab-adopt`, `/fab-continue`'s one-stage sequencer) calls `fab agent <stage> -o yaml` before each post-intake stage and **branches on `dispatch:` key presence**: absent ⇒ native Agent-tool dispatch (model via `model_alias`, effort via the YAML `effort`); present ⇒ the CLI adapter `fab dispatch` (the launch rides `dispatch.command`, which skills never execute themselves). The ship (`quick`) and review-pr (`worker`) sites branch on the same rule; their delegated `/git-pr` / `/git-pr-review` workers self-manage their stage's transitions on every arm. See [_shared/context-loading.md](/_shared/context-loading.md) § Per-Stage Model Resolution and [pipeline/execution-skills.md](/pipeline/execution-skills.md) § Status-transition ownership.
- **The operator launch** is HexoKit's (`rk operator`): it resolves `operator` (an alias of `session`) through `fab agent operator -o yaml` / `--print`. fab has no operator launcher of its own (see [operator.md](/runtime/operator.md)).
- **Batch worker spawns** (`fab batch new`/`switch`) launch gig's `session` role in each worktree, with the same wrap and inside-the-wrap shell fallback (see [agent-primitives.md](/runtime/agent-primitives.md) § Spawn composition).

[`fab dispatch`](/runtime/dispatch.md) runs the command selected by the current ladder; `fab dispatch start` re-resolves the ladder so pane reachability is current at launch time.
