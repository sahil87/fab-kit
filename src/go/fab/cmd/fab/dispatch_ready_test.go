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

// The fixtures keep a non-shell foreground for scripted hexokit readiness
// receipts and optionally print a banner for capture assertions.
const parkedPaneCommand = "echo TRUST-THIS-FOLDER-WALL; exec sleep 300"
const bootingPaneCommand = "exec sleep 300"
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
		t.Fatalf("record during hexokit send = %+v, %v; want delivery marker set", current, err)
	}
	keysPath := filepath.Join(control, "rk-calls")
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
		t.Fatalf("ready invoked hexokit: calls before %q, after %q (%v)", before, after, err)
	}
}

// A live worker with an unfinished stage is protected from hexokit readiness probes.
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

// A pane with a recycled ID is treated as gone before hexokit can probe it.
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

// Non-ready reports include the pane and socket, with a header only when
// the capture has content.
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
			report := "running"
			if tt.want == pane.ReadyParked {
				report = "settled"
			}
			t.Setenv("FAB_TEST_RK_READY_REPORT", report)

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

func TestExistingPaneCommandsRequireCapableRK(t *testing.T) {
	repoRoot, id := setupDispatchRepo(t, "")
	const stage, server = "apply", "fabtest-rk-required"
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))
	dir := seedPaneDispatch(t, repoRoot, id, stage, "%99", server)
	mustWrite(t, dispatch.PromptPath(dir, stage), "prompt\n")
	mustWrite(t, dispatch.ResultPath(dir, stage), "status: success\n")

	for _, capability := range []pane.RKAvailability{pane.RKNotFound, pane.RKTooOld} {
		t.Run(string(capability), func(t *testing.T) {
			stubDispatchRKCapability(t, capability)
			for _, verb := range []string{"ready", "deliver", "kill", "reap"} {
				out, stderr, code := runFabCLI(t, "dispatch", verb, id, stage)
				if code != 1 || out != "" || !strings.Contains(stderr, capability.Err().Error()) {
					t.Errorf("%s = %q, %q, %d; want operational error %v", verb, out, stderr, code, capability.Err())
				}
			}
		})
	}
}
