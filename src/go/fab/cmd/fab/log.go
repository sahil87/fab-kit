package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/log"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/sahil87/fab-kit/src/go/fab/internal/statusfile"
	"github.com/spf13/cobra"
)

func logCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "log",
		Short: "Append-only JSON logging to .history.jsonl",
	}

	cmd.AddCommand(logCommandCmd(), logConfidenceCmd(), logReviewCmd(), logTransitionCmd(), logDispatchCmd(), logTaskCmd())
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
			return log.Transition(fabRoot, args[0], args[1], args[2], from, reason, driver, time.Now())
		},
	}
}

func logDispatchCmd() *cobra.Command {
	var run log.DispatchRun
	var state string
	cmd := &cobra.Command{
		Use:   "dispatch <change> <stage> <start|end>",
		Short: "Log a native worker run's start or end",
		Long:  "Append native worker history to .history.jsonl. Ends copy the profile from the matching start. Logging failures warn on stderr and exit 0.",
		Args:  cobra.ExactArgs(3),
		Example: `  fab log dispatch b91h review start --kind fresh
  fab log dispatch b91h review end --state done`,
		Run: func(cmd *cobra.Command, args []string) {
			run.Stage = args[1]
			if err := runLogDispatch(args[0], args[2], run, state); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: fab log dispatch: %v\n", err)
			}
		},
	}
	cmd.Flags().StringVar(&run.Rung, "rung", string(dispatch.ModeNative), "Dispatch rung (native only)")
	cmd.Flags().StringVar(&run.Kind, "kind", dispatch.KindFresh, "Run kind for start (fresh or continuation)")
	cmd.Flags().StringVar(&run.Cli, "cli", "", "Resolved worker CLI for start")
	cmd.Flags().StringVar(&run.Model, "model", "", "Resolved worker model for start")
	cmd.Flags().StringVar(&run.Effort, "effort", "", "Resolved worker effort for start")
	cmd.Flags().StringVar(&state, "state", "", "Native worker outcome (done or failed, required for end)")
	return cmd
}

func logTaskCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "task <change> <task-id> <action>",
		Short:   "Append a task completion to .history.jsonl",
		Long:    "Record a completed plan task. The action must be done. Logging failures warn on stderr and exit 0.",
		Example: "  fab log task b91h T003 done",
		Args:    cobra.ExactArgs(3),
		Run: func(cmd *cobra.Command, args []string) {
			if err := runLogTask(args[0], args[1], args[2]); err != nil {
				// Change references and filesystem paths can contain newlines.
				message := strings.NewReplacer("\r", `\r`, "\n", `\n`).Replace(err.Error())
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: fab log task: %s\n", message)
			}
		},
	}
}

func runLogTask(changeArg, taskID, action string) error {
	fabRoot, err := resolve.FabRoot()
	if err != nil {
		return err
	}
	return log.Task(fabRoot, changeArg, taskID, action)
}

func runLogDispatch(changeArg, action string, run log.DispatchRun, state string) error {
	if action != log.DispatchActionStart && action != log.DispatchActionEnd {
		return fmt.Errorf("invalid action %q (expected start or end)", action)
	}
	if statusfile.StageNumber(run.Stage) == 0 {
		return fmt.Errorf("unknown stage %q (valid: %s)", run.Stage, strings.Join(statusfile.StageOrder, ", "))
	}
	if run.Rung != string(dispatch.ModeNative) {
		return fmt.Errorf("invalid --rung %q (expected native)", run.Rung)
	}
	if action == log.DispatchActionStart {
		if run.Kind != dispatch.KindFresh && run.Kind != dispatch.KindContinuation {
			return fmt.Errorf("invalid --kind %q (expected fresh or continuation)", run.Kind)
		}
	} else if dispatch.State(state) != dispatch.StateDone && dispatch.State(state) != dispatch.StateFailed {
		return fmt.Errorf("end requires --state done or failed, got %q", state)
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
		_, err := log.DispatchStart(changeDir, run, nil)
		return err
	}
	appended, err := log.DispatchEnd(changeDir, run, "", state, time.Now())
	if err == nil && !appended {
		return fmt.Errorf("no open dispatch start for %s/%s", changeArg, run.Stage)
	}
	return err
}
