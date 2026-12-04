# Plan: Fix `fab pane open` Splitting the Viewed Window Instead of the Invoker's

**Change**: 261204-vp94-pane-open-split-invoker-window
**Intake**: `intake.md`

## Requirements

### Runtime: `fab pane open` split target

#### R1: The plain split targets the invoking pane
When `fab pane open` takes the split shape (`$TMUX_PANE` non-empty and no `--server`), the spawn SHALL run `tmux split-window -t <$TMUX_PANE> -P -F '#{pane_id}' -c <dir> <cmd>`, so the new pane lands in the invoking pane's window regardless of which window any client is viewing. The split SHALL carry no size (`-l`), no direction flag, and no title.

- **GIVEN** a tmux session whose current (viewed) window is not the window of pane `%A`
- **WHEN** `fab pane open` runs from pane `%A` (`$TMUX_PANE=%A`, no `--server`)
- **THEN** the new pane is created in `%A`'s window
- **AND** the session's current window gains no pane

#### R2: The shape decision is unchanged
The split-vs-window decision SHALL stay exactly as before: split when `$TMUX_PANE` is non-empty and `--server` was not given; otherwise an unnamed `new-window` with no `-t`.

- **GIVEN** `$TMUX_PANE=%7` and `--server work`
- **WHEN** `fab pane open --cli kimi --server work` runs
- **THEN** the spawn is `-L work new-window -P -F #{pane_id} -c <dir> <cmd>` with no `-t`

- **GIVEN** `$TMUX_PANE` empty
- **WHEN** `fab pane open --cli kimi` runs
- **THEN** the spawn is an unnamed `new-window` with no `-t`

#### R3: `OpenPlainPane` takes the target pane
`pane.OpenPlainPane` and `plainPaneArgs` SHALL take the target pane id in place of the `split bool`: an empty target composes the unnamed `new-window`, a non-empty target composes the targeted `split-window`. The `OpenPlainPane` doc comment SHALL state that the split targets the invoker's pane explicitly because an untargeted `split-window` issued by a client-less subprocess resolves against the session's current window, not the invoker's.

- **GIVEN** `plainPaneArgs("%7", "/repo", "kimi --agent")`
- **WHEN** the argv is composed
- **THEN** it equals `split-window -t %7 -P -F #{pane_id} -c /repo kimi --agent`

#### R4: Docs describe the targeted split
The `fab pane open` cobra `Long` help, `src/kit/skills/_cli-fab-pane.md` § fab pane open, `src/kit/skills/_cli-agents.md`, and `docs/memory/runtime/pane-commands.md` SHALL describe the split as a plain split of the invoking pane (`-t $TMUX_PANE`), not "the current window".

- **GIVEN** a reader of any of those docs
- **WHEN** they look up where `fab pane open` splits
- **THEN** the doc names the invoking pane, with no "current window" wording

### Non-Goals

- `fab dispatch open` / `OpenSplitPane` / `splitArgs` — already targeted, untouched
- Output format, exit codes, `--json` shape — unchanged

### Design Decisions

#### Target the Plain Split at the Invoking Pane
**Decision**: `fab pane open`'s split passes `-t "$TMUX_PANE"` explicitly; `OpenPlainPane` takes the target pane id (empty = unnamed new window).
**Why**: `fab` runs as a subprocess with no tmux client of its own, so an untargeted `split-window` resolves against the session's current window — the one the user is viewing — and lands the pane beside an unrelated agent (observed on tmux 3.8). `$TMUX_PANE` is the invoker's pane and is already read for the shape decision; `fab dispatch open` targets its splits the same way.
**Rejected**: Relying on tmux's implicit current-pane resolution (it follows the viewer, not the caller); a `split bool` plus separate target parameter (a redundant, contradictable pair for a single caller).
*Introduced by*: 261204-vp94-pane-open-split-invoker-window

## Tasks

### Phase 2: Core Implementation

- [x] T001 In `src/go/fab/internal/pane/create.go`, change `OpenPlainPane(server string, split bool, dir, cmd string)` and `plainPaneArgs(split bool, dir, cmd string)` to take `target string` (empty → unnamed `new-window`; non-empty → `split-window -t <target>`), and rewrite the `OpenPlainPane` doc comment per R3 <!-- R1 R3 -->
- [x] T002 In `src/go/fab/cmd/fab/pane_open.go`, pass `$TMUX_PANE` as the target unless `--server` was set (empty otherwise), and update the `Long` help text to "a plain split of the invoking pane's window" <!-- R1 R2 R4 -->

### Phase 3: Integration & Edge Cases

- [x] T003 [P] In `src/go/fab/internal/pane/create_test.go`, update `TestPlainPaneArgs` (split argv carries `-t %7`, window argv stays unnamed with no `-t`; refresh its doc comment) and the `plainPaneArgs` calls in `TestPaneCreatorsNeverShellWrap` <!-- R3 -->
- [x] T004 [P] In `src/go/fab/cmd/fab/pane_open_test.go` `TestPaneOpen_SpawnShapes`, flip the in-pane subtest to require ` -t %7 ` (still no ` -l `), and assert the `--server` and outside-tmux subtests carry no ` -t ` <!-- R1 R2 -->
- [x] T005 Add a real-tmux regression test in `src/go/fab/internal/pane/create_test.go` (private socket via `tmuxSocketDir`, skipped without tmux): open a session, capture window 1's pane, create a second window so it is current, call `OpenPlainPane(server, pane1, dir, "sh")`, and assert the new pane's `#{window_id}` equals window 1's <!-- R1 -->

### Phase 4: Polish

- [x] T006 Update `src/kit/skills/_cli-fab-pane.md` § fab pane open and `src/kit/skills/_cli-agents.md` to say the split targets the invoking pane (`split-window -t $TMUX_PANE`); sweep for other "split of the current window" occurrences in `src/kit/`, `docs/specs/`, and `docs/site/` <!-- R4 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: From `$TMUX_PANE=%A` with no `--server`, the spawn argv is `split-window -t %A -P -F #{pane_id} -c <dir> <cmd>` with no `-l`, direction flag, or title
- [x] A-002 R3: `OpenPlainPane`/`plainPaneArgs` take a target pane id; empty composes the unnamed `new-window`, non-empty the targeted split
- [x] A-003 R4: Help text, `_cli-fab-pane.md`, `_cli-agents.md` describe the split as targeting the invoking pane

### Behavioral Correctness

- [x] A-004 R1: The real-tmux test proves the pane lands in the invoker's window when the session's current window differs

### Scenario Coverage

- [x] A-005 R2: `--server` (with `$TMUX_PANE` set) and empty `$TMUX_PANE` both still produce an untargeted unnamed `new-window`, covered by `TestPaneOpen_SpawnShapes`
- [x] A-006 R3: `TestPlainPaneArgs` pins both argv shapes

### Edge Cases & Error Handling

- [x] A-007 R1: The real-tmux test skips cleanly when tmux is unavailable and never touches the host tmux server (private socket, `$TMUX`/`$TMUX_PANE` scrubbed)

### Code Quality

- [x] A-008 Pattern consistency: New code follows naming and structural patterns of surrounding code (argv composer + runPaneCreator split, test helper reuse)
- [x] A-009 No unnecessary duplication: Existing utilities (`runPaneCreator`, `tmuxSocketDir`) reused
- [x] A-010 Readability: The `OpenPlainPane` comment states the corrected tmux behavior without narrating the old one
- [x] A-011 CLI ⇒ docs + tests: `_cli-fab-pane.md` updated and Go tests updated alongside the `.go` changes

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None. The fix removes the old split selector, and both pane creation paths still have callers.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Regression test lives in `internal/pane/create_test.go` beside `TestPlainPaneArgs` | Exercises `OpenPlainPane` directly; `tmuxSocketDir` is in the same package | S:80 R:95 A:85 D:80 |
| 2 | Confident | Memory `runtime/pane-commands.md` is updated at hydrate, not apply | Hydrate owns `docs/memory/` writes | S:70 R:90 A:90 D:80 |

2 assumptions (1 certain, 1 confident, 0 tentative).
