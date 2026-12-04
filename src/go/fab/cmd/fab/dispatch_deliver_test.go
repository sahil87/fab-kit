package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
)

// This file covers `fab dispatch deliver` and `fab dispatch ready` at the COMMAND
// layer: the guards that decide whether a delivery may happen at all, and the
// end-to-end delivery into a real tmux pane. The send-keys choreography itself —
// echo verification, the single retry, the busy confirmation — is unit-tested
// against a scripted fake in internal/pane/gate_test.go, which is where the
// retry path can be forced deterministically.

// runDeliver executes `fab dispatch deliver`, returning stdout, stderr, and error.
func runDeliver(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := dispatchDeliverCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), errb.String(), err
}

// pauseDispatchDelivery holds the final verification capture after tmux has
// processed Enter. Optionally the worker publishes a result on submission.
func pauseDispatchDelivery(t *testing.T, dir, id, stage, resultOnSubmit string, args ...string) (string, func() error) {
	t.Helper()
	tmuxBinary, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux not available")
	}
	control := t.TempDir()
	t.Setenv("FAB_TEST_DELIVER_TMUX", tmuxBinary)
	t.Setenv("FAB_TEST_DELIVER_CONTROL", control)
	t.Setenv("FAB_TEST_DELIVER_RECORD", dispatch.YAMLPath(dir, stage))
	t.Setenv("FAB_TEST_DELIVER_RESULT", dispatch.ResultPath(dir, stage))
	t.Setenv("FAB_TEST_DELIVER_RESULT_CONTENT", resultOnSubmit)
	// The wrapper runs tmux under the ORIGINAL PATH. The resolved tmux may be a
	// shim (e.g. run-kit's) that looks tmux up on PATH again; with the control
	// dir first it would find this wrapper and recurse forever.
	t.Setenv("FAB_TEST_TMUX_PATH", os.Getenv("PATH"))
	t.Setenv("PATH", control+string(os.PathListSeparator)+os.Getenv("PATH"))
	const tmuxWrapper = `#!/bin/sh
set -e
control="$FAB_TEST_DELIVER_CONTROL"
tmux="$FAB_TEST_DELIVER_TMUX"
PATH="$FAB_TEST_TMUX_PATH"
export PATH
case "$*" in
  *'send-keys -t '*)
    if [ ! -e "$control/first-key.yaml" ]; then
      cp "$FAB_TEST_DELIVER_RECORD" "$control/first-key.yaml"
    fi
    printf '%s\n' "$*" >> "$control/keys" ;;
esac
case "$*" in
  *'send-keys -t '*' Enter')
    "$tmux" "$@"
    if [ -n "$FAB_TEST_DELIVER_RESULT_CONTENT" ]; then
      printf '%s' "$FAB_TEST_DELIVER_RESULT_CONTENT" > "$FAB_TEST_DELIVER_RESULT"
    fi
    : > "$control/submitted" ;;
  *'capture-pane '*)
    if [ -e "$control/submitted" ] && mkdir "$control/paused" 2>/dev/null; then
      "$tmux" "$@" > "$control/capture"
      : > "$control/verifying"
      while [ ! -e "$control/release" ]; do sleep 0.01; done
      cat "$control/capture"
    else
      exec "$tmux" "$@"
    fi ;;
  *) exec "$tmux" "$@" ;;
esac
`
	if err := os.WriteFile(filepath.Join(control, "tmux"), []byte(tmuxWrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	finished := make(chan struct{})
	var deliveryErr error
	var stderr string
	go func() {
		defer close(finished)
		_, stderr, deliveryErr = runDeliver(t, append([]string{id, stage}, args...)...)
	}()
	finish := func() error {
		mustWriteAsync(filepath.Join(control, "release"), "")
		<-finished
		if deliveryErr != nil {
			return fmt.Errorf("%w (%s)", deliveryErr, stderr)
		}
		return nil
	}
	t.Cleanup(func() { _ = finish() })
	deadline := time.After(8 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(control, "verifying")); err == nil {
			return control, finish
		}
		select {
		case <-finished:
			t.Fatalf("delivery stopped before verification: %v (%s)", deliveryErr, stderr)
		case <-deadline:
			t.Fatal("delivery did not reach the verification capture")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// contendWithDelivery starts a competing verb and verifies it waits while the
// delivery capture is paused. Cleanup releases delivery even on test failure.
func contendWithDelivery(t *testing.T, finish func() error, run func() error) func() error {
	t.Helper()
	started, done := make(chan struct{}), make(chan struct{})
	var err error
	go func() {
		defer close(done)
		close(started)
		err = run()
	}()
	t.Cleanup(func() { _ = finish(); <-done })
	<-started
	select {
	case <-done:
		t.Fatalf("competing command returned before delivery finalized: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	return func() error {
		<-done
		return err
	}
}

// newTmuxPane starts a PRIVATE tmux server (its socket dir isolated per test),
// opens one session whose pane runs command, and returns a runner bound to that
// server plus the pane id. The live-agent stand-in for a "ready" fixture is
// readyPaneCommand — never an empty command: the default shell is a SHELL
// foreground, which the gate's agent-takeover precondition classifies
// `booting` (the cooked-tty false-echo window is the exact failure the gate
// now closes), so a bare shell can no longer stand in for an agent.
// A non-empty command is returned only once its program has taken the pane's
// foreground (awaitTakeover). tmux absence is a skip, never a failure.
func newTmuxPane(t *testing.T, server, command string, width int) (tmux func(args ...string) (string, error), paneID string) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not available")
	}
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))
	tmux = func(args ...string) (string, error) {
		out, err := exec.Command("tmux", append([]string{"-L", server}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	newSession := []string{"new-session", "-d", "-s", "s", "-x", strconv.Itoa(width), "-y", "24"}
	if command != "" {
		newSession = append(newSession, command)
	}
	if out, err := tmux(newSession...); err != nil {
		t.Skipf("could not start tmux server (%v): %s", err, out)
	}
	t.Cleanup(func() { _, _ = tmux("kill-server") })
	paneID, err := tmux("display-message", "-p", "-t", "s", "#{pane_id}")
	if err != nil || paneID == "" {
		t.Fatalf("resolve pane id: %v (%q)", err, paneID)
	}
	if command != "" {
		awaitTakeover(t, tmux, paneID)
	}
	return tmux, paneID
}

// awaitTakeover waits until the pane's foreground is the fixture's own program.
// Every non-empty fixture ends by EXPLICITLY exec'ing a non-shell (`exec cat`,
// `exec sleep`) — the test default-shell is /bin/sh, which, unlike zsh, does not
// exec the last command of a list on its own — but until then the foreground reads `tmux`
// (the forked child before its exec) or `sh` (still running the fixture's
// leading commands) — and a probe in that window is correctly classified
// `booting` by the agent-takeover precondition, failing any fixture that
// expects `parked` or `ready`. How long the window lasts depends on the host's
// process start-up cost, so it is waited out rather than raced.
func awaitTakeover(t *testing.T, tmux func(args ...string) (string, error), paneID string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var cur string
	for time.Now().Before(deadline) {
		out, err := tmux("display-message", "-p", "-t", paneID, "#{pane_current_command}")
		cur = out
		if err == nil && cur != "" && cur != "tmux" && !pane.IsShellCommand(cur) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("pane %s foreground never left the shell (last %q)", paneID, cur)
}

// settledPane returns the pane's content once its initial screen has finished
// drawing — non-empty and unchanged across two consecutive reads. The refused-verb
// tests diff a later capture against this baseline to prove nothing was typed; a
// baseline taken before the shell draws its prompt makes that diff blame the
// prompt's late arrival on the verb under test (the CI-runner race).
func settledPane(t *testing.T, tmux func(args ...string) (string, error), paneID string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var prev string
	for time.Now().Before(deadline) {
		cur, err := tmux("capture-pane", "-p", "-t", paneID)
		if err == nil && cur != "" && cur == prev {
			return cur
		}
		if err == nil {
			prev = cur
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("pane %s never settled (last capture %q)", paneID, prev)
	return ""
}

// runReady executes `fab dispatch ready`, returning stdout and error.
func runReady(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := dispatchReadyCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

// TestDispatchDeliver_RefusesNonPaneDispatches pins the two shared preconditions of
// `ready` and `deliver`: both verbs only make sense against a LIVE PANE worker, and
// each refusal names what the caller should reach for instead.
func TestDispatchDeliver_RefusesNonPaneDispatches(t *testing.T) {
	t.Run("headless record", func(t *testing.T) {
		repoRoot, id := setupDispatchRepo(t, "sh -c 'exit 0'")
		dir := dispatch.DirFor(repoRoot, id)
		mustMkdir(t, dir)
		if err := dispatch.Save(dir, "apply", &dispatch.Dispatch{
			PID: 4242, PGID: 4242, SpawnCmd: "x", StartedAt: "t",
		}); err != nil {
			t.Fatal(err)
		}

		for verb, run := range map[string]func() error{
			"deliver": func() error { _, _, err := runDeliver(t, "abcd", "apply"); return err },
			"ready":   func() error { _, err := runReady(t, "abcd", "apply"); return err },
		} {
			err := run()
			if err == nil {
				t.Fatalf("%s must refuse a headless dispatch", verb)
			}
			if !strings.Contains(err.Error(), "headless") {
				t.Errorf("%s error = %q, want it to name the headless record", verb, err)
			}
		}
	})

	t.Run("dead pane", func(t *testing.T) {
		repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
		// An unreachable socket makes the recorded pane unobservable, i.e. dead.
		t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, "fabtest-deliver-dead"))
		seedPaneDispatch(t, repoRoot, id, "apply", "%99", "fabtest-deliver-dead")

		_, _, err := runDeliver(t, "abcd", "apply")
		if err == nil {
			t.Fatal("deliver must refuse when the pane is gone")
		}
		if !strings.Contains(err.Error(), "fab dispatch restart") {
			t.Errorf("error = %q, want it to point at restart (the verb that opens a fresh worker)", err)
		}
	})

	t.Run("no dispatch at all", func(t *testing.T) {
		setupDispatchRepo(t, "sh -c 'exit 0'")
		_, _, err := runDeliver(t, "abcd", "apply")
		if err == nil {
			t.Fatal("deliver must error when no dispatch record exists")
		}
		if !strings.Contains(err.Error(), "no dispatch for") {
			t.Errorf("error = %q, want the family's no-dispatch message", err)
		}
	})
}

// TestDispatchDeliver_RefusesAMidStageWorker is the no-input-injection rule in
// code: between `open` and a successful `deliver` the pane holds no stage context
// and may be typed into, but a DELIVERED worker executing its stage never may. The
// pane must be genuinely alive for the refusal to be about the worker's state
// rather than the pane's absence.
func TestDispatchSenders_RefuseCompletedRecordOfOccupiedPane(t *testing.T) {
	repoRoot, id := setupDispatchRepo(t, "")
	dir := dispatch.DirFor(repoRoot, id)
	tmux, source := reusePaneFixture(t)
	if err := dispatch.Save(dir, "apply", source); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, dispatch.ResultPath(dir, "apply"), "status: success\n")
	prompt := dispatch.PromptPath(dir, "apply")
	mustWrite(t, prompt, "apply continuation\n")
	if _, err := runOpen(t, "hydrate prompt", id, "hydrate", "--reuse-pane", "apply"); err != nil {
		t.Fatalf("handoff to hydrate: %v", err)
	}
	awaitTakeover(t, tmux, source.Pane)
	if _, stderr, err := runDeliver(t, id, "hydrate"); err != nil {
		t.Fatalf("deliver hydrate: %v (stderr: %s)", err, stderr)
	}
	beforeFiles := readReuseFiles(t, dir)
	beforeScreen := settledPane(t, tmux, source.Pane)

	for _, args := range [][]string{
		{"dispatch", "deliver", id, "apply", "--prompt-file", prompt},
		{"dispatch", "ready", id, "apply"},
	} {
		t.Run(args[1], func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(args, &out, &errOut)
			if code != 1 || out.Len() != 0 || !strings.Contains(errOut.String(), "occupied by running stage abcd/hydrate") {
				t.Errorf("%s exit = %d, stdout = %q, stderr = %q; want occupied pane refusal",
					args[1], code, out.String(), errOut.String())
			}
			if screen := mustTmux(t, tmux, "capture-pane", "-p", "-t", source.Pane); screen != beforeScreen {
				t.Errorf("refusal changed pane contents from %q to %q", beforeScreen, screen)
			}
			if files := readReuseFiles(t, dir); !reflect.DeepEqual(files, beforeFiles) {
				t.Errorf("refusal changed dispatch files: before = %v, after = %v", beforeFiles, files)
			}
		})
	}
}

func TestDispatchDeliver_RefusesAMidStageWorker(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
	server := "fabtest-midstage"
	tmux, paneID := newTmuxPane(t, server, readyPaneCommand, 80)

	dir := seedPaneDispatch(t, repoRoot, id, "apply", paneID, server)
	rec, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatal(err)
	}
	rec.Delivered = true
	if err := dispatch.Save(dir, "apply", rec); err != nil {
		t.Fatal(err)
	}

	// Delivered, live pane, NO result ⇒ the worker is executing its stage.
	before := settledPane(t, tmux, paneID)
	_, _, err = runDeliver(t, "abcd", "apply")
	if err == nil {
		t.Fatal("deliver must refuse a worker that is mid-stage")
	}
	if !strings.Contains(err.Error(), "still running") {
		t.Errorf("error = %q, want it to name the running worker", err)
	}
	// And nothing was typed: the refusal precedes every send.
	if after, err := tmux("capture-pane", "-p", "-t", paneID); err == nil && after != before {
		t.Errorf("the pane changed (%q → %q); a refused delivery must send nothing", before, after)
	}

	// The sanctioned continuation case: the worker finished and sits at its prompt
	// (result present ⇒ `done`), so a continuation prompt MAY be delivered. Only the
	// guard is under test here, so a missing prompt file is enough to prove it was
	// passed — the error is about the file, not about the worker's state.
	mustWrite(t, dispatch.ResultPath(dir, "apply"), "stage: apply\nstatus: success\n")
	_, _, err = runDeliver(t, "abcd", "apply", "--prompt-file", "nope.md")
	if err == nil || strings.Contains(err.Error(), "still running") {
		t.Errorf("a `done` worker must pass the mid-stage guard, got %v", err)
	}
}

// TestDispatchDeliver_MissingPromptFileErrorsBeforeTyping: a pointer at a file that
// is not there would type cleanly, verify cleanly, and leave the worker reading
// nothing — the silent failure the whole choreography exists to prevent. Both the
// stage's own prompt and a --prompt-file continuation are checked.
func TestDispatchDeliver_MissingPromptFileErrorsBeforeTyping(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
	server := "fabtest-noprompt"
	_, paneID := newTmuxPane(t, server, readyPaneCommand, 80)

	seedPaneDispatch(t, repoRoot, id, "apply", paneID, server) // no {stage}-prompt.md

	for _, args := range [][]string{
		{"abcd", "apply"},
		{"abcd", "apply", "--prompt-file", "does/not/exist.md"},
	} {
		_, _, err := runDeliver(t, args...)
		if err == nil {
			t.Fatalf("%v: deliver must refuse when the prompt file is absent", args)
		}
		if !strings.Contains(err.Error(), "nothing to deliver") {
			t.Errorf("%v: error = %q, want the nothing-to-deliver message", args, err)
		}
	}
}

// TestDeliveryPointerPath_PromptFileIsRepoRelative pins the anchoring of a
// caller-supplied --prompt-file. The flag is documented and exampled as
// repo-relative (`.fab-dispatch/{id}/apply-continuation.md`), but a raw os.Stat
// reads it against the CALLER's cwd — and `fab` runs from anywhere inside the
// repo, because resolve.FabRoot walks upward. Delivered from a subdirectory, that
// mismatch failed the existence check on a file that was right there, so a
// rework-cycle continuation was unreachable outside the repo root.
//
// It is exercised below the command layer because the guards above it need a live
// tmux pane; the anchoring is what is under test, not the choreography.
func TestDeliveryPointerPath_PromptFileIsRepoRelative(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
	dir := dispatch.DirFor(repoRoot, id)
	rel := filepath.Join(dispatch.DirName, id, "apply-continuation.md")
	mustWrite(t, filepath.Join(repoRoot, rel), "rework: fix the thing\n")

	// The cwd the raw Stat got wrong. setupDispatchRepo's cleanup restores it.
	sub := filepath.Join(repoRoot, "src", "go")
	mustMkdir(t, sub)
	if err := os.Chdir(sub); err != nil {
		t.Fatal(err)
	}

	want := filepath.ToSlash(rel)
	for _, tc := range []struct{ name, arg string }{
		{"repo-relative", rel},
		{"absolute", filepath.Join(repoRoot, rel)},
	} {
		got, err := deliveryPointerPath(dir, "apply", tc.arg)
		if err != nil {
			t.Fatalf("%s --prompt-file must resolve from a subdirectory: %v", tc.name, err)
		}
		// Both spellings name one file, so both must type the same short pointer —
		// the pane's cwd is the repo root, which is what makes it readable there.
		if got != want {
			t.Errorf("%s: pointer = %q, want the repo-relative %q", tc.name, got, want)
		}
	}

	// The anchoring must not invent a file: a relative path with nothing behind it
	// still fails the existence check, which is the silent-failure guard itself.
	if _, err := deliveryPointerPath(dir, "apply", "does/not/exist.md"); err == nil {
		t.Error("an anchored --prompt-file that is absent must still be refused")
	}
}

// TestDispatchDeliver_PartialStashIsRestored covers the failure the stash exists
// for turning on the stash itself: the result file has already been removed when
// the NEXT signal fails to stash, so a stash that dropped what it had got through
// would lose the previous cycle's result for good and leave the dispatch at
// `delivered: true` with no result — derived state `running`, which every
// recovery verb refuses.
//
// An unreadable `{stage}.exit` (here a directory, the cheapest portable way to
// make os.ReadFile fail on a path that stats fine) forces the partial failure.
func TestDispatchDeliver_PartialStashIsRestored(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
	server := "fabtest-deliver-stash"
	_, paneID := newTmuxPane(t, server, readyPaneCommand, 80)

	dir := seedPaneDispatch(t, repoRoot, id, "apply", paneID, server)
	mustWrite(t, dispatch.PromptPath(dir, "apply"), "the full stage prompt\n")
	const priorResult = "stage: apply\nstatus: success\nsummary: cycle 1\n"
	mustWrite(t, dispatch.ResultPath(dir, "apply"), priorResult)
	if err := os.Mkdir(dispatch.ExitPath(dir, "apply"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, _, err := runDeliver(t, "abcd", "apply"); err == nil {
		t.Fatal("a stash that cannot read a completion signal must fail the delivery")
	}
	got, err := os.ReadFile(dispatch.ResultPath(dir, "apply"))
	if err != nil {
		t.Fatalf("the already-stashed result must be put back on a partial failure: %v", err)
	}
	if string(got) != priorResult {
		t.Errorf("restored result = %q, want the untouched %q", got, priorResult)
	}
}

// TestDispatchDeliver_Integration is the end-to-end path against a real tmux pane
// running a non-shell foreground (readyPaneCommand) — enough of an "agent" for the
// choreography's terms to mean something: it echoes typed text (the echo check)
// and reacts to Enter (the busy check).
//
// It pins the three observable outcomes of a successful delivery: the readiness
// probe reports `ready`, the pointer reaches the pane, and the record flips to
// delivered. Together they are what a sequencer reads to know a worker
// actually has its prompt — the thing the previous spawn-time argument could not
// tell anyone.
func TestDispatchDeliver_Integration(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
	server := "fabtest-deliver"
	tmux, paneID := newTmuxPane(t, server, readyPaneCommand, 200)

	dir := seedPaneDispatch(t, repoRoot, id, "apply", paneID, server)
	mustWrite(t, dispatch.PromptPath(dir, "apply"), "the full stage prompt\nline two\n")
	// A stale result from a previous cycle: delivery must clear it, or the very
	// next `wait` would return `done` on the OLD result instead of the work just
	// started.
	mustWrite(t, dispatch.ResultPath(dir, "apply"), "stage: apply\nstatus: success\n")

	// The gate first: a live non-shell foreground echoes the sentinel, so the pane
	// reads ready and the report is the bare word with no snippet.
	readyOut, err := runReady(t, "abcd", "apply")
	if err != nil {
		t.Fatalf("ready: %v", err)
	}
	if readyOut != string(pane.ReadyReady)+"\n" {
		t.Errorf("ready output = %q, want exactly %q", readyOut, string(pane.ReadyReady)+"\n")
	}

	stdout, _, err := runDeliver(t, "abcd", "apply")
	if err != nil {
		t.Fatalf("deliver: %v", err)
	}
	// EQUALITY, not containment: the pointer must be the REPO-RELATIVE path, and a
	// containment check is satisfied by an absolute path that merely ends with it —
	// which is exactly how a broken repo-relative rendering would read.
	wantPointer := ".fab-dispatch/" + id + "/apply-prompt.md"
	wantLine := "delivered " + id + "/apply (pane " + paneID + ", prompt " + wantPointer + ")\n"
	if stdout != wantLine {
		t.Errorf("stdout = %q, want exactly %q", stdout, wantLine)
	}

	rec, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !rec.Delivered {
		t.Error("a verified delivery must flip the record's delivery marker")
	}
	if _, err := os.Stat(dispatch.ResultPath(dir, "apply")); !os.IsNotExist(err) {
		t.Error("delivery must clear the previous attempt's result file")
	}

	// The pane really received the POINTER — never the prompt body, which cannot
	// ride send-keys reliably.
	captured, err := tmux("capture-pane", "-p", "-t", paneID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(captured, wantPointer) {
		t.Errorf("pane captured %q, want the pointer naming %s", captured, wantPointer)
	}
	if strings.Contains(captured, "line two") {
		t.Errorf("pane received prompt BODY content (%q); only the pointer is delivered", captured)
	}

	historyPath := dispatchHistoryPath(repoRoot)
	events := readDispatchEvents(t, historyPath)
	if len(events) != 1 || events[0]["action"] != "start" || events[0]["rung"] != "pane" || events[0]["kind"] != "fresh" ||
		len(rec.Run) != 8 || events[0]["run"] != rec.Run {
		t.Fatalf("want one fresh pane start, got %v", events)
	}
	resultPath := dispatch.ResultPath(dir, "apply")
	mustWrite(t, resultPath, "status: success\n")
	resultTS := time.Now().Add(-40 * time.Second).UTC().Truncate(time.Second)
	if err := os.Chtimes(resultPath, resultTS, resultTS); err != nil {
		t.Fatal(err)
	}
	continuation := filepath.Join(dir, "apply-continuation.md")
	mustWrite(t, continuation, "rework the reported finding\n")
	if _, stderr, err := runDeliver(t, id, "apply", "--prompt-file", continuation); err != nil {
		t.Fatalf("deliver continuation: %v (stderr: %s)", err, stderr)
	}
	events = readDispatchEvents(t, historyPath)
	continued, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[1]["action"] != "end" || events[1]["kind"] != "fresh" || events[1]["state"] != "done" ||
		events[1]["ts"] != resultTS.Format(time.RFC3339) || events[1]["run"] != rec.Run || events[2]["action"] != "start" ||
		events[2]["kind"] != "continuation" || events[2]["run"] != continued.Run || continued.Run == rec.Run {
		t.Fatalf("want prior run closed at the result time, then continuation started: %v", events)
	}
	mustWrite(t, resultPath, "status: success\n")
	if _, err := runReap(t, id, "apply"); err != nil {
		t.Fatal(err)
	}
	events = readDispatchEvents(t, historyPath)
	if len(events) != 4 || events[3]["action"] != "end" || events[3]["kind"] != "continuation" || events[3]["state"] != "done" {
		t.Fatalf("want reap to close the continuation: %v", events)
	}
}

// TestDispatchDeliver_FailedContinuationStaysRecoverable is the fallback path the
// pane-arm resume rests on: resume is an OPTIMIZATION, so a continuation that
// fails to deliver must leave the dispatch exactly as it found it — otherwise the
// record sits at `delivered: true` with no result, derived state `running`, and
// every recovery verb refuses (`deliver` via the mid-stage guard, `open` via its
// already-running check), which would make the documented fresh-dispatch fallback
// unexecutable without an undocumented `fab dispatch kill`.
//
// A pane parked behind a wall (echo off, stable screen) is the failure: the
// readiness precondition refuses both attempts, so nothing is ever submitted.
func TestDispatchDeliver_ReconcilesResultDuringVerification(t *testing.T) {
	repoRoot, id := setupDispatchRepo(t, "")
	const stage, server = "apply", "fabtest-deliver-fast-result"
	_, paneID := newTmuxPane(t, server, readyPaneCommand, 200)
	dir := seedPaneDispatch(t, repoRoot, id, stage, paneID, server)
	mustWrite(t, dispatch.PromptPath(dir, stage), "apply the change\n")
	control, finish := pauseDispatchDelivery(t, dir, id, stage, "status: success\n")
	beforeSend, err := dispatch.Load(control, "first-key")
	if err != nil || len(beforeSend.Run) != 8 || beforeSend.Delivered {
		t.Fatalf("first keystroke saw record %+v, %v; want a token with delivery unset", beforeSend, err)
	}
	resultTime := time.Now().Add(-5 * time.Second).UTC().Truncate(time.Second)
	if err := os.Chtimes(dispatch.ResultPath(dir, stage), resultTime, resultTime); err != nil {
		t.Fatal(err)
	}
	historyPath := dispatchHistoryPath(repoRoot)
	if events := readDispatchEvents(t, historyPath); len(events) != 0 {
		t.Fatalf("unverified delivery recorded history: %v", events)
	}
	if err := finish(); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	// Check history before status can append the end. Removing reconciliation
	// leaves only the start and fails this assertion.
	events := readDispatchEvents(t, historyPath)
	if len(events) != 2 || events[0]["action"] != "start" || events[1]["action"] != "end" ||
		events[0]["run"] != beforeSend.Run || events[1]["run"] != beforeSend.Run ||
		events[1]["state"] != "done" || events[1]["ts"] != resultTime.Format(time.RFC3339) {
		t.Fatalf("want verified start followed by one end at the result mtime, got %v", events)
	}
	if state, err := runStatus(t, id, stage); err != nil || state != "done\n" {
		t.Fatalf("status after verification = %q, %v; want done", state, err)
	}
	if after := readDispatchEvents(t, historyPath); !reflect.DeepEqual(after, events) {
		t.Fatalf("status changed history: before %v, after %v", events, after)
	}
}

func TestDispatchDeliver_FailedContinuationStaysRecoverable(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
	server := "fabtest-deliver-fail"
	_, paneID := newTmuxPane(t, server, parkedPaneCommand, 80)

	dir := seedPaneDispatch(t, repoRoot, id, "apply", paneID, server)
	rec, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatal(err)
	}
	rec.Delivered = true
	if err := dispatch.Save(dir, "apply", rec); err != nil {
		t.Fatal(err)
	}
	// The previous cycle's result — what makes this a CONTINUATION (state `done`,
	// the sanctioned case) rather than an initial delivery.
	const priorResult = "stage: apply\nstatus: success\nsummary: cycle 1\n"
	resultPath := dispatch.ResultPath(dir, "apply")
	mustWrite(t, resultPath, priorResult)
	resultTS := time.Now().Add(-time.Minute).Truncate(time.Second)
	if err := os.Chtimes(resultPath, resultTS, resultTS); err != nil {
		t.Fatal(err)
	}
	priorToken := seedDispatchHistory(t, repoRoot, "apply")
	continuation := filepath.Join(dir, "apply-continuation.md")
	mustWrite(t, continuation, "rework: fix the thing\n")

	_, stderr, err := runDeliver(t, "abcd", "apply", "--prompt-file", continuation)
	if err == nil {
		t.Fatal("delivery into a parked pane must fail")
	}
	// The capture snippet is the last thing written to stderr, so it must end its
	// line — the same shared termination `ready`'s report relies on.
	if !strings.HasSuffix(stderr, "\n") {
		t.Errorf("stderr = %q, want the capture snippet to end with a newline", stderr)
	}

	got, err := os.ReadFile(dispatch.ResultPath(dir, "apply"))
	if err != nil {
		t.Fatalf("the previous result must survive a delivery that never verified: %v", err)
	}
	if string(got) != priorResult {
		t.Errorf("restored result = %q, want the untouched %q", got, priorResult)
	}
	if info, err := os.Stat(resultPath); err != nil || !info.ModTime().Equal(resultTS) {
		t.Errorf("result timestamp not restored: %v, %v", info, err)
	}
	if events := readDispatchEvents(t, dispatchHistoryPath(repoRoot)); len(events) != 1 || events[0]["action"] != "start" {
		t.Errorf("failed delivery altered worker history: %v", events)
	}

	// Which is what keeps the fallback executable: the dispatch reads `done`, not
	// `running`, so a fresh `fab dispatch open` is not refused.
	after, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatal(err)
	}
	if after.Run != priorToken || !after.Delivered {
		t.Errorf("failed delivery did not restore the prior record: %+v", after)
	}
	running, err := priorRunning(dir, "apply", after)
	if err != nil {
		t.Fatal(err)
	}
	if running {
		t.Error("a failed continuation left the dispatch reading `running`; the fresh-dispatch fallback would be refused")
	}
}
