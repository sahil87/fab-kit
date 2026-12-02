package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// runResolveAgentCmd executes `fab resolve-agent <args>`; stdout only.
func runResolveAgentCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := resolveAgentCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestResolveAgent_LinesComeFromGig(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	a := gigtest.ClaudeAnswer("worker")
	a.Model, a.Effort = "claude-sonnet-5-5", "medium"
	fake.Who(t, "worker", a)

	out, err := runResolveAgentCmd(t, "apply")
	if err != nil {
		t.Fatal(err)
	}
	if want := "model=claude-sonnet-5-5\neffort=medium\nprovider=claude\n"; out != want {
		t.Errorf("lines = %q, want %q", out, want)
	}
	out, err = runResolveAgentCmd(t, "apply", "--alias")
	if err != nil {
		t.Fatal(err)
	}
	if want := "model=sonnet\neffort=medium\nprovider=claude\n"; out != want {
		t.Errorf("--alias lines = %q, want %q", out, want)
	}
}

func TestResolveAgent_StageAndAliasRoles(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	for _, c := range []struct{ name, role string }{
		{"apply", "worker"}, {"review", "review"}, {"ship", "quick"}, {"intake", "session"},
		{"doing", "worker"}, {"fast", "quick"}, {"default", "session"}, {"operator", "session"},
	} {
		if _, err := runResolveAgentCmd(t, c.name); err != nil {
			t.Fatalf("resolve-agent %s: %v", c.name, err)
		}
		calls := fake.WhoCalls(t)
		if got := calls[len(calls)-1].Argv[1]; got != c.role {
			t.Errorf("resolve-agent %s asked gig for %q, want %q", c.name, got, c.role)
		}
	}
}

func TestResolveAgent_NonNativeCLIEmitsTheDispatchLine(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: native\n")
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))
	out, err := runResolveAgentCmd(t, "apply")
	if err != nil {
		t.Fatal(err)
	}
	want := "model=gpt-6-astra\neffort=high\nprovider=codex\ndispatch=codex exec --dangerously-bypass-approvals-and-sandbox -m gpt-6-astra -c model_reasoning_effort=high\n"
	if out != want {
		t.Errorf("lines = %q, want %q", out, want)
	}
}

func TestResolveAgent_OverridesAreForwarded(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	if _, err := runResolveAgentCmd(t, "apply", "--cli", "codex", "--model", "m", "--effort", "low"); err != nil {
		t.Fatal(err)
	}
	calls := fake.WhoCalls(t)
	want := []string{"who", "worker", "--cli", "codex", "--model", "m", "--effort", "low", "--json"}
	if got := calls[len(calls)-1].Argv; !reflect.DeepEqual(got, want) {
		t.Errorf("asked gig %q, want %q", got, want)
	}
}

func TestResolveAgent_NoReachableRungNamesGig(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: headless\n")
	a := gigtest.CodexAnswer("worker")
	a.Command.Run, a.Can.Run = nil, false
	fake.Who(t, "worker", a)

	_, err := runResolveAgentCmd(t, "apply")
	if err == nil {
		t.Fatal("expected a no-capability error")
	}
	if !strings.Contains(err.Error(), "gig clis show codex") || strings.Contains(err.Error(), "clis.codex") {
		t.Errorf("err = %v, want the gig definition hint, not config keys", err)
	}
}

func TestResolveAgent_GigMissingUsesFallback(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	gigtest.Missing(t)
	out, err := runResolveAgentCmd(t, "apply")
	if err != nil {
		t.Fatal(err)
	}
	if want := "model=\nprovider=claude\n"; out != want {
		t.Errorf("fallback lines = %q, want %q (empty model = inherit)", out, want)
	}
}

func TestNoDispatchCapabilityError_PointsAtGig(t *testing.T) {
	for _, preference := range []string{"pane", "native", "headless"} {
		err := noDispatchCapabilityError("void", "claude-opus-5-5", dispatch.NativeNoCapability, preference, dispatch.ErrNoMode)
		msg := err.Error()
		for _, want := range []string{`"void"`, preference, "gig clis show void"} {
			if !strings.Contains(msg, want) {
				t.Errorf("preference %s: error %q must name %q", preference, msg, want)
			}
		}
		if strings.Contains(msg, "clis.void") {
			t.Errorf("preference %s: error %q still names a retired config key", preference, msg)
		}
	}
}
