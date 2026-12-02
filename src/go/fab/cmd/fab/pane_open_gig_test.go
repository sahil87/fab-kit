package main

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

func TestPaneOpen_ResolvesViaGigWithThePinnedCLI(t *testing.T) {
	argLog := paneOpenStubTmux(t)
	fake := gigtest.Install(t)
	fake.WhoAny(t, gigtest.ClaudeAnswer("session"))
	fake.WhoCLI(t, "session", "codex", gigtest.CodexAnswer("session"))
	fake.WhoCLI(t, "quick", "codex", gigtest.CodexAnswer("quick"))
	chdirTestEnv(t, t.TempDir(), map[string]string{"TMUX": "", "TMUX_PANE": ""})

	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"open", "--cli", "codex"}, []string{"who", "session", "--cli", "codex", "--json"}},
		{[]string{"open", "--cli", "codex", "--role", "quick"}, []string{"who", "quick", "--cli", "codex", "--json"}},
	} {
		out, _, err := runPaneCmd(t, c.args...)
		if err != nil {
			t.Fatalf("fab pane %v: %v", c.args, err)
		}
		if out != "opened pane %42 (CLI codex)\n" {
			t.Errorf("output = %q", out)
		}
		calls := fake.WhoCalls(t)
		if got := calls[len(calls)-1].Argv; !reflect.DeepEqual(got, c.want) {
			t.Errorf("fab pane %v asked gig %q, want %q", c.args, got, c.want)
		}
	}
	data, err := os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "codex --dangerously-bypass-approvals-and-sandbox -m gpt-6-astra -c model_reasoning_effort=high") {
		t.Errorf("tmux argv = %q, want gig's quoted start argv", data)
	}
}

func TestPaneOpen_GigErrorIsTheResolutionError(t *testing.T) {
	fake := gigtest.Install(t)
	fake.WhoError(t, "session", 1, "operational", `unknown CLI "nosuch" (known: agy, claude, codex, kimi)`)
	chdirTestEnv(t, t.TempDir(), map[string]string{"TMUX": "", "TMUX_PANE": ""})

	_, _, err := runPaneCmd(t, "open", "--cli", "nosuch")
	if err == nil || !strings.Contains(err.Error(), `unknown CLI "nosuch" (known: agy, claude, codex, kimi)`) {
		t.Errorf("err = %v, want gig's message", err)
	}
}

func TestPaneOpen_CLIWithoutAStartCommandNamesGig(t *testing.T) {
	fake := gigtest.Install(t)
	a := gigtest.CodexAnswer("session")
	a.Command.Start = nil
	fake.WhoAny(t, a)
	chdirTestEnv(t, t.TempDir(), map[string]string{"TMUX": "", "TMUX_PANE": ""})

	_, _, err := runPaneCmd(t, "open", "--cli", "codex")
	if err == nil || !strings.Contains(err.Error(), "gig clis show codex") || strings.Contains(err.Error(), "clis.codex") {
		t.Errorf("err = %v, want a hint to the gig definition", err)
	}
}
