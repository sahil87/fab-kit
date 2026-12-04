package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
	"github.com/spf13/pflag"
)

// runPaneCmd executes a `fab pane` subcommand through the real parent (so the
// persistent --server/-L flag resolves), returning stdout, stderr, and the
// RunE error.
func runPaneCmd(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := paneCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), errb.String(), err
}

// stubPaneTmux writes a fake `tmux` executable (a POSIX sh body) into a temp
// dir prepended to $PATH, so the spawn path can be exercised in-process
// without a tmux server — the stubBatchNewBinaries precedent.
func stubPaneTmux(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// paneOpenStubTmux stubs the two calls `fab pane open` makes: list-sessions
// (the reachability probe) answers successfully, and both creators print a
// pane id. Every argv is appended to $ARGLOG for shape assertions. The -L
// prefix (when --server is given) is shifted off before dispatch.
func paneOpenStubTmux(t *testing.T) string {
	t.Helper()
	argLog := filepath.Join(t.TempDir(), "argv.log")
	t.Setenv("ARGLOG", argLog)
	stubPaneTmux(t, `echo "$@" >> "$ARGLOG"
if [ "$1" = "-L" ]; then shift 2; fi
case "$1" in
list-sessions) exit 0 ;;
new-window) echo "%42" ;;
split-window) echo "%43" ;;
esac
exit 0`)
	return argLog
}

func TestPaneOpenCmd(t *testing.T) {
	t.Run("cli help uses a string placeholder", func(t *testing.T) {
		flag := paneOpenCmd().Flags().Lookup("cli")
		if flag == nil {
			t.Fatal("expected --cli flag to exist")
		}
		if strings.ContainsRune(flag.Usage, '`') {
			t.Errorf("--cli flag usage contains a backtick: %q", flag.Usage)
		}
		if name, _ := pflag.UnquoteUsage(flag); name != "string" {
			t.Errorf("--cli help placeholder = %q, want string", name)
		}
	})

	t.Run("requires --cli", func(t *testing.T) {
		_, _, err := runPaneCmd(t, "open")
		if want := `required flag(s) "cli" not set`; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("rejects the former CLI alias", func(t *testing.T) {
		_, fake := agentGigRepo(t, "project:\n  name: test\n")
		answer := gigtest.ClaudeAnswer("session")
		answer.CLI = "kimi"
		fake.WhoCLI(t, "session", "kimi", answer)
		argLog := paneOpenStubTmux(t)

		flag := "--" + "provider"
		stdout, stderr, err := runPaneCmd(t, "open", flag, "kimi")
		if want := "unknown flag: " + flag; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
		if stdout != "" || stderr != "" {
			t.Errorf("stdout = %q, stderr = %q, want both empty", stdout, stderr)
		}
		if _, err := os.Stat(argLog); !os.IsNotExist(err) {
			t.Errorf("tmux argv log should not exist, stat error = %v", err)
		}
	})

	t.Run("role defaults to the session role", func(t *testing.T) {
		cmd := paneOpenCmd()
		role, _ := cmd.Flags().GetString("role")
		if role != agent.GigRoleSession {
			t.Errorf("role default = %q, want %q", role, agent.GigRoleSession)
		}
	})

	t.Run("cwd flag with -c shorthand", func(t *testing.T) {
		cmd := paneOpenCmd()
		flag := cmd.Flags().Lookup("cwd")
		if flag == nil {
			t.Fatal("expected --cwd flag to exist")
		}
		if flag.Shorthand != "c" {
			t.Errorf("expected shorthand %q, got %q", "c", flag.Shorthand)
		}
	})

	t.Run("server flag inherited from pane parent", func(t *testing.T) {
		parent := paneCmd()
		for _, c := range parent.Commands() {
			if strings.HasPrefix(c.Use, "open ") {
				if c.InheritedFlags().Lookup("server") == nil {
					t.Error("expected --server to be visible on pane open subcommand")
				}
				return
			}
		}
		t.Fatal("paneCmd did not register an open subcommand")
	})
}

// TestPaneOpen_ResolutionErrors pins the exit-1 resolution failures: gig's own
// error (an unknown CLI) and a CLI whose gig definition has no start command.
// Both are RunE errors raised BEFORE any tmux call, so neither needs a server.
func TestPaneOpen_ResolutionErrors(t *testing.T) {
	t.Run("unknown CLI carries gig's message", func(t *testing.T) {
		fake := gigtest.Install(t)
		fake.WhoError(t, "session", 1, "operational", `unknown CLI "nosuch" (known: agy, claude, codex, kimi)`)
		chdirTestEnv(t, t.TempDir(), nil)
		_, _, err := runPaneCmd(t, "open", "--cli", "nosuch")
		if err == nil {
			t.Fatal("an unknown CLI must fail")
		}
		if !strings.Contains(err.Error(), `unknown CLI "nosuch"`) || !strings.Contains(err.Error(), "known:") {
			t.Errorf("error = %q, want gig's unknown-cli message", err)
		}
	})

	t.Run("CLI without a start command is a hard error", func(t *testing.T) {
		fake := gigtest.Install(t)
		a := gigtest.ClaudeAnswer("session")
		a.CLI, a.Command.Start = "myagent", nil
		fake.WhoAny(t, a)
		chdirTestEnv(t, t.TempDir(), nil)
		_, _, err := runPaneCmd(t, "open", "--cli", "myagent")
		if err == nil {
			t.Fatal("a CLI without a start command must fail")
		}
		want := "CLI \"myagent\" has no start command in its gig definition; see `gig clis show myagent`"
		if err.Error() != want {
			t.Errorf("error = %q, want exactly %q", err, want)
		}
	})
}

// kimiGig installs a fake gig that answers every role with Kimi's `--auto`
// start command, so spawn-shape tests assert a recognisable launch.
func kimiGig(t *testing.T) {
	t.Helper()
	fake := gigtest.Install(t)
	a := gigtest.ClaudeAnswer("session")
	a.CLI, a.Command.Start = "kimi", []string{"kimi", "--auto"}
	fake.WhoAny(t, a)
}

// TestPaneOpen_SpawnShapes drives the spawn end to end against a stub tmux:
// the reachability probe answers, the creator prints a pane id, and every argv
// is logged. Pins the split-vs-window decision, the output lines, and the
// no-dispatch-record guarantee.
func TestPaneOpen_SpawnShapes(t *testing.T) {
	readLog := func(t *testing.T, argLog string) []string {
		t.Helper()
		data, err := os.ReadFile(argLog)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}

	t.Run("outside tmux opens an unnamed window", func(t *testing.T) {
		kimiGig(t)
		argLog := paneOpenStubTmux(t)
		dir := t.TempDir()
		chdirTestEnv(t, dir, map[string]string{"TMUX_PANE": ""})

		stdout, _, err := runPaneCmd(t, "open", "--cli", "kimi")
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		if stdout != "opened pane %42 (CLI kimi)\n" {
			t.Errorf("stdout = %q, want the pane id line", stdout)
		}
		calls := readLog(t, argLog)
		if len(calls) != 2 || !strings.HasPrefix(calls[0], "list-sessions") {
			t.Fatalf("tmux calls = %v, want the reachability probe then the spawn", calls)
		}
		spawn := calls[1]
		if !strings.HasPrefix(spawn, "new-window ") {
			t.Errorf("spawn = %q, want an unnamed new-window", spawn)
		}
		for _, frag := range []string{"-P", "-F", "#{pane_id}", "-c " + dir, `${SHELL:-/bin/sh} -i -c 'kimi --auto`} {
			if !strings.Contains(spawn, frag) {
				t.Errorf("spawn = %q, want it to carry %q", spawn, frag)
			}
		}
		if strings.Contains(spawn, " -n ") {
			t.Errorf("spawn = %q, want NO window name (titling is dispatch's convention)", spawn)
		}
		if strings.Contains(spawn, " -t ") {
			t.Errorf("spawn = %q, want an untargeted window", spawn)
		}
		if _, err := os.Stat(filepath.Join(dir, ".fab-dispatch")); !os.IsNotExist(err) {
			t.Errorf("fab pane open must write no .fab-dispatch state")
		}
	})

	t.Run("inside a tmux pane spawns a plain split", func(t *testing.T) {
		kimiGig(t)
		argLog := paneOpenStubTmux(t)
		dir := t.TempDir()
		chdirTestEnv(t, dir, map[string]string{"TMUX_PANE": "%7"})

		stdout, _, err := runPaneCmd(t, "open", "--cli", "kimi")
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		if stdout != "opened pane %43 (CLI kimi)\n" {
			t.Errorf("stdout = %q, want the pane id line", stdout)
		}
		calls := readLog(t, argLog)
		spawn := calls[len(calls)-1]
		if !strings.HasPrefix(spawn, "split-window ") || !strings.Contains(spawn, " -t %7 ") {
			t.Errorf("spawn = %q, want a split targeting pane %%7", spawn)
		}
		if strings.Contains(spawn, " -l ") {
			t.Errorf("spawn = %q, want tmux's default split size", spawn)
		}
	})

	t.Run("--server forces a window and prints the socket", func(t *testing.T) {
		kimiGig(t)
		argLog := paneOpenStubTmux(t)
		chdirTestEnv(t, t.TempDir(), map[string]string{"TMUX_PANE": "%7"})

		stdout, _, err := runPaneCmd(t, "open", "--cli", "kimi", "--server", "work")
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		want := "opened pane %42 (CLI kimi)\nserver: work\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
		calls := readLog(t, argLog)
		spawn := calls[len(calls)-1]
		if !strings.HasPrefix(spawn, "-L work new-window ") {
			t.Errorf("spawn = %q, want a socket-scoped unnamed window even from inside tmux", spawn)
		}
		if strings.Contains(spawn, " -t ") {
			t.Errorf("spawn = %q, want an untargeted window with --server", spawn)
		}
	})
}

// TestPaneOpen_JSON pins the --json success shape — {"pane","cli","server"}
// with server null on the default socket and the label under --server — against
// the stub tmux (the spawn path's in-process harness).
func TestPaneOpen_JSON(t *testing.T) {
	t.Run("default socket reports null server", func(t *testing.T) {
		kimiGig(t)
		paneOpenStubTmux(t)
		chdirTestEnv(t, t.TempDir(), map[string]string{"TMUX": "", "TMUX_PANE": ""})

		stdout, _, err := runPaneCmd(t, "open", "--cli", "kimi", "--json")
		if err != nil {
			t.Fatalf("open --json: %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout)
		}
		if len(got) != 3 || got["pane"] != "%42" || got["cli"] != "kimi" {
			t.Errorf("json = %v", got)
		}
		if s, ok := got["server"]; !ok || s != nil {
			t.Errorf("server = %v (present %v), want JSON null", s, ok)
		}
	})

	t.Run("--server carries the label", func(t *testing.T) {
		kimiGig(t)
		paneOpenStubTmux(t)
		chdirTestEnv(t, t.TempDir(), map[string]string{"TMUX": "", "TMUX_PANE": ""})

		stdout, _, err := runPaneCmd(t, "open", "--cli", "kimi", "--server", "work", "--json")
		if err != nil {
			t.Fatalf("open --json: %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout)
		}
		if got["server"] != "work" {
			t.Errorf("server = %v, want %q", got["server"], "work")
		}
	})
}
