package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
	"github.com/spf13/cobra"
)

func dispatchReadyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ready <change> <stage>",
		Short: "Probe whether an opened pane worker can accept typed input (ready / booting / parked)",
		Long: "Check whether a worker opened by fab dispatch open can accept input.\n\n" +
			"A shell foreground reports booting and only captures the screen. Once the\n" +
			"agent has taken over, hexokit mux await --ready probes with a 20-second timeout.\n" +
			"The probe requires a capable hexokit and refuses while this or another stage is\n" +
			"running in the same pane.\n\n" +
			"  ready    the pane accepts input. Use fab dispatch deliver.\n" +
			"  booting  the pane is still a shell or hexokit timed out. Wait and re-probe.\n" +
			"  parked   the screen has settled, hexokit found a wall, or hexokit detected a draft.\n\n" +
			"All three reports exit 0. Booting and parked include the pane, its socket if\n" +
			"named, and a capture snippet when the screen has content. A pane below hexokit's\n" +
			"80x20 readiness floor or a failed hexokit probe exits 1.",
		Example: `  fab dispatch ready b91h apply`,
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDispatchReady(cmd, args[0], args[1])
		},
	}
}

// runDispatchReady checks the live worker under the dispatch record lock.
// The mid-stage guard also protects readiness because hexokit may probe the input.
func runDispatchReady(cmd *cobra.Command, changeArg, stage string) error {
	dir, _, err := resolveDispatchDir(changeArg)
	if err != nil {
		return err
	}
	unlock, err := lockDispatchRecord(dir, stage)
	if errors.Is(err, os.ErrNotExist) {
		return noDispatchRecordError(changeArg, stage)
	}
	if err != nil {
		return err
	}
	defer unlock()
	rec, err := loadPaneDispatch(dir, changeArg, stage, "ready")
	if err != nil {
		return err
	}
	if err := refuseMidStageDelivery(cmd.ErrOrStderr(), dir, changeArg, stage, rec); err != nil {
		return err
	}

	state, snippet, err := pane.NewGate(rec.Server).Probe(rec.Pane)
	if err != nil {
		writePaneFailureSnippet(cmd, rec.Pane, snippet)
		return err
	}

	out := cmd.OutOrStdout()
	fmt.Fprintln(out, state)
	if state == pane.ReadyReady {
		return nil
	}
	// The pane and socket identify the target for first-run judgment rounds.
	fmt.Fprintf(out, "pane: %s\n", rec.Pane)
	if rec.Server != "" {
		fmt.Fprintf(out, "server: %s\n", rec.Server)
	}
	// No header over an empty snippet: a pane that has drawn nothing yet is the
	// ordinary `booting` case, and a header with nothing under it reads as a
	// truncated report rather than as "there is nothing on the screen".
	if snippet != "" {
		fmt.Fprintf(out, "--- last %d lines ---\n", pane.SnippetLines)
		fmt.Fprint(out, snippet)
	}
	return nil
}

// loadPaneDispatch checks that a record names a live pane worker and that
// the installed hexokit can drive it. The caller holds the dispatch record lock.
func loadPaneDispatch(dir, changeArg, stage, verb string) (*dispatch.Dispatch, error) {
	rec, err := loadDispatchRecord(dir, changeArg, stage)
	if err != nil {
		return nil, err
	}
	if !rec.IsPane() {
		return nil, fmt.Errorf("%s/%s is a headless dispatch; `fab dispatch %s` applies only to pane workers (a headless worker is handed its prompt on stdin by `fab dispatch start`)",
			changeArg, stage, verb)
	}
	if err := rkCapability().Err(); err != nil {
		return nil, err
	}
	if !paneWorkerAlive(rec) {
		return nil, fmt.Errorf("pane %s for %s/%s is gone; run `fab dispatch restart %s %s` to open a fresh worker",
			rec.Pane, changeArg, stage, changeArg, stage)
	}
	return rec, nil
}
