---
type: memory
description: "Agent CLI interaction: gig-resolved spawning, the interactive-shell launch wrap and shell fallback, receiver-aware skill prompts, shell quoting, pane readiness and delivery, process inspection, waiting, and a CLI dictionary of observed quirks and model-discovery pointers."
---
# Agent Primitives (`_cli-agents`)

**Domain**: runtime

## Overview

`_cli-agents` is the kit's reusable agent-CLI interaction helper (`src/kit/skills/_cli-agents.md`): the generic mechanics of driving *another* agent CLI — composing its invocation, opening it in a tmux pane, delivering a prompt reliably, reading its output and state, and waiting for it — plus a per-CLI operational dictionary. It is opt-in via a skill's frontmatter `helpers:` list, so any skill or ad-hoc session can load it. The split against an operator (HexoKit's, `rk skill operator`) is **agent primitives vs. orchestration**: this helper owns *how* to talk to an agent CLI, a caller owns *when and whether* to. The agent surfaces it drives are gig's (`gig who`/`start`/`run`) plus `fab dispatch resolve` and `fab pane`, documented in [clis-and-profiles.md](/runtime/clis-and-profiles.md) and [pane-commands.md](/runtime/pane-commands.md); the `@rk_pane_agent_state` convention it reads is [runtime-agents.md](/runtime/runtime-agents.md).

Pipeline pane workers use the [dispatch record and stage guards](/runtime/dispatch.md). The [pane primitives](/runtime/pane-commands.md) own spawn, readiness, and verified delivery by pane ID. Ad-hoc probes use `fab pane open --cli <name>`, then `fab pane ready <pane>` and `fab pane deliver <pane> --text "<prompt>"`.

## Requirements

### Requirement: An opt-in helper carrying only generic mechanics

`_cli-agents` SHALL be an internal helper (`user-invocable: false`, `disable-model-invocation: true`, `metadata.internal: true`) declared per-skill via `helpers:` — it is NOT part of the always-load layer (see [_shared/context-loading.md](/_shared/context-loading.md) § Skill Helper Declaration, where it is one of the ten allowed values). It SHALL carry **no orchestration policy**: repo targeting, worktree creation, change-pointer activation, tracked-item management, dependency resolution, queue choreography, confirmation tiers, and bounded-retry budgets are caller concerns and stay with the caller (the fab-owned `wt`/tmux choreography is in `_cli-external.md`). A consumer supplies its own policy around the primitives.

#### Scenario: a session needs to drive another agent CLI

- **GIVEN** a skill or ad-hoc session that must spawn, prompt, peek at, or await an agent CLI
- **WHEN** it reads `.agents/skills/_cli-agents/SKILL.md`
- **THEN** it finds the five procedures plus the CLI dictionary, and no orchestration content

### Requirement: Five agent-interaction procedures

The helper SHALL carry exactly five procedural sections, each stated once and referenced (never restated) by consumers:

1. **Spawn composition** — a session command is never hand-assembled. **gig** composes it: `gig who <role> --json` answers which CLI, model and effort play the role and carries the composed `start` argv (`result.command.start`, with its `env` references as `$NAME` refs), and `gig start <role>` (headless: `gig run <role>`) replaces the current process with that agent in the current terminal. The role is one of gig's four shipped roles (`session`, `worker`, `review`, `quick`; omitted means `session`). gig resolves from the directory it is called in, so a spawn for another repo runs gig from there — never from the caller's own. `--cli`, `--model` and `--effort` are one-launch overrides gig takes on any form; `gig who session --cli <name>` is the CLI-addressed form (gig re-derives model and effort for that CLI). A pipeline stage's mapped role and fab's dispatch decision for it come from `fab dispatch resolve <stage> -o yaml` ([clis-and-profiles.md](/runtime/clis-and-profiles.md)); fab has no `fab agent` launcher. With gig missing, fab's own launches (dispatch, `fab pane open`, `fab batch`) use the built-in Claude fallback answer after one notice. The raw open form is `rk tab new [--session =<session>] --cwd <dir> --name <name> --ready --json -- <composed-argv…> ["<initial-prompt>"]`: the composed command and prompt ride as **argv tokens after `--`**, never a composed shell string (no shell quoting, escaping, or `;`-chaining is applied or needed), rk resolves the landing session (its role-aware default — an `_rk-*` caller never gets the window beside itself; `--session =S` overrides; reported as `session`/`session_rung`) while `--cwd`/`--name` pin directory and name, `--ready` makes rk probe readiness and report a `ready:` verdict in the `--json` report (alongside `session`/`session_rung`/`window_id`/`pane_id`), and **rk appends the interactive shell fallback itself** (1xqx): when the agent exits for any reason, a fresh interactive shell takes over the tab — same cwd, scrollback and position survive. On Linux the non-interactive wrapper remains the foreground process-group leader for the agent's entire life (verified live 2026-09-02), and `#{pane_current_command}` reports the wrapper shell while that child is live; it is not pane-ownership ground truth for this spawn shape. **Shell-fallback scope rule: interactive (human-typed-into) spawns only.** `fab dispatch open` pane workers and `fab pane open` are excluded — they run the composed command under the interactive-shell wrap but carry no fallback — their `running`/`done`/`orphaned` state machine treats pane death as the worker's terminal event, so a surviving fallback shell would read as a live worker (in Go the suffix is owned by `internal/spawn.WithShellFallback`; no call site spells it literally). The initial prompt embedded at spawn carries **exactly one leading command**: an agent harness reads at most one leading skill invocation (rendered per Skill Prompt Rendering below) and `&&` is not a shell operator in a prompt, so an `&&`-joined pair does not run two commands. Arguments for the launched CLI ride `-- <agent-args>...`, shell-quoted per token because the composed line is executed via `sh -c`; a wrapper script therefore never needs to re-derive the command (`exec fab agent -- "$@"`). The mechanized no-prompt form — `fab pane open` → `fab pane ready` → `fab pane deliver` — covers probes and verified deliveries.
2. **Pre-send validation** checks pane identity and socket, then matches intent to the agent's state. Route unattended commands to idle agents. Use `rk mux send --answer` after inspecting a waiting agent's question. The plain and answer modes refuse an active turn. An unknown state can warn and allow a send, so inspect it first. `rk skill mux` documents explicit overrides and named keys. Fab's senders and `rk mux send` clear active tmux pane modes before delivery. For direct `tmux send-keys`, probe `#{pane_in_mode}` and run `send-keys -X cancel` only when it returns `1`. [Pane-mode guard](/runtime/pane-commands.md#shared-pane-package-internalpane) (o6ke)
3. **Delivery probe** — the recovery for the printed-prompt trap (below).
4. **Peek** — output and agent state read as two independent axes, with capture as the universal fallback (below).
5. **Await** — the mechanized `rk mux await` blocking wait, a poll loop, or a worker-announced signal (below).

#### Scenario: a consumer sends to a non-idle pane

- **GIVEN** a tracked pane whose agent state reads `waiting`
- **WHEN** the consumer runs the pre-send gate
- **THEN** the gate reports not-idle and the consumer applies its own policy — explicit user confirmation before sending

### Requirement: Skill Prompt Rendering

`internal/agent.SkillPrefix(CLI)` SHALL return `$` for the exact CLI name `codex` and `/` for every other name, including built-in, custom, unknown and empty. It is the single owner of the rule. `internal/agent.SkillPrompt(CLI, skill, arguments)` composes `<prefix><skill>[ <arguments>]` through it: nonempty arguments follow one separating space and retain their bytes; the renderer receives a bare skill name and does not rewrite argument text.

`fab dispatch resolve … -o yaml` exposes the rule as `result.skill_prefix` — gig's own value (the built-in Claude fallback answers `/`); `gig who <role> --json` carries the same `result.skill_prefix` (see [clis-and-profiles.md](/runtime/clis-and-profiles.md)). There is no standalone rendering CLI.

Receiver identity: for a fresh session-role spawn, command composition and prefix selection come from the same target-repository resolution (`gig who session --json`, run from `<target-repo>`, supplies both `result.command.start` and `result.skill_prefix`); other fresh roles use the `skill_prefix` of their own resolution. For existing panes, the caller identifies the receiving interactive harness from live process evidence (§ Peek's process tree), including a child beneath a wrapper shell; sender configuration, model IDs, nested tool workers and mutable repository defaults do not identify that receiver. Unknown identity uses `/`.

`_cli-agents.md` § Skill Prompts owns composition and routing usage: the caller renders `<skill_prefix><skill>[ <args>]` with arguments verbatim and shell-quotes the whole prompt once, as one token, exactly like any other initial prompt — the spawn-embedding rule for a new window, the normal send mechanism plus pre-send gate for an existing pane. Explicit skill invocations use this procedure; ordinary text, answers, keys, prompt-file pointers and native TUI controls retain their own contracts.

Batch new/switch resolve `session` through gig per worktree (cwd = that worktree) and render the skill prompt with gig's `skill_prefix` (`SkillPromptWithPrefix`) before shell quoting; with gig missing the Claude fallback answer supplies `/`. `rk operator` owns its kickoff independently.

### Requirement: Spawn composition covers the empty-model case

Omitting `--model`/`--effort` on the CLI-addressed form (`gig who session --cli <name>`): gig drops an empty `{model}`/`{effort}` placeholder together with its flag, so the installed CLI's own default model applies unless the resolved role or preset supplies one. This is the documented way to spawn a CLI whose current model IDs the caller does not know. Pass `--model` explicitly when a specific model is wanted. Which model a role carries is gig's concern (`gig preset`), not fab's. (6lnw)

#### Scenario: spawning codex without knowing its model IDs

- **GIVEN** gig's codex definition with `-m {model}` and no model resolved for the role
- **WHEN** `gig who session --cli codex --json` runs
- **THEN** `result.command.start` is gig's codex argv without a `-m` pair, and the session launches on the codex CLI's own default model

### Requirement: Fab launches CLI commands under the user's interactive shell

`spawn.WithInteractiveShell(cmd)` SHALL return exactly `${SHELL:-/bin/sh} -i -c ` followed by `shellquote.Single(cmd)` (POSIX single quotes; an embedded `'` is written `'\''`). The outer `${SHELL:-/bin/sh}` is expanded by the shell that receives the string (tmux's default-shell, or the headless wrapper's `sh -c`) — the user's shell when `$SHELL` is set, `/bin/sh` when it is unset or empty — and the quoted command is inserted **unexpanded**, so every `$(…)` inside it (`$(basename "$(pwd)")`, `"$(cat)"`) is evaluated by the inner interactive shell after its rc files have loaded. The wrap exists because a tmux shell-command argument and the headless `sh -c` are both non-interactive and source no rc file: env exported only by interactive-shell startup (CLI auth tokens such as `CLAUDE_CODE_OAUTH_TOKEN`, PATH additions) would be missing and the worker would boot at a login wall. The helper detects nothing and appends nothing — no already-wrapped check, no `exec "$SHELL"` tail.

Every place fab hands a resolved CLI command to tmux or to `sh` applies it once, at the launch seam:

| Seam | Composed shell command |
|------|------------------------|
| dispatch pane worker (`launchPane`: split, window, and the geometry-floor manual-window demotion) | `WithInteractiveShell(resolvedCmd)` — applied once before the shape branch; no shell fallback |
| `fab pane open` | `WithInteractiveShell(resolvedCmd)`; no shell fallback |
| headless worker (`dispatch.WrapperArgv`) | `sh -c '[timeout -s HUP N ]${SHELL:-/bin/sh} -i -c '\''<cmd>'\'' < prompt > log 2>&1; echo $? > exit'` |
| `fab batch new`, `fab batch switch` | `WithInteractiveShell(WithShellFallback(<gig start argv, env-prefixed> <quoted prompt>))` → `${SHELL:-/bin/sh} -i -c 'NAME="$REF" <agent> <prompt>; exec "$SHELL"'` — gig's env references and the fallback both inside the wrap |

Not wrapped: `gig start`/`gig run` (gig replaces itself with the CLI in the caller's own shell), stage hooks (user commands, not CLI launches), and the `rk operator` launch (rk owns that launch). The dispatch record's `spawn_cmd` and `fab dispatch resolve -o yaml`'s `dispatch.command` stay the **unwrapped** resolved command (gig's quoted argv) — the wrap is a constant launch mechanism, not CLI resolution.

A project config that hand-wraps its own `interactive_command`/`headless_command` in `${SHELL:-/bin/sh} -i -c '…'` still works — the wrap nests and the rc files are sourced twice — but the per-repo wrap is unnecessary. In a pane the interactive shell execs (bash, zsh) or forks and waits on (dash) the sole `-c` command, so the CLI becomes the pane's foreground process once it starts and the pane still dies with it; while the rc files load, the pane's foreground reads as the shell, which the readiness gate classifies `booting` (the gate is unchanged and text-free — it has no login-wall matching). One caveat: an rc that runs an external command in the foreground (`keychain`, a bare `sleep`) makes that command the pane's foreground for its duration, so the gate's takeover precondition can be satisfied before the agent has started (backlog [ow43]). In headless mode the `< prompt` redirect is applied by the outer `sh` to the interactive shell, and the [headless launch](/runtime/dispatch.md#requirement---headless-is-the-explicit-opt-out---pane----headless-is-a-usage-error) delivers it using the selected gig prompt mode. The exit file holds the command's exit code; shell startup noise (bash's `no job control in this shell`, rc-file output) can precede the CLI's output in `{stage}.log` — the result file, not the log, is the success token. **Limitation — POSIX shells only:** on the tmux paths `${SHELL:-/bin/sh}` is expanded by tmux's default-shell, so a non-POSIX default-shell (fish, nushell) rejects the syntax and the launch fails; a non-POSIX `$SHELL` would likewise interpret the quoted command itself. No shell detection is attempted.

#### Scenario: a dispatch worker needs an rc-exported token

- **GIVEN** `CLAUDE_CODE_OAUTH_TOKEN` is exported only in `~/.zshrc` and `$SHELL` is zsh
- **WHEN** `fab dispatch open` or a headless `fab dispatch start` launches a claude worker
- **THEN** the worker runs under `zsh -i -c '<cmd>'`, sees the token, and boots authenticated, with `spawn_cmd` still recording the unwrapped command

#### Scenario: an interactive spawn's agent exits

- **GIVEN** `fab batch new` opened its tab under bash, zsh, or dash
- **WHEN** the agent exits
- **THEN** the same interactive shell runs `exec "$SHELL"` and the pane stays alive as the user's shell in the same cwd

### Requirement: The printed-prompt trap has a probe-and-retype recovery

A `/command` visible at an agent's `❯` prompt MAY be *printed output* rather than a live input buffer, in which case Enter submits nothing — a silent no-op indistinguishable on screen from a pane about to run the command. The recovery SHALL be: send a literal harmless sentinel (e.g. `XYZTEST`) with no Enter → re-capture (sentinel appended ⇒ the buffer is live; absent ⇒ printed output) → clear the line with `C-u`, retype, send Enter → **confirm delivery** by re-capturing for a working indicator (spinner / thinking line / the agent's own turn start). "The send call succeeded" and "the agent received the command" are independent facts; only the post-send capture establishes the second. `fab pane deliver <pane> (--text <string> | --prompt-file <path>)` mechanizes the whole choreography — readiness probe → `C-u` → literal type → wrap-tolerant echo-verify → Enter → screen-advance confirm, with one retry — addressed by pane id; a consumer that can use the binary runs it instead of hand-rolling the sequence, and the manual probe remains the fallback where it cannot. For plain message sends, `rk mux send` (when rk is present) mechanizes the probe itself — baseline capture → bracketed paste → novelty echo probe → probe-gated Enter; a probe failure stages the text, warns on stderr, and exits 1 (re-capture and decide — never blind-resend).

#### Scenario: a send that appears to land but does nothing

- **GIVEN** a pane displaying a `/command` at its prompt with no spinner after Enter
- **WHEN** the consumer applies the delivery probe
- **THEN** it re-establishes a live buffer via `C-u` + retype and confirms delivery from a working indicator, instead of re-sending blind

### Requirement: Peek reads two independent axes; capture is the universal fallback

Peeking SHALL read output and agent state as separate axes: output via `rk mux capture <pane> [-l N] [--json|--raw]` (`-l N` returns the last N lines, `--raw` the bare captured text, `--json` the metadata wrapper with the pane's reconciled agent state); state via the pane's `@rk_pane_agent_state` option (surfaced by `fab pane map`'s Agent column and `rk mux capture --json`'s reconciled agent-state fields). A wide capture window (`-l 50`+) compensates for line wrapping when scanning for a prompt. **Pending-prompt classification** — "is this pane blocked on a prompt, and what shape of answer does it want?" — rides `rk mux capture <pane> --lines 40 --classify --json`, which reports a pending-prompt class (yes/no, numbered menu, colon prompt, open question, press-key, or `none` with a reason) plus the matched line; the classification contract is tool-owned (`rk skill`). Process-tree inspection rides `rk mux process <pane> [--json]` (a live agent pid from `@rk_pane_agent_state` classifies its node `agent` authoritatively), and pane removal rides the agent-state-gated `rk mux kill <pane>` (`--force` skips the gate). fab's own `fab pane capture`/`kill`/`process` are dispatch-internal — kept for the rk-less pane arm (see [pane-commands.md](/runtime/pane-commands.md)).

**State-writer caveat — uninstrumented panes read unknown.** fab is a pure *consumer* of `@rk_pane_agent_state`; the writer is run-kit's `rk agent setup` global agent-harness hooks, which cover **Claude Code, Codex, Copilot, Gemini, and OpenCode**. The unknown case is therefore an **uninstrumented pane** — no `rk agent setup` in that environment, or a harness those hooks do not cover — not a non-claude one. Such a pane reports `—` (unknown), indistinguishable from "no state". Instrumentation is a property of the environment, not of the CLI, so a claude pane is no exception. State reads are an optimization on instrumented panes, not a portable signal: **capture is the universal fallback**, and a flow MUST NOT be gated on a non-unknown state read.

#### Scenario: peeking at a pane in an environment without `rk agent setup`

- **GIVEN** a pane running any instrumentable harness on a machine where `rk agent setup` never ran
- **WHEN** a consumer reads its agent state
- **THEN** the state reads `—` (unknown) and the consumer falls back to capture rather than treating unknown as a failure

### Requirement: Await has no completion callback — poll or have the worker announce

There SHALL be no cross-CLI equivalent of the Agent-tool "sub-agent finished, here is its result" callback when driving a CLI in a pane. The available signals are (1) **`rk mux await`** — `rk mux await <pane> [--until <states>] [--file <path>] [--timeout <secs>]` (and the composed `rk mux send --await`) mechanizes the wait over exactly these signals — report words `idle` / `waiting` / `file` / `running` (timeout expired) / `gone` (the pane died mid-wait; exit 1 under rk's toolkit codes) — the preferred mechanized wait a consumer runs instead of hand-rolling a poll loop (the full await contract is tool-owned, `rk skill`; [pane-commands.md](/runtime/pane-commands.md) records why the fab-side verbs were retired); (2) **poll** — when no `await` signal fits (e.g. a completion signal that is a screen pattern), loop capture (plus the state read, where instrumented) on a fixed unhurried cadence until a completion signal the consumer *defined* appears; and (3) **worker announcement** — instruct the worker in its prompt to run a notification as its last act (e.g. `rk notify`, fail-silent), converting polling into an event at the cost of depending on the worker honoring the instruction. Asking for an **artifact** (a file at a named path) is preferred over a screen pattern: a file's presence is unambiguous, survives scrollback, and is readable without the pane.

### Requirement: The CLI dictionary points to gig definitions

Half B SHALL provide entries for Claude Code, Codex, Antigravity, and Kimi. Each entry points to `gig clis show <cli>` for argv, prompt mode, model and effort fills, and capabilities, and to `gig models <cli>` and the installed CLI for model discovery. The entries record only observed CLI quirks, including trust walls and input echo behavior. The Codex MCP bridge recipe lives alongside the entries. The dictionary's exec contract governs foreground ownership for `start`. See [CLI definitions and presets](/runtime/clis-and-profiles.md). (o6ke)

#### Scenario: Resolving a Codex invocation and model

- **GIVEN** a caller needs Codex's invocation form and an accepted model
- **WHEN** it reads the Codex dictionary entry
- **THEN** it uses `gig clis show codex` for the definition, `gig models codex` for discovery, and `codex exec --help` for the installed argument forms

### Requirement: The codex MCP bridge is `codex mcp-server`

The dictionary SHALL carry the codex MCP-bridge recipe as session configuration only — fab ships nothing for it. Registering codex as a stdio MCP server inside a claude session turns cross-CLI work into ordinary tool use with full context retained on both sides, instead of piping temp files and reading terminal scrollback. The server subcommand is **`codex mcp-server`** (starts codex *as* a stdio MCP server); **`codex mcp` is a different subcommand** that *manages* the external MCP servers codex itself connects to (list/add/remove/login). The recipe capability-probes the installed binary (`codex --version`, then confirm `codex mcp-server` in `codex --help`) before relying on it. Bridging is preferred when the goal is a *conversation* (asking codex about a diff, iterating on its answer); pane-driving is preferred for a *long-running autonomous task* to watch and steer.

## Design Decisions

### Agent Primitives Extracted into an Opt-In `_cli-agents` Helper
**Decision**: The generic spawn / pre-send-validation / delivery-probe / peek / await mechanics live in `_cli-agents.md`, declared opt-in via `helpers:`, so any orchestrating skill references those sections instead of restating them.
**Why**: How to spawn an agent CLI, deliver a prompt into its TUI, peek at it, and wait for it is generic knowledge with many potential consumers, so it belongs somewhere loadable rather than inside a 700-line caller skill only that caller can read — otherwise every cross-CLI moment reinvents it, and the printed-prompt/send-keys trap in particular is a recurring, expensive failure to rediscover. A helper is the cheapest home: markdown only, no new binary, no behavior change to any existing spawn or dispatch path, and it gives an interactive stage-dispatch adapter a primitive layer to build on rather than forcing a second extraction.
**Rejected**: Adding the mechanics to the always-load layer (every skill would pay for content few need — `_cli-*` helpers are opt-in and always-load stays lean); copying the procedures into a second file (the duplicate-truth failure the sweep rules exist to prevent); a standalone agent-orchestration tool (deferred — the one-helper-plus-markdown-dictionary shape keeps a later move cheap).
*Introduced by*: 260805-nvad-cli-agents-helper-provider-spawn

### Gig Owns CLI Invocation Definitions
**Decision**: `gig clis show <cli>` is the authoritative read for invocation grammar, prompt transport, fills, and capabilities. The markdown dictionary carries observed quirks and pointers to installed model discovery. It also carries the Codex MCP bridge recipe.

**Why**: The gig query exposes the same definitions launchers consume, including local overrides. Model discovery reflects the installed environment. The dictionary can describe what an agent actually encounters in a pane without carrying another invocation table.

**Rejected**: Copying gig's argv or model fills into the dictionary, which creates an independently maintained reference. Hardcoded catalogs and speculative quirks can send callers to unsupported invocations.

*Introduced by*: 260805-nvad-cli-agents-helper-provider-spawn
*Updated by*: 261204-o6ke-prose-sweep-cli-references

### The MCP Bridge Rides in the Dictionary as Recipe Text
**Decision**: Registering codex as an MCP server inside a claude session is documented as a recipe subsection in the dictionary — capability-probe, register `codex mcp-server`, converse through the resulting tools — with no fab machinery behind it.
**Why**: It is session configuration, not fab behavior: nothing in the kit needs to run, resolve, or validate it, so a recipe is the whole deliverable. Naming the correct subcommand explicitly is load-bearing because `codex mcp` and `codex mcp-server` are adjacent and only one starts codex as a stdio server.
**Rejected**: A fab subcommand or config surface for the bridge (machinery for something the harness's own MCP config already expresses); its own change phase (nothing to build).
*Introduced by*: 260805-nvad-cli-agents-helper-provider-spawn

### CLI Probes Ride the `fab pane open` → `ready` → `deliver` Flow
**Decision**: Ad-hoc CLI probes (the rpsr pre-ship probe, first-run wall discovery) run the three-command primitive flow — `fab pane open --cli <name>` → `fab pane ready <pane>` → `fab pane deliver <pane> --text` — instead of hand-rolled raw-tmux choreography.
**Why**: Every piece of the probe choreography (the readiness classifier, the wall-answering gate, the wrap-tolerant echo-verify) is mechanized in the binary; hand-rolling it with `tmux split-window` / `capture-pane` / `send-keys` per probe re-implements machinery that already exists and risks a divergent copy of the echo-verify.
**Rejected**: Hand-rolled tmux probes (re-implemented choreography per probe); record-bypass flags on the dispatch verbs (muddies the dispatch state machine for an ad-hoc use).
*Introduced by*: 260810-1lah-provider-generic-pane-verbs

### The Interactive Spawn Carries a `; exec "$SHELL"` Shell Fallback
**Decision**: Every interactive agent spawn carries the shell fallback, from whichever layer owns the spawn: fab-composed spawns — `fab batch new`/`switch` — append `; exec "$SHELL"` via `internal/spawn.WithShellFallback` to the agent command (after gig's env prefix, so the prefix still scopes the agent command only) and then wrap the whole string in `WithInteractiveShell`, so the fallback runs INSIDE the interactive shell that owns the terminal; operator-spawned agent windows ride `rk tab new`, where **rk** appends the fallback itself (the argv form never spells it). Either way the user's shell takes the pane over (same cwd) when the agent exits. On the fab side, one Go helper owns the suffix; no call site spells it literally.
**Why**: The atomic spawn avoids a shell-prompt readiness race, send-keys delivery, and alias/quoting detours while preserving the pane's cwd, scrollback, and tab position after exit. On Linux an rk-composed spawn's non-interactive wrapper remains the foreground process-group leader for the live child, so consumers use process-tree confirmation rather than treating `#{pane_current_command}` as ownership ground truth. (260902-ssyf-operator-liveness-process-tree)
**Rejected**: Opening a bare shell then `send-keys`-ing the agent command (a readiness race and a two-step choreography on every spawn, routed through the user's aliases/quoting); `remain-on-exit`/`respawn-pane` designs (a dead pane is not a terminal); using the wrapped pane's foreground command as the primary liveness signal (it reports the shell for an rk-composed wrapper's entire lifetime on Linux).
*Introduced by*: 260829-1xqx-agent-exit-shell-fallback

### Dispatch Pane Workers Carry No Shell Fallback
**Decision**: The shell fallback applies to interactive, human-typed-into spawns only; `fab dispatch open`, `fab pane open`, and the `pane.OpenWindow`/`pane.OpenSplitPane`/`pane.OpenPlainPane` creators they ride launch the composed `interactive_command` under the interactive-shell wrap with no fallback tail.
**Why**: The pane adapter's `running`/`done`/`orphaned` subset and `dispatch.reap_done` treat pane death as the worker's terminal event; a surviving fallback shell would read as a live worker, and nobody types into a reaped worker.
**Rejected**: Wrapping all spawns and re-deriving `orphaned` from `pane_current_command` (changes the adapter contract for no user-facing gain); a `--shell-fallback` flag on `fab pane open` (no consumer needs it).
*Introduced by*: 260829-1xqx-agent-exit-shell-fallback

### The Interactive-Shell Wrap Sits at the Launch Seams, Not in CLI Grammar
**Decision**: One helper, `spawn.WithInteractiveShell`, wraps the resolved CLI command wherever fab hands it to tmux or to `sh -c` — the dispatch pane launch, headless `WrapperArgv`, `fab pane open`, and the batch interactive spawns. The resolved command, the dispatch record's `spawn_cmd`, and `fab dispatch resolve -o yaml`'s `dispatch.command` stay unwrapped, and the readiness gate stays text-free.
**Why**: The missing env is a property of how fab launches, not of any CLI's grammar, so one seam covers every CLI — built-in, user-defined, and overridden — and every launch path, and the record keeps documenting the CLI command that ran. A constant mechanism applied at the seam also keeps `{model}`/`{effort}` token-drop out of a quoted nested shell. Fixing the env removes the cause of a login wall; the gate keeps classifying only what it can see mechanically.
**Rejected**: Baking `${SHELL} -i -c` into the built-in `interactive_command`/`headless_command` strings (misses user-defined CLIs and overrides, and pushes placeholder substitution into a nested quote layer); "Not logged in" text matching in the readiness gate (treats the symptom, and the gate would still escalate); detecting and collapsing an already-wrapped command (fragile string sniffing — the nested double wrap works, only sourcing the rc twice); handling non-POSIX `$SHELL` by shell detection (new scope; documented as a limitation).
*Introduced by*: 261111-u1ev-launch-provider-interactive-shell

### The Shell Fallback Composes Inside the Interactive-Shell Wrap
**Decision**: For `fab batch new` and `fab batch switch` the composition is `WithInteractiveShell(WithShellFallback(<env-prefixed gig start argv> <prompt>))` — gig's env prefix and the `; exec "$SHELL"` tail both inside the wrap.
**Why**: The inner `-i` shell takes the terminal's foreground process group; with the fallback OUTSIDE the wrap, the outer non-interactive shell runs `exec "$SHELL"` from a group that no longer owns the terminal, and bash and zsh die on their first tty read after the agent exits, closing the pane (verified live under bash, zsh, and dash; the live `TestInteractiveSpawnFallbackKeepsThePane` fails under the outside order). Inside, the same interactive shell that owns the terminal takes the pane over. The env prefix inside the wrap is set after the rc files load, so an rc cannot clobber it, and it still scopes the agent command only.
**Rejected**: Fallback outside the wrap (kills the pane under bash/zsh).
*Introduced by*: 261111-u1ev-launch-provider-interactive-shell

### Shared Skill Rendering Uses the Receiving CLI
**Decision**: One pure Go function (`agent.SkillPrefix`) owns skill-prefix selection; the Go launchers render through it (batch uses the `skill_prefix` of gig's answer), gig's answer carries it as `skill_prefix` (echoed by `fab dispatch resolve`), and skill prose identifies the receiver itself (target-repo resolution for fresh spawns, process evidence for existing panes) and quotes the composed prompt once.
**Why**: Binary launchers and skill-driven routing require the same open-ended rule, while existing panes can differ from their sender and current repository defaults. The only prose consumer that needs the prefix already resolves the target repo through one `gig who session --json` call, so one resolution supplies both the session command and the prefix with no second resolver to drift.
**Rejected**: A CLI capability setting; per-caller Claude/Codex branches; blanket slash replacement; identifying existing receivers from sender configuration; a standalone `fab skill-prompt` renderer CLI (a second default-role resolver with its own failure semantics, plus a shell-quote/`eval` round-trip for a one-character decision).
*Introduced by*: 260908-tfzn-fix-agent-skill-prefix, 260908-gxbf-agent-yaml-skill-prefix
