package main

import (
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// The pane-open `--provider` flag stays a hidden deprecated alias of `--cli` (the
// provider → cli rename of kit 2.31.0); this pins that compatibility surface.

const providerDeprecationLine = "--provider is deprecated, use --cli"

func TestPaneOpenProviderFlagAlias(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	noStart := gigtest.ClaudeAnswer("session")
	noStart.CLI, noStart.Command.Start = "myagent", nil
	fake.WhoCLI(t, "session", "myagent", noStart)

	// The alias reaches the same resolution error as --cli, plus the deprecation line.
	_, stderr, err := runPaneCmd(t, "open", "--provider", "myagent")
	if err == nil || !strings.Contains(err.Error(), `CLI "myagent" has no start command`) {
		t.Fatalf("--provider myagent error = %v", err)
	}
	if !strings.Contains(stderr, providerDeprecationLine) {
		t.Errorf("stderr = %q, want %q", stderr, providerDeprecationLine)
	}

	if _, _, err := runPaneCmd(t, "open"); err == nil || !strings.Contains(err.Error(), `"cli"`) {
		t.Errorf("open with neither flag must name the missing cli flag, got %v", err)
	}
	if _, _, err := runPaneCmd(t, "open", "--cli", "a", "--provider", "b"); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Errorf("conflicting flags must be a usage error, got %v", err)
	}
}

// --- fab config set / unset with the deprecated keys ---
