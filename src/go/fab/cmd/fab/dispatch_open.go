package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/spf13/cobra"
)

// dispatchOpenCmd selects a pane for the stage, by spawning a worker or by
// reusing a completed worker. Prompt delivery is a separate step.
//
// It exists as its own verb because handing a pane worker its prompt is a
// separate, VERIFIED step that Go cannot complete unattended. A freshly spawned
// agent TUI may be booting, or parked behind a trust dialog, a survey, or a login
// wall, and deciding what a given screen wants is judgment — so the sequence is
// `open` → `fab dispatch ready` (a mechanical echo probe the sequencer loops
// over, answering walls itself) → `fab dispatch deliver` (the verified send-keys
// choreography). The previous single-shot `start --pane` embedded a pointer to
// the prompt file as a positional spawn argument, which is fire-and-forget: a CLI
// that silently drops it leaves a worker at an empty prompt while the dispatch
// reads `running`.
//
// Fresh open uses the shared launch path. Both forms of open persist
// {stage}-prompt.md, which `deliver` later points the worker at.
//
// Pane mode here is EXPLICIT, never a ladder result: `open` opens a pane or it
// errors. A missing prerequisite (unreachable tmux, no start command in the
// resolved CLI's gig definition) is a hard error with nothing launched and nothing persisted,
// rather than a silent descent to headless — which is the opposite of what this
// verb's caller asked for.
func dispatchOpenCmd() *cobra.Command {
	// Declared before the command literal so RunE can close over it; addLaunchFlags
	// binds it to the registered flags before any RunE can run.
	var f *launchFlags
	var fromStage string
	cmd := &cobra.Command{
		Use:   "open <change> <stage> [--server <name> | --reuse-pane <from-stage>]",
		Short: "Open or reuse a pane-mode stage worker without delivering its prompt",
		Long: "Open an interactive stage worker in a tmux pane and persist the stage prompt\n" +
			"from stdin, delivering nothing.\n\n" +
			"Use `fab dispatch deliver` to hand over the prompt. A fresh worker first needs\n" +
			"the `fab dispatch ready` readiness gate — a freshly spawned agent TUI may still\n" +
			"be booting or parked behind a first-run wall, and answering one is the\n" +
			"sequencer's judgment, not the binary's. Nothing is appended to gig's\n" +
			"`start` command (it runs under the user's interactive shell,\n" +
			"${SHELL:-/bin/sh} -i -c '...', so rc-exported env such as auth tokens is\n" +
			"present), so prompt delivery no longer depends on whether a CLI\n" +
			"accepts a positional prompt.\n\n" +
			"Pane mode is explicit here: unreachable tmux or a CLI with no\n" +
			"start command in its gig definition is a hard error, not a descent to headless.\n\n" +
			"With --reuse-pane, open records the live pane of a completed stage in the same\n" +
			"change, persists the new prompt, and spawns nothing. It uses the source record's\n" +
			"socket, so --server is incompatible. If reuse is refused, try a fresh open.",
		Example: `  # Open the worker, gate it, then deliver its prompt
  fab dispatch open b91h apply < prompt.md
  fab dispatch ready b91h apply
  fab dispatch deliver b91h apply

  # Target a specific tmux socket (works from outside tmux)
  fab dispatch open b91h review --server work < prompt.md

  # Hand hydrate to the completed apply worker's pane
  fab dispatch open b91h hydrate --reuse-pane apply < hydrate-prompt.md
  fab dispatch deliver b91h hydrate`,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(2)(cmd, args); err != nil {
				return err
			}
			if cmd.Flags().Changed("reuse-pane") && cmd.Flags().Changed("server") {
				return fmt.Errorf("--reuse-pane and --server are mutually exclusive; run `fab dispatch open %s %s` to open a fresh worker",
					args[0], args[1])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			changeArg, stage := args[0], args[1]
			if !cmd.Flags().Changed("reuse-pane") {
				return runDispatchLaunch(cmd, changeArg, stage, f, promptFromStdin)
			}
			if err := runDispatchReusePane(cmd, changeArg, stage, fromStage); err != nil {
				return fmt.Errorf("cannot reuse pane for %s/%s: %w; run `fab dispatch open %s %s` to open a fresh worker",
					changeArg, stage, err, changeArg, stage)
			}
			return nil
		},
	}
	f = addLaunchFlags(cmd, paneForced)
	cmd.Flags().StringVar(&fromStage, "reuse-pane", "", "Reuse the live pane of a completed `from-stage` in this change")
	return cmd
}

func runDispatchReusePane(cmd *cobra.Command, changeArg, stage, fromStage string) error {
	for _, name := range []string{stage, fromStage} {
		if _, ok := agent.GigRoleForStage(name); !ok {
			return fmt.Errorf("unknown stage %q (valid: %s)", name, strings.Join(agent.StageNames(), ", "))
		}
	}
	if stage == fromStage {
		return fmt.Errorf("source and target must be different stages")
	}
	dir, id, err := resolveDispatchDir(changeArg)
	if err != nil {
		return err
	}
	source, err := dispatch.Load(dir, fromStage)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("load source %s/%s: %w", id, fromStage, err)
	}
	running, err := loadRunningDispatch(dir, stage)
	if err != nil {
		return err
	}

	sourceIsPane := source != nil && source.IsPane()
	sourcePaneAlive := sourceIsPane && paneWorkerAlive(source)
	sourceState := dispatch.DerivePaneState(dispatch.ResultPresent(dir, fromStage), sourcePaneAlive)
	switch verdict := dispatch.DecideReuse(source != nil, sourceIsPane, sourceState, sourcePaneAlive, running != nil); verdict {
	case dispatch.ReusePane:
	case dispatch.ReuseTargetRunning:
		return fmt.Errorf("%s (%s); run `fab dispatch kill %s %s` first",
			verdict, priorIdentity(running), changeArg, stage)
	default:
		return fmt.Errorf("%s/%s: %s", id, fromStage, verdict)
	}

	if _, err := prepareDispatchFiles(cmd, dir, stage, promptFromStdin); err != nil {
		return err
	}
	reused := &dispatch.Dispatch{
		Pane:      source.Pane,
		Window:    source.Window,
		Server:    source.Server,
		PanePID:   source.PanePID,
		SpawnCmd:  source.SpawnCmd,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := dispatch.Save(dir, stage, reused); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "opened %s/%s (pane %s, reusing %s/%s)\n", id, stage, source.Pane, id, fromStage)
	return nil
}
