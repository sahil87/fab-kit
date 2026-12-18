---
type: memory
description: "How fab picks agents — gig answers which CLI, model and effort play a role (session/worker/review/fast); the fixed stage→role map, `fab dispatch resolve` (selector grammar, YAML document, rung selection using gig, tmux, and hexokit capabilities), Claude fallback when gig is absent, the removed `fab agent`/`fab resolve-agent` stubs, and the ignored retired-key notice."
---
# Agent Resolution (gig)

**Domain**: runtime

## Overview

fab does not choose agents. It maps a stage (or a selector typed by a user) to one of four **gig roles** and asks the `gig` binary which agent CLI, model and effort play that role and how to start it. gig owns the CLI definitions, the role→agent assignment (presets), model discovery and the launch grammar; fab owns the stage→role map, the dispatch-mode ladder and the composition of launches from gig's answer. fab has no agent config: no `agent.*`, `agent_presets` or `clis` keys, no role resolver, no model-discovery package.

**Vocabulary**:

| Term | Meaning |
|------|---------|
| **gig role** | one of `session` (agents a user talks to; intake), `worker` (execution: apply, review-pr, hydrate), `review` (the author/critic split), `fast` (near-mechanical work; ship) |
| **answer** | gig's `who <role> --json` result: `{role, registered, preset, cli, model, effort, command{start, run, prompt}, env, can{run, native, resume, effort}, skill_prefix}` plus `sources[]` and `warnings[]` |
| **selector** | what `fab dispatch resolve` takes: a pipeline stage or one of the four gig roles fab uses |
| **depth (Tier 1 / Tier 2)** | the agents a user talks to vs. the agents pipeline stages dispatch to. A pane worker is still Tier 2: the defining property is "owes a result artifact and owns no transitions" ([dispatch.md](/runtime/dispatch.md)); ship/review-pr workers are the single carve-out, self-managing their stage's transitions |

This file covers the gig client, the stage→role map, `fab dispatch resolve`, the dispatch ladder inputs, launch composition, the removed command stubs and the retired-key notice. The dispatch-seam wiring is [_shared/context-loading.md](/_shared/context-loading.md) § Per-Stage Model Resolution. `docs/specs/stage-models.md` is the human-curated design counterpart.

## Requirements

### Requirement: One gig client, CLI + JSON only

fab SHALL reach gig only through `internal/gig`, invoking the `gig` binary on `PATH` and parsing its schema `1` `--json` envelope (`{schema, result, sources, warnings}` / `{schema, error}`). It never links gig code and never reads gig's files.

- `Who(dir, role, overrides)` runs `gig who <role> [--preset P] [--cli C] [--model M] [--effort E] --json` with the working directory set to `dir` (gig's `{dir}` and repo-file lookup follow it). An override is forwarded only when its flag was **supplied** (cobra `Flag.Changed`), so an explicitly empty `--model=` still reaches gig. `who` is the only gig query fab makes; every resolution and launch path (`fab dispatch resolve|start|restart|open`, `fab pane open`, `fab batch`, the `fab doctor` probes) is one `who` call.
- A non-zero gig exit becomes a fab error carrying gig's `error.message` (else its stderr). A `schema` other than `1`, an unparseable stdout, or a result that does not match the schema is an error that names the version problem ("update gig or fab").
- gig's stderr and `warnings[]` are passed through to fab's stderr (a warning already present in gig's stderr is not printed twice).
- gig's `env` must map shell-identifier names to either `$NAME` references (`^\$[A-Za-z_][A-Za-z0-9_]*$`) or one of the four closed lowercase boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`). `Who` refuses any other value with an error naming only the variable key and allowed grammar (never echoing the rejected value so arbitrary secrets stay redacted). `EnvPrefix` renders `$NAME` references double-quoted (`NAME="$REF" `) for expansion in the inner interactive shell and single-quotes all non-reference values (`NAME='1' `) via `shellquote.Single` so toggle literals pass without shell expansion and arbitrary non-references stay unexpanded as defense in depth. (8t21)
- The package's tests run under a shared fake `gig` on a temp `PATH` (`internal/gig/gigtest`: records argv, cwd and stdin, returns canned envelopes, shadows any real `gig`) with `$HOME` in a temp dir; no test touches `~/.config/gig/`, `~/.config/fab-kit/` or `~/.fab-kit/`.

#### Scenario: gig fails

- **GIVEN** a gig that exits 1 with `error.message` `unknown CLI "nope" (known: agy, claude, codex, kimi)`
- **WHEN** `fab dispatch resolve review --cli nope -o yaml` runs
- **THEN** fab exits non-zero and its stderr contains `unknown CLI "nope"`

### Requirement: gig missing → Claude fallback, one notice

When `gig` is not on `PATH`, every role resolves to a built-in answer: `cli: claude`, empty model and effort, `start: [claude, --permission-mode, bypassPermissions, -n, <basename of dir>]`, `run: [claude, -p, --permission-mode, bypassPermissions]`, `prompt: stdin`, `can: {run: true, native: true, resume: false}`, `skill_prefix: "/"`, empty preset. One notice per process is printed on stderr: `fab: gig is not installed; every agent role falls back to Claude Code with its default model (install gig to choose agents per role)`. Supplied `--cli/--model/--effort` print one further "ignoring …" line per process.

#### Scenario: two roles, one notice

- **GIVEN** `PATH` without `gig`
- **WHEN** one fab process resolves two roles
- **THEN** both resolve to the fallback and the notice appears exactly once

### Requirement: Fixed stage → gig role map

The stage→role map is Go policy (`internal/agent/gigroles.go`), not user-overridable; the user's lever is `gig preset` (or a repo `gig.yaml` or a gig context hook), which changes what a role resolves to.

| Stage | gig role |
|-------|----------|
| `intake` | `session` |
| `apply` | `worker` |
| `review-pr` | `worker` |
| `hydrate` | `worker` |
| `review` | `review` |
| `ship` | `fast` |

`session`, `worker`, `review` and `fast` are the four gig roles fab uses and pass through as themselves. There are no aliases: `default`, `operator` and `doing` are not selectors, and `hydrate` is a stage only, never a role. A Go-only drift guard pins the map against the stage tables in `docs/specs/stage-models.md`.

### Requirement: `fab dispatch resolve <stage|role>` — the one resolution query

`fab dispatch resolve` is a **pure query** in the `fab dispatch` family: no side effects, no `.fab-dispatch/` state, no change argument. For one selector it returns the gig role, gig's answer verbatim and fab's dispatch decision. It runs outside a fab project too: `dispatch.mode` then degrades to the project-free cascade (env > system > built-in).

- **Selector**: one required positional. A stage maps through the fixed map (`kind: stage`); one of the four roles resolves as itself (`kind: role`); `review` is both a stage and a role and reports `kind: stage`, because a stage name wins (it asks gig for the same role either way). Anything else — the retired aliases included — exits **2** naming the valid stages and roles. `-o` accepts only `yaml`; any other value exits 2.
- **Flags**: `--cli`, `--model`, `--effort` are forwarded to `gig who` only when supplied. They bind the native Agent-tool arm only: `fab dispatch start` takes no override flags and re-asks gig, so `--cli` is query-only and cannot move a stage onto another CLI. Moving a stage between CLIs is a gig change (`gig preset`, a repo `gig.yaml`, a context hook) or a `dispatch.mode` change.
- **`-o yaml` document**, key order fixed and byte-stable for the same gig answer: `selector` (what was typed), `kind`, `role` (the gig role asked for), `result` (gig's schema-1 `result` object, keys as gig emits them: `role, registered, preset, cli, model, effort, command{start, run, prompt}, env, can{run, effort, resume, native}, skill_prefix`; absent lists and maps render as `[]`/`{}`), `model_alias`, `dispatch?{rung, command, reason?}`. `model_alias` is the Agent-tool short alias for a Claude model (`agent.HasNativeModel`/`ModelAlias`: a versioned Claude ID maps to `opus`/`sonnet`/`haiku`/`fable`, a bare alias passes through) and empty otherwise. `dispatch` is the selected non-native rung and is **absent exactly when native resolves**; `command` is the shell line fab composes from gig’s `start` argv for pane or `run` argv and `prompt` mode for headless. Both modes shell-quote argv and include environment prefixes. `reason` carries the descent causes joined with `; ` and is omitted without descent.
- **Human form** (no `-o`): one `key: value` line per field — `selector`, `role`, `cli`, `model`, `effort`, `model_alias`, `rung` (`rung: native` for native), plus `command` and `reason` for a non-native rung. For people, not a parsed contract.
- **Composition**: `cmd/fab/resolution.go` owns `dispatchResolutionFor` (the ladder over one gig answer) and `noDispatchCapabilityError`; `dispatch_resolve.go` owns the selector, flags and document.
- **Errors**: a gig error surfaces as fab's error carrying gig's message; a CLI with no reachable rung exits 1 with the no-capability error, which names what the CLI's gig definition lacks and points at `gig clis show <cli>` (an alias-less model that removed native also names that cause and offers an alias or an empty model).

#### Scenario: key order

- **GIVEN** a canned `review` envelope (codex, `can.native: false`)
- **WHEN** `fab dispatch resolve review -o yaml` runs
- **THEN** the top-level keys are `selector, kind, role, result, model_alias, dispatch` in that order, and `result` echoes gig's fields

#### Scenario: selector mapping

- **GIVEN** a recording fake gig
- **WHEN** `fab dispatch resolve <x> -o yaml` runs for `intake apply review-pr review hydrate ship session fast`
- **THEN** gig was asked for `session worker worker review worker fast session fast`
- **AND** `fab dispatch resolve doing` exits 2

### Requirement: `dispatch.mode` — preference-bounded descent over gig's capabilities

`dispatch.mode` (`pane`, `native`, `headless`; default `native`; scope `both`) is a **ceiling**: selection starts at that rung and moves only downward pane → native → headless. `dispatch.SelectMode` receives gig-derived inputs from one answer for `role(stage)` with cwd = repo root:

- **pane-capable** = a gig `command.start`, tmux availability, and a capable hexokit.
- **headless-capable** = `can.run`;
- **native** = `dispatch.NativeAvailabilityFor(can.native, agent.HasNativeModel(model))` — available when the CLI declares native **and** the model is empty or has a native Agent-tool alias; otherwise "no native capability" or "model has no native alias".

The first possible rung wins. Selection fails when no rung at or below the preference is possible. Descent causes are strings: `pane unavailable: no tmux`, `pane unavailable: tmux unreachable`, `pane unavailable: no interactive_command` (missing gig `start`), `pane unavailable: hexokit not found`, `pane unavailable: hexokit too old (hexokit mux send lacks draft_present)`, `native unavailable`, `native unavailable: model has no native alias`. `fab dispatch resolve`, launch selection, and `fab setup check` share the automatic pane predicate and selector. An explicit `open` validates pane prerequisites directly. `fab dispatch start` points to native dispatch when that rung wins.

#### Scenario: a non-native CLI descends

- **GIVEN** a gig `worker` answer for codex with `can.native: false`, `can.run: true`, `prompt: stdin`, and `dispatch.mode: native`
- **WHEN** `fab dispatch resolve apply -o yaml` runs
- **THEN** `dispatch.rung: headless` carries the quoted codex `run` argv with `reason: native unavailable`

#### Scenario: native stays native

- **GIVEN** a `review` answer claude/opus/high with `can.native: true` under `dispatch.mode: native`
- **WHEN** `fab dispatch resolve review -o yaml` runs
- **THEN** there is no `dispatch:` key, `model_alias: opus`, `result.effort: high`

### Requirement: Launch commands are composed from gig's argv

One gig answer per launch feeds both the ladder and the command. The pane command is the shell-quoted `start` argv with env prefixes, wrapped exactly as the existing pane launch wrap. The headless command is the quoted `run` argv with env prefixes plus prompt delivery by the answer's `prompt` mode: `stdin` adds nothing (the wrapper redirects the prompt file into stdin), `argument` appends `"$(cat)"`, `flag:<n>` appends `<n> "$(cat)"`. Quoting is `internal/shellquote` (gig's own argv quoted only where needed; passthrough always single-quoted). `{model}`-style placeholders never appear in a launch line — gig substitutes them. `fab pane open --cli C [--role R]` resolves `gig who <role> --cli C --json` in the pane's directory and launches the quoted `start` argv (`--role` defaults to `session`). `fab batch new|switch` resolves `session` per worktree with cwd = that worktree and launches the quoted `start` argv inside the existing tmux wrap and `; exec $SHELL` fallback; the skill prompt uses gig's `skill_prefix` for the CLI that runs (`agent.SkillPromptWithPrefix`), so a gig-only CLI still gets its harness's prefix. A gig failure is reported per batch item like a tmux failure. Nothing in fab resolves a command from config: `internal/spawn` only decides how a resolved command is handed to the interactive shell.

### Requirement: `fab agent` and `fab resolve-agent` are removed

`fab agent` (any arguments — `presets`, `models`, `apply -o yaml`, `-- --resume`) exits **2** with one stderr message pointing at gig: start an agent with `gig start [role]` (headless: `gig run [role]`), presets `gig preset ls`, models `gig models`, a stage's dispatch decision `fab dispatch resolve <stage>`. `fab resolve-agent …` exits **2** pointing at `fab dispatch resolve <stage>` (or `gig who <role>`). Both are **hidden stub commands** with flag parsing disabled, so any argv reaches the message instead of a cobra "unknown flag" error; they fail in cobra's argument-validation phase, which `run()` classifies as a usage error. They are absent from `fab --help` and the help dump. The launcher flags (`--workers`, `--preset`, `--repo`, `--headless`, `-t`) and the `resolve-agent` line protocol no longer exist.

#### Scenario: removed commands

- **WHEN** `fab agent apply -o yaml` or `fab resolve-agent apply` runs
- **THEN** the exit code is 2 and stderr carries the pointer to gig / `fab dispatch resolve`

### Requirement: Retired agent keys are ignored with one notice

No resolution or launch path reads `agent.*`, `agent_presets`, `clis`, `providers`, or the `FAB_AGENT_*`, `FAB_CLIS*` and `FAB_PROVIDERS*` environment variables. `config.RetiredConfigKeys` (`agent`, `agent_presets`, `clis`, `providers`) is the one list; the notice and `fab config upgrade`'s deletion both read it. When a live retired key is present in the project config, the machine config the loader reads, or the environment, every resolution entry point (`gigClientFor`) prints once per process: `fab: agent.*, agent_presets and clis in <where> are ignored — gig now chooses agents; use \`gig preset\` to set them, and \`fab config upgrade --all\` (or \`/fab-setup migrations\`) deletes the keys`, where `<where>` names the source(s), the machine file under its actual (new or old) display path. The check reads only raw top-level key names (an empty value such as `agent: {}` does not count), never the config loader. The environment prefix is `FAB_AGENT_` (with the underscore), so the unrelated `FAB_AGENTS` (the `fab sync` target override) stays silent. A machine config holding only `dispatch.*` prints nothing. The notice is not an error; exit status is unaffected. `fab config set agent.workers codex` and `fab config explain agent_presets` fail as unknown keys.

#### Scenario: old keys do not steer

- **GIVEN** a project config with `agent: {workers: codex}`, `FAB_AGENT_PRESET=codex-review` in the environment, and a gig answering claude
- **WHEN** `fab dispatch resolve apply -o yaml` runs
- **THEN** `result.cli: claude`, gig received no `--preset`, the notice appears once and the exit is 0

## Design Decisions

### fab Composes gig's Argv for Pane, Headless and Batch Launches
**Decision**: Resolve once with `gig who --json` and shell-quote `command.start`/`run` (env-prefixed, prompt delivered per `prompt` mode) inside fab's existing launch wraps.
**Why**: One resolution per launch feeds both the dispatch ladder and the command; launching a different resolution than the ladder judged cannot happen.
**Rejected**: Running `gig start`/`gig run` as the worker command, which resolves twice and can disagree with the ladder's decision.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### The Stage → Role Map Is Fixed Go Policy
**Decision**: The stage→gig-role map lives in `internal/agent/gigroles.go` and has its own Go-only drift guard; users change what a role means with `gig preset`, never which stages belong to it.
**Why**: The taxonomy (which stage is a critic, which is mechanical) is fab's; the budget is gig's.
**Rejected**: A `stage_roles` config or per-stage escape hatch.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### The Rung Decision Stays in fab as `fab dispatch resolve`
**Decision**: The query that tells a skill how to dispatch a stage lives in the `fab dispatch` family, returns gig's answer verbatim under `result`, and adds only fab's own facts (`selector`, `kind`, `role`, `model_alias`, `dispatch`).
**Why**: The rung comes from `dispatch.mode` and the CLI's capabilities — fab's decision — so it cannot move to gig, and deleting `fab agent <stage> -o yaml` without a replacement would break every pipeline dispatch site. Echoing gig's `result` keeps one source for cli/model/effort.
**Rejected**: Keeping `fab agent` as the home of the query (the launcher and its config are gone); emitting gig's envelope directly (skills need `dispatch` and `model_alias`); per-stage override config keys.
*Introduced by*: 261202-8ixj-remove-fab-agent-config

### No Aliases, One Resolver
**Decision**: The selector grammar is the six stages plus gig's four roles; the fab role aliases (`default`, `operator`, `doing`, and fab's own pre-gig `fast`, distinct from gig's `fast` role) and `fab resolve-agent` are deleted rather than kept for another release.
**Why**: With the config gone the aliases name nothing fab owns, and two resolvers would disagree the moment one drifts. Removed commands stay as exit-2 stubs so a stale script gets a pointer instead of "unknown command".
**Rejected**: Keeping `resolve-agent` for stages for one more release; passing unknown names through to gig (it would resolve them as a worker with a warning and hide typos).
*Introduced by*: 261202-8ixj-remove-fab-agent-config

### Retired-Key Notice Reads Raw Keys, Not the Loader
**Decision**: The ignored-keys notice inspects the raw top-level key names of the project and machine config files and the environment prefixes directly, from one canonical key list shared with `fab config upgrade`.
**Why**: Detection must not depend on any config schema for the retired keys, and a raw read is silent and cannot fail; sharing the list means the notice and the deletion cannot disagree.
**Rejected**: Keeping the keys in the loader schema to detect them; a second hand-copied list.
*Introduced by*: 261202-6lnw-fab-resolves-agents-through-gig

### A Model Without a Native Alias Descends Instead of Erroring or Warning
**Decision**: A non-empty model with no Agent-tool alias removes the native rung; the ladder descends (headless for claude). An empty model keeps native and inherits the session model. One predicate (`agent.HasNativeModel`) serves every rung-selection site.
**Why**: The Agent tool's `model` parameter accepts only `opus`/`sonnet`/`haiku`/`fable`; resolving native for another model would silently run the worker on the session model.
**Rejected**: Erroring; warning; aliasing custom models.
*Introduced by*: 261117-3ms2-native-rung-descends-without-alias

### Native Availability Is a Reason-Carrying Value
**Decision**: `dispatch.SelectMode` takes a caller-computed `NativeAvailability` (the `TmuxAvailability` idiom); `dispatch.reason` exposes the skip list for any descent.
**Why**: Keeps the selector pure while the reason names the real cause.
**Rejected**: A second bool parameter.
*Introduced by*: 261117-3ms2-native-rung-descends-without-alias

### Overrides Bind the Native Arm Only
**Decision**: Invocation-time CLI/model/effort overrides on `fab dispatch resolve` bind only the native Agent-tool arm; `fab dispatch start` re-resolves the stage itself and takes no override flags.
**Why**: Every dispatch site makes one structured resolution call and branches on `dispatch:`; a second override channel would need its own precedence and visibility contract. Moving a stage between native and CLI dispatch is a `gig preset` or `dispatch.mode` change.
**Rejected**: Plumbing the flags through `fab dispatch start`; per-stage override config keys.
*Introduced by*: 260805-j3cm-builtin-provider-templates-and-fill

### Closed Four-Value Boolean Toggle Allowlist with Value Redaction on Rejection
**Decision**: `internal/gig.ValidateEnv` accepts the closed lowercase boolean toggle set `{"0", "1", "true", "false"}` alongside `$NAME` references, `EnvPrefix` single-quotes all non-`$NAME` values via `shellquote.Single`, and value-mismatch errors omit the rejected value (naming only the env key and allowed grammar).
**Why**: Keeps fab aligned with gig's `clis.IsEnvToggle` / `clis.IsEnvRef` contract so 1-bit feature flags (such as `pi`'s `PI_CLIPBOARD_OSC52: "1"`) work across every dispatch, pane, batch, and setup probe without admitting hardcoded secrets or shell-injection payloads; omitting the raw value prevents secret leakage into stderr/logs if a misconfigured gig emits a secret literal, while single-quoting preserves defense in depth inside `WithInteractiveShell`.
**Rejected**: Accepting arbitrary literal strings (admits hardcoded secrets); relaxing matching to case-insensitive booleans or arbitrary numbers (diverges from gig's closed set); echoing `%q` of the rejected value in stderr (risks leaking a secret).
*Introduced by*: 261218-8t21-accept-gig-env-toggles

### Exec Contract for CLIs
**Decision**: A CLI's `start` command must exec its binary, so the binary — not a wrapper shell — owns the pane's foreground. The contract is stated once in the CLI-authoring guidance (`_cli-agents.md`).
**Why**: The readiness gate's takeover precondition keys on the pane's foreground command; a wrapper CLI fails observably (`booting` with the shell prompt in the snippet).
**Rejected**: Time-bounding the precondition; comparing against `spawn_cmd`.
*Introduced by*: 260829-57mp-pane-readiness-agent-takeover

## Consumers

- **The dispatch seam** (`/fab-ff`, `/fab-fff`, `/fab-proceed`, `/fab-adopt`, `/fab-continue`'s one-stage sequencer) calls `fab dispatch resolve <stage> -o yaml` before each post-intake stage and **branches on `dispatch:` key presence**: absent ⇒ native Agent-tool dispatch (model via `model_alias`, effort via `result.effort`); present ⇒ the CLI adapter `fab dispatch` (the launch rides `dispatch.command`, which skills never execute themselves). The ship (`fast`) and review-pr (`worker`) sites branch on the same rule; their delegated `/git-pr` / `/git-pr-review` workers self-manage their stage's transitions on every arm. `/fab-proceed`'s prefix steps resolve `session` (the `_intake` procedure) and `fast` (`/fab-switch`, `/git-branch`) by role. See [_shared/context-loading.md](/_shared/context-loading.md) § Per-Stage Model Resolution and [pipeline/execution-skills.md](/pipeline/execution-skills.md) § Status-transition ownership.
- **Starting an agent by hand** is `gig start [role]` / `gig run [role]`; HexoKit's operator launch resolves `session` through gig itself (see [operator.md](/runtime/operator.md)). fab has no agent launcher.
- **Batch worker spawns** (`fab batch new`/`switch`) launch gig's `session` role in each worktree, with the same wrap and inside-the-wrap shell fallback (see [agent-primitives.md](/runtime/agent-primitives.md) § Spawn composition).

[`fab dispatch`](/runtime/dispatch.md) runs the command selected by the current ladder; `fab dispatch start` re-resolves the ladder so pane reachability is current at launch time.
