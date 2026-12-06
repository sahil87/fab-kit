package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// dispatchResolveCmd implements `fab dispatch resolve <stage|role> [--cli <name>]
// [--model <id>] [--effort <level>] [-o yaml]` — the one fab-owned query that
// decides HOW a stage is dispatched. It is a pure query: no side effects, no
// .fab-dispatch/ state, no change argument. Which CLI, model and effort play the
// role is gig's answer (`gig who <role> --json`, whose schema-1 result keys fab echoes under `result`);
// the rung — native, pane or headless — is fab's decision, made from dispatch.mode
// and the capabilities gig reports for the CLI.
//
// The selector is a pipeline stage (mapped through the fixed stage → gig-role map)
// or one of the four gig roles fab uses; anything else, including the retired role
// aliases, is a usage error (exit 2).
func dispatchResolveCmd() *cobra.Command {
	var output, cli, model, effort string
	cmd := &cobra.Command{
		Use:   "resolve <stage|role> [-o yaml]",
		Short: "Resolve a stage (or gig role) to gig's agent answer and the dispatch rung (pure query)",
		Long: "Resolves a pipeline stage — or one of the four gig roles fab uses (session, worker,\n" +
			"review, fast) — to the agent gig chooses for it and the rung fab dispatches it\n" +
			"through. Pure query: no side effects, no .fab-dispatch/ state, no change argument.\n\n" +
			"Stage → gig role: intake → session; apply, hydrate, review-pr → worker; review →\n" +
			"review; ship → fast. Any other selector (including the retired default, operator\n" +
			"and doing) exits 2.\n\n" +
			"-o yaml prints the structured document: selector, kind, role, result (gig's answer\n" +
			"the schema-1 keys fab knows), model_alias (the native Agent-tool alias of a Claude model, else empty)\n" +
			"and dispatch (rung pane|headless, its command, and why selection descended). The\n" +
			"dispatch key is ABSENT exactly when the native rung resolves. Without -o, one\n" +
			"key: value line per field.\n\n" +
			"--cli, --model and --effort are forwarded to gig only when supplied (--model=\n" +
			"clears the model). The rung descends pane → native → headless from dispatch.mode\n" +
			"against what gig reports for the CLI. Pane requires tmux, a gig start command\n" +
			"and a hexokit whose mux send help lists draft_present. No reachable rung exits 1.",
		Example: `  fab dispatch resolve apply -o yaml
  fab dispatch resolve review --model opus
  fab dispatch resolve session`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return fmt.Errorf("accepts exactly 1 selector (%s), received %d", agent.SelectorHelp(), len(args))
			}
			if _, _, ok := agent.GigRole(args[0]); !ok {
				return fmt.Errorf("unknown selector %q — valid %s", args[0], agent.SelectorHelp())
			}
			if cmd.Flags().Changed("output") && output != "yaml" {
				return fmt.Errorf("--output accepts exactly <yaml>, got %q", output)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadProjectConfig()
			if err != nil {
				return err
			}
			role, kind, _ := agent.GigRole(args[0]) // validated by Args
			answer, err := gigClientFor(cmd, "").Who("", role, gig.Overrides{
				CLI: cli, CLISet: cmd.Flags().Changed("cli"),
				Model: model, ModelSet: cmd.Flags().Changed("model"),
				Effort: effort, EffortSet: cmd.Flags().Changed("effort"),
			})
			if err != nil {
				return err
			}
			if answer.Role == "" {
				answer.Role = role // the fallback answer names no role
			}
			rung, err := dispatchResolutionFor(answer, cfg.GetDispatchMode(), os.Getenv("TMUX"))
			if err != nil {
				native := dispatch.NativeAvailabilityFor(answer.Can.Native, agent.HasNativeModel(answer.Model))
				return noDispatchCapabilityError(answer.CLI, answer.Model, native, cfg.GetDispatchMode(), err)
			}
			doc := dispatchResolution{
				Selector: args[0],
				Kind:     kind,
				Role:     role,
				Result:   resultDocFrom(answer),
				Dispatch: rung,
			}
			if agent.HasNativeModel(answer.Model) {
				doc.ModelAlias = agent.ModelAlias(answer.Model)
			}

			out := cmd.OutOrStdout()
			if output == "yaml" {
				enc := yaml.NewEncoder(out)
				enc.SetIndent(2)
				if err := enc.Encode(doc); err != nil {
					return err
				}
				return enc.Close()
			}
			fmt.Fprint(out, doc.humanLines())
			return nil
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", `print the resolution as a structured document; only "yaml" is accepted`)
	cmd.Flags().StringVar(&cli, "cli", "", "CLI override, forwarded to gig (re-derives model, effort and the rung from that CLI)")
	cmd.Flags().StringVar(&model, "model", "", "model override, forwarded to gig (an explicitly empty value is forwarded too)")
	cmd.Flags().StringVar(&effort, "effort", "", "effort override, forwarded to gig")
	return cmd
}

// dispatchResolution is the `-o yaml` document. Key order is fixed and the output
// is byte-stable for the same gig answer. dispatch is omitempty, so a native
// resolution (nil) has no such key.
type dispatchResolution struct {
	Selector   string        `yaml:"selector"`
	Kind       string        `yaml:"kind"`
	Role       string        `yaml:"role"`
	Result     resultDoc     `yaml:"result"`
	ModelAlias string        `yaml:"model_alias"`
	Dispatch   *dispatchRung `yaml:"dispatch,omitempty"`
}

// resultDoc is gig's schema-1 `result` object, key for key as gig emits it. fab
// re-projects the keys it knows (typed, so the output is byte-stable); a key a
// later schema-1 revision of gig adds is not echoed until fab learns it.
type resultDoc struct {
	Role        string            `yaml:"role"`
	Registered  bool              `yaml:"registered"`
	Preset      string            `yaml:"preset"`
	CLI         string            `yaml:"cli"`
	Model       string            `yaml:"model"`
	Effort      string            `yaml:"effort"`
	Command     commandDoc        `yaml:"command"`
	Env         map[string]string `yaml:"env"`
	Can         canDoc            `yaml:"can"`
	SkillPrefix string            `yaml:"skill_prefix"`
}

type commandDoc struct {
	Start  []string `yaml:"start"`
	Run    []string `yaml:"run"`
	Prompt string   `yaml:"prompt"`
}

type canDoc struct {
	Run    bool     `yaml:"run"`
	Effort []string `yaml:"effort"`
	Resume bool     `yaml:"resume"`
	Native bool     `yaml:"native"`
}

// resultDocFrom projects gig's answer onto the schema-1 `result` shape. Absent
// lists and maps render as empty ones (gig emits [] and {}, never null).
func resultDocFrom(a gig.Answer) resultDoc {
	nonNil := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	env := a.Env
	if env == nil {
		env = map[string]string{}
	}
	return resultDoc{
		Role: a.Role, Registered: a.Registered, Preset: a.Preset,
		CLI: a.CLI, Model: a.Model, Effort: a.Effort,
		Command:     commandDoc{Start: nonNil(a.Command.Start), Run: nonNil(a.Command.Run), Prompt: a.Command.Prompt},
		Env:         env,
		Can:         canDoc{Run: a.Can.Run, Effort: nonNil(a.Can.Effort), Resume: a.Can.Resume, Native: a.Can.Native},
		SkillPrefix: a.SkillPrefix,
	}
}

// humanLines is the no -o form: one key: value line per field, for people (not a
// parsed contract). `rung: native` is printed for the native case; command and
// reason appear only for a non-native rung.
func (d dispatchResolution) humanLines() string {
	var b strings.Builder
	line := func(key, value string) { fmt.Fprintf(&b, "%s: %s\n", key, value) }
	line("selector", d.Selector)
	line("role", d.Role)
	line("cli", d.Result.CLI)
	line("model", d.Result.Model)
	line("effort", d.Result.Effort)
	line("model_alias", d.ModelAlias)
	if d.Dispatch == nil {
		line("rung", string(dispatch.ModeNative))
		return b.String()
	}
	line("rung", d.Dispatch.Rung)
	line("command", d.Dispatch.Command)
	if d.Dispatch.Reason != "" {
		line("reason", d.Dispatch.Reason)
	}
	return b.String()
}
