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

// EnvPrefix renders env as `NAME="$REF" ` assignments (sorted), each value kept
// inside double quotes so a `$NAME` reference expands in the shell that runs the
// command — after its rc files loaded. Empty env renders as "".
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
		fmt.Fprintf(&b, "%s=%q ", n, env[n])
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

// TemplateLine shell-joins an unsubstituted definition argv: like shellquote.Join
// but `{model}`-style placeholders stay bare so the template reads as written.
func TemplateLine(argv []string) string {
	words := make([]string, len(argv))
	for i, a := range argv {
		if probe := placeholderRE.ReplaceAllString(a, "x"); probe != a && shellquote.Word(probe) == probe {
			words[i] = a
			continue
		}
		words[i] = shellquote.Word(a)
	}
	return strings.Join(words, " ")
}
