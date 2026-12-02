// Package spawn wraps an agent launch command so it runs under the user's
// interactive shell (and, for interactive spawns, survives the agent's exit).
// Which command to run is gig's answer (internal/gig); this package only decides
// how a resolved command is handed to the shell.
package spawn

import (
	"github.com/sahil87/fab-kit/src/go/fab/internal/shellquote"
)

// WithInteractiveShell wraps a resolved CLI command so it runs under the
// user's interactive shell: `${SHELL:-/bin/sh} -i -c '<cmd>'`.
//
// Why: tmux runs a new-window/split-window shell-command through its
// default-shell `-c`, and headless dispatch runs the worker through a plain
// `sh -c` — both NON-interactive, so neither sources the user's interactive rc
// files (~/.zshrc, ~/.bashrc). Env exported only there (CLI auth tokens
// such as CLAUDE_CODE_OAUTH_TOKEN, PATH additions) would be missing and the
// CLI would boot unauthenticated or not be found. Running the command
// through `$SHELL -i -c` loads the rc first.
//
// `${SHELL:-/bin/sh}` is expanded by the OUTER shell (tmux's default-shell, or
// the headless wrapper's `sh -c`): the user's shell when $SHELL is set, `/bin/sh`
// when it is unset or empty. The command itself is single-quoted (via
// shellquote.Single: embedded single quotes use the close/escape/reopen idiom)
// and inserted UNEXPANDED, so everything inside it (`$(basename "$(pwd)")`,
// `"$(cat)"`) is evaluated by the inner interactive shell, after rc files have
// loaded.
//
// The interactive shell either execs a sole simple `-c` command (bash, zsh) or
// forks it into its own foreground process group and waits (dash) — either way
// the CLI becomes the pane's foreground process (`#{pane_current_command}`
// reads the CLI once started; while rc files load it reads the shell,
// which the readiness gate treats as booting — or briefly any external command
// the rc runs) and the pane still dies with the
// CLI. The wrap adds NO `exec "$SHELL"` tail — dispatch pane workers rely
// on pane death as their terminal event.
//
// Composition order for interactive spawns: the shell fallback goes INSIDE the
// wrap — WithInteractiveShell(WithShellFallback(cmd)) — so the same interactive
// shell that owns the terminal runs `exec "$SHELL"` after the agent exits. With
// the fallback OUTSIDE, the outer non-interactive shell runs it from a process
// group that no longer owns the terminal, and bash/zsh die on their first tty
// read, taking the pane with them. Any env prefix (the workers env) also goes
// INSIDE the wrap, so it is set after the rc files load and scopes the agent
// command only.
//
// There is no idempotence detection: an already-wrapped command (a repo that
// hand-wraps its interactive_command the same way) simply nests — the outer
// interactive shell runs the inner one, which runs the CLI. That works;
// it only sources the rc files twice, and the per-repo wrap is unnecessary.
//
// Limitation: the wrap assumes POSIX shells. On the tmux paths the outer
// `${SHELL:-/bin/sh}` is expanded by tmux's default-shell, so a non-POSIX
// default-shell (fish, nushell) rejects the `${VAR:-default}` syntax and the
// launch fails; a non-POSIX $SHELL would likewise interpret the quoted command
// itself. No shell detection is attempted.
func WithInteractiveShell(cmd string) string {
	return `${SHELL:-/bin/sh} -i -c ` + shellquote.Single(cmd)
}

// WithShellFallback appends the interactive-spawn shell fallback so the pane
// survives the agent's exit: the agent runs as the wrapper shell's foreground
// child (a two-command string defeats the wrapper shell's exec optimisation)
// and `exec "$SHELL"` takes the pane over afterwards, in the same cwd.
// Interactive spawns only — dispatch pane workers (pane.OpenWindow /
// pane.OpenSplitPane callers in dispatch_start.go, `fab dispatch open`,
// `fab pane open`) deliberately do NOT use it: their state machine treats
// pane death as the worker's terminal event. Callers compose it INSIDE
// WithInteractiveShell — WithInteractiveShell(WithShellFallback(cmd)) — see
// WithInteractiveShell for why the outside order kills the pane.
func WithShellFallback(cmd string) string {
	return cmd + `; exec "$SHELL"`
}
