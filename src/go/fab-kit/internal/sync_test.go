package internal

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestVersionGuard_DevBypass(t *testing.T) {
	stubReexec(t, nil)
	if err := versionGuard("0.99.0", "dev"); err != nil {
		t.Errorf("expected dev build to bypass guard, got: %v", err)
	}
}

func TestVersionGuard_SufficientVersion(t *testing.T) {
	stubReexec(t, nil)
	if err := versionGuard("0.44.10", "0.44.10"); err != nil {
		t.Errorf("expected equal versions to pass, got: %v", err)
	}
	if err := versionGuard("0.44.9", "0.45.0"); err != nil {
		t.Errorf("expected older fab_version to pass, got: %v", err)
	}
}

// overrideGuardSeams overrides the versionGuard seams and restores them on
// cleanup. The re-exec seam defaults to a stub that fails the test if called
// (a real syscall.Exec would replace the test binary); tests that expect a
// re-exec call stubReexec again with their own stub.
func overrideGuardSeams(t *testing.T, brewInstalled bool, installedVersion string, installedErr error) {
	t.Helper()
	origShll := isShllInstalled
	origBrew := isBrewInstalled
	origLook := lookPathShll
	origInstalled := installedBinaryVersion
	isShllInstalled = func() bool { return false }
	isBrewInstalled = func() bool { return brewInstalled }
	lookPathShll = func() (string, error) { return "", exec.ErrNotFound }
	installedBinaryVersion = func() (string, error) { return installedVersion, installedErr }
	t.Cleanup(func() {
		isShllInstalled = origShll
		isBrewInstalled = origBrew
		lookPathShll = origLook
		installedBinaryVersion = origInstalled
	})
	stubReexec(t, nil)
}

// stubReexec replaces the reexecFabKit seam and clears the loop-guard env var.
// A nil stub fails the test if the guard tries to re-exec.
func stubReexec(t *testing.T, stub func(installed string) error) {
	t.Helper()
	t.Setenv(reexecEnvVar, "")
	orig := reexecFabKit
	if stub == nil {
		stub = func(installed string) error {
			t.Errorf("unexpected re-exec (installed v%s)", installed)
			return fmt.Errorf("unexpected re-exec")
		}
	}
	reexecFabKit = stub
	t.Cleanup(func() { reexecFabKit = orig })
}

func TestVersionGuard_NotBrewInstalledFails(t *testing.T) {
	// Non-brew install: Update returns ErrNotBrewInstalled, installed binary
	// stays old — the guard must fail with actionable instructions (it used
	// to silently pass on Update's old nil return).
	overrideGuardSeams(t, false, "0.9.0", nil)

	err := versionGuard("1.0.0", "0.9.0")
	if err == nil {
		t.Fatal("expected guard to fail for non-brew install with too-old binary")
	}
	if !strings.Contains(err.Error(), "manually") || !strings.Contains(err.Error(), "shll update fab-kit") {
		t.Errorf("expected actionable manual-update instructions mentioning shll update fab-kit, got: %v", err)
	}
}

func TestVersionGuard_PostStateUpdatedReexecs(t *testing.T) {
	// The installed binary on PATH is new enough after the update attempt —
	// post-state decides (even though Update itself errored). The guard must
	// re-exec the upgraded binary exactly once, with the installed version,
	// instead of continuing the current sync on the old code.
	overrideGuardSeams(t, false, "1.0.0", nil)
	var calls []string
	stubReexec(t, func(installed string) error {
		calls = append(calls, installed)
		// A real exec never returns; returning an error lets the guard finish.
		return fmt.Errorf("stub: exec returned")
	})

	err := versionGuard("1.0.0", "0.9.0")
	if len(calls) != 1 || calls[0] != "1.0.0" {
		t.Fatalf("expected exactly one re-exec with installed version 1.0.0, got %v", calls)
	}
	// The stub returned, so the guard must fall back to the re-run error.
	if err == nil || !strings.Contains(err.Error(), "re-run 'fab sync'") {
		t.Errorf("expected re-run fallback after a returning exec, got: %v", err)
	}
}

func TestVersionGuard_ReexecRunsBeforeExitFirst(t *testing.T) {
	// A successful re-exec replaces the process, so nothing after it runs:
	// BeforeExit has to come first.
	overrideGuardSeams(t, false, "1.0.0", nil)
	var order []string
	orig := BeforeExit
	BeforeExit = func() { order = append(order, "before-exit") }
	t.Cleanup(func() { BeforeExit = orig })
	stubReexec(t, func(string) error {
		order = append(order, "re-exec")
		return fmt.Errorf("stub: exec returned")
	})

	_ = versionGuard("1.0.0", "0.9.0")
	if len(order) != 2 || order[0] != "before-exit" || order[1] != "re-exec" {
		t.Errorf("guard ran %v, want [before-exit re-exec]", order)
	}
}

func TestVersionGuard_ReexecLoopGuard(t *testing.T) {
	// A process started by a previous re-exec must never re-exec again — it
	// fails with the re-run error instead of looping.
	overrideGuardSeams(t, false, "1.0.0", nil)
	t.Setenv(reexecEnvVar, "1.0.0")

	err := versionGuard("1.0.0", "0.9.0")
	if err == nil {
		t.Fatal("expected guard to fail inside a re-exec'd process")
	}
	if !strings.Contains(err.Error(), "re-run 'fab sync'") {
		t.Errorf("expected re-run guidance, got: %v", err)
	}
}

func TestVersionGuard_ReexecFailureFallsBack(t *testing.T) {
	// If the upgraded binary cannot be exec'd, the guard falls back to the
	// re-run error — never worse than before.
	overrideGuardSeams(t, false, "1.0.0", nil)
	stubReexec(t, func(string) error { return fmt.Errorf("fab-kit not found on PATH") })

	err := versionGuard("1.0.0", "0.9.0")
	if err == nil {
		t.Fatal("expected guard to fail when re-exec fails")
	}
	if !strings.Contains(err.Error(), "re-run 'fab sync'") {
		t.Errorf("expected re-run fallback, got: %v", err)
	}
}

func TestVersionGuard_BrewReleaseLagFails(t *testing.T) {
	// Brew-installed, but the tap's latest equals the current version
	// (release lag): Update returns nil having upgraded nothing. The
	// post-state check must catch the still-old binary.
	tmpDir := t.TempDir()
	brewScript := "#!/bin/sh\nif [ \"$1\" = \"info\" ]; then printf '%s' '{\"formulae\":[{\"versions\":{\"stable\":\"0.9.0\"}}]}'; fi\nexit 0\n"
	if err := os.WriteFile(filepath.Join(tmpDir, "brew"), []byte(brewScript), 0755); err != nil {
		t.Fatalf("write fake brew: %v", err)
	}
	t.Setenv("PATH", tmpDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	overrideGuardSeams(t, true, "0.9.0", nil)

	err := versionGuard("1.0.0", "0.9.0")
	if err == nil {
		t.Fatal("expected guard to fail on brew release lag (Update no-op, binary still old)")
	}
	if !strings.Contains(err.Error(), "still older") {
		t.Errorf("expected release-lag error, got: %v", err)
	}
}

func TestVersionGuard_UnverifiablePostStateFails(t *testing.T) {
	// If the installed version cannot be verified after the update attempt,
	// the guard must fail rather than trust the nil return.
	overrideGuardSeams(t, false, "", fmt.Errorf("fab-kit not found on PATH"))

	err := versionGuard("1.0.0", "0.9.0")
	if err == nil {
		t.Fatal("expected guard to fail when post-state cannot be verified")
	}
}

func TestReexecFabKit_NotOnPathReturnsError(t *testing.T) {
	// The production seam resolves fab-kit via PATH (never os.Executable — brew
	// cleanup deletes the old Cellar dir). With no fab-kit on PATH it must
	// return an error before any exec, so the guard can fall back.
	t.Setenv("PATH", t.TempDir())

	err := reexecFabKit("1.0.0")
	if err == nil || !strings.Contains(err.Error(), "not found on PATH") {
		t.Errorf("expected PATH lookup error, got: %v", err)
	}
}

func TestReexecEnv_ReplacesInheritedMarker(t *testing.T) {
	// An inherited marker (exported empty, or a stale value) must be replaced,
	// not shadowed: the result carries exactly one entry, set to installed.
	for _, inherited := range []string{reexecEnvVar + "=", reexecEnvVar + "=0.1.0"} {
		env := reexecEnv([]string{"A=1", inherited, "B=2"}, "1.0.0")
		var markers []string
		for _, kv := range env {
			if strings.HasPrefix(kv, reexecEnvVar+"=") {
				markers = append(markers, kv)
			}
		}
		if !slices.Equal(markers, []string{reexecEnvVar + "=1.0.0"}) {
			t.Errorf("inherited %q: expected exactly one %s=1.0.0 entry, got %v", inherited, reexecEnvVar, markers)
		}
		if !slices.Contains(env, "A=1") || !slices.Contains(env, "B=2") {
			t.Errorf("inherited %q: other variables dropped: %v", inherited, env)
		}
	}
}

// TestReexecEnv_HelperProcess is the child half of
// TestReexecEnv_ChildSeesInstalledWithExportedEmptyMarker; it is a no-op
// unless that test spawns it.
func TestReexecEnv_HelperProcess(t *testing.T) {
	if os.Getenv("FAB_KIT_REEXEC_HELPER") != "1" {
		t.Skip("helper process only")
	}
	fmt.Print(os.Getenv(reexecEnvVar))
	os.Exit(0)
}

func TestReexecEnv_ChildSeesInstalledWithExportedEmptyMarker(t *testing.T) {
	// Regression: with FAB_KIT_REEXEC exported empty, the re-exec'd process
	// must read the installed version. os.StartProcess, like syscall.Exec,
	// passes the env slice through without de-duplication (os/exec would
	// dedupe and mask the bug), so the child sees what an exec'd fab-kit sees.
	t.Setenv(reexecEnvVar, "")
	env := append(reexecEnv(os.Environ(), "1.0.0"), "FAB_KIT_REEXEC_HELPER=1")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	proc, err := os.StartProcess(os.Args[0],
		[]string{os.Args[0], "-test.run=^TestReexecEnv_HelperProcess$"},
		&os.ProcAttr{Env: env, Files: []*os.File{nil, w, os.Stderr}})
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(r)
	r.Close()
	if _, err := proc.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); !strings.HasPrefix(got, "1.0.0") {
		t.Errorf("child read %s=%q, want 1.0.0", reexecEnvVar, got)
	}
}
