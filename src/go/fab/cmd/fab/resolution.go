package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
)

// loadProjectConfig loads the current repo's fab/ config (upward search). Agent
// choice never comes from it — gig decides — only settings such as dispatch.mode
// do. Outside any fab project it degrades to the project-free cascade (env >
// system > built-in defaults) rather than failing closed: a config-only command
// (`fab dispatch resolve`) keeps working there, while project-state commands keep
// erroring (cmd/fab/skill.md's config-free-commands rule).
func loadProjectConfig() (*config.Config, error) {
	fabRoot, err := resolve.FabRoot()
	if err != nil {
		if !errors.Is(err, resolve.ErrNoFabRoot) {
			// A cwd that cannot be read is a broken environment, not "no
			// project" — surface it instead of silently reading built-ins.
			return nil, err
		}
		return config.LoadNoProject(), nil
	}
	return config.Load(fabRoot)
}

// dispatchRung is the non-native dispatch projection: the rung (pane or
// headless), gig's launch command for it, and — when selection descended from the
// preference — why. A native resolution has no projection at all (nil), which the
// `-o yaml` document renders as an absent `dispatch:` key.
type dispatchRung struct {
	Rung    string `yaml:"rung"`
	Command string `yaml:"command"`
	Reason  string `yaml:"reason,omitempty"`
}

// dispatchResolutionFor selects and composes the non-native dispatch projection.
// A nil result is native. The ladder inputs are gig's: pane-capable when it has a
// start command, headless-capable when can.run, native when can.native and the
// model has a native alias. tmuxEnv is supplied by the cobra layer, keeping the
// selector pure and deterministic in tests.
func dispatchResolutionFor(a gig.Answer, preference, tmuxEnv string) (*dispatchRung, error) {
	tmux := dispatch.TmuxAbsent
	if tmuxEnv != "" {
		tmux = dispatch.TmuxAvailable
	}
	native := dispatch.NativeAvailabilityFor(a.Can.Native, agent.HasNativeModel(a.Model))
	hasStart := len(a.Command.Start) > 0
	mode, reason, err := dispatch.SelectMode(false, false, false, false, preference,
		native, hasStart, a.Can.Run, tmux, automaticPaneRK(preference, tmux, hasStart))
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
	return &dispatchRung{
		Rung:    string(mode),
		Command: command,
		Reason:  reason.DescentReason(),
	}, nil
}

var rkCapability = pane.RKCapability

// Probe rk only when automatic selection can reach the pane rung.
func automaticPaneRK(preference string, tmux dispatch.TmuxAvailability, hasStart bool) pane.RKAvailability {
	if preference == string(dispatch.ModePane) && tmux == dispatch.TmuxAvailable && hasStart {
		return rkCapability()
	}
	return pane.RKAvailable
}

// noDispatchCapabilityError reports that no rung at or below the configured
// dispatch.mode preference is reachable for this CLI. Selection descends
// pane → native → headless and never ascends, so the remedies name only the
// rungs the preference can actually reach. The capabilities live in the CLI's gig
// definition (`gig clis show <cli>`), so that is where the remedies point. When
// native was skipped for an alias-less model, the error names that cause and
// offers an alias or an empty model instead.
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
		return fmt.Errorf("CLI %q has no dispatch capability at or below dispatch.mode %q: model %q has no native Agent-tool alias; use an alias (opus/sonnet/haiku/fable) or an empty model (a gig preset or --model) — or %s: %w",
			cli, preference, model, definition, cause)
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
