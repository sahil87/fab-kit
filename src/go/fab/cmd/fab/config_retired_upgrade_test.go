package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// retiredKeysFixture carries every retired top-level key (the whole agent: block
// with session/workers/preset/profiles, agent_presets:, clis:, and the pre-2.31
// providers:), each under its own leading comment, between keys that must
// survive byte for byte. The two commented `# clis:` lines are scaffold text,
// never live keys, and are never touched.
const retiredKeysFixture = `# project identity
project:
    name: demo
    description: A demo

# commented example — not a live key
# clis:
#   codex: {}

# Pipeline hooks
stage_hooks:
    apply:
        pre: echo hi

# Which CLI plays session and workers
agent:
    session: codex
    workers: codex
    preset: claude-codex
    profiles:
        review:
            cli: codex
# Presets I defined
agent_presets:
    mine:
        workers: codex
# CLI table
clis:
    codex:
        interactive_command: codex
providers:
    codex:
        interactive_command: codex
`

// survivingFixtureLines are the lines of retiredKeysFixture that must be
// byte-preserved by an upgrade that deletes the retired keys.
var survivingFixtureLines = []string{
	"# project identity",
	"project:",
	"    name: demo",
	"    description: A demo",
	"# commented example — not a live key",
	"# clis:",
	"#   codex: {}",
	"# Pipeline hooks",
	"stage_hooks:",
	"    apply:",
	"        pre: echo hi",
}

// retiredLeadingComments are the comment lines that belong to the deleted keys
// and go with them.
var retiredLeadingComments = []string{
	"# Which CLI plays session and workers",
	"# Presets I defined",
	"# CLI table",
}

func liveTopLevelKeys(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s does not parse after upgrade: %v\n%s", path, err, b)
	}
	return m
}

func assertRetiredKeysGone(t *testing.T, path string) {
	t.Helper()
	m := liveTopLevelKeys(t, path)
	for _, key := range []string{"agent", "agent_presets", "clis", "providers"} {
		if _, live := m[key]; live {
			t.Errorf("%s still has live retired key %q", path, key)
		}
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "parked by fab config upgrade") {
		t.Errorf("%s parked a retired key; retired keys are DELETED, not parked:\n%s", path, b)
	}
	for _, line := range retiredLeadingComments {
		if strings.Contains(string(b), line) {
			t.Errorf("%s kept %q, the leading comment of a deleted key", path, line)
		}
	}
}

func assertRemovedReports(t *testing.T, out string, want int) {
	t.Helper()
	for _, key := range []string{"agent", "agent_presets", "clis", "providers"} {
		if n := strings.Count(out, `removed retired key "`+key+`"`); n != want {
			t.Errorf("report names %q %d times, want %d\n%s", key, n, want, out)
		}
	}
}

func TestUpgradeDeletesEveryRetiredKeyWithOneReportLineEach(t *testing.T) {
	repo, _ := setupConfigRepo(t, retiredKeysFixture)
	path := filepath.Join(repo, "fab", "project", "config.yaml")

	stdout, stderr, code := runFabCLI(t, "config", "upgrade")
	if code != 0 {
		t.Fatalf("upgrade exit = %d\n%s%s", code, stdout, stderr)
	}
	assertRemovedReports(t, stdout, 1)
	assertRetiredKeysGone(t, path)

	got, _ := os.ReadFile(path)
	for _, line := range survivingFixtureLines {
		if !strings.Contains(string(got), line+"\n") {
			t.Errorf("an upgrade must byte-preserve %q:\n%s", line, got)
		}
	}
	for _, retiredValue := range []string{"claude-codex", "interactive_command"} {
		if strings.Contains(string(got), retiredValue) {
			t.Errorf("the retired values leaked into the file (%q):\n%s", retiredValue, got)
		}
	}
	if !strings.Contains(string(got), "# >>> fab reference (kit ") {
		t.Errorf("the managed fence must be (re)generated:\n%s", got)
	}
}

func TestUpgradeFenceHasNoAgentBlock(t *testing.T) {
	repo, _ := setupConfigRepo(t, retiredKeysFixture)
	runFabCLI(t, "config", "upgrade")
	got, _ := os.ReadFile(filepath.Join(repo, "fab", "project", "config.yaml"))
	fence := string(got)[strings.Index(string(got), "# >>> fab reference"):]
	for _, retired := range []string{"agent.session", "agent.workers", "agent_presets", "clis", "providers"} {
		if strings.Contains(fence, retired) {
			t.Errorf("the regenerated fence still advertises %q", retired)
		}
	}
	if !strings.Contains(fence, "dispatch.mode") {
		t.Error("the fence must keep advertising dispatch.*")
	}
}

func TestUpgradeSecondRunIsByteIdenticalAndSilent(t *testing.T) {
	repo, _ := setupConfigRepo(t, retiredKeysFixture)
	path := filepath.Join(repo, "fab", "project", "config.yaml")

	if _, _, code := runFabCLI(t, "config", "upgrade"); code != 0 {
		t.Fatal("first upgrade failed")
	}
	first, _ := os.ReadFile(path)

	stdout, _, code := runFabCLI(t, "config", "upgrade")
	if code != 0 {
		t.Fatal("second upgrade failed")
	}
	second, _ := os.ReadFile(path)
	if string(first) != string(second) {
		t.Errorf("a second upgrade changed the bytes\nfirst:\n%s\nsecond:\n%s", first, second)
	}
	if strings.Contains(stdout, "removed retired key") {
		t.Errorf("a second upgrade must report no removals:\n%s", stdout)
	}
	if !strings.Contains(stdout, "already up to date") {
		t.Errorf("a second upgrade is a no-op:\n%s", stdout)
	}
}

func TestUpgradeLeavesAFileWithNoRetiredKeysUnchanged(t *testing.T) {
	const clean = "# project identity\nproject:\n    name: demo\n\n# Pipeline hooks\nstage_hooks:\n    apply:\n        pre: echo hi\n"
	repo, _ := setupConfigRepo(t, clean)
	path := filepath.Join(repo, "fab", "project", "config.yaml")

	if _, _, code := runFabCLI(t, "config", "upgrade"); code != 0 { // writes the fence once
		t.Fatal("seeding upgrade failed")
	}
	seeded, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(seeded), clean) {
		t.Errorf("an upgrade of a clean file must keep every user line verbatim:\n%s", seeded)
	}

	stdout, _, code := runFabCLI(t, "config", "upgrade")
	if code != 0 {
		t.Fatal("second upgrade failed")
	}
	again, _ := os.ReadFile(path)
	if string(again) != string(seeded) {
		t.Errorf("a clean file changed on re-upgrade:\n%s", again)
	}
	if strings.Contains(stdout, "removed retired key") {
		t.Errorf("no retired keys, yet the report says: %s", stdout)
	}
}

func TestUpgradeCheckReportsRetiredKeysWithoutWriting(t *testing.T) {
	repo, _ := setupConfigRepo(t, retiredKeysFixture)
	path := filepath.Join(repo, "fab", "project", "config.yaml")
	stdout, _, code := runFabCLI(t, "config", "upgrade", "--check")
	if code == 0 {
		t.Error("--check must fail when retired keys are live (the file has drifted)")
	}
	assertRemovedReports(t, stdout, 1)
	if got, _ := os.ReadFile(path); string(got) != retiredKeysFixture {
		t.Errorf("--check wrote the file:\n%s", got)
	}
}

func TestUpgradeAllCleansProjectAndMachineFiles(t *testing.T) {
	repo, home := setupConfigRepo(t, retiredKeysFixture)
	projectPath := filepath.Join(repo, "fab", "project", "config.yaml")
	machinePath := filepath.Join(home, ".config", "fab-kit", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(machinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	machine := "dispatch:\n    mode: pane\nagent:\n    session: codex\nclis:\n    codex:\n        interactive_command: codex\n"
	if err := os.WriteFile(machinePath, []byte(machine), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runFabCLI(t, "config", "upgrade", "--all")
	if code != 0 {
		t.Fatalf("upgrade --all exit = %d\n%s%s", code, stdout, stderr)
	}
	assertRetiredKeysGone(t, projectPath)
	assertRetiredKeysGone(t, machinePath)
	if m := liveTopLevelKeys(t, machinePath); m["dispatch"] == nil {
		t.Errorf("the machine file lost dispatch: %v", m)
	}
	if n := strings.Count(stdout, `removed retired key "agent"`); n != 2 {
		t.Errorf("project and machine each report the agent block: got %d lines\n%s", n, stdout)
	}

	// Second run: both files byte-identical, nothing reported.
	p1, _ := os.ReadFile(projectPath)
	m1, _ := os.ReadFile(machinePath)
	stdout2, _, code := runFabCLI(t, "config", "upgrade", "--all")
	if code != 0 {
		t.Fatal("second --all failed")
	}
	p2, _ := os.ReadFile(projectPath)
	m2, _ := os.ReadFile(machinePath)
	if string(p1) != string(p2) || string(m1) != string(m2) {
		t.Error("a second `upgrade --all` changed bytes")
	}
	if strings.Contains(stdout2, "removed retired key") {
		t.Errorf("second --all reported removals:\n%s", stdout2)
	}
}
