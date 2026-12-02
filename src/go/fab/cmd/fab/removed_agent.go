package main

import (
	"errors"

	"github.com/spf13/cobra"
)

// The `fab agent` launcher and `fab resolve-agent` are removed: gig owns agent
// choice and launch, and the one live query — how a stage dispatches — is
// `fab dispatch resolve`. Both names stay registered as HIDDEN stubs so a stale
// script or an old habit gets a pointer instead of "unknown command".
//
// The stubs disable flag parsing, so any argv (`fab agent apply -o yaml`,
// `fab agent -- --resume`, `fab resolve-agent apply --alias`) reaches the message
// and not a cobra "unknown flag" error. They fail in the argument-validation
// phase — before RunE — which is what run() classifies as a usage error (exit 2).
// They are absent from `fab --help` and the help dump.

const (
	removedAgentMessage = "`fab agent` was removed — start an agent with `gig start [role]` (headless: `gig run [role]`); " +
		"presets: `gig preset ls`; models: `gig models`; a stage's dispatch decision: `fab dispatch resolve <stage>`"
	removedResolveAgentMessage = "`fab resolve-agent` was removed — use `fab dispatch resolve <stage>` (or `gig who <role>`)"
)

func removedStub(use, message string) *cobra.Command {
	return &cobra.Command{
		Use:                use,
		Hidden:             true,
		DisableFlagParsing: true,
		Args:               func(*cobra.Command, []string) error { return errors.New(message) },
		// Never reached: Args always fails. A RunE keeps the command runnable, so
		// cobra validates Args instead of printing help.
		RunE: func(*cobra.Command, []string) error { return errors.New(message) },
	}
}

func removedAgentCmd() *cobra.Command { return removedStub("agent", removedAgentMessage) }

func removedResolveAgentCmd() *cobra.Command {
	return removedStub("resolve-agent", removedResolveAgentMessage)
}
