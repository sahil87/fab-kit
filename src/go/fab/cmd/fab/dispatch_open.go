package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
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
// Fresh open selects pane mode explicitly. Unreachable tmux or a missing gig
// start command fails a fresh launch before writing dispatch state.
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
			"A fresh open selects pane mode explicitly and requires reachable tmux and a\n" +
			"gig start command. A missing prerequisite fails the fresh launch.\n\n" +
			"With --reuse-pane, open records the live pane of a completed stage in the same\n" +
			"change and persists the prompt. It spawns nothing and skips gig. The socket\n" +
			"comes from the source record, so --server is incompatible. On success it prints\n" +
			"  opened <id>/<stage> (pane %N, reusing <id>/<from-stage>)\n\n" +
			"Reuse requires a pane with a live process and a readable PID matching the source\n" +
			"record. It refuses missing, headless, or unfinished sources, a pane occupied by\n" +
			"another running stage, a running target, or identical or unknown stages. The\n" +
			"prior target files are restored by rename if publishing fails. A retry with\n" +
			"--reuse-pane recovers an interrupted publication before checking dispatch state.\n" +
			"Use plain fab dispatch open <change> <stage> for a fresh worker. After reuse,\n" +
			"kill or an eligible reap on either stage record reaches the same pane.",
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
	f = addLaunchFlags(cmd, paneForced, dispatch.KindFresh)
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
	unlock, err := lockDispatchRecord(dir, stage)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s/%s: %s", id, fromStage, dispatch.ReuseMissingSource)
	}
	if err != nil {
		return err
	}
	defer unlock()
	if err := recoverReusedPane(dir, stage); err != nil {
		return err
	}
	// Drain stdin before observing dispatch state. A slow producer must not
	// leave a gap between the reuse checks and publication.
	prompt, _, err := promptFromStdin(cmd, dir, stage)
	if err != nil {
		return err
	}
	source, err := reusableDispatchPane(cmd.ErrOrStderr(), dir, id, stage, fromStage)
	if err != nil {
		return err
	}

	reused := &dispatch.Dispatch{
		Pane:      source.Pane,
		Window:    source.Window,
		Server:    source.Server,
		PanePID:   source.PanePID,
		SpawnCmd:  source.SpawnCmd,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
		Cli:       source.Cli,
		Model:     source.Model,
		Effort:    source.Effort,
		Kind:      dispatch.KindReuse,
	}
	closePriorDispatch(cmd, changeArg, dir, id, stage)
	if observed, err := observeDispatch(dir, id, fromStage, source); err == nil && observed.history.state == dispatch.StateDone {
		dispatchHistoryEnd(cmd, changeArg, dir, fromStage, observed.history)
	}
	if err := publishReusedPane(cmd, dir, stage, prompt, reused); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "opened %s/%s (pane %s, reusing %s/%s)\n", id, stage, source.Pane, id, fromStage)
	return nil
}

func reusableDispatchPane(warnings io.Writer, dir, id, stage, fromStage string) (*dispatch.Dispatch, error) {
	source, err := dispatch.Load(dir, fromStage)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("load source %s/%s: %w", id, fromStage, err)
	}
	running, err := loadRunningDispatch(dir, stage)
	if err != nil {
		return nil, err
	}

	sourceIsPane := source != nil && source.IsPane()
	sourcePaneAlive := false
	if sourceIsPane && source.PanePID > 0 {
		pid, err := pane.LivePanePID(source.Pane, source.Server)
		sourcePaneAlive = err == nil && pid == source.PanePID
	}
	sourceState := dispatch.DerivePaneState(dispatch.ResultPresent(dir, fromStage), sourcePaneAlive)
	var occupant string
	if sourcePaneAlive && sourceState == dispatch.StateDone && running == nil {
		occupant = findPaneOccupant(warnings, dir, fromStage, source)
	}
	switch verdict := dispatch.DecideReuse(source != nil, sourceIsPane, sourceState, sourcePaneAlive, running != nil, occupant != ""); verdict {
	case dispatch.ReusePane:
		return source, nil
	case dispatch.ReuseTargetRunning:
		return nil, fmt.Errorf("%s (%s); run `fab dispatch kill %s %s` first",
			verdict, priorIdentity(running), id, stage)
	case dispatch.ReusePaneOccupied:
		return nil, fmt.Errorf("%s %s/%s", verdict, id, occupant)
	default:
		return nil, fmt.Errorf("%s/%s: %s", id, fromStage, verdict)
	}
}

// findPaneOccupant checks the other stages of this change for a running record
// on the same socket and pane. Completed records may share the pane.
func findPaneOccupant(warnings io.Writer, dir, addressedStage string, source *dispatch.Dispatch) string {
	for _, stage := range agent.StageNames() {
		if stage == addressedStage || dispatch.ResultPresent(dir, stage) {
			continue
		}
		record, err := dispatch.Load(dir, stage)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			fmt.Fprintf(warnings, "warning: skipping sibling dispatch %s during pane occupancy check: %v\n", stage, err)
			continue
		}
		if record.Pane != source.Pane || record.Server != source.Server {
			continue
		}
		// A matching pane record uses the pane arm of priorRunning, which
		// rechecks the result in case it appeared while loading the record.
		if running, _ := priorRunning(dir, stage, record); running {
			return stage
		}
	}
	return ""
}
