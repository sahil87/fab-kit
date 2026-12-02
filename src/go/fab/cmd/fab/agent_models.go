package main

import (
	"github.com/spf13/cobra"
)

// agentModelsCmd implements `fab agent models [cli] [--repo <path>] [--json]`: one
// pointer notice on stderr, then `gig models [cli] [--json]` with stdout, stderr
// and the exit code passed through unchanged.
func agentModelsCmd() *cobra.Command {
	var jsonOutput bool
	var repo string
	cmd := &cobra.Command{
		Use:   "models [cli]",
		Short: "List the models agent CLIs offer (delegates to `gig models`)",
		Long: "Model discovery lives in gig now. Prints a pointer notice on stderr, then runs " +
			"`gig models [cli] [--json]` and passes its output and exit code through. Needs gig installed.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			gigArgs := append([]string{"models"}, args...)
			if jsonOutput {
				gigArgs = append(gigArgs, "--json")
			}
			return delegateToGig(cmd, repo, modelsPointerNotice, gigArgs)
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "print gig's JSON envelope")
	cmd.Flags().StringVar(&repo, "repo", "", "repo root to run gig in (default: current directory)")
	return cmd
}
