package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// The machine config lives at ~/.config/fab-kit/config.yaml (a fixed root under
// the toolkit config-home standard); ~/.fab-kit/config.yaml is read for one more
// release when the new file is absent. Every test points HOME at a temp dir —
// nothing reads or writes the real ~/.config/fab-kit or ~/.fab-kit.

func newMachinePath(home string) string {
	return filepath.Join(home, ".config", "fab-kit", "config.yaml")
}

func oldMachinePath(home string) string { return filepath.Join(home, ".fab-kit", "config.yaml") }

func writeMachineConfig(t *testing.T, home, content string) {
	t.Helper()
	writeFileAt(t, newMachinePath(home), content)
}

func writeOldMachineConfig(t *testing.T, home, content string) {
	t.Helper()
	writeFileAt(t, oldMachinePath(home), content)
}

func writeFileAt(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(b)
}

// captureOSStderr runs fn with os.Stderr redirected, returning what was written.
// The loader's fail-open notices go to os.Stderr (resolved at call time).
func captureOSStderr(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	done := make(chan string)
	go func() {
		var buf bytes.Buffer
		io.Copy(&buf, r)
		done <- buf.String()
	}()
	func() {
		defer func() { os.Stderr = orig }()
		fn()
	}()
	w.Close()
	return <-done
}

func resetNotices(t *testing.T) {
	t.Helper()
	config.ResetSystemNotices()
	gig.ResetNotices()
}

const (
	moveLine     = "moved ~/.fab-kit/config.yaml to ~/.config/fab-kit/config.yaml"
	leftInPlace  = "~/.fab-kit/config.yaml left in place and ignored (~/.config/fab-kit/config.yaml exists)"
	readingOld   = "fab: reading ~/.fab-kit/config.yaml — run `fab config upgrade --system` to move it to ~/.config/fab-kit/config.yaml (the old location is read for one more release)"
	ignoredOld   = "fab: ~/.fab-kit/config.yaml is ignored because ~/.config/fab-kit/config.yaml exists — delete the old file"
	unsetHomeErr = "$HOME is not set; cannot locate ~/.config/fab-kit/config.yaml"
)

func TestUpgradeSystemMovesTheOldMachineFileThenReconcilesIt(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	writeOldMachineConfig(t, home, "dispatch:\n    mode: pane\nagent:\n    session: codex\n")

	stdout, stderr, code := runFabCLI(t, "config", "upgrade", "--system")
	if code != 0 {
		t.Fatalf("exit = %d\n%s%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, moveLine) {
		t.Errorf("stdout must report the move %q:\n%s", moveLine, stdout)
	}
	if fileExists(oldMachinePath(home)) {
		t.Error("the old file must be gone after the move")
	}
	moved := mustRead(t, newMachinePath(home))
	if !strings.Contains(moved, "mode: pane") {
		t.Errorf("the moved file lost its live dispatch.mode:\n%s", moved)
	}
	if m := liveTopLevelKeys(t, newMachinePath(home)); m["agent"] != nil {
		t.Errorf("the moved file must be reconciled (retired agent key deleted): %v", m)
	}
	if !strings.Contains(stdout, `removed retired key "agent"`) {
		t.Errorf("the reconcile after the move must report the deleted key:\n%s", stdout)
	}
	if !strings.Contains(moved, "# >>> fab reference (kit ") {
		t.Errorf("the moved file must carry the managed fence:\n%s", moved)
	}
}

func TestUpgradeSystemWithBothFilesReconcilesOnlyTheNewOne(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	const oldBytes = "dispatch:\n    mode: pane\nagent:\n    session: codex\n"
	writeOldMachineConfig(t, home, oldBytes)
	writeMachineConfig(t, home, "dispatch:\n    mode: native\nagent:\n    workers: codex\n")

	stdout, stderr, code := runFabCLI(t, "config", "upgrade", "--system")
	if code != 0 {
		t.Fatalf("exit = %d\n%s%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, leftInPlace) {
		t.Errorf("stdout must say the old file is left in place and ignored:\n%s", stdout)
	}
	if strings.Contains(stdout, "moved ~/.fab-kit") {
		t.Errorf("with both present nothing is moved:\n%s", stdout)
	}
	if got := mustRead(t, oldMachinePath(home)); got != oldBytes {
		t.Errorf("the old file must be untouched, got:\n%s", got)
	}
	newBytes := mustRead(t, newMachinePath(home))
	if !strings.Contains(newBytes, "mode: native") || strings.Contains(newBytes, "mode: pane") {
		t.Errorf("the new file must keep ITS values and never merge the old file's:\n%s", newBytes)
	}
	if m := liveTopLevelKeys(t, newMachinePath(home)); m["agent"] != nil {
		t.Errorf("the new file is still reconciled (agent deleted): %v", m)
	}
}

func TestUpgradeSystemWithNeitherFileDoesNotMove(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	stdout, stderr, code := runFabCLI(t, "config", "upgrade", "--system")
	if code != 0 {
		t.Fatalf("exit = %d\n%s%s", code, stdout, stderr)
	}
	if strings.Contains(stdout, "moved ") || strings.Contains(stdout, "left in place") {
		t.Errorf("nothing to move, yet:\n%s", stdout)
	}
	if fileExists(filepath.Join(home, ".fab-kit")) {
		t.Error("an upgrade with no old file must not create ~/.fab-kit")
	}
	if !fileExists(newMachinePath(home)) {
		t.Error("the scaffold is created at the new path")
	}
}

func TestUpgradeSystemTwiceMovesOnceAndKeepsTheBytes(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	writeOldMachineConfig(t, home, "dispatch:\n    mode: pane\n")
	if _, _, code := runFabCLI(t, "config", "upgrade", "--system"); code != 0 {
		t.Fatal("first upgrade failed")
	}
	first := mustRead(t, newMachinePath(home))
	stdout, _, code := runFabCLI(t, "config", "upgrade", "--system")
	if code != 0 {
		t.Fatal("second upgrade failed")
	}
	if strings.Contains(stdout, "moved ") {
		t.Errorf("a second upgrade prints no move line:\n%s", stdout)
	}
	if mustRead(t, newMachinePath(home)) != first {
		t.Error("a second upgrade changed the bytes")
	}
}

func TestMachinePathIgnoresXDGConfigHome(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	writeOldMachineConfig(t, home, "dispatch:\n    mode: pane\n")
	if _, _, code := runFabCLI(t, "config", "upgrade", "--system"); code != 0 {
		t.Fatal("upgrade failed")
	}
	if !fileExists(newMachinePath(home)) {
		t.Errorf("the file must land at %s", newMachinePath(home))
	}
	if fileExists(filepath.Join(xdg, "fab-kit", "config.yaml")) {
		t.Error("$XDG_CONFIG_HOME must not move the machine config")
	}
}

func TestSystemWritersMoveTheOldFileFirst(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"set", []string{"config", "set", "--system", "dispatch.mode", "pane"}, "mode: pane"},
		{"unset", []string{"config", "unset", "--system", "dispatch.column_width"}, "reap_done: false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, home := setupConfigRepo(t, "project:\n  name: test\n")
			writeOldMachineConfig(t, home, "dispatch:\n    reap_done: false\n    column_width: 30\n")
			if _, stderr, code := runFabCLI(t, tc.args...); code != 0 {
				t.Fatalf("exit = %d: %s", code, stderr)
			}
			if fileExists(oldMachinePath(home)) {
				t.Error("the old file must be moved before the write, so settings never split across two files")
			}
			got := mustRead(t, newMachinePath(home))
			if !strings.Contains(got, "reap_done: false") || !strings.Contains(got, tc.want) {
				t.Errorf("new file lost the old settings or the write (want %q and reap_done: false):\n%s", tc.want, got)
			}
		})
	}
}

func TestSystemSetWithNeitherFileCreatesTheNewPath(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	if _, stderr, code := runFabCLI(t, "config", "set", "--system", "dispatch.mode", "pane"); code != 0 {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if !fileExists(newMachinePath(home)) || fileExists(oldMachinePath(home)) {
		t.Errorf("set --system must write only %s", newMachinePath(home))
	}
}

func TestInitSystemWritesTheNewPath(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	if _, stderr, code := runFabCLI(t, "config", "init", "--system"); code != 0 {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	scaffold := mustRead(t, newMachinePath(home))
	if !strings.Contains(scaffold, "~/.config/fab-kit/config.yaml") || strings.Contains(scaffold, "~/.fab-kit/config.yaml") {
		t.Errorf("the scaffold header must name the new path:\n%s", scaffold)
	}
	if fileExists(oldMachinePath(home)) {
		t.Error("init --system must not write the old path")
	}
}

// init --system with only the old machine file refuses instead of moving it:
// moving first would leave nothing for init to scaffold, and --force would then
// overwrite the moved settings. The old file stays put and no new file appears.
func TestInitSystemRefusesWhenOnlyTheOldFileExists(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	old := oldMachinePath(home)
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	const body = "dispatch:\n  mode: pane\n"
	if err := os.WriteFile(old, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := runFabCLI(t, "config", "init", "--system")
	if code != 1 {
		t.Errorf("exit = %d, want 1: %s", code, stderr)
	}
	if !strings.Contains(stderr, "fab config upgrade --system") {
		t.Errorf("stderr must point at `fab config upgrade --system`, got: %s", stderr)
	}
	if got := mustRead(t, old); got != body {
		t.Errorf("the old file must be left untouched, got:\n%s", got)
	}
	if fileExists(newMachinePath(home)) {
		t.Error("init --system must not create the new file when it refuses")
	}
}

func TestSystemTargetedCommandsFailActionablyWhenHomeIsUnset(t *testing.T) {
	setupConfigRepo(t, "project:\n  name: test\n")
	t.Setenv("HOME", "")
	for _, args := range [][]string{
		{"config", "set", "--system", "dispatch.mode", "pane"},
		{"config", "unset", "--system", "dispatch.mode"},
		{"config", "init", "--system"},
		{"config", "upgrade", "--system"},
		{"config", "upgrade", "--all"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			_, stderr, code := runFabCLI(t, args...)
			if code != 1 {
				t.Errorf("exit = %d, want 1", code)
			}
			if !strings.Contains(stderr, unsetHomeErr) {
				t.Errorf("stderr must say %q, got: %s", unsetHomeErr, stderr)
			}
		})
	}
}

func TestReadsStayFailOpenWhenHomeIsUnset(t *testing.T) {
	setupConfigRepo(t, "dispatch:\n  mode: pane\n")
	t.Setenv("HOME", "")
	out, stderr, code := runFabCLI(t, "config", "show", "dispatch.mode")
	if code != 0 {
		t.Fatalf("a read with $HOME unset must keep working: exit %d: %s", code, stderr)
	}
	if !strings.Contains(out, "pane") {
		t.Errorf("project-only reads still resolve: %s", out)
	}
}

func TestLoaderReadsTheOldFileWithAOneTimeNotice(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	writeOldMachineConfig(t, home, "dispatch:\n  mode: pane\n")
	resetNotices(t)

	var out1, out2 string
	stderr := captureOSStderr(t, func() {
		out1, _, _ = runFabCLI(t, "config", "show", "dispatch.mode")
		out2, _, _ = runFabCLI(t, "config", "show", "dispatch.mode")
	})
	for _, out := range []string{out1, out2} {
		if !strings.Contains(out, "pane") {
			t.Errorf("the old file's dispatch.mode must still be read:\n%s", out)
		}
	}
	if n := strings.Count(stderr, readingOld); n != 1 {
		t.Errorf("the old-location notice appears %d times, want once per process\n%s", n, stderr)
	}
}

func TestLoaderWithBothFilesReadsOnlyTheNewOneAndSaysSo(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	writeOldMachineConfig(t, home, "dispatch:\n  mode: pane\n")
	writeMachineConfig(t, home, "dispatch:\n  mode: headless\n")
	resetNotices(t)

	var out string
	stderr := captureOSStderr(t, func() {
		out, _, _ = runFabCLI(t, "config", "show", "dispatch.mode")
		runFabCLI(t, "config", "show", "dispatch.mode")
	})
	if !strings.Contains(out, "headless") || strings.Contains(out, "pane") {
		t.Errorf("the new file wins:\n%s", out)
	}
	if n := strings.Count(stderr, ignoredOld); n != 1 {
		t.Errorf("the ignored-old-file notice appears %d times, want once\n%s", n, stderr)
	}
	if strings.Contains(stderr, readingOld) {
		t.Errorf("with both present the old file is not read, so no `reading` notice:\n%s", stderr)
	}
}

func TestLoaderSilentWhenOnlyTheNewFileExists(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	writeMachineConfig(t, home, "dispatch:\n  mode: headless\n")
	resetNotices(t)
	stderr := captureOSStderr(t, func() { runFabCLI(t, "config", "show", "dispatch.mode") })
	if strings.Contains(stderr, "~/.fab-kit") {
		t.Errorf("only the new file exists, yet stderr says: %s", stderr)
	}
}

func TestConfigShowOriginReportsThePathActuallyRead(t *testing.T) {
	_, home := setupConfigRepo(t, "project:\n  name: test\n")
	writeOldMachineConfig(t, home, "dispatch:\n  mode: pane\n")
	resetNotices(t)
	var out string
	captureOSStderr(t, func() { out, _, _ = runFabCLI(t, "config", "show", "dispatch.mode", "--origin") })
	if !strings.Contains(out, oldMachinePath(home)) && !strings.Contains(out, "~/.fab-kit/config.yaml") {
		t.Errorf("--origin must name the old path that was actually read:\n%s", out)
	}

	writeMachineConfig(t, home, "dispatch:\n  mode: headless\n")
	resetNotices(t)
	captureOSStderr(t, func() { out, _, _ = runFabCLI(t, "config", "show", "dispatch.mode", "--origin") })
	if strings.Contains(out, ".fab-kit") || (!strings.Contains(out, newMachinePath(home)) && !strings.Contains(out, "~/.config/fab-kit/config.yaml")) {
		t.Errorf("--origin must name the new path once it exists:\n%s", out)
	}
}

func TestMachineConfigWithOnlyDispatchKeysPrintsNoLegacyNotice(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeMachineConfig(t, home, "dispatch:\n  mode: pane\n  reap_done: false\n")
	resetNotices(t)

	var stdout, runStderr string
	osStderr := captureOSStderr(t, func() {
		stdout, runStderr, _ = runFabCLI(t, "dispatch", "resolve", "apply", "-o", "yaml")
	})
	if m := yamlKeys(t, stdout); dispatchBlock(t, m)["rung"] != "pane" {
		t.Errorf("fab must resolve dispatch.mode from the machine file:\n%s", stdout)
	}
	for _, noise := range []string{"ignored", "gig preset", "fab config upgrade", "~/.fab-kit"} {
		if strings.Contains(osStderr+runStderr, noise) {
			t.Errorf("a dispatch-only machine config must print no legacy notice (%q):\n%s%s", noise, osStderr, runStderr)
		}
	}
}

func TestLegacyKeyNoticeFiresOncePerProcessAndPointsAtUpgrade(t *testing.T) {
	_, _ = agentGigRepo(t, "project:\n  name: test\nagent:\n  workers: codex\n")
	resetNotices(t)

	var first, second string
	_, first, _ = runFabCLI(t, "dispatch", "resolve", "apply", "-o", "yaml")
	_, second, _ = runFabCLI(t, "dispatch", "resolve", "review", "-o", "yaml")
	if n := strings.Count(first+second, "are ignored"); n != 1 {
		t.Errorf("the legacy-key notice appears %d times across two commands, want 1\nfirst: %s\nsecond: %s", n, first, second)
	}
	for _, want := range []string{"gig preset", "fab config upgrade"} {
		if !strings.Contains(first, want) {
			t.Errorf("the notice must mention %q: %s", want, first)
		}
	}
}

func TestLegacyEnvVariableTriggersTheNotice(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	t.Setenv("FAB_AGENT_WORKERS", "codex")
	resetNotices(t)
	_, stderr, _ := runFabCLI(t, "dispatch", "resolve", "apply", "-o", "yaml")
	if !strings.Contains(stderr, "the environment") || !strings.Contains(stderr, "fab config upgrade") {
		t.Errorf("a FAB_AGENT_* variable must trigger the notice: %s", stderr)
	}
}

func TestLegacyNoticeProbesTheMachineFileTheLoaderReads(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	home := t.TempDir()
	t.Setenv("HOME", home)

	writeMachineConfig(t, home, "agent:\n  session: codex\n")
	resetNotices(t)
	_, stderr, _ := runFabCLI(t, "dispatch", "resolve", "apply", "-o", "yaml")
	if !strings.Contains(stderr, "~/.config/fab-kit/config.yaml") {
		t.Errorf("a retired key in the new machine file must be named: %s", stderr)
	}
}
