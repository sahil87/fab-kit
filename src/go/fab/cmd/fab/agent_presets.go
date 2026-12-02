package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

// presetsPointerNotice and modelsPointerNotice are printed on stderr before the
// delegated gig command runs: agent presets and model discovery live in gig now.
const (
	presetsPointerNotice = "fab: agent presets now live in gig — use `gig preset ls`"
	modelsPointerNotice  = "fab: model discovery now lives in gig — use `gig models`"
)

// agentPresetsCmd implements `fab agent presets [--repo <path>] [--json]`: one
// pointer notice on stderr, then `gig preset ls [--json]` with stdout, stderr and
// the exit code passed through unchanged. With --json the output is gig's
// schema 1 envelope, not fab's former array.
func agentPresetsCmd() *cobra.Command {
	var jsonOutput bool
	var repo string
	cmd := &cobra.Command{
		Use:   "presets",
		Short: "List agent presets (delegates to `gig preset ls`)",
		Long: "Agent presets live in gig now. Prints a pointer notice on stderr, then runs " +
			"`gig preset ls [--json]` and passes its output and exit code through; with --json " +
			"the document is gig's {schema, result} envelope. Needs gig installed.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			gigArgs := []string{"preset", "ls"}
			if jsonOutput {
				gigArgs = append(gigArgs, "--json")
			}
			return delegateToGig(cmd, repo, presetsPointerNotice, gigArgs)
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "print gig's JSON envelope")
	cmd.Flags().StringVar(&repo, "repo", "", "repo root to run gig in (default: current directory)")
	return cmd
}

// delegateToGig prints notice, then runs `gig <args>` in repo with the command's
// streams and exits with gig's code. A missing gig is an error: there is nothing
// to list without it.
func delegateToGig(cmd *cobra.Command, repo, notice string, args []string) error {
	stderr := cmd.ErrOrStderr()
	client := gigClientFor(cmd, repo)
	fmt.Fprintln(stderr, notice)
	code, err := client.Passthrough(workingDir(repo), args, cmd.InOrStdin(), cmd.OutOrStdout(), stderr)
	if err != nil {
		return err
	}
	if code != 0 {
		return &exitCodeError{code: code}
	}
	return nil
}
