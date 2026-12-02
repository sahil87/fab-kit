package spawn

import (
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/shellquote"
)

// DefaultSpawnCommand is the fallback interactive command Command returns when
// the default role's CLI resolves no interactive_command (or config.yaml
// cannot be read/parsed) — the fallback keys on the RESOLVED CLI, which the
// agent.session knob selects, not on the claude entry specifically. Its value is
// the built-in claude CLI's interactive command, re-exported from
// internal/agent (the CLI table's owner) so raw-consumer sites keep a
// single spelling. Like the
// underlying value it is a {model}/{effort} TEMPLATE — callers resolve it
// through WithProfile (template mode), which yields the same byte-identical
// command the former plain form produced via append mode.
//
// A var, not a const, because the string it re-exports is now parsed from
// the module-root embedded defaults.yaml (parsed by internal/agent) rather than written as a Go literal.
var DefaultSpawnCommand = agent.DefaultInteractiveCommand

// Command reads the default CLI's interactive command from the given
// config.yaml path via the shared internal/config loader (the single config.yaml
// parser).
//
// Deprecated: nothing launches through it any more — gig answers which command
// starts an agent (internal/gig); F2 deletes it with the legacy resolver.
// Returns clis.<default-role.cli>.interactive_command resolved over
// fab-kit's built-in CLI table, or DefaultSpawnCommand if it resolves empty
// or the file cannot be read/parsed. The path-based signature is kept because
// `fab agent --repo <path>` builds the path from an arbitrary repo root.
func Command(configPath string) string {
	cfg, err := config.LoadPath(configPath)
	if err != nil {
		return DefaultSpawnCommand
	}

	// The interactive command lives on the default role's CLI (which the
	// agent.session knob selects). Resolve the role to find which CLI, then
	// that CLI's interactive command.
	profile, err := agent.ResolveRole(cfg, agent.RoleDefault)
	if err != nil {
		return DefaultSpawnCommand
	}
	if prov, ok := agent.ResolveCLI(cfg, profile.CLI); ok {
		if prov.InteractiveCommand != "" {
			return prov.InteractiveCommand
		}
	}
	return DefaultSpawnCommand
}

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

// Placeholder tokens recognized in a templated spawn_command. Their presence
// (either one) switches WithProfile from append mode to template mode.
const (
	modelPlaceholder  = "{model}"
	effortPlaceholder = "{effort}"
)

// WithProfile injects the resolved model/effort into spawnCmd. It operates in
// one of two modes, selected by whether spawnCmd contains a placeholder:
//
//   - Template mode (spawnCmd contains "{model}" or "{effort}"): substitute
//     every occurrence of each placeholder with the resolved value. Template
//     mode is all-or-nothing — the presence of ANY placeholder disables the
//     append below entirely, so a value whose placeholder is absent from the
//     template is simply not injected (this prevents e.g. a Claude --effort
//     flag being appended to a codex command that only templated {model}).
//     CLI grammar therefore lives in the user's config, consistent with
//     the resolver's verbatim/no-validation philosophy.
//   - Append mode (no placeholder): today's behavior, byte-for-byte. Append
//     --model/--effort to the END of spawnCmd (last-wins), omitting each flag
//     when its value is empty; model before effort. Appending last is
//     deliberate: the configured spawn_command may already pin a --model/
//     --effort, and a trailing occurrence wins on the claude CLI (duplicate
//     --effort is accepted without a parse error), so the caller's deliberate
//     role choice overrides whatever the spawn_command defaulted to.
//
// An empty value mirrors the documented `empty ⇒ omit` convention (_preamble.md
// § Per-Stage Model Resolution): in append mode it omits the flag entirely; in
// template mode it triggers the empty-value token-drop rule (see resolveTemplate).
func WithProfile(spawnCmd, model, effort string) string {
	if IsTemplate(spawnCmd) {
		return resolveTemplate(spawnCmd, model, effort)
	}

	var b strings.Builder
	b.WriteString(spawnCmd)
	if model != "" {
		b.WriteString(" --model ")
		b.WriteString(model)
	}
	if effort != "" {
		b.WriteString(" --effort ")
		b.WriteString(effort)
	}
	return b.String()
}

// IsTemplate reports whether spawnCmd contains at least one placeholder, which
// switches WithProfile into template mode. Exported so resolution reporting can
// name the mode without duplicating the discriminator.
func IsTemplate(spawnCmd string) bool {
	return strings.Contains(spawnCmd, modelPlaceholder) ||
		strings.Contains(spawnCmd, effortPlaceholder)
}

// resolveTemplate substitutes {model}/{effort} in a templated spawnCmd.
//
// The two paths are structurally distinct:
//
//   - When BOTH substituted values are non-empty, substitution is a plain
//     strings.ReplaceAll over the RAW command string — the author's whitespace
//     (multi-space runs, tabs) is preserved exactly, because non-empty
//     substitution needs no token surgery.
//
//   - When at least one substituted value is EMPTY (the "inherit/omit" signal),
//     the command is tokenized on whitespace so a dangling flag can be dropped:
//     rather than leave e.g. `-m` or `model_reasoning_effort=`, we drop the
//     whitespace-delimited token containing the empty placeholder AND the
//     immediately preceding token when it begins with `-`. Surviving tokens are
//     rejoined with a single space (so whitespace-run preservation applies only
//     to the all-non-empty path above). This cleanly handles the common flag
//     shapes:
//
//     -m {model}                         → both tokens dropped
//     --model {model}                    → both tokens dropped
//     --model={model}                    → single token dropped (no preceding -flag)
//     -c model_reasoning_effort={effort} → the `...={effort}` token and `-c` dropped
//
// Grammar limits: the token-drop rule is quote-blind and covers only the four
// flag shapes above. A placeholder inside quotes (e.g. `"{model}"`), or one
// preceded by a valueless flag that begins with `-` (e.g. `--verbose {model}`
// with an empty model, or the argument separator `-- {model}`), is OUTSIDE the
// supported grammar — the empty-value drop would remove the wrong preceding
// token. Templated spawn_commands are expected to use plain value-carrying
// flags (`-m`, `--model`, `--model=`, `-c key=`).
//
// Quote-blindness has one consequence worth naming, because two built-ins now
// nest a shell (`sh -c 'kimi -m {model} -p "$(cat)"'`): a droppable placeholder
// must not be the LAST token of such a command, or the drop takes the closing
// quote with it. Both nested-shell built-ins put `-p "$(cat)"` after the
// placeholder, so the drop is always INTERIOR and the quoting survives — that
// ordering is load-bearing, not incidental.
func resolveTemplate(spawnCmd, model, effort string) string {
	// Whitespace-preserving fast path: taken when no placeholder that ACTUALLY
	// APPEARS in spawnCmd would substitute an empty value. Gating on the present
	// placeholders (not merely `model != "" && effort != ""`) means a command
	// carrying only {model} with a non-empty model still preserves its raw
	// whitespace even when effort is empty — the absent {effort} needs no
	// token-drop, so tokenizing (which collapses whitespace runs) is unwarranted.
	modelNeedsDrop := model == "" && strings.Contains(spawnCmd, modelPlaceholder)
	effortNeedsDrop := effort == "" && strings.Contains(spawnCmd, effortPlaceholder)
	if !modelNeedsDrop && !effortNeedsDrop {
		out := strings.ReplaceAll(spawnCmd, modelPlaceholder, model)
		return strings.ReplaceAll(out, effortPlaceholder, effort)
	}

	// Empty-value path: tokenize so a dangling flag can be dropped.
	tokens := strings.Fields(spawnCmd)
	out := make([]string, 0, len(tokens))

	for _, tok := range tokens {
		// A token may carry either or both placeholder flavors (e.g.
		// `--profile={model}-{effort}`), and the default branch substitutes
		// every occurrence of each; a token with no placeholder is kept verbatim.
		// Token-drop fires only when a placeholder present in the token has an
		// empty substitution value.
		switch {
		case strings.Contains(tok, modelPlaceholder) && model == "",
			strings.Contains(tok, effortPlaceholder) && effort == "":
			// Empty-value drop: drop this token, plus a preceding `-`-flag token.
			if n := len(out); n > 0 && strings.HasPrefix(out[n-1], "-") {
				out = out[:n-1]
			}
		default:
			// Substitute every occurrence of each placeholder (non-empty values;
			// an empty value here means the token has no placeholder of that kind).
			tok = strings.ReplaceAll(tok, modelPlaceholder, model)
			tok = strings.ReplaceAll(tok, effortPlaceholder, effort)
			out = append(out, tok)
		}
	}
	return strings.Join(out, " ")
}
