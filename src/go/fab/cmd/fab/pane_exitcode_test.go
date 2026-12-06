package main

import (
	"errors"
	"os"
	"os/exec"
	"testing"
)

func TestPaneOpen_UnreachableTmuxExitsThree(t *testing.T) {
	const server = "fabtest-open-dead-socket"
	if os.Getenv("FAB_PANE_EXITCODE_HELPER") == "1" {
		os.Exit(run([]string{"pane", "open", "--cli", "kimi", "-L", server}, os.Stdout, os.Stderr))
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not available")
	}
	t.Setenv("TMUX_TMPDIR", tmuxSocketDir(t, server))
	child := exec.Command(os.Args[0], "-test.run=^TestPaneOpen_UnreachableTmuxExitsThree$")
	child.Env = append(os.Environ(), "FAB_PANE_EXITCODE_HELPER=1")
	child.Dir = t.TempDir()
	out, err := child.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("open must exit 3 with unreachable tmux, got %v (output: %s)", err, out)
	}
}
