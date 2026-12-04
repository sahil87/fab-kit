package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/log"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
)

func logCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "log",
		Short: "Append-only JSON logging to .history.jsonl",
	}

	cmd.AddCommand(logCommandCmd(), logConfidenceCmd(), logReviewCmd(), logTransitionCmd(), logDispatchCmd())
	return cmd
}

func logCommandCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "command <cmd> [change] [args]",
		Short: "Log a skill invocation",
		Args:  cobra.RangeArgs(1, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			// `fab log command` is pure telemetry and OWNS its best-effort
			// contract: it always exits 0, printing a one-line warning on
			// internal failure (no fab root, bad explicit change arg,
			// unwritable .history.jsonl). Call sites need no shell guard — a
			// telemetry hiccup can never become a pipeline failure mode.
			// `log review`/`log confidence`/`log transition` keep their
			// fail-loud behavior.
			if err := runLogCommand(args); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: fab log command: %v\n", err)
			}
			return nil
		},
	}
}

// runLogCommand performs the actual telemetry append; extracted so the
// always-exit-0 wrapper above stays trivially auditable and the failure paths
// stay unit-testable.
func runLogCommand(args []string) error {
	fabRoot, err := resolve.FabRoot()
	if err != nil {
		return err
	}
	cmdName := args[0]
	changeArg := ""
	extraArgs := ""
	if len(args) >= 2 {
		changeArg = args[1]
	}
	if len(args) >= 3 {
		extraArgs = args[2]
	}
	return log.Command(fabRoot, cmdName, changeArg, extraArgs)
}

func logConfidenceCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "confidence <change> <score> <delta> <trigger>",
		Short: "Log a confidence score change",
		Args:  cobra.ExactArgs(4),
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			score, err := strconv.ParseFloat(args[1], 64)
			if err != nil {
				return fmt.Errorf("invalid score: %s", args[1])
			}
			changeDir, err := resolve.ToAbsDir(fabRoot, args[0])
			if err != nil {
				return err
			}
			return log.ConfidenceLog(changeDir, score, args[2], args[3])
		},
	}
}

func logReviewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "review <change> <result> [rework]",
		Short: "Log a review outcome",
		Args:  cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			rework := ""
			if len(args) >= 3 {
				rework = args[2]
			}
			return log.Review(fabRoot, args[0], args[1], rework)
		},
	}
}

func logTransitionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "transition <change> <stage> <action> [from] [reason] [driver]",
		Short: "Log a stage transition",
		Args:  cobra.RangeArgs(3, 6),
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			from, reason, driver := "", "", ""
			if len(args) >= 4 {
				from = args[3]
			}
			if len(args) >= 5 {
				reason = args[4]
			}
			if len(args) >= 6 {
				driver = args[5]
			}
			return log.Transition(fabRoot, args[0], args[1], args[2], from, reason, driver)
		},
	}
}

func logDispatchCmd() *cobra.Command {
	var run log.DispatchRun
	var state string
	cmd := &cobra.Command{
		Use:   "dispatch <change> <stage> <start|end> --rung <rung> --kind <kind>",
		Short: "Log a dispatched worker run's start or end",
		Long:  "Append worker history to .history.jsonl. Logging failures warn on stderr and exit 0.",
		Args:  cobra.ExactArgs(3),
		Example: `  fab log dispatch b91h review start --rung native --kind fresh
  fab log dispatch b91h review end --rung native --kind fresh --state done`,
		Run: func(cmd *cobra.Command, args []string) {
			run.Stage = args[1]
			if err := runLogDispatch(args[0], args[2], run, state); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: fab log dispatch: %v\n", err)
			}
		},
	}
	cmd.Flags().StringVar(&run.Rung, "rung", "", "Dispatch rung (native, pane, or headless)")
	cmd.Flags().StringVar(&run.Kind, "kind", "", "Run kind (fresh, continuation, restart, or reuse)")
	cmd.Flags().StringVar(&run.Cli, "cli", "", "Resolved worker CLI")
	cmd.Flags().StringVar(&run.Model, "model", "", "Resolved worker model")
	cmd.Flags().StringVar(&run.Effort, "effort", "", "Resolved worker effort")
	cmd.Flags().StringVar(&state, "state", "", "Terminal worker state (required for end)")
	return cmd
}

func runLogDispatch(changeArg, action string, run log.DispatchRun, state string) error {
	if action != log.DispatchActionStart && action != log.DispatchActionEnd {
		return fmt.Errorf("invalid action %q (expected start or end)", action)
	}
	if action == log.DispatchActionEnd {
		switch dispatch.State(state) {
		case dispatch.StateDone, dispatch.StateFailed, dispatch.StateFailedNoResult, dispatch.StateOrphaned, dispatch.StateKilled:
		default:
			return fmt.Errorf("end requires a valid terminal --state, got %q", state)
		}
	}
	switch dispatch.Mode(run.Rung) {
	case dispatch.ModeNative, dispatch.ModePane, dispatch.ModeHeadless:
	default:
		return fmt.Errorf("invalid --rung %q", run.Rung)
	}
	switch run.Kind {
	case dispatch.KindFresh, dispatch.KindContinuation, dispatch.KindRestart, dispatch.KindReuse:
	default:
		return fmt.Errorf("invalid --kind %q", run.Kind)
	}
	fabRoot, err := resolve.FabRoot()
	if err != nil {
		return err
	}
	changeDir, err := resolve.ToAbsDir(fabRoot, changeArg)
	if err != nil {
		return err
	}
	if action == log.DispatchActionStart {
		return log.DispatchStart(changeDir, run)
	}
	appended, err := log.DispatchEnd(changeDir, run, state, time.Now())
	if err == nil && !appended {
		return fmt.Errorf("no open dispatch start for %s/%s", changeArg, run.Stage)
	}
	return err
}
