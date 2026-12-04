---
name: _cli-agents
description: "Agent CLI interaction reference for spawning, verified delivery, pane inspection, waiting, and per-CLI quirks."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Agent CLI Interaction Reference

> Load on demand via `helpers: [_cli-agents]` or a point-of-use read.

## Contents

- Scope Boundary
- Half A — Agent-Interaction Procedures
  - Spawn Composition
    - Skill Prompts
  - Pre-Send Validation
  - Delivery Probe (the printed-prompt trap)
  - Peek
  - Await
- Half B — CLI Dictionary
  - Dictionary Discipline
  - claude
  - codex
  - agy
  - kimi
  - Codex MCP Bridge (recipe)

## Scope Boundary

This helper owns agent-CLI interaction. The caller chooses the repo, branch, change, confirmation requirements, and wait or retry budget. Use `gig skill` for role resolution and command composition, `rk skill mux` for pane messaging and inspection commands, and `_cli-fab-pane.md` § fab pane for the fab primitives. Fab deploys the portable `.agents/skills/<skill>/SKILL.md` form for agy and kimi, which both discover it natively.

## Half A — Agent-Interaction Procedures

### Spawn Composition

Resolve a launch with gig from the target repo. Use `gig who <role> --json` for the role's composed `result.command.start` argv and environment references. `gig start <role>` launches in the current terminal, while `gig run <role>` takes a headless prompt on stdin. For a specific CLI, resolve the session role with `--cli <name>` so gig still supplies the CLI's fills. Model and effort overrides apply to that query or invocation only. For a pipeline stage, use `fab dispatch resolve <stage> -o yaml` and see `_cli-fab-pane.md` § fab dispatch resolve. Config retirement is documented in `_cli-fab-lifecycle.md` § fab config.

**Open it in a pane.** Run `fab pane open --cli <name> [--role <role>] [-c <dir>]`. Use the returned pane ID with `fab pane ready <pane>`. Inspect a parked screen and re-probe after resolving the wall. When the report is `ready`, use `fab pane deliver <pane> --text "<prompt>"`. To probe a CLI, use this flow with a test prompt and record the actual first-run walls. See `_cli-fab-pane.md` § fab pane for output forms and mechanics.

For a prompt that can be passed at spawn time, use the composed argv:

```sh
rk tab new [--session =<session>] --cwd <dir> --name <name> --ready --json -- <composed-argv…> ["<initial-prompt>"]
```

- Pass literal argv tokens after `--`. Pass a supported interactive initial prompt as one trailing token. For skill prompts, embed one leading invocation. A second command joined with `&&` becomes text in the first invocation's arguments. Execute a prerequisite separately or send a second prompt after the first completes.
- Read `result.session`, `session_rung`, `window_id`, `pane_id`, and `ready` in the JSON receipt. An exact session selector is `--session =S`. For a non-ready verdict, inspect the pane before submitting.
- `rk tab new` supplies the interactive shell fallback after the agent exits. Keep it for interactive tabs and let dispatch workers close so liveness remains meaningful. See `_cli-fab-pane.md` § Interactive-shell launch for fab's launch contract.
- Spawn-time prompting has no receipt from the agent. Use `open`, `ready`, and `deliver` when receipt matters. For stage-worker sequencing, see `_dispatch.md` § CLI-Adapter Dispatch and `_cli-fab-pane.md` § fab dispatch.

#### Skill Prompts

1. **Identify the receiver.** For a fresh launch, use `result.skill_prefix` and the command from a single gig query in the target directory or from a single `fab dispatch resolve … -o yaml` response. For an existing pane, identify the interactive CLI through its live process tree (see § Peek), including a CLI under a wrapper. Treat launch defaults, model labels, screen text, and nested tool processes as insufficient evidence. The explicit skill prefix is `$` for Codex and `/` for other or unknown receivers.
2. **Compose one prompt.** Render `<prefix><skill>[ <arguments>]` with arguments verbatim. Pass it as one argv token at spawn or through `rk mux send <pane> "<prompt>"` after § Pre-Send Validation. Protect a literal Codex `$` prefix from expansion by the invoking shell.
3. Apply prefixes only to explicit skill invocations. Send ordinary prompts, answers, keys, `Read <path> and execute it.` pointers, and native controls such as `/loop` and `/clear` in their own input forms.

### Pre-Send Validation

1. **Refresh pane identity.** Use `fab pane map [--all-sessions] [--json]` to check that the pane and socket are current.
2. **Match intent to state.** Route an unattended command to an idle agent. Use `rk mux send --answer` for a question on a waiting agent after checking the current screen with § Peek. Leave active agents to finish. Unknown state can still allow a send with a warning, so capture before acting. See `rk skill mux` for the gate, explicit override, and named-key inputs. See `_cli-fab-pane.md` § Agent state for the state convention.
3. **Clear pane mode before raw input.** Use `tmux [-L <server>] display-message -p -t <pane> '#{pane_in_mode}'`. If it prints `1`, run `tmux [-L <server>] send-keys -X -t <pane> cancel` before typing. A mode can consume keys while the send reports success. Unconditional cancel errors outside a mode. A read-only tmux client can permit the mode command while ordinary typing remains blocked. Fab delivery and current `rk mux send` apply the mode check internally.

### Delivery Probe (the printed-prompt trap)

A slash command visible after a prompt glyph can be printed output. Enter then submits nothing. For fab's verified delivery see `_cli-fab-pane.md` § fab pane → § deliver. With `rk mux send`, a failed probe can leave text staged. Inspect the pane before retrying so a second paste cannot duplicate it. See `rk skill mux` for the send report words.

When driving raw tmux, follow § Pre-Send Validation and use this recovery:

1. Type a literal harmless sentinel such as `XYZTEST` without Enter.
2. Capture the pane and look for the sentinel in the composer. An echo appended to the visible command shows a live input buffer.
3. Clear the line with `C-u`, type the intended command, and press Enter.
4. Capture again and confirm a working indicator such as a spinner, thinking line, or turn start. A successful send call alone gives no confirmation. Inspect the screen before sending again.

### Peek

- **Screen:** `rk mux capture <pane> [-l N] [--json|--raw]`. Use a wider tail (for example `-l 50`) when wraps can hide the prompt. Accept the bare JSON object or the object under `result` in an `ok: true` envelope. An `ok: false` envelope with `error` signals a failure.
- **State:** Use the Agent column in `fab pane map` or the reconciled state in `rk mux capture --json`. See `_cli-fab-pane.md` § Agent state. Capture is the fallback when a pane is uninstrumented or state is unknown.
- **Waiting question:** `rk mux capture <pane> --lines 40 --classify --json` provides the detected class and matching snippet. Use the screen or report to decide what input fits. See `rk skill mux` for its schema.
- **Process tree and removal:** `rk mux process <pane> [--json]` identifies the live harness, with the instrumented live PID taking precedence when available. Use the state-gated `rk mux kill <pane>` for removal and consult `rk skill mux` for refusal and override behavior.

### Await

Prefer a worker result artifact at a named path. Its presence survives scrollback and is readable even after the pane closes. When the worker's output contract cannot name an artifact, choose a detectable screen pattern or use pane state if instrumented.

- `rk mux await <pane> [--until <states>] [--file <path>] [--timeout <dur>]` waits for state or file. `rk mux send --await` composes send and wait. A `gone` report exits `1`. See `rk skill mux` for reports and timeout behavior.
- With only a screen pattern, capture at a fixed, unhurried interval for the chosen signal (for example the agent's summary line or a requested sentinel string).
- A worker can invoke `rk notify` as its last act when the caller requests a notification. Follow `_cli-external.md` § Delegation and binary gate.

## Half B — CLI Dictionary

### Dictionary Discipline

`gig clis show <cli>` owns argv, prompt mode, fills, and capabilities. Use `gig models <cli>` and the installed CLI's discovery surface when selecting a model. Use `gig preset` to pin a result or `--model` for a one-invocation choice. Record interactive quirks only after observing them.

**Exec contract** (the owner statement — point here, never restate): a CLI's `start` command MUST **exec its binary** so the CLI owns the pane foreground. A wrapper that leaves a shell in the foreground is unsupported. Readiness reports `booting` until the caller's allowance is spent and the run escalates.

### claude

- Invocation definition: `gig clis show claude`.
- Model discovery: `gig models claude`, then `claude --help` for the installed CLI's accepted model forms. For Agent-tool aliases see `_cli-fab-pane.md` § fab dispatch resolve.

### codex

- Invocation definition: `gig clis show codex`. Its headless entry is the `codex exec` subcommand.
- Model discovery: `gig models codex`, then `codex exec --help` for installed argument forms.
- For a multi-turn stdio connection, see § Codex MCP Bridge (recipe).

### agy

- Invocation definition: `gig clis show agy`. The `-p` headless flag requires a prompt argument and ignores stdin.
- Model discovery: `gig models agy`; `agy models` on the installed binary lists accepted IDs.
- A fresh workspace can show a trust prompt even if permission skipping was requested. Resolve it and re-probe before delivery. Trust is remembered for the exact path. A caller can pre-seed that path in `trustedWorkspaces` in `~/.gemini/antigravity-cli/settings.json`. Fab leaves the trust store to the CLI.

### kimi

- Invocation definition: `gig clis show kimi`. The `-p` flag requires a prompt argument and ignores stdin. Pairing it with `--yolo` fails with `Cannot combine --prompt with --yolo`; keep `--auto` for the interactive form too.
- Model discovery: `gig models kimi`. The installed configuration and `kimi --help` determine the local aliases and default.
- A fresh folder can park at `Trust this folder?`. Enter accepts this wall and the answer is remembered for that folder. Re-probe before delivery.
- Wrapped echoes can interleave vertical box rules (`││`) in a capture. See `_cli-fab-pane.md` § fab pane → § deliver for verification.

### Codex MCP Bridge (recipe)

For a multi-turn conversation from a Claude session to Codex:

1. Run `codex --version` and check for `codex mcp-server` in the installed `codex --help`.
2. Configure the Claude session to use `codex mcp-server` as a stdio MCP server. Use `codex mcp` when managing servers that Codex itself connects to.
3. Converse using the server's tools in Claude's tool list. Use § Half A for a long-running pane task that needs terminal observation and steering.
