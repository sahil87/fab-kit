package main

import (
	"fmt"
	"os"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/spf13/cobra"
)

// resolveAgentCmd implements `fab resolve-agent <stage|role>` — a pure query (no
// side effects) in the same family as `fab resolve`, kept for its frozen line
// protocol. Its argument is a pipeline STAGE (mapped through the fixed
// stage→gig-role map), a one-release role alias (default, operator, doing, fast,
// hydrate) or a gig role name, which passes through to gig. gig answers which
// {cli, model, effort} plays the role, and fab echoes it VERBATIM — no validation
// against any CLI's accepted set (CLI neutrality).
//
// Output (byte-stable for the same answer): a `model=` line always, then optional
// `effort=`, `provider=`, and `dispatch=` lines:
//
//	model=<id>
//	effort=<level>
//	provider=<name>
//	dispatch=<command>
//
// The effort line is omitted when the answer has no effort; the CLI line is
// omitted when it has no CLI. An empty model emits an empty `model=` line,
// signaling "inherit the session/orchestrator model". The dispatch line is derived
// from dispatch.mode, gig's capabilities for the CLI (start command, can.run,
// can.native) and $TMUX: native omits it, pane emits the quoted start command,
// headless emits the quoted run command. A CLI with no reachable rung errors
// actionably, pointing at `gig clis show <cli>`.
//
// The optional `--alias` flag is the Claude-Code Agent-tool adapter: when set,
// the resolved model is mapped to its short alias (opus/sonnet/haiku/fable) on the
// `model=` line via agent.ModelAlias. The `dispatch=` line ALWAYS embeds the
// resolved model verbatim — CLI dispatch never aliases.
//
// INVOCATION-TIME OVERRIDES: `--cli <name>`, `--model <id>` and `--effort <level>`
// are forwarded to gig only when supplied (`gig who <role> --cli … --model …`), so
// gig applies them on top of its own precedence. `--cli` re-derives the `dispatch=`
// line from the NAMED CLI's capabilities. gig's failures (an unknown CLI, say)
// surface as fab's error with gig's message.
func resolveAgentCmd() *cobra.Command {
	var alias bool
	var cli, provider string
	var model string
	var effort string
	cmd := &cobra.Command{
		Use:   "resolve-agent <stage|role>",
		Short: "Resolve a pipeline stage (or agent role) to the {cli, model, effort} gig chooses",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Config-only command: it resolves an agent, never change state, so with
			// no fab/ project it degrades to env > system > built-in defaults for
			// dispatch.mode instead of failing closed (see loadRepoConfig in agent.go
			// and cmd/fab/skill.md's config-free-commands rule).
			cfg, err := loadRepoConfig("")
			if err != nil {
				return err
			}

			// Overrides key on whether the flag was SUPPLIED (cobra's Flag.Changed),
			// not on value emptiness — so `--model=` explicitly clears the model
			// instead of being silently ignored.
			cli, cliSet, err := resolveCLIFlag(cmd, cli, provider)
			if err != nil {
				return err
			}
			role, kind := agent.GigRole(args[0])
			resolution, _, err := composeAgentResolution(gigClientFor(cmd, ""), resolutionRequest{
				Selector:     args[0],
				Kind:         kind,
				Role:         role,
				Overrides:    overridesFrom(cmd, cli, cliSet),
				Dispatch:     true,
				DispatchMode: cfg.GetDispatchMode(),
				TmuxEnv:      os.Getenv("TMUX"),
			})
			if err != nil {
				return err
			}

			fmt.Fprint(cmd.OutOrStdout(), resolution.Lines(alias))
			return nil
		},
	}
	cmd.Flags().BoolVar(&alias, "alias", false, "emit the Claude-Code short model alias (opus/sonnet/haiku/fable) on the model= line instead of a versioned ID (Agent-tool adapter)")
	addCLIFlag(cmd, &cli, &provider, "override the resolved CLI, forwarded to gig (re-derives dispatch= from that CLI)")
	cmd.Flags().StringVar(&model, "model", "", "override the resolved model, forwarded to gig")
	cmd.Flags().StringVar(&effort, "effort", "", "override the resolved effort, forwarded to gig")
	return cmd
}
