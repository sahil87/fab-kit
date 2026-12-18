---
name: _cli-external
description: "Fab integration reference for wt, idea, hop, tmux, and hexokit (HexoKit)."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# External CLI Tool Reference

## Contents

- Reference Model
  - Delegation and binary gate
  - The help-dump contract
  - Functional entry points
- wt (Worktree Manager)
- idea (Backlog Manager)
- hop (Multi-Repo Navigator)
- tmux
  - Commands
  - Usage Notes
- hexokit (HexoKit)
  - Pipeline escalation send
  - Agent messaging
  - Pane peek/kill/process

## Reference Model

Use `<tool> skill` for usage and `<tool> help-dump` or `<tool> <command> --help` for the command surface. The installed binary owns both.

### Delegation and binary gate

For informational reads, use `command -v <tool> >/dev/null 2>&1` before calling `wt`, `idea`, `hop`, or `hexokit`. If absent, skip silently. The `<tool> skill` bundle is static raw Markdown on stdout, with exit `0` and empty stderr on success. If the binary exists but the skill call fails or returns no content, silently use the hosted bundle. [wt](https://hexokit.com/wt/skill/) · [idea](https://hexokit.com/idea/skill/) · [hop](https://hexokit.com/hop/skill/) · [HexoKit](https://hexokit.com/docs/skill/)

### The `help-dump` contract

The gated command prints a single JSON envelope with `tool`, `version`, `schema_version`, and a recursive `root` node. A node carries `name`, `path`, `short`, `usage`, `text`, and `commands` (empty for a leaf). `aliases` is optional. The capture timestamp is supplied by the publisher, outside the binary payload.

### Functional entry points

The missing-`wt` diagnostic for batch launches includes `install it via: shll install wt (see https://shll.ai/install)`. See `_cli-fab.md` § fab batch for launch prerequisites and list paths.

## wt (Worktree Manager)

Worktree creation for Fab batch launches uses `wt`. Follow § Delegation and binary gate for the tool's branch and checkout forms.

## idea (Backlog Manager)

`idea` manages `fab/backlog.md`, the inbox for `/fab-new <id>`. The skill can resolve backlog IDs directly if the binary is absent. Follow § Delegation and binary gate for backlog syntax.

## hop (Multi-Repo Navigator)

`hop` locates registered repos. Follow § Delegation and binary gate for discovery usage.

## tmux

### Commands

```sh
tmux new-window [-t '<session>:'] -n <name> -c <dir> "<cmd>"
```

Without `-t`, the window lands in the ambient session.

### Usage Notes

- For panes across sessions, `fab pane map --all-sessions --json` includes each pane's own main-worktree root as `repo`, or `null` when unresolved.
- Use § Agent messaging and § Pane peek/kill/process for existing panes. See `_cli-agents.md` § Spawn Composition for opening agents with `hexokit tab new`.

## hexokit (HexoKit)

`hexokit` is the HexoKit command. Follow § Delegation and binary gate for its skill bundle and live environment queries. Resolve the server URL at use time with `hexokit url`. See `hexokit skill` § Where am I for session and pane discovery. [HexoKit skill](https://hexokit.com/docs/skill/#where-am-i)

### Pipeline escalation send (fab-owned)

Fab uses the fail-silent `hexokit notify` command for non-blocking escalation. See `_dispatch.md` § CLI-Adapter Dispatch for when to send.

```sh
hexokit notify "{change}: {summary} ({repo})" --title "Fab: strategic question"
```

### Agent messaging (fab-owned — pointer)

For `hexokit mux send` and `hexokit mux await` in skills, see `_cli-agents.md` § Pre-Send Validation and § Await. For command contracts, use `hexokit skill mux`.

### Pane peek/kill/process (fab-owned — pointer)

See `_cli-agents.md` § Peek for the uses of `hexokit mux capture`, `hexokit mux kill`, and `hexokit mux process`. For stage-worker use, see `_cli-fab-pane.md` § Pane dispatch requirements.
