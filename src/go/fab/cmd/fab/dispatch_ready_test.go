package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
)

// This file covers `fab dispatch ready`'s REPORT — the surface the sequencer's
// judgment rounds read. The classification itself is unit-tested against scripted
// captures in internal/pane/gate_test.go; what can only be pinned here is what
// a non-`ready` answer actually prints, and that answering at all is a success.
//
// The `ready` case rides the end-to-end delivery test in dispatch_deliver_test.go,
// where a live non-shell pane (readyPaneCommand) echoes the sentinel.

// parkedPaneCommand is a pane that swallows typed input on a stable screen —
// mechanically indistinguishable from a first-run trust dialog, which is the
// point: the gate classifies by echo and stability, never by dialog text. `stty
// -echo` stops the tty echoing what is typed, and `sleep` never reads it.
const parkedPaneCommand = "stty -echo; echo TRUST-THIS-FOLDER-WALL; exec sleep 300"

// bootingPaneCommand is the same swallowed input on a screen that has not been
// drawn yet — a TUI still starting rather than a wall holding the input.
const bootingPaneCommand = "stty -echo; exec sleep 300"

// readyPaneCommand is the live-agent stand-in for every "ready" fixture: a
// NON-shell foreground that still echoes typed text and reacts to Enter. This
// fixture changed BECAUSE THE GATE'S SPEC CHANGED (Constitution VII — spec
// drives tests, never the reverse): the readiness gate now requires agent
// takeover — while a pane's foreground command is a shell it classifies
// `booting` and types nothing, because a cooked-mode shell echoes the
// sentinel by itself (the false-ready window this gate closed). The default
// shell that previously stood in here can therefore never classify `ready`;
// `cat` (basename outside the shell set, cooked-mode tty echo, screen
// advances on Enter) holds every property the choreography asserts without
// depending on which login shell the host runs. The leading `echo` draws a
// banner so the pane's settled screen is non-blank — the refusal tests'
// baseline diff (settledPane/settledCapture) requires one, and a bare `cat`
// screen stays empty until something is typed.
const readyPaneCommand = "echo READY-PANE; exec cat"

func TestDispatchReady_WaitsForDeliveryAndRefusesMidStageInput(t *testing.T) {
	repoRoot, id := setupDispatchRepo(t, "")
	const stage, server = "apply", "fabtest-ready-during-delivery"
	_, paneID := newTmuxPane(t, server, readyPaneCommand, 200)
	dir := seedPaneDispatch(t, repoRoot, id, stage, paneID, server)
	rec, err := dispatch.Load(dir, stage)
	if err != nil {
		t.Fatal(err)
	}
	rec.Delivered = true
	if err := dispatch.Save(dir, stage, rec); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, dispatch.ResultPath(dir, stage), "status: success\n")
	continuation := filepath.Join(dir, "apply-continuation.md")
	mustWrite(t, continuation, "rework the change\n")
	control, finish := pauseDispatchDelivery(t, dir, id, stage, "", "--prompt-file", continuation)
	current, err := dispatch.Load(dir, stage)
	if err != nil || !current.Delivered {
		t.Fatalf("record after Enter = %+v, %v; want delivery marker set", current, err)
	}
	keysPath := filepath.Join(control, "keys")
	before, err := os.ReadFile(keysPath)
	if err != nil {
		t.Fatal(err)
	}
	readyResult := contendWithDelivery(t, finish, func() error {
		_, err := runReady(t, id, stage)
		return err
	})
	if err := finish(); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	if err := readyResult(); err == nil || !strings.Contains(err.Error(), "still running") {
		t.Fatalf("ready = %v; want mid-stage refusal", err)
	}
	if after, err := os.ReadFile(keysPath); err != nil || string(after) != string(before) {
		t.Fatalf("ready sent input: keys before %q, after %q (%v)", before, after, err)
	}
}

// TestDispatchReady_RefusesAMidStageWorker: the probe is a SENDER — it types the
// sentinel and presses C-u — so it is bound by the same no-input-injection rule as
// `deliver`. Against a delivered worker still executing its stage it must refuse
// before touching the keyboard; against the same worker once its result is present
// (`done`, the sanctioned continuation case) it must still answer.
func TestDispatchReady_RefusesAMidStageWorker(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
	server := "fabtest-ready-midstage"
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

	before := settledPane(t, tmux, paneID)
	if _, err := runReady(t, "abcd", "apply"); err == nil {
		t.Fatal("ready must refuse a worker that is mid-stage")
	} else if !strings.Contains(err.Error(), "still running") {
		t.Errorf("error = %q, want it to name the running worker", err)
	}
	if after, err := tmux("capture-pane", "-p", "-t", paneID); err == nil && after != before {
		t.Errorf("the pane changed (%q → %q); a refused probe must send nothing", before, after)
	}

	// Result present ⇒ `done`: the worker is back at its prompt, so probing it
	// ahead of a continuation delivery is exactly what the gate is for.
	mustWrite(t, dispatch.ResultPath(dir, "apply"), "stage: apply\nstatus: success\n")
	out, err := runReady(t, "abcd", "apply")
	if err != nil {
		t.Fatalf("a `done` worker must pass the mid-stage guard: %v", err)
	}
	if out != string(pane.ReadyReady)+"\n" {
		t.Errorf("report = %q, want %q from the live pane", out, string(pane.ReadyReady)+"\n")
	}
}

// TestDispatchReady_RefusesAnAliasedPane: a record whose pane ID EXISTS but
// whose pane_pid no longer matches (the restart-alias) must hit the same
// gone-worker refusal as a dead pane — the probe is a SENDER, so no sentinel
// may ever be typed into the impostor. Skipped when tmux is unavailable (the
// pane must genuinely exist for the mismatch to be real).
func TestDispatchReady_RefusesAnAliasedPane(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
	server := "fabtest-ready-alias"
	tmux, paneID := newTmuxPane(t, server, readyPaneCommand, 80)

	livePID, err := pane.GetPanePID(paneID, server)
	if err != nil {
		t.Fatalf("read pane pid: %v", err)
	}
	dir := dispatch.DirFor(repoRoot, id)
	mustMkdir(t, dir)
	if err := dispatch.Save(dir, "apply", &dispatch.Dispatch{
		Pane: paneID, Window: dispatch.WindowName(id, "apply"), Server: server,
		PanePID: livePID + 1, SpawnCmd: "claude", StartedAt: "t",
	}); err != nil {
		t.Fatal(err)
	}

	before := settledPane(t, tmux, paneID)
	_, err = runReady(t, "abcd", "apply")
	if err == nil {
		t.Fatal("ready must refuse an aliased (impostor) pane")
	}
	for _, want := range []string{"gone", "fab dispatch restart"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err.Error(), want)
		}
	}
	if after, err := tmux("capture-pane", "-p", "-t", paneID); err == nil && after != before {
		t.Errorf("the impostor pane changed (%q → %q); a refused probe must type nothing", before, after)
	}
}

// TestDispatchReady_NonReadyReports pins both non-`ready` answers end to end: the
// classification line, the pane/socket lines the judgment rounds need to send raw
// `tmux send-keys` (the socket also rides `status --json` as `server`), the
// capture snippet that lets the sequencer see WHAT is holding the input, and
// exit 0 — an observed answer is a success however inconvenient it is, exactly as
// with `fab dispatch wait`'s timeout.
//
// The evidence header rides the snippet: a pane that has drawn nothing yet (the
// booting row) reports the classification and the pane/socket lines and stops,
// because a header with nothing under it reads as a truncated report.
func TestDispatchReady_NonReadyReports(t *testing.T) {
	for _, tt := range []struct {
		name    string
		command string
		want    pane.Readiness
		screen  string
	}{
		{"parked behind a wall", parkedPaneCommand, pane.ReadyParked, "TRUST-THIS-FOLDER-WALL"},
		{"still booting", bootingPaneCommand, pane.ReadyBooting, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repoRoot, id := setupDispatchRepoWithCommands(t, "", "claude")
			server := "fabtest-ready-" + string(tt.want)
			_, paneID := newTmuxPane(t, server, tt.command, 80)
			seedPaneDispatch(t, repoRoot, id, "apply", paneID, server)

			out, err := runReady(t, "abcd", "apply")
			if err != nil {
				t.Fatalf("a classification is never an error: %v", err)
			}

			lines := strings.SplitN(out, "\n", 2)
			if lines[0] != string(tt.want) {
				t.Fatalf("report = %q, want it to open with %q", out, tt.want)
			}
			wants := []string{"pane: " + paneID, "server: " + server}
			if tt.screen != "" {
				wants = append(wants, fmt.Sprintf("--- last %d lines ---", pane.SnippetLines), tt.screen)
			}
			for _, want := range wants {
				if !strings.Contains(out, want) {
					t.Errorf("report = %q, want it to carry %q", out, want)
				}
			}
			if tt.screen == "" && strings.Contains(out, "--- last") {
				t.Errorf("report = %q, want no evidence header above an empty snippet", out)
			}
			// The snippet is the last thing written, so the report must end its
			// line — otherwise the shell prompt lands on the evidence.
			if !strings.HasSuffix(out, "\n") {
				t.Errorf("report = %q, want it to end with a newline", out)
			}
		})
	}
}
