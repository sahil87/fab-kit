package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// batchSessionFake installs a fake gig whose `session` answer launches Codex with
// an env reference, so the composed worker command is recognisably gig's.
func batchSessionFake(t *testing.T) *gigtest.Fake {
	t.Helper()
	fake := gigtest.Install(t)
	a := gigtest.CodexAnswer("session")
	a.Env = map[string]string{"CODEX_TOKEN": "$CODEX_TOKEN"}
	fake.Who(t, "session", a)
	return fake
}

func TestRunBatchNew_ResolvesSessionViaGigInTheWorktree(t *testing.T) {
	chdirBatchNewFixture(t, testBacklog)
	t.Setenv("TMUX", "/tmp/tmux-fake/default,123,0")
	fake := batchSessionFake(t)
	wtDir := t.TempDir()
	capture := filepath.Join(t.TempDir(), "tmux-args")
	stubBatchNewBinaries(t, "echo "+wtDir, `printf '%s\n' "$@" >> `+capture+`; exit 0`)

	if _, stderr, err := runBatchNewCmd(t, "90g5"); err != nil {
		t.Fatalf("batch new: %v\n%s", err, stderr)
	}

	calls := fake.WhoCalls(t)
	if len(calls) != 1 {
		t.Fatalf("who calls = %d, want 1", len(calls))
	}
	if want := []string{"who", "session", "--json"}; !reflect.DeepEqual(calls[0].Argv, want) {
		t.Errorf("argv = %q, want %q", calls[0].Argv, want)
	}
	want, _ := filepath.EvalSymlinks(wtDir)
	if got, _ := filepath.EvalSymlinks(calls[0].Cwd); got != want {
		t.Errorf("gig cwd = %q, want the worktree %q", calls[0].Cwd, want)
	}

	args, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	inner := capturedSpawnInner(t, args)
	if !strings.HasPrefix(inner, `CODEX_TOKEN="$CODEX_TOKEN" codex --dangerously-bypass-approvals-and-sandbox -m gpt-6-astra -c model_reasoning_effort=high `) {
		t.Errorf("worker command is not gig's quoted start argv with env:\n%s", inner)
	}
	// codex receives its skill with the `$` prefix gig reported.
	if !strings.Contains(inner, "'$fab-new") {
		t.Errorf("codex skill prefix missing from the launch prompt:\n%s", inner)
	}
}

func TestRunBatchSwitch_ResolvesSessionViaGigInTheWorktree(t *testing.T) {
	_, change := batchSwitchFixture(t, "claude")
	fake := batchSessionFake(t)
	wtDir := t.TempDir()
	capture := filepath.Join(t.TempDir(), "tmux-args")
	bin := t.TempDir()
	for name, body := range map[string]string{
		"wt":   "echo " + wtDir,
		"tmux": `printf '%s\n' "$@" >> ` + capture,
		"git":  `case "$1" in show-ref) exit 1 ;; *) exit 0 ;; esac`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if stderr, err := runBatchSwitchOnce(t, change); err != nil {
		t.Fatalf("batch switch: %v\n%s", err, stderr)
	}
	calls := fake.WhoCalls(t)
	if len(calls) != 1 || calls[0].Argv[1] != "session" {
		t.Fatalf("who calls = %+v, want one session call", calls)
	}
	want, _ := filepath.EvalSymlinks(wtDir)
	if got, _ := filepath.EvalSymlinks(calls[0].Cwd); got != want {
		t.Errorf("gig cwd = %q, want the worktree %q", calls[0].Cwd, want)
	}
	args, _ := os.ReadFile(capture)
	inner := capturedSpawnInner(t, args)
	if !strings.HasPrefix(inner, `CODEX_TOKEN="$CODEX_TOKEN" codex `) || !strings.Contains(inner, "'$fab-switch") {
		t.Errorf("worker command = %q", inner)
	}
}

func TestRunBatchNew_GigMissingUsesClaudeFallback(t *testing.T) {
	chdirBatchNewFixture(t, testBacklog)
	t.Setenv("TMUX", "/tmp/tmux-fake/default,123,0")
	gigtest.Missing(t)
	wtDir := t.TempDir()
	capture := filepath.Join(t.TempDir(), "tmux-args")
	stubBatchNewBinaries(t, "echo "+wtDir, `printf '%s\n' "$@" >> `+capture+`; exit 0`)

	_, stderr, err := runBatchNewCmd(t, "90g5")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(stderr, missingNotice); n != 1 {
		t.Errorf("notice printed %d times, want once: %q", n, stderr)
	}
	args, _ := os.ReadFile(capture)
	if inner := capturedSpawnInner(t, args); !strings.HasPrefix(inner, "claude --permission-mode bypassPermissions -n "+filepath.Base(wtDir)+" '/fab-new") {
		t.Errorf("fallback worker command = %q", inner)
	}
}

// The skill prefix comes from gig's answer, not fab's own CLI-name table: a gig
// CLI that extends codex under another name still receives `$`.
func TestRunBatchNew_UsesGigSkillPrefix(t *testing.T) {
	chdirBatchNewFixture(t, testBacklog)
	t.Setenv("TMUX", "/tmp/tmux-fake/default,123,0")
	fake := gigtest.Install(t)
	a := gigtest.CodexAnswer("session")
	a.CLI = "codex-azure"
	a.Command.Start[0] = "codex"
	fake.Who(t, "session", a)
	wtDir := t.TempDir()
	capture := filepath.Join(t.TempDir(), "tmux-args")
	stubBatchNewBinaries(t, "echo "+wtDir, `printf '%s\n' "$@" >> `+capture+`; exit 0`)

	if _, stderr, err := runBatchNewCmd(t, "90g5"); err != nil {
		t.Fatalf("batch new: %v\n%s", err, stderr)
	}
	args, _ := os.ReadFile(capture)
	if inner := capturedSpawnInner(t, args); !strings.Contains(inner, "'$fab-new") {
		t.Errorf("gig's skill_prefix `$` not used for CLI codex-azure:\n%s", inner)
	}
}
