# Intake: Fix `fab pane open` Splitting the Viewed Window Instead of the Invoker's

**Change**: 261204-vp94-pane-open-split-invoker-window
**Created**: 2026-12-04

## Origin

> /fab-new vp94

One-shot invocation from backlog item `[vp94]` (`fab/backlog.md`), recorded 2026-12-04:

> (BUG) `fab pane open` splits whichever window the user is viewing, not the window of the pane that ran it. `plainPaneArgs` in src/go/fab/internal/pane/create.go composes `split-window -P -F <fmt> -c <dir> <cmd>` with no `-t`. The comment on `OpenPlainPane` says tmux resolves the current pane from the invoking client; in practice the split lands in the session's current window. Observed 2026-12-04 on tmux 3.8: panes opened by `fab pane open --cli codex` from a pane in window riff-qol-u7 appeared in window riff-qol-u8 while the user was viewing that tab, splitting another agent's pane there (screen recording; the user then confirmed the panes followed whichever tab was in view). `fab dispatch open` is not affected: `splitArgs` passes `-t <target>`. FIX: pass `-t "$TMUX_PANE"` in the plain split (the cmd layer already reads it, src/go/fab/cmd/fab/pane_open.go:113), correct the comment, and add a test that opens from a pane whose window is not the session's current one.

No prior design conversation; the backlog entry carries the diagnosis and the fix.

## Why

**Problem.** `fab pane open --cli <name>` run from inside a tmux pane is documented to spawn "a plain split of the current window" — meaning the invoker's own window. The split argv carries no `-t` target:

```go
// src/go/fab/internal/pane/create.go — plainPaneArgs
return []string{verb, "-P", "-F", "#{pane_id}", "-c", dir, cmd}
```

`fab` runs as a subprocess with no attached tmux client of its own, so tmux resolves an untargeted `split-window` against the **session's current window** — the window the user is looking at — not the window of the pane that ran the command. When an agent in window A runs `fab pane open` while the user is viewing window B, the new pane splits window B, landing next to (and squeezing) an unrelated agent's pane. Observed 2026-12-04 on tmux 3.8 (windows `riff-qol-u7` → `riff-qol-u8`, confirmed on a screen recording).

**Consequence if unfixed.** Every agent-driven `fab pane open` (the CLI-probe recipe in `_cli-agents.md`, ad-hoc agent spawns) is placed by whatever tab the human happens to be viewing. Panes appear in the wrong worktree's window, cramp other agents' panes, and the pane id returned to the caller points at a pane the caller cannot see beside itself. The more agents run in parallel, the more likely it is.

**Why this approach.** The cmd layer already reads `$TMUX_PANE` to decide the split shape (`pane_open.go`: `split := os.Getenv("TMUX_PANE") != "" && !serverSet`). Passing that same pane id as `-t` makes tmux split exactly the invoker's pane, independent of any client's view — the same mechanism `fab dispatch open` already uses (`splitArgs` passes `-t <target>`), which is why dispatch is not affected. No new flag, no new env read, no placement policy.

## What Changes

### 1. `internal/pane/create.go` — target the plain split

Replace the `split bool` parameter of `OpenPlainPane` / `plainPaneArgs` with the target pane id; an empty target keeps the unnamed new-window shape, a non-empty target produces a targeted split:

```go
// OpenPlainPane(server, target, dir, cmd string) (paneID string, err error)
func plainPaneArgs(target, dir, cmd string) []string {
	if target == "" {
		return []string{"new-window", "-P", "-F", "#{pane_id}", "-c", dir, cmd}
	}
	return []string{"split-window", "-t", target, "-P", "-F", "#{pane_id}", "-c", dir, cmd}
}
```

Still: no size (`-l`), no direction flag, no title — the split stays tmux's default plain split, placement remains dispatch policy. Only the target is added.

Correct the `OpenPlainPane` doc comment: drop the claim that "split-window with no -t: tmux resolves the current pane from the invoking client"; state instead that the split targets the invoker's own pane (`$TMUX_PANE`, passed in by the cmd layer) because an untargeted `split-window` from a client-less subprocess resolves against the session's *current* (viewed) window, not the invoker's.

### 2. `cmd/fab/pane_open.go` — pass `$TMUX_PANE` as the target

```go
// A pane id is meaningless cross-socket, so --server always opens a window;
// only an invoker that IS a tmux pane on the target server gets the split,
// and the split targets that pane explicitly.
target := ""
if !serverSet {
	target = os.Getenv("TMUX_PANE")
}
paneID, err := pane.OpenPlainPane(server, target, absDir, spawn.WithInteractiveShell(resolvedCmd))
```

The shape decision is unchanged: `$TMUX_PANE` set and no `--server` → split; otherwise → unnamed new window. Update the cobra `Long` text "a plain split of the current window" → "a plain split of the invoking pane's window" (same meaning, now unambiguous).

### 3. Tests

- **`internal/pane/create_test.go` `TestPlainPaneArgs`**: the split argv becomes `{"split-window", "-t", "%7", "-P", "-F", "#{pane_id}", "-c", "/repo", "kimi --agent"}`; the empty-target case stays the unnamed `new-window`. Update the test's doc comment (it currently asserts the split "carries no target"). Still assert no `-l` and no `-n`. `TestPaneCreatorsNeverShellWrap`'s `plainPaneArgs` calls move to the new signature.
- **`cmd/fab/pane_open_test.go` `TestPaneOpen_SpawnShapes`** "inside a tmux pane spawns a plain split": with `TMUX_PANE=%7`, assert the spawn carries `-t %7` (currently it asserts there is NO ` -t `) and still no ` -l `. The `--server` subtest keeps asserting an untargeted `new-window` even with `TMUX_PANE=%7`.
- **New real-tmux regression test** in `internal/pane` (using the existing private-socket `tmuxSocketDir` helper and its `$TMUX`/`$TMUX_PANE` scrub contract, `pane_test.go`): start a detached session, note its first window's pane (`%A`), create a second window so it becomes the session's **current** window, then call `OpenPlainPane(server, "%A", dir, "sh")` and assert via `display-message -p -t <new-pane> '#{window_id}'` that the new pane's window equals `%A`'s window, not the current one. This reproduces the bug without the fix (the untargeted split lands in the current window) and passes with it. Skip when `tmux` is not on PATH, per the existing real-tmux tests' convention.

### 4. Docs (kit reference)

`src/kit/skills/_cli-fab-pane.md` § `fab pane open` (line ~77) and `src/kit/skills/_cli-agents.md` (line ~70): "a **plain split** of the current window" → "a **plain split** of the invoking pane (`split-window -t $TMUX_PANE`)". Per the constitution, a changed command behavior updates its CLI reference partial.

## Affected Memory

- `runtime/pane-commands`: (modify) § Subcommand `fab pane open` **Spawn shape** — the split targets the invoker's pane (`-t $TMUX_PANE`) rather than "the current window"; § Shared Pane Package `OpenPlainPane` description (target-pane parameter). Add a Design Decision recording why the split must be explicitly targeted (client-less subprocess resolves an untargeted split against the session's viewed window).

## Impact

- `src/go/fab/internal/pane/create.go` — `OpenPlainPane`, `plainPaneArgs` signature + comment
- `src/go/fab/cmd/fab/pane_open.go` — pass `$TMUX_PANE` as target; `Long` help text
- `src/go/fab/internal/pane/create_test.go`, `src/go/fab/internal/pane/pane_test.go` (or a new `create_tmux_test.go`) — argv test update + real-tmux regression
- `src/go/fab/cmd/fab/pane_open_test.go` — spawn-shape assertion flips
- `src/kit/skills/_cli-fab-pane.md`, `src/kit/skills/_cli-agents.md` — wording
- `fab dispatch open` / `OpenSplitPane` / `splitArgs` untouched (already targeted). No change to output format, exit codes, JSON shape, or the split-vs-window decision.

## Open Questions

None — the backlog entry specifies the diagnosis, the fix, and the regression test.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Fix by passing `-t "$TMUX_PANE"` on the plain split | Specified verbatim in backlog vp94; mirrors `fab dispatch open`'s already-targeted `splitArgs` | S:95 R:90 A:95 D:95 |
| 2 | Certain | Split-vs-window decision unchanged (`$TMUX_PANE` set and no `--server` → split; else unnamed window) | Bug is only about which window the split lands in; `--server` rule documented in memory and `_cli-fab-pane.md` | S:90 R:90 A:95 D:95 |
| 3 | Confident | Replace `OpenPlainPane`'s `split bool` with a `target string` (empty = new window) | Single caller; a bool plus a target would be a redundant, contradictable pair. Internal API only | S:60 R:85 A:80 D:70 |
| 4 | Certain | Regression test uses a real private-socket tmux server (two windows, current ≠ invoker's), skipped without tmux | Backlog asks for a test opening from a pane whose window is not the current one; `tmuxSocketDir` + real-tmux test precedent exists in `internal/pane/pane_test.go` | S:75 R:90 A:80 D:75 |
| 5 | Certain | Update `_cli-fab-pane.md` and `_cli-agents.md` wording plus `runtime/pane-commands` memory | Constitution requires CLI reference updates for changed command behavior; memory currently says "current window" | S:70 R:90 A:85 D:80 |
| 6 | Certain | No size, direction, or title added to the plain split | Placement and titling are dispatch policy (pane-commands.md Design Decision rejects worker-column placement on `fab pane open`) | S:85 R:90 A:95 D:95 |

6 assumptions (5 certain, 1 confident, 0 tentative, 0 unresolved).
