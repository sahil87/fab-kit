package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
	"gopkg.in/yaml.v3"
)

// agentGigRepo creates a temp fab repo with the given project config body,
// chdirs into it (TMUX cleared, cwd restored on cleanup) and installs a fake gig
// that answers the four shipped roles with Claude Code. Individual tests
// override a role's answer through the returned fake.
//
// The fake gig, a temp HOME and a PATH scrubbed of the real gig are the only
// gig surface tests see (plan Rules 2 and 6).
func agentGigRepo(t *testing.T, configBody string) (root string, fake *gigtest.Fake) {
	t.Helper()
	fake = gigtest.Install(t)
	for _, role := range []string{"session", "worker", "review", "quick"} {
		fake.Who(t, role, gigtest.ClaudeAnswer(role))
	}
	fake.CLIShow(t, "claude", gig.CLIDef{
		Name:   "claude",
		Start:  []string{"claude", "--permission-mode", "bypassPermissions", "-n", "{dir}", "--model", "{model}", "--effort", "{effort}"},
		Run:    []string{"claude", "-p", "--permission-mode", "bypassPermissions", "--model", "{model}", "--effort", "{effort}"},
		Prompt: "stdin",
	})
	fake.CLIShow(t, "codex", gig.CLIDef{
		Name:   "codex",
		Start:  []string{"codex", "--dangerously-bypass-approvals-and-sandbox", "-m", "{model}", "-c", "model_reasoning_effort={effort}"},
		Run:    []string{"codex", "exec", "--dangerously-bypass-approvals-and-sandbox", "-m", "{model}", "-c", "model_reasoning_effort={effort}"},
		Prompt: "stdin",
	})

	root = t.TempDir()
	projectDir := filepath.Join(root, "fab", "project")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "config.yaml"), []byte(configBody), 0o644); err != nil {
		t.Fatal(err)
	}
	chdirTestEnv(t, root, map[string]string{"TMUX": ""})
	return root, fake
}

// agentTestRepo is agentGigRepo for tests that do not inspect the fake.
func agentTestRepo(t *testing.T, configBody string) string {
	t.Helper()
	root, _ := agentGigRepo(t, configBody)
	return root
}

// runAgentCapture executes `fab agent <args>` and returns stdout, stderr and the
// error separately.
func runAgentCapture(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := agentCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), errb.String(), err
}

// runAgentPrint executes `fab agent --print <args>`; stdout only.
func runAgentPrint(t *testing.T, args ...string) (string, error) {
	t.Helper()
	out, _, err := runAgentCapture(t, append([]string{"--print"}, args...)...)
	return out, err
}

// runAgentExec captures agentCmd's stdout+stderr combined (for `-t`/`-o`).
func runAgentExec(t *testing.T, args ...string) (string, error) {
	t.Helper()
	out, errb, err := runAgentCapture(t, args...)
	return out + errb, err
}

// runAgentYAML executes `fab agent -o <args>` — pass "yaml" first.
func runAgentYAML(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return runAgentExec(t, append([]string{"-o"}, args...)...)
}

// execCall is what the stubbed execAgent seam recorded.
type execCall struct {
	called bool
	path   string
	argv   []string
	env    []string
	cwd    string
}

// stubExecAgent replaces the process-replacing exec seam for one test.
func stubExecAgent(t *testing.T) *execCall {
	t.Helper()
	rec := &execCall{}
	orig := execAgent
	execAgent = func(path string, argv []string, env []string) error {
		rec.called, rec.path, rec.argv, rec.env = true, path, argv, env
		rec.cwd, _ = os.Getwd()
		return nil
	}
	t.Cleanup(func() { execAgent = orig })
	return rec
}

// yamlKeys unmarshals a `-o yaml` document and returns its top-level key set.
func yamlKeys(t *testing.T, doc string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal([]byte(doc), &m); err != nil {
		t.Fatalf("-o yaml output did not parse: %v\ndoc:\n%s", err, doc)
	}
	return m
}

// yamlKeyOrder returns the document's top-level keys in document order.
func yamlKeyOrder(t *testing.T, doc string) []string {
	t.Helper()
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(doc), &root); err != nil || len(root.Content) == 0 {
		t.Fatalf("-o yaml output did not parse: %v\ndoc:\n%s", err, doc)
	}
	var keys []string
	m := root.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		keys = append(keys, m.Content[i].Value)
	}
	return keys
}

// whoRoles returns the role argument of every `gig who` call, in order.
func whoRoles(t *testing.T, fake *gigtest.Fake) []string {
	t.Helper()
	var roles []string
	for _, c := range fake.WhoCalls(t) {
		if len(c.Argv) > 1 && !strings.HasPrefix(c.Argv[1], "-") {
			roles = append(roles, c.Argv[1])
		}
	}
	return roles
}

const missingNotice = "fab: gig is not installed; every agent role falls back to Claude Code with its default model (install gig to choose agents per role)"
