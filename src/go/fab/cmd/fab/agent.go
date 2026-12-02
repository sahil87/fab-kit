package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
)

// agentCmd implements
// `fab agent [role|stage] [--cli <name>] [--model <id>] [--effort <level>] [--preset <name>] [--headless] [-t|--template] [-o <format>] [--workers <cli>] [-p|--print] [--repo <path>] [-- <agent-args>...]`
// — start (or print) the agent that plays a role, as chosen by gig.
//
// fab owns only the mapping from its vocabulary to gig's roles: a stage name
// (intake/apply/review/hydrate/ship/review-pr) maps to session/worker/review/
// quick, the one-release aliases (default, operator, doing, fast, hydrate) map to
// their gig roles, and any other name passes through to gig, which warns and
// resolves an unregistered role as a worker. No selector means `session`. gig
// answers which CLI, model and effort play the role and how to start it;
// agent.*, agent_presets, clis and FAB_AGENT_* are no longer read (one notice per
// process says so).
//
// One SELECTOR is addressable; `--cli <name>` with no selector asks for
// `session` on that CLI (`gig who session --cli <name>`), and with a selector
// re-resolves that role on the CLI. `--model`/`--effort`/`--preset` are
// forwarded to gig only when supplied (cobra's Flag.Changed), so an explicitly
// empty `--model=` still reaches it.
//
// Output modes, one sink per invocation:
//
//   - Default: replaces this process with `gig start <role> [flags] [-- args]`
//     (`gig run` with `--headless`, the prompt coming from fab's stdin), via the
//     execAgent seam, with the working directory set to `--repo` when given.
//     With gig not installed it execs the built-in Claude Code fallback instead,
//     after one notice.
//   - `-p, --print`: prints the quoted `start` (or `run`) command from gig's
//     answer: env prefixes, shell-quoted argv, passthrough args quoted.
//   - `-t, --template`: prints the CLI's unsubstituted command from
//     `gig clis show` (placeholders intact). Rejects `--model`/`--effort`.
//   - `-o, --output yaml`: prints the structured resolution: the 2.31.1 key set
//     in the 2.31.1 order, values from gig's envelope, plus the selected non-native
//     dispatch rung when present.
//
// `--workers <cli>` is accepted and ignored with a notice for one release; `gig
// preset` replaces it.
var execAgent = syscall.Exec

func agentCmd() *cobra.Command {
	var printOnly bool
	var template bool
	var headless bool
	var output string
	var repo string
	var cli, provider string
	var model string
	var effort string
	var preset string
	cmd := &cobra.Command{
		Use:   "agent [role|stage] [-- <agent-args>...]",
		Short: "Start (or --print) the agent gig chooses for a role or stage",
		// Everything after `--` is passthrough for the launched agent CLI, so the
		// count of POSITIONALS cannot be validated by arity alone — only the args
		// BEFORE the dash are fab's. cobra records that boundary in
		// ArgsLenAtDash(); MaximumNArgs(1) would count the passthrough as extra
		// roles and reject `fab agent -- --resume`.
		Args: func(cmd *cobra.Command, args []string) error {
			if n := cmd.ArgsLenAtDash(); n > 1 {
				return fmt.Errorf("accepts at most 1 arg before `--`, received %d (everything after `--` is passed to the agent CLI)", n)
			} else if n < 0 && len(args) > 1 {
				return fmt.Errorf("accepts at most 1 arg(s), received %d (to pass arguments to the agent CLI, put them after `--`)", len(args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			// ArgsLenAtDash is the count of args before `--`, or -1 when no `--`
			// was given. It is the ONLY reliable split: cobra strips the dash
			// itself, so the passthrough is otherwise indistinguishable from a
			// second positional.
			selector, passthrough := "", []string(nil)
			if n := cmd.ArgsLenAtDash(); n >= 0 {
				if n == 1 {
					selector = args[0]
				}
				passthrough = args[n:]
			} else if len(args) == 1 {
				selector = args[0]
			}

			cli, cliSet, err := resolveCLIFlag(cmd, cli, provider)
			if err != nil {
				return err
			}

			// Template is implied print-mode; --model/--effort feed the fill step
			// that it skips, so they are rejected rather than silently ignored.
			if template && (cmd.Flags().Changed("model") || cmd.Flags().Changed("effort")) {
				return fmt.Errorf("--model/--effort have no effect with --template (substitution never runs)")
			}

			// `-o yaml` is its own print sink — combination usage errors are
			// hand-checked (cobra's MarkFlagsMutuallyExclusive pairs strings
			// indistinguishably for output vs field names).
			if cmd.Flags().Changed("output") {
				if output != "yaml" {
					return fmt.Errorf("--output accepts exactly <yaml>")
				}
				if printOnly {
					return fmt.Errorf("--output and --print are mutually exclusive (one output sink per invocation)")
				}
				if template {
					return fmt.Errorf("--output and --template are mutually exclusive (one output sink per invocation)")
				}
			}

			noteWorkersFlagIfSet(cmd)
			return resolveAgentInvocation(cmd, agentMode{
				Selector:    selector,
				Overrides:   overridesFrom(cmd, cli, cliSet),
				Print:       printOnly,
				Template:    template,
				Headless:    headless,
				Output:      output,
				Repo:        repo,
				Passthrough: passthrough,
			})
		},
	}
	cmd.Flags().BoolVarP(&printOnly, "print", "p", false, "print the quoted launch command from gig's answer instead of starting the agent")
	cmd.Flags().BoolVarP(&template, "template", "t", false, "print the CLI's command template un-substituted (from `gig clis show`); implies --print")
	cmd.Flags().BoolVar(&headless, "headless", false, "use the headless form: exec `gig run` (the prompt comes from stdin), or print/resolve the run command")
	cmd.Flags().StringVarP(&output, "output", "o", "", `print the resolution as a structured document; only "yaml" is accepted`)
	cmd.Flags().StringVar(&repo, "repo", "", "repo root to resolve in: the working directory of every gig call and of the launch (default: current directory)")
	addCLIFlag(cmd, &cli, &provider, "CLI override, forwarded to gig (alone: resolves the session role on that CLI)")
	cmd.Flags().StringVar(&model, "model", "", "model override, forwarded to gig (an explicitly empty value is forwarded too)")
	cmd.Flags().StringVar(&effort, "effort", "", "effort override, forwarded to gig")
	cmd.Flags().String("workers", "", "ignored for one release (prints a notice): `gig preset` chooses worker agents now")
	cmd.Flags().StringVar(&preset, "preset", "", "gig preset for this resolution, forwarded verbatim to gig")
	cmd.AddCommand(agentModelsCmd())
	cmd.AddCommand(agentPresetsCmd())
	return cmd
}

// agentMode is the one-input resolveAgentInvocation call bundle — what the cobra
// layer normalized out of the flag set.
type agentMode struct {
	Selector    string // a role or stage name; empty = session
	Overrides   gig.Overrides
	Print       bool
	Template    bool
	Headless    bool
	Output      string
	Repo        string
	Passthrough []string
}

func resolveAgentInvocation(cmd *cobra.Command, m agentMode) error {
	cliOnly := m.Overrides.CLISet && m.Selector == ""
	role, kind := agent.GigRole(m.Selector)
	selector := m.Selector
	switch {
	case cliOnly:
		kind = "cli" // selector stays empty: only --cli was typed
	case selector == "":
		selector = role
	}

	client := gigClientFor(cmd, m.Repo)
	if !m.Print && !m.Template && m.Output == "" {
		return execGig(cmd, client, role, m)
	}

	cfg, err := loadRepoConfig(m.Repo)
	if err != nil {
		return err
	}
	resolution, answer, err := composeAgentResolution(client, resolutionRequest{
		Selector:     selector,
		Kind:         kind,
		Role:         role,
		Dir:          m.Repo, // "" = the current directory
		Overrides:    m.Overrides,
		Headless:     m.Headless,
		Passthrough:  m.Passthrough,
		Template:     m.Template || m.Output != "",
		Dispatch:     m.Output != "",
		DispatchMode: cfg.GetDispatchMode(),
		TmuxEnv:      os.Getenv("TMUX"),
	})
	if err != nil {
		return err
	}
	if resolution.Command == "" {
		return noLaunchCommandError(selector, answer, m.Headless)
	}

	out := cmd.OutOrStdout()
	switch {
	case m.Output != "":
		b, err := resolution.YAML()
		if err != nil {
			return err
		}
		fmt.Fprint(out, string(b))
	case m.Template:
		if resolution.Template == "" {
			return fmt.Errorf("gig could not show the definition of CLI %q; see `gig clis show %s`", resolution.CLI, resolution.CLI)
		}
		fmt.Fprintln(out, appendPassthrough(resolution.Template, m.Passthrough))
	default:
		fmt.Fprintln(out, resolution.Command)
	}
	return nil
}

// execGig replaces this process with the agent: `gig start <role>` (`gig run`
// with --headless) when gig is installed, else the Claude Code fallback command
// through the shell, after the missing-gig notice. No TTY guard: the agent CLI
// reports its own error when stdin is not a terminal.
func execGig(cmd *cobra.Command, client gig.Client, role string, m agentMode) error {
	sub := gig.SubStart
	if m.Headless {
		sub = gig.SubRun
	}
	if err := chdirForExec(m.Repo); err != nil {
		return err
	}
	if path, ok := gig.Installed(); ok {
		argv := append([]string{path}, gig.ExecArgv(sub, role, m.Overrides, m.Passthrough)...)
		return execAgent(path, argv, os.Environ())
	}

	// gig is missing: Who returns the fallback answer (and prints the notice).
	answer, err := client.Who("", role, m.Overrides)
	if err != nil {
		return err
	}
	command := launchLine(answer, m.Headless, m.Passthrough)
	return execAgent("/bin/sh", []string{"/bin/sh", "-c", command}, os.Environ())
}

// loadRepoConfig loads the config from an explicit repo root (--repo) or the
// current repo's fab/ (upward search). Agent choice no longer comes from it —
// only settings such as dispatch.mode do. A missing file yields an empty config.
func loadRepoConfig(repo string) (*config.Config, error) {
	if repo != "" {
		return config.LoadPath(filepath.Join(repo, "fab", projectConfigFile))
	}
	fabRoot, err := resolve.FabRoot()
	if err != nil {
		if !errors.Is(err, resolve.ErrNoFabRoot) {
			// A cwd that cannot be read is a broken environment, not "no
			// project" — surface it instead of silently reading built-ins.
			return nil, err
		}
		// No fab/ project anywhere up the tree. `fab agent` is a CONFIG-ONLY
		// command, so it degrades to the project-free cascade (env > system >
		// built-in defaults) rather than failing closed; project-state commands
		// keep erroring here (cmd/fab/skill.md's config-free-commands rule).
		return config.LoadNoProject(), nil
	}
	return config.Load(fabRoot)
}
