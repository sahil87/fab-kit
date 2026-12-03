package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
	"gopkg.in/yaml.v3"
)

// agentGigRepo creates a temp fab repo with the given project config body,
// chdirs into it (TMUX cleared, cwd restored on cleanup) and installs a fake gig
// that answers the four gig roles fab uses with Claude Code. Individual tests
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
