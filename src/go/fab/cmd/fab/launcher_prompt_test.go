package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
	"github.com/sahil87/fab-kit/src/go/fab/internal/shellquote"
	"github.com/spf13/cobra"
)

// Exercise each actual launcher with fake external commands. The captured
// window command is then parsed by a shell with fake agent functions, proving
// its final argv retains the prompt's dollar sign and metacharacters.
func TestSkillPromptLaunchers(t *testing.T) {
	for _, cli := range []string{"codex", "claude", "agy", "kimi", "custom", "missing"} {
		for _, launcher := range []string{"new", "switch"} {
			t.Run(cli+"/"+launcher, func(t *testing.T) {
				root, change := batchSwitchFixture(t, "claude")
				content := "Fix $HOME and $(printf EXPANDED) `printf EXPANDED` 'quotes'"
				if err := os.WriteFile(filepath.Join(root, "fab", "backlog.md"), []byte("- [ ] [ab12] 2026-09-08: "+content+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				// gig answers the session role with the CLI under test (and its skill
				// prefix); "missing" is gig not being installed at all.
				if cli == "missing" {
					gigtest.Missing(t)
				} else {
					fake := gigtest.Install(t)
					a := gigtest.ClaudeAnswer("session")
					a.CLI, a.Command.Start, a.SkillPrefix = cli, []string{cli}, "/"
					if cli == "codex" {
						a.SkillPrefix = "$"
					}
					fake.Who(t, "session", a)
				}
				capture := filepath.Join(t.TempDir(), "window-command")
				bin := t.TempDir()
				for name, body := range map[string]string{
					"wt":   "printf '%s\\n' /fake/worktree",
					"git":  `case "$1" in rev-parse) printf '%s\n' "$PWD";; show-ref) exit 1;; esac`,
					"tmux": `if [ "$1" = new-window ]; then for arg do last=$arg; done; printf '%s' "$last" > ` + shellquote.Single(capture) + `; fi`,
				} {
					if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
				var cmd *cobra.Command
				skill, arguments := "fab-operator", ""
				switch launcher {
				case "new":
					cmd, skill, arguments = batchNewCmd(), "fab-new", content
					cmd.SetArgs([]string{"ab12"})
				case "switch":
					cmd, skill, arguments = batchSwitchCmd(), "fab-switch", change
					cmd.SetArgs([]string{change})
				}
				cmd.SetOut(&bytes.Buffer{})
				cmd.SetErr(&bytes.Buffer{})
				if err := cmd.Execute(); err != nil {
					t.Fatal(err)
				}
				windowCommand, err := os.ReadFile(capture)
				if err != nil {
					t.Fatal(err)
				}
				// The agent command runs under the interactive-shell wrap with the
				// shell fallback inside it as its tail; evaluate the unwrapped command.
				inner := unwrapInteractiveShell(t, string(windowCommand), true)
				prefix := "/"
				if cli == "codex" {
					prefix = "$"
				}
				want := prefix + skill
				if arguments != "" {
					want += " " + arguments
				}
				prelude := ""
				for _, name := range []string{"claude", "codex", "agy", "kimi", "custom"} {
					prelude += name + `() { for arg do last=$arg; done; printf '%s' "$last"; }; `
				}
				got, err := exec.Command("/bin/sh", "-c", prelude+inner).Output()
				if err != nil || string(got) != want {
					t.Fatalf("launcher prompt = %q, error %v; want %q; command %s", got, err, want, windowCommand)
				}
			})
		}
	}
}
