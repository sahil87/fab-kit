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

// saveDispatchStart publishes the record and its token while the history lock
// is held, so an end observer can wait for the matching start to be appended.
func saveDispatchStart(cmd *cobra.Command, changeArg, dir string, rec *dispatch.Dispatch, run log.DispatchRun) error {
	var saveErr error
	saveAttempted := false
	withDispatchHistory(cmd, changeArg, func(changeDir string) error {
		_, err := log.DispatchStart(changeDir, run, func(token string) error {
			saveAttempted = true
			rec.Run = token
			saveErr = dispatch.Save(dir, run.Stage, rec)
			return saveErr
		})
		if saveErr != nil {
			return nil // The caller reports the record save failure itself.
		}
		return err
	})
	if saveAttempted {
		return saveErr
	}
	// History setup failed before publication. The worker still needs a record.
	rec.Run = ""
	return dispatch.Save(dir, run.Stage, rec)
}

type dispatchEndObservation struct {
	token string
	mode  dispatch.Mode
	state dispatch.State
	endTS time.Time
}

func dispatchHistoryEnd(cmd *cobra.Command, changeArg, dir, stage string, observed dispatchEndObservation) {
	if observed.token == "" {
		return
	}
	switch observed.state {
	case dispatch.StateDone, dispatch.StateFailed, dispatch.StateFailedNoResult, dispatch.StateOrphaned, dispatch.StateKilled:
	default:
		return
	}
	withDispatchHistory(cmd, changeArg, func(changeDir string) error {
		return appendObservedDispatchEnd(changeDir, dir, stage, observed)
	})
}

func appendObservedDispatchEnd(changeDir, dir, stage string, observed dispatchEndObservation) error {
	current, err := dispatch.Load(dir, stage)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	// The first read preceded the terminal signals and timestamp. This
	// second read must still identify the same run before we write an end.
	if current.Run == "" || current.Run != observed.token {
		return nil
	}
	return appendDispatchHistoryEnd(changeDir, stage, observed)
}

func appendDispatchHistoryEnd(changeDir, stage string, observed dispatchEndObservation) error {
	run := log.DispatchRun{Stage: stage, Rung: string(observed.mode)}
	_, err := log.DispatchEnd(changeDir, run, observed.token, string(observed.state), observed.endTS)
	return err
}

// closePriorDispatch records the old attempt's outcome while its result and
// exit signals still exist. Launch and reuse guards run before this call.
func closePriorDispatch(cmd *cobra.Command, changeArg, dir, id, stage string) {
	prior, err := dispatch.Load(dir, stage)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		warnDispatchHistory(cmd, err)
		return
	}
	observed, err := observeDispatch(dir, id, stage, prior)
	if err != nil {
		warnDispatchHistory(cmd, err)
		return
	}
	dispatchHistoryEnd(cmd, changeArg, dir, stage, observed.history)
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
		warnDispatchHistory(cmd, err)
	}
}

func warnDispatchHistory(cmd *cobra.Command, err error) {
	fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %s: dispatch history: %v\n", cmd.CommandPath(), err)
}
