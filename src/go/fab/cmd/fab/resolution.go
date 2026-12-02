package main

import (
	"fmt"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/shellquote"
)

// resolutionRequest is the normalized addressing/output intent shared by the
// two CLI surfaces. Cobra owns environment reads and flag supplied-ness; this
// composer owns every answer-to-resolution assembly step.
type resolutionRequest struct {
	Selector     string // what was typed
	Kind         string // stage | role | cli
	Role         string // the gig role asked for
	Dir          string // working directory of the gig calls ("" = current)
	Overrides    gig.Overrides
	Headless     bool
	Passthrough  []string
	Template     bool   // fetch the unsubstituted template (`gig clis show`): only -o yaml and -t need it
	Dispatch     bool   // project the dispatch rung
	DispatchMode string // dispatch.mode preference
	TmuxEnv      string
}

// composeAgentResolution is the single assembly site for agent.Resolution: one
// `gig who` answer becomes the profile, the launch command, the template, the
// provenance and (on request) the dispatch rung. It also returns the answer for
// callers that launch from it.
func composeAgentResolution(client gig.Client, request resolutionRequest) (agent.Resolution, gig.Answer, error) {
	answer, err := client.Who(request.Dir, request.Role, request.Overrides)
	if err != nil {
		return agent.Resolution{}, gig.Answer{}, err
	}

	command := launchLine(answer, request.Headless, request.Passthrough)

	resolution := agent.Resolution{
		Selector: request.Selector,
		Kind:     request.Kind,
		Role:     answer.Role,
		CLI:      answer.CLI,
		Model:    answer.Model,
		Effort:   answer.Effort,
		Command:  command,

		FillMode: agent.FillModeTemplate,
		Source: agent.Source{
			CLI:    answer.SourceFor("cli"),
			Model:  answer.SourceFor("model"),
			Effort: answer.SourceFor("effort"),
		},
		Preset:      answer.Preset,
		SkillPrefix: answer.SkillPrefix,
	}
	if request.Template {
		resolution.Template = definitionTemplate(client, request.Dir, answer, request.Headless)
	}
	if resolution.Role == "" {
		resolution.Role = request.Role // the fallback answer names no role
	}
	// A versioned Claude ID maps to its alias, and a bare alias passes through as
	// itself; anything else has no native alias.
	if agent.HasNativeModel(answer.Model) {
		resolution.ModelAlias = agent.ModelAlias(answer.Model)
	}

	if request.Dispatch {
		resolution.Dispatch, err = dispatchResolutionFor(answer, request.DispatchMode, request.TmuxEnv)
		if err != nil {
			native := dispatch.NativeAvailabilityFor(answer.Can.Native, agent.HasNativeModel(answer.Model))
			return agent.Resolution{}, gig.Answer{}, noDispatchCapabilityError(answer.CLI, answer.Model, native, request.DispatchMode, err)
		}
	}
	return resolution, answer, nil
}

// launchLine is the answer's start (or, headless, run) command as a shell line.
func launchLine(a gig.Answer, headless bool, passthrough []string) string {
	if headless {
		return gig.RunLine(a, passthrough)
	}
	return gig.StartLine(a, passthrough)
}

// noLaunchCommandError reports that gig's definition of the resolved CLI has no
// command for the requested form.
func noLaunchCommandError(selector string, a gig.Answer, headless bool) error {
	slot := "start"
	if headless {
		slot = "run"
	}
	return fmt.Errorf("%q resolves to CLI %q, whose gig definition has no %s command; see `gig clis show %s`",
		selector, a.CLI, slot, a.CLI)
}

// definitionTemplate is the unsubstituted start (or run) argv of the answer's CLI
// from `gig clis show`, shell-joined; empty when gig cannot show it. With gig
// missing the fallback argv is its own template (it has no placeholders).
func definitionTemplate(client gig.Client, dir string, a gig.Answer, headless bool) string {
	def, err := client.CLIShow(dir, a.CLI)
	if err != nil {
		if _, installed := gig.Installed(); installed {
			return ""
		}
		return gig.TemplateLine(slotArgv(a.Command.Start, a.Command.Run, headless))
	}
	return gig.TemplateLine(slotArgv(def.Start, def.Run, headless))
}

func slotArgv(start, run []string, headless bool) []string {
	if headless {
		return run
	}
	return start
}

// dispatchResolutionFor selects and composes the non-native dispatch projection.
// A nil result is native. The ladder inputs are gig's: pane-capable when it has a
// start command, headless-capable when can.run, native when can.native and the
// model has a native alias. tmuxEnv is supplied by the cobra layer, keeping the
// selector pure and deterministic in tests.
func dispatchResolutionFor(a gig.Answer, preference, tmuxEnv string) (*agent.DispatchResolution, error) {
	tmux := dispatch.TmuxAbsent
	if tmuxEnv != "" {
		tmux = dispatch.TmuxAvailable
	}
	native := dispatch.NativeAvailabilityFor(a.Can.Native, agent.HasNativeModel(a.Model))
	mode, reason, err := dispatch.SelectMode(false, false, false, false, preference,
		native, len(a.Command.Start) > 0, a.Can.Run, tmux)
	if err != nil {
		return nil, err
	}

	var command string
	switch mode {
	case dispatch.ModeNative:
		return nil, nil
	case dispatch.ModePane:
		command = gig.StartLine(a, nil)
	case dispatch.ModeHeadless:
		command = gig.RunLine(a, nil)
	default:
		return nil, fmt.Errorf("unexpected dispatch mode %q", mode)
	}
	return &agent.DispatchResolution{
		Rung:    string(mode),
		Command: command,
		Reason:  reason.DescentReason(),
	}, nil
}

// noDispatchCapabilityError reports that no rung at or below the configured
// dispatch.mode preference is reachable for this CLI. Selection descends
// pane → native → headless and never ascends, so the remedies name only the
// rungs the preference can actually reach. The capabilities live in the CLI's gig
// definition (`gig clis show <cli>`), so that is where the remedies point. When
// native was skipped for an alias-less model, the error names that cause and
// offers an alias, an empty model, or ToolDefaultModel instead.
func noDispatchCapabilityError(cli, model string, native dispatch.NativeAvailability, preference string, cause error) error {
	var remedies []string
	if preference == string(dispatch.ModePane) {
		remedies = append(remedies, "a start command for pane")
	}
	if native != dispatch.NativeNoAlias && (preference == string(dispatch.ModePane) || preference == string(dispatch.ModeNative)) {
		remedies = append(remedies, "can.native for native")
	}
	remedies = append(remedies, "a run command for headless")
	definition := fmt.Sprintf("its gig definition (`gig clis show %s`) needs %s", cli, joinRemedies(remedies))
	if native == dispatch.NativeNoAlias && preference != string(dispatch.ModeHeadless) {
		return fmt.Errorf("CLI %q has no dispatch capability at or below dispatch.mode %q: model %q has no native Agent-tool alias; set the model to an alias (opus/sonnet/haiku/fable), leave it empty to inherit, or set it to %s — or %s: %w",
			cli, preference, model, agent.ToolDefaultModel, definition, cause)
	}
	return fmt.Errorf("CLI %q has no dispatch capability at or below dispatch.mode %q; %s: %w",
		cli, preference, definition, cause)
}

// joinRemedies renders a remedy list as prose: "A", "A or B", "A, B, or C".
func joinRemedies(remedies []string) string {
	switch len(remedies) {
	case 1:
		return remedies[0]
	case 2:
		return remedies[0] + " or " + remedies[1]
	default:
		return strings.Join(remedies[:len(remedies)-1], ", ") + ", or " + remedies[len(remedies)-1]
	}
}

// appendPassthrough appends caller-supplied agent-CLI arguments to a command
// line, one shell-quoted token each. Single-quoting every token is what makes
// `-p "two words"` arrive as one argument and keeps a token containing $,
// backticks or ; inert when the line is re-parsed by a shell. An empty slice
// returns the command unchanged.
func appendPassthrough(command string, args []string) string {
	for _, a := range args {
		command += " " + shellquote.Single(a)
	}
	return command
}
