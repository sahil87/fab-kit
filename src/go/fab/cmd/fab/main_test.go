package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/configscope"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// TestMain isolates the external config layers for the whole cmd/fab test package
// before running any test. The cascade makes internal/config.LoadPath merge
// environment overrides and ~/.fab-kit/config.yaml (via os.UserHomeDir, which
// honors $HOME on unix) into every config read, so a developer's real preferences
// would perturb the exact-byte assertions in
// resolve_agent_test.go, agent_test.go, batch_*_test.go, and dispatch_start_test.go.
// Pointing HOME at a fresh empty temp dir for the package makes those resolved-
// command tests see no system layer; clearing every registry-derived variable does
// the same for the environment layer. Individual tests opt back in with t.Setenv.
//
// TestMain puts a scripted hexokit on PATH so tests control the mux receipts.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "fab-cmd-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: creating temp HOME:", err)
		os.Exit(1)
	}
	os.Setenv("HOME", home)
	// CLI launches run under `${SHELL:-/bin/sh} -i -c` (spawn.WithInteractiveShell);
	// pin the shell so tmux-backed tests never start the developer's interactive
	// shell (rc files, or zsh's new-user wizard under the temp HOME). Scratch tmux
	// servers inherit it as their default-shell.
	os.Setenv("SHELL", "/bin/sh")
	for _, key := range configscope.DottedKeys() {
		os.Unsetenv("FAB_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_")))
	}
	rkDir, err := os.MkdirTemp("", "fab-cmd-test-rk-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: creating hexokit stub dir:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join(rkDir, "hexokit"), []byte(rkTestScript), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: writing hexokit stub:", err)
		os.Exit(1)
	}
	os.Setenv("PATH", rkDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	// No test may reach the real gig (plan Rule 2): gigtest.Main scrubs PATH of
	// every directory holding a gig binary, then runs the package. Tests that
	// need gig install a fake (gigtest.Install) or assert its absence.
	code := gigtest.Main(m)
	os.RemoveAll(home)
	os.RemoveAll(rkDir)
	os.Exit(code)
}
