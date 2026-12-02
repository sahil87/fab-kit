package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
)

// projectConfigFile is the project config's path under a fab root.
var projectConfigFile = filepath.Join("project", "config.yaml")

// gigClientFor is the one way a command obtains gig: a client whose diagnostics
// go to cmd's stderr, after the once-per-process notice that agent.*,
// agent_presets, clis and FAB_AGENT_* no longer choose agents. repo is the
// `--repo` root ("" = discover from the working directory); every resolution
// entry point comes through here, so the notice cannot be missed.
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

// overridesFrom reads gig's `who` overrides off cmd's flag set, keyed on cobra's
// Flag.Changed (an explicitly empty `--model=` is still supplied). cli is the
// merged --cli/--provider value; a flag the command does not define is unset.
func overridesFrom(cmd *cobra.Command, cli string, cliSet bool) gig.Overrides {
	changed := func(name string) bool {
		f := cmd.Flags().Lookup(name)
		return f != nil && f.Changed
	}
	value := func(name string) string {
		v, _ := cmd.Flags().GetString(name)
		return v
	}
	return gig.Overrides{
		Preset: value("preset"), PresetSet: changed("preset"),
		CLI: cli, CLISet: cliSet,
		Model: value("model"), ModelSet: changed("model"),
		Effort: value("effort"), EffortSet: changed("effort"),
	}
}

// exitCodeError makes fab exit with a specific code after a delegated gig
// command already printed its own output; run() maps it without adding text.
type exitCodeError struct{ code int }

func (e *exitCodeError) Error() string { return fmt.Sprintf("gig exited with status %d", e.code) }

// ExitCode is the status fab exits with.
func (e *exitCodeError) ExitCode() int { return e.code }

// exitCodeOf reports the status carried by err, if it carries one.
func exitCodeOf(err error) (int, bool) {
	var e *exitCodeError
	if errors.As(err, &e) {
		return e.code, true
	}
	return 0, false
}

// workingDir is the directory a command's gig calls run in: --repo when given,
// else the current directory ("" lets exec.Command use it).
func workingDir(repo string) string { return repo }

// chdirForExec moves the process into repo before a process-replacing exec, so
// the exec'd agent starts there ("" keeps the current directory).
func chdirForExec(repo string) error {
	if repo == "" {
		return nil
	}
	if err := os.Chdir(repo); err != nil {
		return fmt.Errorf("--repo %s: %w", repo, err)
	}
	return nil
}
