package main

import (
	"fmt"
	"os"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/spf13/cobra"
)

// sessionSpawnCommand composes the worker session command for `fab batch
// new`/`switch`: gig's `session` role resolved in the worker's own worktree (so
// gig's `{dir}` and repo-file lookup name that worktree), rendered as the quoted
// `start` argv with its env prefix. The caller adds the tmux wrap, the skill
// prompt and the `; exec $SHELL` fallback. skillPrefix is gig's skill_prefix for
// the CLI that will run, so the receiving harness gets the prefix it understands.
//
// The worktree already exists when this runs (wt created it). A dir that is not a
// directory — only a stubbed wt in tests — resolves from the current directory.
func sessionSpawnCommand(client gig.Client, dir string) (command, skillPrefix string, err error) {
	if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
		dir = ""
	}
	answer, err := client.Who(dir, agent.GigRoleSession, gig.Overrides{})
	if err != nil {
		return "", "", err
	}
	command = gig.StartLine(answer, nil)
	if command == "" {
		return "", "", fmt.Errorf("the session role resolves to CLI %q, whose gig definition has no start command; see `gig clis show %s`", answer.CLI, answer.CLI)
	}
	return command, answer.SkillPrefix, nil
}

func batchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "batch",
		Short: "Multi-target batch operations",
	}

	cmd.AddCommand(
		batchNewCmd(),
		batchSwitchCmd(),
		batchArchiveCmd(),
	)

	return cmd
}
