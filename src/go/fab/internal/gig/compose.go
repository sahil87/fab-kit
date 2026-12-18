package gig

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/shellquote"
)

// Prompt-delivery modes of a gig CLI definition's `prompt` field.
const (
	promptStdin      = "stdin"
	promptArgument   = "argument"
	promptFlagPrefix = "flag:"
)

// catPrompt is how a headless worker reads the prompt as one shell argument: the
// launch wrapper redirects the prompt file into stdin, so `$(cat)` yields it.
const catPrompt = `"$(cat)"`

var (
	envNameRE  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	envValueRE = regexp.MustCompile(`^\$[A-Za-z_][A-Za-z0-9_]*$`)
)

// isEnvToggle reports whether val is one of gig's four closed lowercase boolean
// toggle literals ("0", "1", "true", "false"), non-secret by construction.
func isEnvToggle(val string) bool {
	switch val {
	case "0", "1", "true", "false":
		return true
	}
	return false
}

// ValidateEnv checks gig's env contract: names are shell identifiers and values
// are either `$NAME` references or one of the four closed boolean toggle
// literals ("0", "1", "true", "false"). Anything else is refused so arbitrary
// literal secrets and shell-injection payloads stay blocked; the rejected value
// is never echoed in the error.
func ValidateEnv(env map[string]string) error {
	names := make([]string, 0, len(env))
	for n := range env {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if !envNameRE.MatchString(n) {
			return fmt.Errorf("gig answered with env name %q, which is not a shell identifier; update gig or fab", n)
		}
		if !envValueRE.MatchString(env[n]) && !isEnvToggle(env[n]) {
			return fmt.Errorf("gig answered with env %s, which is not a $NAME reference or boolean toggle (\"0\", \"1\", \"true\", \"false\"); update gig or fab", n)
		}
	}
	return nil
}

// EnvPrefix renders env as sorted shell assignments: `$NAME` references as
// `NAME="$REF" ` (double-quoted so they expand in the inner interactive shell
// after rc files load) and every non-reference value — including boolean toggle
// literals ("0", "1", "true", "false") — single-quoted via shellquote.Single
// (`NAME='1' `) so it is never expanded. Empty env renders as "". ValidateEnv
// refuses non-toggle literals before they reach EnvPrefix; single-quoting
// arbitrary non-references stays as defense in depth.
func EnvPrefix(env map[string]string) string {
	if len(env) == 0 {
		return ""
	}
	names := make([]string, 0, len(env))
	for n := range env {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		if envValueRE.MatchString(env[n]) {
			fmt.Fprintf(&b, "%s=\"%s\" ", n, env[n])
		} else {
			fmt.Fprintf(&b, "%s=%s ", n, shellquote.Single(env[n]))
		}
	}
	return b.String()
}

// StartLine is the answer's interactive launch as one shell line: env prefix,
// shell-quoted start argv, then each passthrough argument quoted. It is "" when
// the answer has no start command.
func StartLine(a Answer, passthrough []string) string {
	return line(a, a.Command.Start, passthrough, "")
}

// RunLine is the answer's headless launch as one shell line, with the prompt
// delivered per the answer's prompt mode. It is "" when the answer has no run
// command.
func RunLine(a Answer, passthrough []string) string {
	return line(a, a.Command.Run, passthrough, promptSuffix(a.Command.Prompt))
}

func line(a Answer, argv, passthrough []string, suffix string) string {
	if len(argv) == 0 {
		return ""
	}
	out := EnvPrefix(a.Env) + shellquote.Join(argv)
	for _, p := range passthrough {
		out += " " + shellquote.Single(p)
	}
	return out + suffix
}

// promptSuffix is what a headless command ends with so the prompt (on stdin)
// reaches the CLI: nothing for stdin, the prompt for argument, flag plus prompt
// for flag:<name>.
func promptSuffix(mode string) string {
	switch {
	case mode == promptArgument:
		return " " + catPrompt
	case strings.HasPrefix(mode, promptFlagPrefix):
		if flag := strings.TrimPrefix(mode, promptFlagPrefix); flag != "" {
			return " " + shellquote.Word(flag) + " " + catPrompt
		}
	}
	return "" // stdin, or an unknown mode: the wrapper's stdin redirect delivers it
}

var placeholderRE = regexp.MustCompile(`\{[a-z_]+\}`)
