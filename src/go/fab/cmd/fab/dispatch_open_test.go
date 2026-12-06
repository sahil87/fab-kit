package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
)

// This file covers `fab dispatch open` — pane mode's entry — and with it the
// whole pane half of the shared launch path in dispatch_start.go: prerequisites,
// the two placement shapes, worker-column stacking, and refuse-if-running.
//
// These cases used to drive `fab dispatch start --pane`. They moved here with the
// verb, and the central assertion CHANGED: the spawned pane must receive NO
// prompt. Delivery is now a separate, verified step (`fab dispatch deliver`,
// covered in dispatch_deliver_test.go), which is what decouples pane capability
// from whether a CLI's CLI accepts a positional prompt.

// runOpenCapturingStderr executes `fab dispatch open` with a prompt piped on
// stdin, returning stdout, stderr, and the error.
func runOpenCapturingStderr(t *testing.T, prompt string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := dispatchOpenCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetIn(strings.NewReader(prompt))
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), errb.String(), err
}

// runOpen is runOpenCapturingStderr for the tests that assert only stdout.
func runOpen(t *testing.T, prompt string, args ...string) (string, error) {
	t.Helper()
	stdout, _, err := runOpenCapturingStderr(t, prompt, args...)
	return stdout, err
}

func TestDispatchOpen_ReusePane(t *testing.T) {
	repoRoot, id, gig := setupDispatchRepoGig(t, "", "")
	dir := dispatch.DirFor(repoRoot, id)
	tmux, source := reusePaneFixture(t)
	source.Cli, source.Model, source.Effort, source.Kind = "codex", "gpt-6.2-sol", "xhigh", dispatch.KindFresh
	if err := dispatch.Save(dir, "apply", source); err != nil {
		t.Fatal(err)
	}
	source.Run = seedDispatchHistory(t, repoRoot, "apply")
	sourceResult := dispatch.ResultPath(dir, "apply")
	mustWrite(t, sourceResult, "status: success\n")
	sourceEnd := time.Now().Add(-35 * time.Second).UTC().Truncate(time.Second)
	if err := os.Chtimes(sourceResult, sourceEnd, sourceEnd); err != nil {
		t.Fatal(err)
	}
	if err := dispatch.Save(dir, "hydrate", &dispatch.Dispatch{PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	targetRun := seedDispatchHistory(t, repoRoot, "hydrate")
	stale := []string{
		dispatch.ExitPath(dir, "hydrate"),
		dispatch.ResultPath(dir, "hydrate"),
		dispatch.LogPath(dir, "hydrate"),
	}
	mustWrite(t, stale[0], "0\n")
	mustWrite(t, stale[1], "status: failure\n")
	mustWrite(t, stale[2], "previous attempt\n")
	before := mustTmux(t, tmux, "list-panes", "-a", "-F", "#{pane_id}")

	prompt := "Run Hydrate Behavior.\nRe-read plan.md.\n"
	out, err := runOpen(t, prompt, id, "hydrate", "--reuse-pane", "apply")
	want := "opened abcd/hydrate (pane " + source.Pane + ", reusing abcd/apply)\n"
	if err != nil || out != want {
		t.Fatalf("open = %q, %v; want %q", out, err, want)
	}
	if after := mustTmux(t, tmux, "list-panes", "-a", "-F", "#{pane_id}"); after != before {
		t.Errorf("pane list changed from %q to %q", before, after)
	}
	if calls := gig.Calls(t); len(calls) != 0 {
		t.Errorf("reuse must skip gig; got calls %+v", calls)
	}
	rec, err := dispatch.Load(dir, "hydrate")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Pane != source.Pane || rec.Window != source.Window || rec.Server != source.Server || rec.PanePID != source.PanePID {
		t.Errorf("hydrate pane identity = %+v, want identity from %+v", rec, source)
	}
	if rec.Cli != source.Cli || rec.Model != source.Model || rec.Effort != source.Effort || rec.Kind != dispatch.KindReuse {
		t.Errorf("hydrate profile = %+v, want reused profile from %+v", rec, source)
	}
	historyPath := dispatchHistoryPath(repoRoot)
	events := readDispatchEvents(t, historyPath)
	if rec.Run != "" || len(events) != 4 || events[2]["action"] != "end" || events[2]["run"] != targetRun ||
		events[3]["action"] != "end" || events[3]["run"] != source.Run || events[3]["ts"] != sourceEnd.Format(time.RFC3339) {
		t.Fatalf("reuse should close prior target and source runs before delivery: %v", events)
	}
	record := readReuseFiles(t, dir)[filepath.Base(dispatch.YAMLPath(dir, "hydrate"))]
	if rec.Delivered || strings.Contains(record, "delivered:") {
		t.Errorf("new record should omit delivered: %s", record)
	}
	got, err := os.ReadFile(dispatch.PromptPath(dir, "hydrate"))
	if err != nil || string(got) != prompt {
		t.Errorf("prompt file = %q, %v; want %q", got, err, prompt)
	}
	for _, file := range stale {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("old %s was not cleared: %v", file, err)
		}
	}
	afterSource, err := dispatch.Load(dir, "apply")
	if err != nil || *afterSource != *source || !dispatch.ResultPresent(dir, "apply") {
		t.Errorf("source record or result changed: %+v, %v", afterSource, err)
	}

	out, err = runStatus(t, id, "hydrate")
	if err != nil || !strings.Contains(out, "running") {
		t.Fatalf("status after reuse = %q, %v; want running", out, err)
	}
	awaitTakeover(t, tmux, source.Pane)
	out, stderr, err := runDeliver(t, id, "hydrate")
	want = "delivered abcd/hydrate (pane " + source.Pane + ", prompt .fab-dispatch/abcd/hydrate-prompt.md)\n"
	if err != nil || out != want {
		t.Fatalf("deliver = %q, %v; want %q (stderr: %s)", out, err, want, stderr)
	}
	events = readDispatchEvents(t, historyPath)
	if len(events) != 5 || events[4]["action"] != "start" || events[4]["stage"] != "hydrate" ||
		events[4]["rung"] != "pane" || events[4]["kind"] != "reuse" || events[4]["cli"] != source.Cli ||
		events[4]["model"] != source.Model || events[4]["effort"] != source.Effort {
		t.Fatalf("want a hydrate start with the source profile, got %v", events)
	}
	mustWrite(t, dispatch.ResultPath(dir, "hydrate"), "status: success\n")
	out, err = runStatus(t, id, "hydrate")
	if err != nil || !strings.Contains(out, "done") {
		t.Fatalf("status after result = %q, %v; want done", out, err)
	}
	if waited, err := runWait(t, id, "hydrate", "--timeout", "1"); err != nil || waited != out {
		t.Fatalf("wait = %q, %v; want %q", waited, err, out)
	}
	out, err = runReap(t, id, "hydrate")
	if err != nil || !strings.Contains(out, "reaped pane "+source.Pane) || paneWorkerAlive(source) {
		t.Fatalf("reap hydrate = %q, %v; want shared pane gone", out, err)
	}
	out, err = runReap(t, id, "apply")
	if err != nil || !strings.Contains(out, "already gone") {
		t.Fatalf("reap apply = %q, %v; want already gone", out, err)
	}
}

func TestDispatchOpen_FreshFallbackAfterMalformedSource(t *testing.T) {
	for _, tc := range []struct {
		name      string
		completed bool
	}{
		{"completed sibling is skipped before parsing", true},
		{"unparseable sibling is skipped with a warning", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repoRoot, id := setupDispatchRepoWithCommands(t, "", `sh -c 'echo READY-PANE; exec cat' _`)
			tmux, _ := startPrivateTmuxWithPane(t)
			dir := dispatch.DirFor(repoRoot, id)
			mustMkdir(t, dir)
			mustWrite(t, dispatch.YAMLPath(dir, "apply"), "pane: [\n")
			if tc.completed {
				mustWrite(t, dispatch.ResultPath(dir, "apply"), "status: success\n")
			}
			if _, err := runOpen(t, "handoff", id, "hydrate", "--reuse-pane", "apply"); err == nil ||
				!strings.Contains(err.Error(), "fab dispatch open "+id+" hydrate") {
				t.Fatalf("reuse = %v; want a refusal naming the fresh fallback", err)
			}
			if _, err := runOpen(t, "fresh prompt", id, "hydrate"); err != nil {
				t.Fatalf("fresh open: %v", err)
			}
			fresh, err := dispatch.Load(dir, "hydrate")
			if err != nil {
				t.Fatal(err)
			}
			awaitTakeover(t, tmux, fresh.Pane)
			for _, command := range []string{"ready", "deliver"} {
				var out, errOut bytes.Buffer
				if code := run([]string{"dispatch", command, id, "hydrate"}, &out, &errOut); code != 0 {
					t.Fatalf("%s exit = %d, stdout = %q, stderr = %q", command, code, &out, &errOut)
				}
				warned := strings.Contains(errOut.String(), "warning: skipping sibling dispatch apply")
				if warned == tc.completed {
					t.Errorf("%s stderr = %q, want a sibling warning: %t", command, &errOut, !tc.completed)
				}
				if command == "ready" && out.String() != "ready\n" {
					t.Errorf("ready stdout = %q, want ready", &out)
				}
			}
			if fresh, err := dispatch.Load(dir, "hydrate"); err != nil || !fresh.Delivered {
				t.Fatalf("fresh hydrate was not delivered: %+v, %v", fresh, err)
			}
		})
	}
}

func TestDispatchOpen_ReuseRestoresCompletedAttemptOnSaveFailure(t *testing.T) {
	const writeLimitEnv = "FAB_TEST_REUSE_WRITE_LIMIT"
	if os.Getenv(writeLimitEnv) == "1" {
		// Keep the limit in force through rollback. Ignore SIGXFSZ so writes
		// report EFBIG and the command can handle the error.
		signal.Ignore(syscall.SIGXFSZ)
		var limit syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
		limit.Cur = 512
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
		os.Exit(run([]string{"dispatch", "open", "abcd", "hydrate", "--reuse-pane", "apply"}, os.Stdout, os.Stderr))
	}

	repoRoot, id := setupDispatchRepo(t, "")
	dir := dispatch.DirFor(repoRoot, id)
	const stage = "hydrate"
	_, source := reusePaneFixture(t)
	// The prompt fits under the limit but the record copied from apply does not.
	source.SpawnCmd = strings.Repeat("command ", 150)
	if err := dispatch.Save(dir, "apply", source); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, dispatch.ResultPath(dir, "apply"), "status: success\n")
	if err := dispatch.Save(dir, stage, &dispatch.Dispatch{PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, dispatch.PromptPath(dir, stage), strings.Repeat("previous prompt\n", 70))
	mustWrite(t, dispatch.ExitPath(dir, stage), "0\n")
	mustWrite(t, dispatch.ResultPath(dir, stage), "status: success\nsummary: "+strings.Repeat("r", 1100)+"\n")
	mustWrite(t, dispatch.LogPath(dir, stage), "previous log\n")
	before := readReuseFiles(t, dir)

	child := exec.Command(os.Args[0], "-test.run=^TestDispatchOpen_ReuseRestoresCompletedAttemptOnSaveFailure$")
	child.Dir = repoRoot
	child.Env = append(os.Environ(), writeLimitEnv+"=1")
	child.Stdin = strings.NewReader("replacement prompt\n")
	out, err := child.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 ||
		!strings.Contains(string(out), "write dispatch state") || !strings.Contains(string(out), "file too large") {
		t.Fatalf("open under file-size limit = %q, %v; want record write failure", out, err)
	}
	if after := readReuseFiles(t, dir); !reflect.DeepEqual(before, after) {
		t.Errorf("failed save changed dispatch files: before = %v, after = %v", before, after)
	}
	if out, err := runStatus(t, id, stage); err != nil || !strings.Contains(out, "done") {
		t.Fatalf("status after failed save = %q, %v; want done", out, err)
	}
}

func TestDispatchOpen_ReuseRecoversInterruptedPublication(t *testing.T) {
	for _, tc := range []struct {
		name       string
		publishing bool
		hasRecord  bool
	}{
		{name: "interrupted while moving old files"},
		{name: "interrupted after writing new prompt", publishing: true},
		{name: "interrupted after writing new record", publishing: true, hasRecord: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repoRoot, id := setupDispatchRepo(t, "")
			dir := dispatch.DirFor(repoRoot, id)
			const stage = "hydrate"
			_, source := reusePaneFixture(t)
			if err := dispatch.Save(dir, "apply", source); err != nil {
				t.Fatal(err)
			}
			mustWrite(t, dispatch.ResultPath(dir, "apply"), "status: success\n")
			if err := dispatch.Save(dir, stage, &dispatch.Dispatch{PID: os.Getpid()}); err != nil {
				t.Fatal(err)
			}
			promptPath := dispatch.PromptPath(dir, stage)
			recordPath := dispatch.YAMLPath(dir, stage)
			mustWrite(t, promptPath, "old hydrate prompt\n")
			mustWrite(t, dispatch.ResultPath(dir, stage), "status: success\n")
			mustWrite(t, dispatch.ExitPath(dir, stage), "0\n")
			mustWrite(t, dispatch.LogPath(dir, stage), "old hydrate log\n")
			prior := readReuseFiles(t, dir)

			backupDir := reuseBackupDir(dir, stage)
			mustMkdir(t, backupDir)
			if tc.publishing {
				if err := moveReuseBackup(dir, stage, backupDir); err != nil {
					t.Fatal(err)
				}
				mustWrite(t, filepath.Join(backupDir, reusePublishingMarker), "")
				mustWrite(t, promptPath, "abandoned new prompt\n")
				if tc.hasRecord {
					if err := dispatch.Save(dir, stage, source); err != nil {
						t.Fatal(err)
					}
				}
			} else if err := os.Rename(recordPath, filepath.Join(backupDir, filepath.Base(recordPath))); err != nil {
				t.Fatal(err)
			}

			var out bytes.Buffer
			cmd := dispatchOpenCmd()
			cmd.SetArgs([]string{id, stage, "--reuse-pane", "apply"})
			cmd.SetOut(&out)
			cmd.SetIn(dispatchPromptReader(func(p []byte) (int, error) {
				if recovered := readReuseFiles(t, dir); !reflect.DeepEqual(recovered, prior) {
					t.Fatalf("retry did not restore the prior attempt: got %v, want %v", recovered, prior)
				}
				return copy(p, "retry prompt\n"), io.EOF
			}))
			if err := cmd.Execute(); err != nil || !strings.Contains(out.String(), "reusing abcd/apply") {
				t.Fatalf("retry = %q, %v; want successful reuse", &out, err)
			}
			files := readReuseFiles(t, dir)
			if files[filepath.Base(promptPath)] != "retry prompt\n" || dispatch.ResultPresent(dir, stage) {
				t.Errorf("retry left the wrong prompt or a stale result: %v", files)
			}
		})
	}
}

type dispatchPromptReader func([]byte) (int, error)

func (read dispatchPromptReader) Read(p []byte) (int, error) {
	return read(p)
}

func TestDispatchOpen_ReuseChecksTargetAfterReadingPrompt(t *testing.T) {
	repoRoot, id := setupDispatchRepo(t, "")
	dir := dispatch.DirFor(repoRoot, id)
	_, source := reusePaneFixture(t)
	if err := dispatch.Save(dir, "apply", source); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, dispatch.ResultPath(dir, "apply"), "status: success\n")

	// Simulate another invocation starting hydrate while this one reads stdin.
	var before map[string]string
	cmd := dispatchOpenCmd()
	cmd.SetArgs([]string{id, "hydrate", "--reuse-pane", "apply"})
	cmd.SetIn(dispatchPromptReader(func(p []byte) (int, error) {
		if err := dispatch.Save(dir, "hydrate", &dispatch.Dispatch{PID: os.Getpid()}); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, dispatch.PromptPath(dir, "hydrate"), "running attempt's prompt\n")
		before = readReuseFiles(t, dir)
		return copy(p, "replacement prompt\n"), io.EOF
	}))
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "target dispatch is already running") {
		t.Fatalf("open = %v; want running target refusal", err)
	}
	if after := readReuseFiles(t, dir); !reflect.DeepEqual(before, after) {
		t.Errorf("refusal changed dispatch files: before = %v, after = %v", before, after)
	}
}

func TestDispatchOpen_ReusePaneRefusesSecondHandoffWhileOccupied(t *testing.T) {
	repoRoot, id := setupDispatchRepo(t, "")
	dir := dispatch.DirFor(repoRoot, id)
	_, source := reusePaneFixture(t)
	if err := dispatch.Save(dir, "apply", source); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, dispatch.ResultPath(dir, "apply"), "status: success\n")
	if _, err := runOpen(t, "hydrate prompt", id, "hydrate", "--reuse-pane", "apply"); err != nil {
		t.Fatalf("handoff to hydrate: %v", err)
	}

	before := readReuseFiles(t, dir)
	out, err := runOpen(t, "review prompt", id, "review", "--reuse-pane", "apply")
	if err == nil || out != "" {
		t.Fatalf("second handoff = %q, %v; want a refusal with no stdout", out, err)
	}
	for _, want := range []string{"occupied by running stage abcd/hydrate", "fab dispatch open abcd review"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want %q", err, want)
		}
	}
	if after := readReuseFiles(t, dir); !reflect.DeepEqual(before, after) {
		t.Errorf("refusal changed dispatch files: before = %v, after = %v", before, after)
	}

	mustWrite(t, dispatch.ResultPath(dir, "hydrate"), "status: success\n")
	if _, err := runOpen(t, "review prompt", id, "review", "--reuse-pane", "apply"); err != nil {
		t.Fatalf("handoff after hydrate finished: %v", err)
	}
}

func TestDispatchOpen_ReusePaneRefusals(t *testing.T) {
	tests := []struct {
		name         string
		stage, from  string
		extra        []string
		wantError    string
		wantExitCode int
	}{
		{name: "missing", wantError: "source record is missing"},
		{name: "headless", wantError: "source is headless"},
		{name: "not done", wantError: "source dispatch is not done"},
		{name: "dead", wantError: "source pane is dead"},
		{name: "remain on exit", wantError: "source pane is dead"},
		{name: "aliased", wantError: "identity changed"},
		{name: "missing pane PID", wantError: "PID could not be verified"},
		{name: "running target", wantError: "target dispatch is already running"},
		{name: "same stage", from: "hydrate", wantError: "must be different stages"},
		{name: "unknown source", from: "../apply", wantError: "unknown stage"},
		{name: "unknown target", stage: "../hydrate", wantError: "unknown stage"},
		{name: "server conflict", extra: []string{"--server="}, wantError: "mutually exclusive", wantExitCode: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoRoot, id := setupDispatchRepo(t, "")
			dir := dispatch.DirFor(repoRoot, id)
			switch tt.name {
			case "headless":
				if err := dispatch.Save(dir, "apply", &dispatch.Dispatch{PID: 123, PGID: 123}); err != nil {
					t.Fatal(err)
				}
			case "not done", "dead", "remain on exit", "aliased", "missing pane PID", "running target":
				tmux, source := reusePaneFixture(t)
				switch tt.name {
				case "dead":
					mustTmux(t, tmux, "kill-pane", "-t", source.Pane)
				case "remain on exit":
					retainExitedReusePane(t, tmux, source)
				case "aliased":
					source.PanePID++
				case "missing pane PID":
					source.PanePID = 0
					if !paneWorkerAlive(source) {
						t.Fatal("ordinary dispatch liveness should accept a live pane without a recorded PID")
					}
				case "running target":
					if err := dispatch.Save(dir, "hydrate", source); err != nil {
						t.Fatal(err)
					}
				}
				if err := dispatch.Save(dir, "apply", source); err != nil {
					t.Fatal(err)
				}
				if tt.name != "not done" {
					mustWrite(t, dispatch.ResultPath(dir, "apply"), "status: success\n")
				}
			}
			if tt.name != "missing" {
				mustMkdir(t, dir)
				mustWrite(t, dispatch.PromptPath(dir, "hydrate"), "old prompt\n")
				mustWrite(t, dispatch.ExitPath(dir, "hydrate"), "0\n")
				mustWrite(t, dispatch.LogPath(dir, "hydrate"), "old log\n")
				if tt.name != "running target" {
					mustWrite(t, dispatch.ResultPath(dir, "hydrate"), "status: success\n")
				}
			}
			before := readReuseFiles(t, dir)
			stage, from := "hydrate", "apply"
			if tt.stage != "" {
				stage = tt.stage
			}
			if tt.from != "" {
				from = tt.from
			}
			cmd := []string{"dispatch", "open", id, stage, "--reuse-pane", from}
			wantCode := 1
			if tt.wantExitCode != 0 {
				wantCode = tt.wantExitCode
			}
			var out, errOut bytes.Buffer
			if code := run(append(cmd, tt.extra...), &out, &errOut); code != wantCode || out.Len() != 0 {
				t.Fatalf("open exit = %d, stdout = %q, stderr = %q; want exit %d and no stdout", code, out.String(), errOut.String(), wantCode)
			}
			for _, want := range []string{tt.wantError, "`fab dispatch open " + id + " " + stage + "`"} {
				if !strings.Contains(errOut.String(), want) {
					t.Errorf("error = %q, want %q", errOut.String(), want)
				}
			}
			if after := readReuseFiles(t, dir); !reflect.DeepEqual(before, after) {
				t.Errorf("refusal changed dispatch files: before = %v, after = %v", before, after)
			}
		})
	}
}

func retainExitedReusePane(t *testing.T, tmux func(...string) (string, error), source *dispatch.Dispatch) {
	t.Helper()
	mustTmux(t, tmux, "set-option", "-p", "-t", source.Pane, "remain-on-exit", "on")
	awaitTakeover(t, tmux, source.Pane)
	mustTmux(t, tmux, "send-keys", "-t", source.Pane, "C-d")
	deadline := time.Now().Add(5 * time.Second)
	for mustTmux(t, tmux, "display-message", "-p", "-t", source.Pane, "#{pane_dead}") != "1" {
		if time.Now().After(deadline) {
			t.Fatal("pane process did not exit")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Tmux versions differ on whether the retained pane still reports its PID.
	// The ordinary check accepts either the original PID or an unreadable PID.
	if !paneWorkerAlive(source) {
		t.Fatal("ordinary dispatch liveness should still accept the retained pane")
	}
}

func reusePaneFixture(t *testing.T) (func(...string) (string, error), *dispatch.Dispatch) {
	t.Helper()
	tmux, _ := startPrivateTmuxWithPane(t)
	paneID := mustTmux(t, tmux, "split-window", "-dP", "-F", "#{pane_id}", readyPaneCommand)
	pid, err := pane.GetPanePID(paneID, "default")
	if err != nil {
		t.Fatal(err)
	}
	return tmux, &dispatch.Dispatch{
		Pane: paneID, Window: "fab-abcd-apply", Server: "default", PanePID: pid, Delivered: true,
	}
}

func readReuseFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string, len(entries))
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".yaml.lock") {
			continue // Persistent flock sidecars are independent of attempt data.
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = string(data)
	}
	return files
}

// TestDispatchOpen_WithoutTmuxServerErrors: pane mode requires a reachable
// tmux server and must leave no partial dispatch behind. Targeting a --server socket
// that has no running server is the deterministic way to force the failure
// regardless of whether the test host has tmux running.
func TestDispatchOpen_WithoutTmuxServerErrors(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "sh -c 'exit 0'")
	// A private, empty TMUX_TMPDIR guarantees the named socket has no server.
	server := "fabtest-unreachable"
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))

	_, err := runOpen(t, "prompt", "abcd", "apply", "--server", server)
	if err == nil {
		t.Fatal("expected a hard error when no tmux server is reachable")
	}
	msg := err.Error()
	// "pane mode", not a flag name: `open` IS the pane verb, so the message must
	// not quote a flag the caller never passed. "--headless" is the actionable
	// remedy the guidance owes.
	for _, want := range []string{"pane mode", "tmux", "--headless"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error = %q, want it to mention %q", msg, want)
		}
	}
	if _, err := dispatch.Load(dispatch.DirFor(repoRoot, id), "apply"); !os.IsNotExist(err) {
		t.Errorf("no dispatch record should exist after an unreachable-server error, got %v", err)
	}
}

// TestDispatchOpen_Integration drives the real pane path against an ephemeral
// tmux server: the window is created with the dispatch-window name (and no
// operator marker), the FULL prompt lands in {stage}-prompt.md, and the record
// persists the pane identity without pid/pgid.
//
// THE CENTRAL ASSERTION: the pane receives NOTHING. The composed
// interactive_command reaches tmux verbatim, so a CLI tool's positional-prompt
// grammar is irrelevant to whether it can host a pane worker — and the record
// reads as UNDELIVERED, which is what lets `deliver` tell an empty pane from a
// mid-stage one. Skipped when tmux is unavailable.
func TestDispatchOpen_Integration(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not available")
	}
	// A stand-in interactive_command that behaves like a real agent CLI: TEMPLATED
	// with {model}/{effort} (as the built-in claude default is, so WithProfile
	// substitutes rather than appending flags), echoing any trailing argument — so
	// the test can prove NO argument was appended — then staying alive like an
	// interactive worker sitting at its prompt. `_` fills sh -c's $0 slot so a
	// positional would land in $1.
	repoRoot, id := setupDispatchRepoWithCommands(t, "",
		`sh -c 'echo \"model={model} effort={effort}\"; echo \"got:[$1]\"; sleep 30' _`)

	server := "fabtest-pdisp"
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))
	tmux := func(args ...string) (string, error) {
		out, err := exec.Command("tmux", append([]string{"-L", server}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := tmux("new-session", "-d", "-s", "s", "-x", "80", "-y", "24"); err != nil {
		t.Skipf("could not start tmux server (%v): %s", err, out)
	}
	t.Cleanup(func() { _, _ = tmux("kill-server") })

	fullPrompt := "line one of a long stage prompt\nline two\nline three\n"
	out, err := runOpen(t, fullPrompt, "abcd", "apply", "--server", server)
	if err != nil {
		t.Fatalf("open failed: %v", err)
	}
	// "opened", not "dispatched": the pane exists but holds no prompt yet.
	if !strings.Contains(out, "opened abcd/apply") || !strings.Contains(out, "pane ") {
		t.Errorf("output = %q, want an opened line naming the pane", out)
	}
	if strings.Contains(out, "dispatched") {
		t.Errorf("output = %q, must not claim the stage was dispatched before delivery", out)
	}

	dir := dispatch.DirFor(repoRoot, id)
	rec, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatalf("state not persisted: %v", err)
	}
	if !rec.IsPane() || rec.Mode() != dispatch.ModePane {
		t.Fatalf("record reads as %q, want pane mode (%+v)", rec.Mode(), *rec)
	}
	if rec.Delivered {
		t.Error("an opened pane must record as NOT delivered — delivery is a separate step")
	}
	if rec.Cli != "codex" || rec.Model != "gpt-6-astra" || rec.Effort != "high" || rec.Kind != dispatch.KindFresh {
		t.Errorf("unexpected fresh pane profile: %+v", rec)
	}
	if events := readDispatchEvents(t, dispatchHistoryPath(repoRoot)); len(events) != 0 {
		t.Errorf("opening a pane recorded worker history before delivery: %v", events)
	}
	if rec.PID != 0 || rec.PGID != 0 {
		t.Errorf("pane record must not carry pid/pgid, got %d/%d", rec.PID, rec.PGID)
	}
	if rec.Server != server {
		t.Errorf("server = %q, want %q", rec.Server, server)
	}
	if want := dispatch.WindowName(id, "apply"); rec.Window != want {
		t.Errorf("window = %q, want %q", rec.Window, want)
	}

	// The window really exists under the dispatch-window name, carrying neither
	// the operator's `»` enrollment prefix nor its `›` done marker.
	windowName, err := tmux("display-message", "-p", "-t", rec.Pane, "#W")
	if err != nil {
		t.Fatalf("read window name: %v", err)
	}
	if windowName != dispatch.WindowName(id, "apply") {
		t.Errorf("tmux window name = %q, want %q", windowName, dispatch.WindowName(id, "apply"))
	}
	for _, marker := range []string{"»", "›"} {
		if strings.Contains(windowName, marker) {
			t.Errorf("window name %q must not carry the operator marker %q", windowName, marker)
		}
	}

	// The FULL prompt is on disk, ready for `deliver` to point the worker at.
	promptData, err := os.ReadFile(dispatch.PromptPath(dir, "apply"))
	if err != nil {
		t.Fatalf("prompt not persisted: %v", err)
	}
	if string(promptData) != fullPrompt {
		t.Errorf("prompt file = %q, want the full prompt", string(promptData))
	}
	// And the pane got NEITHER the prompt body NOR a pointer: the launch grammar
	// is composed verbatim, so the stand-in's $1 is empty. The pane starts under
	// `$SHELL -i -c`, which can take a moment on a cold runner, so wait (bounded)
	// for the stand-in's `got:` line before judging what it received.
	var captured string
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		captured, err = tmux("capture-pane", "-p", "-t", rec.Pane)
		if err != nil {
			t.Fatalf("capture pane: %v", err)
		}
		if strings.Contains(captured, "got:[") || time.Now().After(deadline) {
			break
		}
	}
	if !strings.Contains(captured, "got:[]") {
		t.Errorf("pane captured %q, want an EMPTY positional — open must append nothing to interactive_command", captured)
	}
	if strings.Contains(captured, ".fab-dispatch/") || strings.Contains(captured, "line two") {
		t.Errorf("pane received prompt content (%q); open delivers nothing", captured)
	}
	assertWrappedPaneLaunch(t, tmux, rec.Pane, rec.SpawnCmd)
	// The pane is observably alive (the liveness signal status keys on).
	if !pane.PaneAlive(rec.Pane, server) {
		t.Errorf("pane %s should be alive right after open", rec.Pane)
	}

	// The liveness discriminator is recorded: the pane's shell pid, matching the
	// server's own reading, so a later observation can prove the pane this ID
	// names is still the worker (the restart-alias guard).
	wantPID, err := pane.GetPanePID(rec.Pane, server)
	if err != nil {
		t.Fatalf("read pane pid: %v", err)
	}
	if rec.PanePID != wantPID {
		t.Errorf("recorded pane_pid = %d, want the pane's live #{pane_pid} %d", rec.PanePID, wantPID)
	}
}

// TestNotePanePID_WarnNonFatalOnReadFailure is the degraded half of the
// open-time discriminator contract: when the pid read fails, the launch's
// outcome is untouched — the helper warns and leaves PanePID zero (absent on
// disk via omitempty), downgrading that dispatch to existence-only liveness
// rather than failing an already-running worker. An unreachable socket makes
// the read fail deterministically without a tmux server.
func TestNotePanePID_WarnNonFatalOnReadFailure(t *testing.T) {
	server := "fabtest-nosrv-pid"
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))

	rec := &dispatch.Dispatch{Pane: "%99", Server: server}
	var warn bytes.Buffer
	notePanePID(&warn, rec, "%99", server)
	if rec.PanePID != 0 {
		t.Errorf("PanePID = %d, want 0 (absent) after a failed read", rec.PanePID)
	}
	if !strings.Contains(warn.String(), "could not record the pane's shell pid") {
		t.Errorf("warning = %q, want the degraded-liveness warning", warn.String())
	}
}

// TestDispatchOpen_RefuseIfRunningHonorsTheResultFile pins that
// refuse-if-running reads the SAME finished-signal `fab dispatch status` derives
// pane state from: result presence wins over pane liveness. An interactive worker
// never exits on completion — it sits at its prompt — so a liveness-only refusal
// would report `done` from `status` while `open` refused forever, permanently
// stranding a completed attempt that the overwrite contract says is replaceable.
// Skipped when tmux is unavailable (a genuinely live pane is the whole point:
// with a dead pane the old rule would pass too).
func TestDispatchOpen_RefuseIfRunningHonorsTheResultFile(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not available")
	}
	repoRoot, id := setupDispatchRepoWithCommands(t, "", `sh -c 'sleep 30' _`)

	server := "fabtest-pdone"
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))
	tmux := func(args ...string) (string, error) {
		out, err := exec.Command("tmux", append([]string{"-L", server}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := tmux("new-session", "-d", "-s", "s", "-x", "80", "-y", "24"); err != nil {
		t.Skipf("could not start tmux server (%v): %s", err, out)
	}
	t.Cleanup(func() { _, _ = tmux("kill-server") })

	dir := dispatch.DirFor(repoRoot, id)
	if _, err := runOpen(t, "first prompt", "abcd", "apply", "--server", server); err != nil {
		t.Fatalf("first open failed: %v", err)
	}
	first, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !pane.PaneAlive(first.Pane, server) {
		t.Fatalf("pane %s should be alive; the test needs a live pane to be meaningful", first.Pane)
	}

	// While that pane is still ALIVE and carries NO result: genuinely running, so
	// a second open must refuse.
	if _, err := runOpen(t, "second prompt", "abcd", "apply", "--server", server); err == nil {
		t.Fatal("expected refusal while the pane is alive with no result file")
	} else if !strings.Contains(err.Error(), "already running") {
		t.Errorf("error = %q, want the already-running refusal", err.Error())
	}

	// The worker finishes: it writes its result and sits at its prompt (pane still
	// alive). status derives `done`, so open must now OVERWRITE rather than refuse.
	mustWrite(t, dispatch.ResultPath(dir, "apply"), "stage: apply\nstatus: success\n")
	if !pane.PaneAlive(first.Pane, server) {
		t.Fatalf("pane %s died; the finished-but-alive case is what this test covers", first.Pane)
	}

	if _, err := runOpen(t, "third prompt", "abcd", "apply", "--server", server); err != nil {
		t.Fatalf("open over a completed pane attempt should succeed, got: %v", err)
	}
	second, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatalf("Load after overwrite: %v", err)
	}
	if second.Pane == first.Pane {
		t.Errorf("record still names the old pane %s; the attempt was not overwritten", first.Pane)
	}
	// The completed attempt's stale result was cleared for the new run.
	if _, err := os.Stat(dispatch.ResultPath(dir, "apply")); !os.IsNotExist(err) {
		t.Error("stale result file should have been cleared by the overwrite")
	}
	promptData, err := os.ReadFile(dispatch.PromptPath(dir, "apply"))
	if err != nil {
		t.Fatalf("prompt not persisted: %v", err)
	}
	if string(promptData) != "third prompt" {
		t.Errorf("prompt = %q, want the new attempt's prompt", string(promptData))
	}
}

// TestDispatchOpen_AliasedPriorPaneIsOverwritten is the refuse-if-running half of
// the restart-alias contract (its status half is
// TestDispatchStatus_AliasedPaneDerivesOrphaned): a prior record whose pane ID
// still EXISTS but whose pane_pid no longer matches the pane's shell pid is NOT
// a running worker — the tmux server recycled the ID onto an impostor — so a
// fresh open overwrites the orphaned attempt instead of refusing with "already
// running". Skipped when tmux is unavailable.
func TestDispatchOpen_AliasedPriorPaneIsOverwritten(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not available")
	}
	repoRoot, id := setupDispatchRepoWithCommands(t, "", `sh -c 'sleep 30' _`)

	server := "fabtest-alias-open"
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))
	tmux := func(args ...string) (string, error) {
		out, err := exec.Command("tmux", append([]string{"-L", server}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := tmux("new-session", "-d", "-s", "s", "-x", "80", "-y", "24"); err != nil {
		t.Skipf("could not start tmux server (%v): %s", err, out)
	}
	t.Cleanup(func() { _, _ = tmux("kill-server") })

	dir := dispatch.DirFor(repoRoot, id)
	if _, err := runOpen(t, "first prompt", "abcd", "apply", "--server", server); err != nil {
		t.Fatalf("first open failed: %v", err)
	}
	first, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if first.PanePID == 0 {
		t.Fatalf("the first record must carry a discriminator for the alias to be detectable: %+v", *first)
	}

	// Simulate the restart-alias: the same pane ID now (by the record's lights)
	// names a pane whose pid is not the worker's.
	first.PanePID = first.PanePID + 1
	if err := dispatch.Save(dir, "apply", first); err != nil {
		t.Fatalf("Save tampered record: %v", err)
	}

	if _, err := runOpen(t, "second prompt", "abcd", "apply", "--server", server); err != nil {
		t.Fatalf("open over an aliased (impostor) pane record must overwrite, not refuse: %v", err)
	}
	second, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatalf("Load after overwrite: %v", err)
	}
	if second.PanePID == first.PanePID {
		t.Errorf("record still carries the tampered pid %d; the attempt was not overwritten", first.PanePID)
	}
}

// TestDispatchOpen_WithoutInteractiveCommandPersistsNothing: `open` selects pane
// EXPLICITLY, so a CLI with no interactive_command is a hard error with
// nothing launched and nothing persisted — never a silent descent to headless,
// which is the opposite of what this verb's caller asked for. tmux is deliberately
// REACHABLE here (an ephemeral server), so the missing interactive_command is the
// sole failure cause and the error cannot be the probe's.
//
// It is also the pane half of the no-cross-substitution rule: pane mode composes
// interactive_command and must never substitute headless_command, so the error
// names the stage's resolved role and the exact config key. Its headless mirror is
// TestDispatchStart_HeadlessStillRequiresHeadlessCommand.
func TestDispatchOpen_WithoutInteractiveCommandPersistsNothing(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not available")
	}
	repoRoot, id := setupDispatchRepoWithCommands(t, "sh -c 'exit 0'", "") // no interactive_command

	server := "fabtest-explicit-nosess"
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))
	tmux := func(args ...string) (string, error) {
		out, err := exec.Command("tmux", append([]string{"-L", server}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := tmux("new-session", "-d", "-s", "s", "-x", "80", "-y", "24"); err != nil {
		t.Skipf("could not start tmux server (%v): %s", err, out)
	}
	t.Cleanup(func() { _, _ = tmux("kill-server") })

	_, stderr, err := runOpenCapturingStderr(t, "prompt", "abcd", "apply", "--server", server)
	if err == nil {
		t.Fatal("open must hard-error when the CLI has no interactive_command")
	}
	if !strings.Contains(err.Error(), "gig clis show codex") {
		t.Errorf("error = %q, want the gig definition hint", err.Error())
	}
	if !strings.Contains(err.Error(), "worker") {
		t.Errorf("error = %q, want mention of the resolved role", err.Error())
	}
	if strings.Contains(stderr, "dispatch selection:") {
		t.Errorf("open must not print a descent notice, stderr = %q", stderr)
	}
	if _, err := dispatch.Load(dispatch.DirFor(repoRoot, id), "apply"); !os.IsNotExist(err) {
		t.Errorf("no dispatch record should exist after the hard error, got %v", err)
	}
}

// TestDispatchOpen_StillHardErrorsOnUnreachableTmux is the other half of the
// explicit-selection rule: a caller who ran `open` requested pane mode, so a
// silent downgrade would defeat the request. Nothing is launched and nothing
// persisted.
func TestDispatchOpen_StillHardErrorsOnUnreachableTmux(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "sh -c 'exit 0'", "sh -c 'sleep 30' _")
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, "fabtest-explicit"))
	t.Setenv("TMUX", "/tmp/tmux-dead/default,9999,0")

	_, stderr, err := runOpenCapturingStderr(t, "prompt", "abcd", "apply")
	if err == nil {
		t.Fatal("open must hard-error when tmux is unreachable")
	}
	if strings.Contains(stderr, "dispatch selection:") {
		t.Errorf("open must not print a descent notice, stderr = %q", stderr)
	}
	if _, err := dispatch.Load(dispatch.DirFor(repoRoot, id), "apply"); !os.IsNotExist(err) {
		t.Errorf("no dispatch record should exist after the hard error, got %v", err)
	}
}

// TestDispatchOpen_SplitPane_Integration is the two-tier hierarchy's core case: a
// dispatcher that IS a tmux pane gets its stage worker as a PANE SPLIT INTO ITS
// OWN WINDOW, not as a separate window. The worker's identity rides the pane TITLE
// (a split pane has no window name of its own), the pane ID is what the record
// stores, and the dispatcher's window count is unchanged — so a worker never costs
// a window in the operator's tab bar.
func TestDispatchOpen_SplitPane_Integration(t *testing.T) {
	// TEMPLATED with {model}/{effort} (as the built-in claude interactive_command is), so
	// spawn.WithProfile SUBSTITUTES rather than appending flags.
	repoRoot, id := setupDispatchRepoWithCommands(t, "",
		`sh -c 'echo \"m={model} e={effort}\"; echo \"got:[$1]\"; sleep 30' _`)
	tmuxScoped, dispatcherPane := startPrivateTmuxWithPane(t)

	windowsBefore, err := tmuxScoped("list-windows", "-a", "-F", "#{window_id}")
	if err != nil {
		t.Fatalf("list windows: %v", err)
	}

	out, err := runOpen(t, "the stage prompt\n", "abcd", "apply")
	if err != nil {
		t.Fatalf("split open failed: %v", err)
	}
	// The split shape's own report: "split, title …" rather than "window …".
	title := dispatch.WindowName(id, "apply")
	if !strings.Contains(out, "split") || !strings.Contains(out, "title "+title) {
		t.Errorf("output = %q, want the split report naming the pane title %q", out, title)
	}
	// `open` selects pane EXPLICITLY, so there is no selection-reason suffix — the
	// verb itself is the explanation.
	if strings.Contains(out, "mode: ") {
		t.Errorf("output = %q, want no selection-reason suffix on an explicit verb", out)
	}

	rec, err := dispatch.Load(dispatch.DirFor(repoRoot, id), "apply")
	if err != nil {
		t.Fatalf("state not persisted: %v", err)
	}
	if !rec.IsPane() || rec.Mode() != dispatch.ModePane {
		t.Fatalf("record reads as %q, want pane mode (%+v)", rec.Mode(), *rec)
	}
	// The record keeps storing the SAME identity string — no schema change.
	if rec.Window != title {
		t.Errorf("window = %q, want the identity string %q", rec.Window, title)
	}

	// THE CLAIM: the worker's pane lives in the DISPATCHER's window.
	if got, want := paneWindow(t, tmuxScoped, rec.Pane), paneWindow(t, tmuxScoped, dispatcherPane); got != want {
		t.Errorf("worker pane %s is in window %s, want the dispatcher's window %s", rec.Pane, got, want)
	}
	// And no new window was opened.
	windowsAfter, err := tmuxScoped("list-windows", "-a", "-F", "#{window_id}")
	if err != nil {
		t.Fatalf("list windows: %v", err)
	}
	if windowsAfter != windowsBefore {
		t.Errorf("window list changed from %q to %q; a split dispatch must open NO window", windowsBefore, windowsAfter)
	}
	if names, err := tmuxScoped("list-windows", "-a", "-F", "#W"); err == nil && strings.Contains(names, title) {
		t.Errorf("a window named %q exists (%q); the identity must ride the pane title in the split shape", title, names)
	}

	// Identity rides the pane title, unmarked by the operator's prefixes.
	if got := paneTitle(t, tmuxScoped, rec.Pane); got != title {
		t.Errorf("pane title = %q, want %q", got, title)
	}
	for _, marker := range []string{"»", "›"} {
		if strings.Contains(title, marker) {
			t.Errorf("pane title %q must not carry the operator marker %q", title, marker)
		}
	}

	// The pane is alive and — as in the window shape — received NOTHING.
	if !pane.PaneAlive(rec.Pane, "") {
		t.Errorf("pane %s should be alive right after open", rec.Pane)
	}
	assertWrappedPaneLaunch(t, tmuxScoped, rec.Pane, rec.SpawnCmd)
	// The discriminator is recorded in the split shape too — same record, same
	// open-time read (a default-socket dispatch this time).
	if wantPID, err := pane.GetPanePID(rec.Pane, ""); err != nil {
		t.Fatalf("read pane pid: %v", err)
	} else if rec.PanePID != wantPID {
		t.Errorf("recorded pane_pid = %d, want the pane's live #{pane_pid} %d", rec.PanePID, wantPID)
	}
	captured, err := tmuxScoped("capture-pane", "-p", "-t", rec.Pane)
	if err != nil {
		t.Fatalf("capture pane: %v", err)
	}
	if strings.Contains(captured, ".fab-dispatch/") {
		t.Errorf("pane received %q, want no prompt pointer — delivery is `fab dispatch deliver`", captured)
	}
}

// TestDispatchOpen_SplitPanesStackInTheRightColumn is the placement rule: with a
// live recorded sibling already present, the SECOND dispatch splits THAT pane rather
// than the dispatcher's, so workers stack down a right-hand column instead of each
// one halving the dispatcher's pane again. All three panes share one window.
//
// REGRESSION (260807-g4a5): the first worker's pane TITLE is deliberately clobbered
// before the second dispatch, reproducing what a harness running inside the worker
// does within seconds of spawn (Claude Code rewrites the pane title via terminal
// escapes). The title-keyed probe this replaced found nothing in that state, so every
// later worker re-split the dispatcher and carved another full-height column until
// the dispatching agent was a sliver. Record-keyed detection is title-independent, so
// stacking must survive the clobber — this test fails against the old implementation.
func TestDispatchOpen_SplitPanesStackInTheRightColumn(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", `sh -c 'sleep 30' _`)
	tmuxScoped, dispatcherPane := startPrivateTmuxWithPane(t)
	dir := dispatch.DirFor(repoRoot, id)
	dispatcherWindow := paneWindow(t, tmuxScoped, dispatcherPane)

	if _, err := runOpen(t, "apply prompt", "abcd", "apply"); err != nil {
		t.Fatalf("first split open failed: %v", err)
	}
	first, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatalf("Load apply: %v", err)
	}
	if !pane.PaneAlive(first.Pane, "") {
		t.Fatalf("pane %s must be alive for the sibling probe to find it", first.Pane)
	}

	// The clobber: the worker's harness owns its pane title from here on.
	if out, err := tmuxScoped("select-pane", "-t", first.Pane, "-T", "✳ some harness title"); err != nil {
		t.Fatalf("could not clobber the worker's pane title: %v (%q)", err, out)
	}

	// A DIFFERENT stage, so this is a second concurrent worker rather than an
	// overwrite of the first. It must be the OTHER `doing`-role stage (review-pr):
	// the fixture points only the doing role at the `cli` CLI, so a stage
	// outside it (e.g. review → the review role) resolves the BUILT-IN claude
	// CLI and launches the real `claude` CLI — alive on a dev box where
	// claude exists (a false local pass, plus a stray real agent session in the
	// test server), dead instantly on CI where it doesn't.
	if _, err := runOpen(t, "review-pr prompt", "abcd", "review-pr"); err != nil {
		t.Fatalf("second split open failed: %v", err)
	}
	second, err := dispatch.Load(dir, "review-pr")
	if err != nil {
		t.Fatalf("Load review-pr: %v", err)
	}

	// All three panes in ONE window: the dispatcher plus both workers.
	for _, p := range []struct{ label, id string }{{"first worker", first.Pane}, {"second worker", second.Pane}} {
		if got := paneWindow(t, tmuxScoped, p.id); got != dispatcherWindow {
			t.Errorf("%s pane %s is in window %s, want the dispatcher's window %s", p.label, p.id, got, dispatcherWindow)
		}
	}
	panes, err := tmuxScoped("list-panes", "-t", dispatcherPane, "-F", "#{pane_id}")
	if err != nil {
		t.Fatalf("list panes: %v", err)
	}
	if n := len(strings.Split(panes, "\n")); n != 3 {
		t.Errorf("window holds %d panes (%q), want 3 (dispatcher + two workers)", n, panes)
	}

	// The stacking rule: the second worker split the FIRST WORKER, not the
	// dispatcher — so it sits directly below the first worker and shares its left
	// edge, while the dispatcher (which was split horizontally) does not.
	firstLeft := paneFormat(t, tmuxScoped, first.Pane, "#{pane_left}")
	secondLeft := paneFormat(t, tmuxScoped, second.Pane, "#{pane_left}")
	dispatcherLeft := paneFormat(t, tmuxScoped, dispatcherPane, "#{pane_left}")
	if secondLeft != firstLeft {
		t.Errorf("second worker's left edge = %s, want the first worker's %s (it must split the SIBLING, stacking the column)",
			secondLeft, firstLeft)
	}
	if firstLeft == dispatcherLeft {
		t.Errorf("worker column left edge %s equals the dispatcher's %s; the first split must be horizontal (-h), carving a right column",
			firstLeft, dispatcherLeft)
	}
	if paneFormat(t, tmuxScoped, second.Pane, "#{pane_top}") == paneFormat(t, tmuxScoped, first.Pane, "#{pane_top}") {
		t.Error("both workers share a top edge; the second split must be vertical (-v), stacking below the first")
	}

	// Titles are still SET at spawn — for identification only, now that placement no
	// longer reads them. The second worker's is untouched (only the first was
	// clobbered above), and the clobbered one proves the point: placement found it
	// anyway.
	if got := paneTitle(t, tmuxScoped, second.Pane); got != dispatch.WindowName(id, "review-pr") {
		t.Errorf("second worker's pane title = %q, want %q", got, dispatch.WindowName(id, "review-pr"))
	}
	if got := paneTitle(t, tmuxScoped, first.Pane); got == dispatch.WindowName(id, "apply") {
		t.Error("the first worker's title was expected to STAY clobbered — the regression scenario did not hold")
	}

	// Killing one worker pane leaves the dispatcher's window (and the other worker)
	// intact — plain tmux kill-pane semantics, which is why KillPane needed no change.
	if err := pane.KillPane(second.Pane, ""); err != nil {
		t.Fatalf("KillPane: %v", err)
	}
	if pane.PaneAlive(second.Pane, "") {
		t.Errorf("pane %s should be gone after KillPane", second.Pane)
	}
	if !pane.PaneAlive(dispatcherPane, "") {
		t.Error("killing a split worker pane must leave the dispatcher's pane alive")
	}
	if !pane.PaneAlive(first.Pane, "") {
		t.Error("killing one worker pane must leave the sibling worker alive")
	}
	if got := paneWindow(t, tmuxScoped, dispatcherPane); got != dispatcherWindow {
		t.Errorf("dispatcher window changed to %s, want %s intact", got, dispatcherWindow)
	}
}

// TestDispatchOpen_UnreadableRecordWarnsAndStillLaunches is the record-read half of
// the degradation contract (the tmux-probe half is covered by the sized-split retry
// tests): a corrupt {stage}.yaml in the checkout's dispatch tree must reach
// launchPane's stderr warning AND still launch the worker. Before this, the record
// walk swallowed every read failure, so a broken tree silently produced blind
// placement with nothing in the output to explain it.
//
// A live recorded sibling sits alongside the corrupt record, so the test also pins
// the partial-set behavior: the readable record still wins the intersection and the
// worker STACKS — a read failure degrades the probe, it does not discard it.
func TestDispatchOpen_UnreadableRecordWarnsAndStillLaunches(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", `sh -c 'sleep 30' _`)
	tmuxScoped, dispatcherPane := startPrivateTmuxWithPane(t)
	dir := dispatch.DirFor(repoRoot, id)

	if _, err := runOpen(t, "apply prompt", "abcd", "apply"); err != nil {
		t.Fatalf("first split open failed: %v", err)
	}
	first, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatalf("Load apply: %v", err)
	}

	// A record the walk cannot parse, in a second change's dir so it neither
	// overwrites nor is overwritten by the dispatch under test.
	corrupt := dispatch.DirFor(repoRoot, "zzzz")
	if err := os.MkdirAll(corrupt, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, dispatch.YAMLPath(corrupt, "apply"), "pane: [unterminated\n")

	_, stderr, err := runOpenCapturingStderr(t, "review-pr prompt", "abcd", "review-pr")
	if err != nil {
		t.Fatalf("a corrupt record must degrade placement, not fail the dispatch: %v", err)
	}
	if !strings.Contains(stderr, "worker-column placement probe failed") {
		t.Errorf("stderr = %q, want the degraded-probe warning", stderr)
	}
	// The warning must name WHAT failed and WHERE the worker went, so the degraded
	// placement is explainable from output alone.
	for _, want := range []string{"zzzz/apply.yaml", "stacking the worker under pane " + first.Pane} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to name %q", stderr, want)
		}
	}

	second, err := dispatch.Load(dir, "review-pr")
	if err != nil {
		t.Fatalf("the worker must still have launched and been recorded: %v", err)
	}
	if !pane.PaneAlive(second.Pane, "") {
		t.Errorf("worker pane %s is not alive; the degraded probe must not cost the dispatch", second.Pane)
	}
	// The readable sibling still won the intersection: same left edge, distinct top.
	if got, want := paneFormat(t, tmuxScoped, second.Pane, "#{pane_left}"),
		paneFormat(t, tmuxScoped, first.Pane, "#{pane_left}"); got != want {
		t.Errorf("second worker's left edge = %s, want the sibling's %s (a partial record read still stacks)", got, want)
	}
	if paneFormat(t, tmuxScoped, second.Pane, "#{pane_top}") == paneFormat(t, tmuxScoped, first.Pane, "#{pane_top}") {
		t.Error("both workers share a top edge; the stacking split must be vertical (-v)")
	}
	if got := paneWindow(t, tmuxScoped, second.Pane); got != paneWindow(t, tmuxScoped, dispatcherPane) {
		t.Errorf("worker landed in window %s, want the dispatcher's", got)
	}
}

// TestDispatchOpen_CarvingSplitSizesTheWorkerColumn is the sizing rule: the
// column-CARVING split runs `-l <n>%`, so the dispatching agent — the pane the user
// is actually watching — keeps the rest of the window instead of being halved. The
// width comes from `dispatch.column_width` (built-in default
// config.DefaultDispatchColumnWidth), and the STACKING split that
// follows leaves the left/right separator untouched: the column invariant.
func TestDispatchOpen_CarvingSplitSizesTheWorkerColumn(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra string
		want  int
	}{
		{"default width", "", config.DefaultDispatchColumnWidth},
		{"configured width", "dispatch:\n  column_width: 20\n", 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repoRoot, id := setupDispatchRepoWithCommands(t, "", `sh -c 'sleep 30' _`)
			if tc.extra != "" {
				appendProjectConfig(t, repoRoot, tc.extra)
			}
			tmuxScoped, dispatcherPane := startPrivateTmuxWithPane(t)
			dir := dispatch.DirFor(repoRoot, id)
			windowWidth := paneInt(t, tmuxScoped, dispatcherPane, "#{window_width}")

			if _, err := runOpen(t, "apply prompt", "abcd", "apply"); err != nil {
				t.Fatalf("split open failed: %v", err)
			}
			first, err := dispatch.Load(dir, "apply")
			if err != nil {
				t.Fatalf("Load apply: %v", err)
			}

			// tmux sizes the NEW pane to the requested percentage of the window; the
			// ±1 tolerance absorbs integer rounding and the separator column.
			gotWidth := paneInt(t, tmuxScoped, first.Pane, "#{pane_width}")
			wantWidth := windowWidth * tc.want / 100
			if gotWidth < wantWidth-1 || gotWidth > wantWidth+1 {
				t.Errorf("worker column is %d cols of a %d-col window, want ~%d (%d%%)",
					gotWidth, windowWidth, wantWidth, tc.want)
			}
			// The point of the sizing: the dispatcher keeps the majority.
			dispatcherWidth := paneInt(t, tmuxScoped, dispatcherPane, "#{pane_width}")
			if dispatcherWidth <= gotWidth {
				t.Errorf("dispatcher kept %d cols vs the worker's %d; a sized carve must leave the dispatcher more",
					dispatcherWidth, gotWidth)
			}

			// A second worker STACKS: the column's width — and therefore the
			// dispatcher's — is unchanged, because `-v` never moves the left/right
			// separator.
			if _, err := runOpen(t, "review-pr prompt", "abcd", "review-pr"); err != nil {
				t.Fatalf("second split open failed: %v", err)
			}
			if got := paneInt(t, tmuxScoped, dispatcherPane, "#{pane_width}"); got != dispatcherWidth {
				t.Errorf("dispatcher width changed to %d after a stacking split, want %d unchanged (the column invariant)",
					got, dispatcherWidth)
			}
			second, err := dispatch.Load(dir, "review-pr")
			if err != nil {
				t.Fatalf("Load review-pr: %v", err)
			}
			if got := paneInt(t, tmuxScoped, second.Pane, "#{pane_width}"); got != gotWidth {
				t.Errorf("stacked worker is %d cols wide, want the column's %d (a `-v` split must not resize the column)",
					got, gotWidth)
			}
		})
	}
}

// TestDispatchOpen_ServerFlagKeepsTheNewWindowShape: `--server <name>` targets a
// possibly DIFFERENT tmux socket, on which the caller's own $TMUX_PANE id is
// meaningless — so naming one keeps the new-window shape even when the caller is
// itself sitting in a pane. $TMUX_PANE is deliberately set to a pane id from
// ANOTHER (private, `-L`-labelled) server here, which is exactly the cross-socket
// confusion the rule prevents.
func TestDispatchOpen_ServerFlagKeepsTheNewWindowShape(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not available")
	}
	repoRoot, id := setupDispatchRepoWithCommands(t, "", `sh -c 'sleep 30' _`)

	server := "fabtest-splitsrv"
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))
	tmux := func(args ...string) (string, error) {
		out, err := exec.Command("tmux", append([]string{"-L", server}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := tmux("new-session", "-d", "-s", "s", "-x", "80", "-y", "24"); err != nil {
		t.Skipf("could not start tmux server (%v): %s", err, out)
	}
	t.Cleanup(func() { _, _ = tmux("kill-server") })

	// A pane id that exists on THIS server but is not the target of a --server run
	// on a different socket; setting it proves --server, not its emptiness, is what
	// keeps the window shape.
	t.Setenv("TMUX_PANE", "%0")

	out, err := runOpen(t, "prompt", "abcd", "apply", "--server", server)
	if err != nil {
		t.Fatalf("--server open failed: %v", err)
	}
	title := dispatch.WindowName(id, "apply")
	if !strings.Contains(out, "window "+title) || strings.Contains(out, "split") {
		t.Errorf("output = %q, want the new-window report %q", out, "window "+title)
	}

	rec, err := dispatch.Load(dispatch.DirFor(repoRoot, id), "apply")
	if err != nil {
		t.Fatalf("state not persisted: %v", err)
	}
	// A real WINDOW carries the name (the window shape's carrier).
	windowName, err := tmux("display-message", "-p", "-t", rec.Pane, "#W")
	if err != nil {
		t.Fatalf("read window name: %v", err)
	}
	if windowName != title {
		t.Errorf("tmux window name = %q, want %q — --server must keep the new-window shape", windowName, title)
	}
	// And that window is the pane's ONLY pane: nothing was split.
	panes, err := tmux("list-panes", "-t", rec.Pane, "-F", "#{pane_id}")
	if err != nil {
		t.Fatalf("list panes: %v", err)
	}
	if panes != rec.Pane {
		t.Errorf("worker window holds panes %q, want only the worker's own %q", panes, rec.Pane)
	}
}

// TestDispatchOpen_NoTmuxPaneKeepsTheNewWindowShape: a headless sequencer
// running `open` has no pane of its own to split, so the new-window shape applies.
// TestDispatchOpen_Integration already covers that rung via --server; this test
// pins the OTHER window rung (no $TMUX_PANE) on the DEFAULT socket, where a stray
// $TMUX_PANE would otherwise be honored.
func TestDispatchOpen_NoTmuxPaneKeepsTheNewWindowShape(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", `sh -c 'sleep 30' _`)
	tmuxScoped, _ := startPrivateTmuxWithPane(t)
	// The sequencer is not a pane: unset the anchor the helper just set.
	t.Setenv("TMUX_PANE", "")

	out, err := runOpen(t, "prompt", "abcd", "apply")
	if err != nil {
		t.Fatalf("open failed: %v", err)
	}
	title := dispatch.WindowName(id, "apply")
	if !strings.Contains(out, "window "+title) || strings.Contains(out, "split") {
		t.Errorf("output = %q, want the new-window report %q", out, "window "+title)
	}

	rec, err := dispatch.Load(dispatch.DirFor(repoRoot, id), "apply")
	if err != nil {
		t.Fatalf("state not persisted: %v", err)
	}
	windowName, err := tmuxScoped("display-message", "-p", "-t", rec.Pane, "#W")
	if err != nil {
		t.Fatalf("read window name: %v", err)
	}
	if windowName != title {
		t.Errorf("tmux window name = %q, want %q — an unset $TMUX_PANE must keep the new-window shape", windowName, title)
	}
}

// TestDispatchOpen_BelowFloorDemotesToSizedWindow is the geometry floor end-to-end
// (the motivating case): a dispatcher in an 80x24 window would carve a 36-column
// worker at the default 45% — below the 50x18 floor — so the launch must NOT split.
// The worker opens in its own DETACHED window pinned to the manual 200x50 size, the
// demotion warning names the measured geometry, the computed column, the floor, and
// the action, and the record carries the pane identity exactly as the window shape
// always has.
func TestDispatchOpen_BelowFloorDemotesToSizedWindow(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", `sh -c 'sleep 30' _`)
	tmuxScoped, dispatcherPane := startPrivateTmuxWithPaneSize(t, 80, 24)
	dir := dispatch.DirFor(repoRoot, id)
	dispatcherWindow := paneWindow(t, tmuxScoped, dispatcherPane)

	_, stderr, err := runOpenCapturingStderr(t, "apply prompt", "abcd", "apply")
	if err != nil {
		t.Fatalf("a below-floor split must demote to a window, not fail: %v", err)
	}
	wantWarning := "window 80x24 too narrow for a 45% column (36 cols < 50): opening worker in its own window"
	if !strings.Contains(stderr, "warning: "+wantWarning) {
		t.Errorf("stderr = %q, want the demotion warning %q", stderr, wantWarning)
	}

	rec, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatalf("Load apply: %v", err)
	}
	if !rec.IsPane() || !pane.PaneAlive(rec.Pane, "") {
		t.Fatalf("the demoted worker must be a live pane dispatch, got %+v", *rec)
	}

	// Demoted: the worker is NOT in the dispatcher's window...
	workerWindow := paneWindow(t, tmuxScoped, rec.Pane)
	if workerWindow == dispatcherWindow {
		t.Error("the worker landed in the dispatcher's window; a below-floor split must open its own window")
	}
	if got := paneFormat(t, tmuxScoped, rec.Pane, "#W"); got != dispatch.WindowName(id, "apply") {
		t.Errorf("worker window name = %q, want %q", got, dispatch.WindowName(id, "apply"))
	}
	assertWrappedPaneLaunch(t, tmuxScoped, rec.Pane, rec.SpawnCmd)
	// ...and its window is manually sized to the fallback constants, immune to the
	// viewer sizing that shrank the dispatcher's window.
	if got := paneInt(t, tmuxScoped, rec.Pane, "#{window_width}"); got != pane.ManualWindowCols {
		t.Errorf("worker window width = %d, want the manual %d", got, pane.ManualWindowCols)
	}
	if got := paneInt(t, tmuxScoped, rec.Pane, "#{window_height}"); got != pane.ManualWindowRows {
		t.Errorf("worker window height = %d, want the manual %d", got, pane.ManualWindowRows)
	}

	// The dispatcher's window is untouched: no column was carved out of it.
	if got := paneInt(t, tmuxScoped, dispatcherPane, "#{pane_width}"); got != 80 {
		t.Errorf("dispatcher pane width = %d, want 80 (no carve happened)", got)
	}
}

func TestDispatchOpen_RequiresCapableRKBeforeWritingState(t *testing.T) {
	repoRoot, id := setupDispatchRepoWithCommands(t, "", "sh -c 'sleep 30' _")
	stubDispatchRKCapability(t, pane.RKNotFound)
	for _, args := range [][]string{{id, "apply"}, {id, "apply", "--reuse-pane", "review"}} {
		_, _, err := runOpenCapturingStderr(t, "prompt", args...)
		if err == nil || !strings.Contains(err.Error(), "hexokit not found") || !strings.Contains(err.Error(), "brew install hexokit") {
			t.Errorf("open %v = %v; want missing hexokit and remedy", args, err)
		}
	}
	if _, err := os.Stat(dispatch.DirFor(repoRoot, id)); !os.IsNotExist(err) {
		t.Errorf("failed open wrote dispatch state: %v", err)
	}
}
