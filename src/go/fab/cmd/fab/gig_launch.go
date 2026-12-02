package main

import (
	"path/filepath"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
)

// projectConfigFile is the project config's path under a fab root.
var projectConfigFile = filepath.Join("project", "config.yaml")

// gigClientFor is the one way a command obtains gig: a client whose diagnostics
// go to cmd's stderr, after the once-per-process notice that agent.*,
// agent_presets, clis and FAB_AGENT_* no longer choose agents. repo is the repo
// root to inspect for retired keys ("" = discover from the working directory);
// every resolution entry point comes through here, so the notice cannot be missed.
func gigClientFor(cmd *cobra.Command, repo string) gig.Client {
	stderr := cmd.ErrOrStderr()
	gig.NoteLegacyConfig(stderr, legacyConfigPath(repo))
	return gig.Client{Stderr: stderr}
}

// legacyConfigPath is the project config file the legacy-key notice inspects:
// <repo>/fab/project/config.yaml, else the discovered fab root's, else "" (no
// project).
func legacyConfigPath(repo string) string {
	if repo != "" {
		return filepath.Join(repo, "fab", projectConfigFile)
	}
	fabRoot, err := resolve.FabRoot()
	if err != nil {
		return ""
	}
	return filepath.Join(fabRoot, projectConfigFile)
}
