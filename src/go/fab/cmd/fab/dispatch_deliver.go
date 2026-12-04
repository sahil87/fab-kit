package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/log"
	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
)

func dispatchDeliverCmd() *cobra.Command {
	var promptFile string
	cmd := &cobra.Command{
		Use:   "deliver <change> <stage>",
		Short: "Hand an opened pane worker its prompt, verifying every step",
		Long: "Type a one-line pointer to the stage prompt into a pane worker and VERIFY that\n" +
			"it landed: readiness probe, clear the input line, type the pointer, check that\n" +
			"it echoed, press Enter, confirm the worker reacted. Any failed check costs one\n" +
			"attempt; there is exactly one retry, and a second failure reports the pane's\n" +
			"screen instead of retrying again.\n\n" +
			"Delivery refuses before typing if another running stage of the same change\n" +
			"occupies the pane, even if the addressed stage has a result.\n\n" +
			"Verification is the point. The pointer used to ride the launch command as a\n" +
			"positional argument, which is fire-and-forget: a CLI that silently drops it\n" +
			"leaves the worker at an empty prompt while the dispatch reads `running`.\n\n" +
			"`--prompt-file` points the worker at a different prompt — the pane-arm RESUME:\n" +
			"a sequencer writes a continuation prompt (triaged findings plus the rework\n" +
			"action) and delivers it into the still-live apply pane instead of paying a cold\n" +
			"start. A verified delivery clears the previous attempt's result file, so the\n" +
			"dispatch reads `running` again; a delivery that never verifies puts it back,\n" +
			"leaving the dispatch exactly as it was found.",
		Example: `  # Initial delivery, after the readiness gate reports ready
  fab dispatch deliver b91h apply

  # Rework-cycle continuation into the same live pane
  fab dispatch deliver b91h apply --prompt-file .fab-dispatch/b91h/apply-continuation.md`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDispatchDeliver(cmd, args[0], args[1], promptFile)
		},
	}
	cmd.Flags().StringVar(&promptFile, "prompt-file", "",
		"Deliver a pointer to this prompt file instead of the stage's own {stage}-prompt.md (the rework-cycle continuation path)")
	return cmd
}

// runDispatchDeliver publishes a token before typing and records the start
// after verification. An unverified delivery restores the prior attempt.
func runDispatchDeliver(cmd *cobra.Command, changeArg, stage, promptFile string) error {
	dir, id, err := resolveDispatchDir(changeArg)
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
	rec, err := loadPaneDispatch(dir, changeArg, stage, "deliver")
	if err != nil {
		return err
	}
	if err := refuseMidStageDelivery(cmd.ErrOrStderr(), dir, changeArg, stage, rec); err != nil {
		return err
	}

	pointerPath, err := deliveryPointerPath(dir, stage, promptFile)
	if err != nil {
		return err
	}
	pending := preparePaneDelivery(cmd, changeArg, rec)

	// Clear old completion signals before publishing the new token. Retain the
	// files and their mtimes for rollback and the preceding run's history end.
	resultPath := dispatch.ResultPath(dir, stage)
	stash, err := stashSignals(resultPath, dispatch.ExitPath(dir, stage))
	if err != nil {
		restoreStash(cmd, stash)
		return err
	}
	if err := checkDeliveryRecord(dir, stage, rec); err != nil {
		return err
	}
	if err := dispatch.Save(dir, stage, pending); err != nil {
		restoreStash(cmd, stash)
		return err
	}
	if snippet, err := verifyPaneDelivery(cmd, dir, stage, pointerPath, pending); err != nil {
		restorePaneDelivery(cmd, dir, stage, rec, pending, stash)
		if snippet != "" {
			fmt.Fprintf(cmd.ErrOrStderr(), "--- pane %s, last %d lines ---\n%s",
				rec.Pane, pane.SnippetLines, snippet)
		}
		return err
	}
	if err := checkDeliveryRecord(dir, stage, pending); err != nil {
		return err
	}
	recordPaneDeliveryHistory(cmd, changeArg, dir, stage, rec, pending, stash)
	fmt.Fprintf(cmd.OutOrStdout(), "delivered %s/%s (pane %s, prompt %s)\n",
		id, stage, rec.Pane, pointerPath)
	return nil
}

func preparePaneDelivery(cmd *cobra.Command, changeArg string, rec *dispatch.Dispatch) *dispatch.Dispatch {
	pending := *rec
	pending.Delivered = false
	// A history failure still permits delivery, with an empty token.
	pending.Run = ""
	withDispatchHistory(cmd, changeArg, func(changeDir string) error {
		var err error
		pending.Run, err = log.NewDispatchToken(changeDir)
		return err
	})
	return &pending
}

func checkDeliveryRecord(dir, stage string, expected *dispatch.Dispatch) error {
	current, err := dispatch.Load(dir, stage)
	if err != nil {
		return err
	}
	if *current != *expected {
		return fmt.Errorf("dispatch record for %s changed during delivery", stage)
	}
	return nil
}

func verifyPaneDelivery(cmd *cobra.Command, dir, stage, pointerPath string, pending *dispatch.Dispatch) (string, error) {
	gate := pane.NewGate(pending.Server)
	gate.BeforeSubmit = func() error {
		if err := checkDeliveryRecord(dir, stage, pending); err != nil {
			return err
		}
		// Publish the marker before Enter, so an unlocked status read cannot
		// see submitted input as undelivered. Failed verification rolls it back.
		if pending.Delivered {
			return nil // The first attempt already published it.
		}
		submitted := *pending
		submitted.Delivered = true
		if err := dispatch.Save(dir, stage, &submitted); err != nil {
			return err
		}
		*pending = submitted
		return nil
	}
	warnings, snippet, err := gate.Deliver(pending.Pane, pane.PointerPrompt(pointerPath))
	for _, w := range warnings {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v\n", w)
	}
	return snippet, err
}

func restorePaneDelivery(cmd *cobra.Command, dir, stage string, prior, pending *dispatch.Dispatch, stash []stashedSignal) {
	if err := checkDeliveryRecord(dir, stage, pending); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not restore %s dispatch: %v\n", stage, err)
		return
	}
	restoreStash(cmd, stash)
	if err := dispatch.Save(dir, stage, prior); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not restore %s dispatch: %v\n", stage, err)
	}
}

func recordPaneDeliveryHistory(cmd *cobra.Command, changeArg, dir, stage string, prior, delivered *dispatch.Dispatch, stash []stashedSignal) {
	if prior.Run == "" && delivered.Run == "" {
		return
	}
	run := dispatchHistoryRun(stage, delivered)
	if cmd.Flags().Changed("prompt-file") {
		run.Kind = dispatch.KindContinuation
	}
	resultPath := dispatch.ResultPath(dir, stage)
	withDispatchHistory(cmd, changeArg, func(changeDir string) error {
		for _, signal := range stash {
			if prior.Run != "" && signal.path == resultPath {
				// Stashing bracketed this result with reads of the prior token.
				end := dispatchEndObservation{token: prior.Run, mode: prior.Mode(), state: dispatch.StateDone, endTS: signal.modTime}
				if err := appendDispatchHistoryEnd(changeDir, stage, end); err != nil {
					return err
				}
				break
			}
		}
		if delivered.Run == "" {
			return nil
		}
		if err := log.DispatchStartWithToken(changeDir, run, delivered.Run); err != nil {
			return err
		}
		return reconcilePaneResult(changeDir, dir, stage, resultPath, delivered.Run)
	})
}

func reconcilePaneResult(changeDir, dir, stage, resultPath, token string) error {
	current, err := dispatch.Load(dir, stage)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if current.Run != token {
		return nil
	}
	if result, err := os.Stat(resultPath); err == nil {
		end := dispatchEndObservation{token: token, mode: dispatch.ModePane, state: dispatch.StateDone, endTS: result.ModTime()}
		return appendObservedDispatchEnd(changeDir, dir, stage, end)
	}
	return nil
}

// stashedSignal is a prior attempt's file held in memory until its replacement
// succeeds.
type stashedSignal struct {
	path    string
	data    []byte
	mode    os.FileMode
	modTime time.Time
}

// stashSignals removes the named files and remembers their bytes. An absent
// file needs no backup.
//
// A failure part-way through returns the signals stashed SO FAR alongside the
// error, because those files are already gone from disk: dropping them would
// lose the previous cycle's result for good and strand the dispatch at
// `delivered: true` with no result — the unrecoverable state this whole
// stash/restore machinery exists to prevent. Every caller therefore restores on
// the error path too.
func stashSignals(paths ...string) ([]stashedSignal, error) {
	var stash []stashedSignal
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return stash, err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return stash, err
		}
		if err := os.Remove(p); err != nil {
			return stash, err
		}
		stash = append(stash, stashedSignal{path: p, data: data, mode: info.Mode().Perm(), modTime: info.ModTime()})
	}
	return stash, nil
}

// restoreStash writes back the prior attempt's files. It reports restore
// failures as warnings so the caller can still return the triggering error.
func restoreStash(cmd *cobra.Command, stash []stashedSignal) {
	for _, s := range stash {
		err := os.WriteFile(s.path, s.data, s.mode)
		if err == nil {
			err = os.Chtimes(s.path, s.modTime, s.modTime)
		}
		if err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not restore %s: %v\n",
				s.path, err)
		}
	}
}

// refuseMidStageDelivery guards both mechanical senders, deliver and ready.
// The addressed record must be undelivered or have a result, and another stage
// must not be using the pane through a shared record.
func refuseMidStageDelivery(warnings io.Writer, dir, changeArg, stage string, rec *dispatch.Dispatch) error {
	if rec.Delivered && !dispatch.ResultPresent(dir, stage) {
		return fmt.Errorf("%s/%s already has its prompt and is still running (pane %s); the pipeline never types into a worker mid-stage — wait for its result, or `fab dispatch kill %s %s` first",
			changeArg, stage, rec.Pane, changeArg, stage)
	}
	if occupant := findPaneOccupant(warnings, dir, stage, rec); occupant != "" {
		return fmt.Errorf("pane %s for %s/%s is occupied by running stage %s/%s; wait for its result",
			rec.Pane, changeArg, stage, changeArg, occupant)
	}
	return nil
}

// deliveryPointerPath resolves what the delivered pointer names, REPO-RELATIVE
// because the worker pane's cwd is the repo root.
//
// With no flag it is the stage's own persisted prompt (written by `open`). With
// --prompt-file it is the caller's continuation prompt, whose existence is
// checked here: a pointer at a file that is not there would type cleanly, verify
// cleanly, and leave the worker reading nothing — the silent failure this whole
// choreography exists to prevent.
func deliveryPointerPath(dir, stage, promptFile string) (string, error) {
	path := dispatch.PromptPath(dir, stage)
	if promptFile != "" {
		path = repoAnchored(dir, promptFile)
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("no prompt at %s — nothing to deliver; open the worker with `fab dispatch open` (prompt on stdin), or point --prompt-file at a file that exists", path)
		}
		return "", err
	}
	return repoRelative(path), nil
}

// repoAnchored resolves a caller-supplied --prompt-file the way the flag is
// documented and exampled — REPO-RELATIVE, like the pointer that gets typed.
// Left raw, os.Stat below would read it against the CALLER's cwd instead, and
// `fab` runs from anywhere inside the repo (resolve.FabRoot walks upward), so a
// continuation delivered from a subdirectory would fail the existence check on a
// file that is right there.
//
// The anchor is derived from the dispatch dir rather than a second
// resolve.FabRoot() walk: dir is always `<repo root>/.fab-dispatch/<id>` (see
// dispatch.DirFor), so the root is exactly two levels up and cannot fail to
// resolve — whereas a FabRoot error would fall back to the cwd-relative reading
// this function exists to remove. An absolute path is already unambiguous and
// passes through untouched.
func repoAnchored(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(filepath.Dir(filepath.Dir(dir)), path)
}

// repoRelative renders path relative to the repository root when it can, so the
// typed pointer stays short and portable across worktrees. An unresolvable root
// (or a path outside it) falls back to the path as given, which still reads
// correctly from the pane's cwd when absolute.
//
// The escape test is `..`, the repo's own idiom (internal/memoryindex's
// gitRelPath): a leading-dot test would reject every `.fab-dispatch/...` path —
// which is to say every pointer this function is ever asked to render.
func repoRelative(path string) string {
	fabRoot, err := resolve.FabRoot()
	if err != nil {
		return path
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	rel, err := filepath.Rel(filepath.Dir(fabRoot), abs)
	if err != nil || rel == "" || rel == "." || strings.HasPrefix(rel, "..") {
		return path
	}
	return filepath.ToSlash(rel)
}
