package main

import (
	"strings"
	"testing"
)

// --workers is a one-release no-op (F2 removes it): accepted everywhere it was,
// it prints a notice and never reaches an environment or gig.
func TestWorkersNotice(t *testing.T) {
	var b strings.Builder
	noteWorkersFlagIgnored(&b)
	for _, want := range []string{"--workers has no effect", "gig preset"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("notice %q must contain %q", b.String(), want)
		}
	}
}

func TestBatchWorkersFlagIsANoOp(t *testing.T) {
	chdirBatchNewFixture(t, testBacklog)
	t.Setenv("TMUX", "/tmp/tmux-fake/default,123,0")
	batchSessionFake(t)
	wtDir := t.TempDir()
	capture := t.TempDir() + "/tmux-args"
	stubBatchNewBinaries(t, "echo "+wtDir, `printf '%s\n' "$@" >> `+capture+`; exit 0`)

	_, stderr, err := runBatchNewCmd(t, "--workers", "co'dex; $(touch nope)", "90g5")
	if err != nil {
		t.Fatalf("batch new --workers must stay accepted: %v", err)
	}
	if !strings.Contains(stderr, "--workers has no effect") {
		t.Errorf("stderr = %q, want the no-op notice", stderr)
	}
}
