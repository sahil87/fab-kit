package main

import (
	"regexp"
	"strings"
	"testing"
)

// The `fab agent` launcher and `fab resolve-agent` are removed: they exit 2 with
// a pointer at gig (start/run/preset/models) or at `fab dispatch resolve`. Both
// are hidden stubs with flag parsing disabled, so ANY argv reaches the pointer
// and no cobra "unknown flag" error replaces it.

func TestRemovedAgentCommandsExitTwoWithAPointerToGig(t *testing.T) {
	for _, args := range [][]string{
		{"agent"},
		{"agent", "worker"},
		{"agent", "apply", "-o", "yaml"},
		{"agent", "-o", "yaml"},
		{"agent", "presets", "--json"},
		{"agent", "models"},
		{"agent", "models", "codex", "--json"},
		{"agent", "--", "--resume"},
		{"agent", "--headless", "--workers", "codex", "-t"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			_, fake := agentGigRepo(t, "project:\n  name: test\n")
			stdout, stderr, code := runFabCLI(t, args...)
			if code != 2 {
				t.Fatalf("exit = %d, want 2\nstdout: %s\nstderr: %s", code, stdout, stderr)
			}
			if stdout != "" {
				t.Errorf("a removed command prints nothing on stdout, got %q", stdout)
			}
			for _, want := range []string{"was removed", "gig start", "gig run", "gig preset ls", "gig models", "fab dispatch resolve"} {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr must point at %q: %s", want, stderr)
				}
			}
			if n := len(fake.Calls(t)); n != 0 {
				t.Errorf("a removed command must not call gig, got %d calls", n)
			}
		})
	}
}

func TestRemovedResolveAgentExitsTwoWithAPointer(t *testing.T) {
	for _, args := range [][]string{
		{"resolve-agent", "apply"},
		{"resolve-agent", "apply", "--alias"},
		{"resolve-agent", "doing", "--cli", "codex"},
		{"resolve-agent"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			_, fake := agentGigRepo(t, "project:\n  name: test\n")
			stdout, stderr, code := runFabCLI(t, args...)
			if code != 2 {
				t.Fatalf("exit = %d, want 2\nstderr: %s", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			for _, want := range []string{"resolve-agent", "was removed", "fab dispatch resolve", "gig who"} {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr must mention %q: %s", want, stderr)
				}
			}
			if n := len(fake.Calls(t)); n != 0 {
				t.Errorf("a removed command must not call gig, got %d calls", n)
			}
		})
	}
}

func TestRemovedCommandsAreHidden(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")

	help, _, code := runFabCLI(t, "--help")
	if code != 0 {
		t.Fatalf("fab --help exit = %d", code)
	}
	listed := regexp.MustCompile(`(?m)^\s+(agent|resolve-agent)\s`)
	if m := listed.FindString(help); m != "" {
		t.Errorf("fab --help lists a removed command %q:\n%s", strings.TrimSpace(m), help)
	}

	dump, _, code := runFabCLI(t, "help-dump")
	if code != 0 {
		t.Fatalf("fab help-dump exit = %d", code)
	}
	// `fab skill` describes "the fab agent skill bundle" — unrelated to the removed command.
	dumpNoSkill := strings.ReplaceAll(dump, "fab agent skill bundle", "")
	for _, retired := range []string{"fab agent", "resolve-agent"} {
		if strings.Contains(dumpNoSkill, retired) {
			t.Errorf("help-dump still mentions %q", retired)
		}
	}
	if !strings.Contains(dump, "fab dispatch resolve") {
		t.Error("help-dump must document `fab dispatch resolve`")
	}
}
