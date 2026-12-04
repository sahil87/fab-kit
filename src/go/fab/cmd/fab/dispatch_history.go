package main

import (
	"fmt"
	"os"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/log"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
)

func dispatchHistoryRun(stage string, rec *dispatch.Dispatch) log.DispatchRun {
	kind := rec.Kind
	if kind == "" {
		kind = dispatch.KindFresh // Records from before worker history have no launch kind.
	}
	return log.DispatchRun{
		Stage: stage, Rung: string(rec.Mode()), Kind: kind,
		Cli: rec.Cli, Model: rec.Model, Effort: rec.Effort,
	}
}

func dispatchHistoryStart(cmd *cobra.Command, changeArg string, run log.DispatchRun, priorResultTS time.Time) {
	withDispatchHistory(cmd, changeArg, func(changeDir string) error {
		if !priorResultTS.IsZero() {
			if _, err := log.DispatchEnd(changeDir, run, string(dispatch.StateDone), priorResultTS); err != nil {
				return err
			}
		}
		return log.DispatchStart(changeDir, run)
	})
}

func dispatchHistoryEnd(cmd *cobra.Command, changeArg, dir, stage string, rec *dispatch.Dispatch, state dispatch.State) {
	switch state {
	case dispatch.StateDone, dispatch.StateFailed, dispatch.StateFailedNoResult, dispatch.StateOrphaned, dispatch.StateKilled:
	default:
		return
	}
	endTS := dispatchEndTime(dir, stage, rec.Mode(), state, time.Now())
	withDispatchHistory(cmd, changeArg, func(changeDir string) error {
		_, err := log.DispatchEnd(changeDir, dispatchHistoryRun(stage, rec), string(state), endTS)
		return err
	})
}

func dispatchEndTime(dir, stage string, mode dispatch.Mode, state dispatch.State, observed time.Time) time.Time {
	var path string
	switch state {
	case dispatch.StateDone:
		path = dispatch.ResultPath(dir, stage)
	case dispatch.StateFailed, dispatch.StateFailedNoResult:
		if mode == dispatch.ModeHeadless {
			path = dispatch.ExitPath(dir, stage)
		}
	}
	if path != "" {
		if info, err := os.Stat(path); err == nil {
			return info.ModTime()
		}
	}
	return observed
}

func withDispatchHistory(cmd *cobra.Command, changeArg string, write func(changeDir string) error) {
	err := func() error {
		fabRoot, err := resolve.FabRoot()
		if err != nil {
			return err
		}
		changeDir, err := resolve.ToAbsDir(fabRoot, changeArg)
		if err != nil {
			return err
		}
		return write(changeDir)
	}()
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %s: dispatch history: %v\n", cmd.CommandPath(), err)
	}
}
