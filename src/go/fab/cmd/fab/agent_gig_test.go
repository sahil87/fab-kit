package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
	"gopkg.in/yaml.v3"
)

// The tests below drive `fab agent` against a fake gig on PATH (plan Rule 2):
// fab asks `gig who <role> --json`, and every launch is composed from gig's
// answer.

// 2.31.1's -o yaml top-level key order (hexokit and the pipeline skills read it).
var yamlKeyOrder231 = []string{
	"selector", "kind", "role", "cli", "provider", "model", "effort", "command",
	"model_alias", "template", "fill_mode", "source", "preset", "dispatch", "skill_prefix",
}

func TestAgentExec_DelegatesToGigStart(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	rec := stubExecAgent(t)

	if _, _, err := runAgentCapture(t, "worker", "--model", "m1", "--", "--foo"); err != nil {
		t.Fatalf("fab agent worker: %v", err)
	}
	if !rec.called {
		t.Fatal("execAgent was not called")
	}
	if rec.path != fake.Path {
		t.Errorf("exec path = %q, want the gig binary %q", rec.path, fake.Path)
	}
	want := []string{fake.Path, "start", "worker", "--model", "m1", "--", "--foo"}
	if !reflect.DeepEqual(rec.argv, want) {
		t.Errorf("exec argv = %q, want %q", rec.argv, want)
	}
}

func TestAgentExec_BareFabAgentStartsSession(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	rec := stubExecAgent(t)
	if _, _, err := runAgentCapture(t); err != nil {
		t.Fatal(err)
	}
	if want := []string{fake.Path, "start", "session"}; !reflect.DeepEqual(rec.argv, want) {
		t.Errorf("exec argv = %q, want %q", rec.argv, want)
	}
}

func TestAgentExec_HeadlessExecsGigRun(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	rec := stubExecAgent(t)

	if _, _, err := runAgentCapture(t, "ship", "--headless"); err != nil {
		t.Fatalf("fab agent ship --headless must no longer be a usage error: %v", err)
	}
	if want := []string{fake.Path, "run", "quick"}; !reflect.DeepEqual(rec.argv, want) {
		t.Errorf("exec argv = %q, want %q", rec.argv, want)
	}
}

func TestAgentExec_ForwardsPresetCLIEffort(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	rec := stubExecAgent(t)

	if _, _, err := runAgentCapture(t, "review", "--preset", "claude-codex", "--cli", "codex", "--effort", "low"); err != nil {
		t.Fatal(err)
	}
	want := []string{fake.Path, "start", "review", "--preset", "claude-codex", "--cli", "codex", "--effort", "low"}
	if !reflect.DeepEqual(rec.argv, want) {
		t.Errorf("exec argv = %q, want %q", rec.argv, want)
	}
}

func TestAgentExec_RepoSetsCwdOfGigAndExec(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	rec := stubExecAgent(t)
	other := t.TempDir()

	if _, _, err := runAgentCapture(t, "apply", "--repo", other, "-o", "yaml"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runAgentCapture(t, "apply", "--repo", other); err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(other)
	for _, c := range fake.WhoCalls(t) {
		if got, _ := filepath.EvalSymlinks(c.Cwd); got != want {
			t.Errorf("gig who ran in %q, want --repo %q", c.Cwd, want)
		}
	}
	if got, _ := filepath.EvalSymlinks(rec.cwd); got != want {
		t.Errorf("exec cwd = %q, want --repo %q", rec.cwd, want)
	}
}

func TestAgentExec_GigMissingFallsBackToClaudeWithOneNotice(t *testing.T) {
	root := agentTestRepo(t, "project:\n  name: test\n")
	gigtest.Missing(t)
	rec := stubExecAgent(t)

	_, stderr, err := runAgentCapture(t, "worker", "--", "--resume", "two words")
	if err != nil {
		t.Fatal(err)
	}
	if rec.path != "/bin/sh" || len(rec.argv) != 3 || rec.argv[1] != "-c" {
		t.Fatalf("fallback exec = %q %q, want /bin/sh -c <line>", rec.path, rec.argv)
	}
	want := "claude --permission-mode bypassPermissions -n " + filepath.Base(root) + " '--resume' 'two words'"
	if rec.argv[2] != want {
		t.Errorf("fallback line = %q, want %q", rec.argv[2], want)
	}
	if n := strings.Count(stderr, missingNotice); n != 1 {
		t.Errorf("notice printed %d times, want once; stderr=%q", n, stderr)
	}
}

func TestAgentExec_GigMissingHeadlessUsesFallbackRun(t *testing.T) {
	agentTestRepo(t, "project:\n  name: test\n")
	gigtest.Missing(t)
	rec := stubExecAgent(t)
	if _, _, err := runAgentCapture(t, "ship", "--headless"); err != nil {
		t.Fatal(err)
	}
	if want := "claude -p --permission-mode bypassPermissions"; rec.argv[2] != want {
		t.Errorf("fallback run line = %q, want %q", rec.argv[2], want)
	}
}

func TestAgentGigMissing_OneNoticeAcrossResolutions(t *testing.T) {
	agentTestRepo(t, "project:\n  name: test\n")
	gigtest.Missing(t)
	cmd := agentCmd()
	var errb strings.Builder
	cmd.SetErr(&errb)
	cmd.SetOut(&strings.Builder{})
	for _, sel := range []string{"apply", "review"} {
		cmd.SetArgs([]string{sel, "--print"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(errb.String(), missingNotice); n != 1 {
		t.Errorf("notice printed %d times across two resolutions, want exactly once", n)
	}
}

func TestAgentStageAndAliasRoles(t *testing.T) {
	cases := []struct{ selector, role string }{
		{"intake", "session"}, {"apply", "worker"}, {"review-pr", "worker"}, {"review", "review"},
		{"hydrate", "worker"}, {"ship", "quick"},
		{"default", "session"}, {"operator", "session"}, {"doing", "worker"}, {"fast", "quick"},
		{"worker", "worker"}, {"session", "session"}, {"quick", "quick"},
		{"scribe", "scribe"}, // unknown names pass through; gig decides
	}
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.WhoAny(t, gigtest.ClaudeAnswer("scribe"))
	for _, c := range cases {
		out, _, err := runAgentCapture(t, c.selector, "-o", "yaml")
		if err != nil {
			t.Fatalf("fab agent %s -o yaml: %v", c.selector, err)
		}
		keys := yamlKeys(t, out)
		if keys["selector"] != c.selector {
			t.Errorf("selector for %s = %v", c.selector, keys["selector"])
		}
		calls := fake.WhoCalls(t)
		if got := calls[len(calls)-1].Argv[1]; got != c.role {
			t.Errorf("fab agent %s asked gig for %q, want %q", c.selector, got, c.role)
		}
	}
}

func TestAgentYAML_KeyOrderIsThe231Order(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	a := gigtest.ClaudeAnswer("session")
	fake.Who(t, "session", a)
	// dispatch: present (codex worker under native mode), preset: present.
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))

	out, _, err := runAgentCapture(t, "-o", "yaml")
	if err != nil {
		t.Fatal(err)
	}
	// session is native-capable → no dispatch key; preset present → included.
	want := without(yamlKeyOrder231, "dispatch")
	if got := yamlKeyOrder(t, out); !reflect.DeepEqual(got, want) {
		t.Errorf("session keys = %v\nwant %v", got, want)
	}

	out, _, err = runAgentCapture(t, "apply", "-o", "yaml")
	if err != nil {
		t.Fatal(err)
	}
	if got := yamlKeyOrder(t, out); !reflect.DeepEqual(got, yamlKeyOrder231) {
		t.Errorf("worker keys = %v\nwant %v", got, yamlKeyOrder231)
	}
}

func TestAgentYAML_ValuesFromGigEnvelope(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	a := gigtest.ClaudeAnswer("session")
	a.Model, a.Effort = "claude-opus-5-5", "high"
	a.Command.Start = []string{"claude", "--permission-mode", "bypassPermissions", "-n", "my proj", "--model", "claude-opus-5-5"}
	fake.Who(t, "session", a)

	out, _, err := runAgentCapture(t, "-o", "yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{}
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	checks := map[string]any{
		"selector": "session", "kind": "role", "role": "session",
		"cli": "claude", "provider": "claude",
		"model": "claude-opus-5-5", "effort": "high", "model_alias": "opus",
		"command":      "claude --permission-mode bypassPermissions -n 'my proj' --model claude-opus-5-5",
		"template":     "claude --permission-mode bypassPermissions -n {dir} --model {model} --effort {effort}",
		"fill_mode":    "template",
		"preset":       "claude",
		"skill_prefix": "/",
	}
	for k, want := range checks {
		if doc[k] != want {
			t.Errorf("%s = %#v, want %#v", k, doc[k], want)
		}
	}
	src := doc["source"].(map[string]any)
	for k, want := range map[string]string{"cli": "preset", "provider": "preset", "model": "cli", "effort": "cli"} {
		if src[k] != want {
			t.Errorf("source.%s = %v, want %v", k, src[k], want)
		}
	}
	if _, has := doc["dispatch"]; has {
		t.Error("native-capable claude with an aliasable model must carry no dispatch: key")
	}
}

func TestAgentYAML_NativeArmCarriesModelAliasAndEffort(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: native\n")
	a := gigtest.ClaudeAnswer("review")
	a.Model, a.Effort = "opus", "high"
	fake.Who(t, "review", a)

	out, _, err := runAgentCapture(t, "review", "-o", "yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := yamlKeys(t, out)
	if _, has := doc["dispatch"]; has {
		t.Error("dispatch: must be absent for the native rung")
	}
	if doc["model_alias"] != "opus" || doc["effort"] != "high" {
		t.Errorf("model_alias=%v effort=%v, want opus/high", doc["model_alias"], doc["effort"])
	}
}

func TestAgentYAML_NonNativeCLIGetsHeadlessDispatchRung(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: native\n")
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))

	out, _, err := runAgentCapture(t, "apply", "-o", "yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := yamlKeys(t, out)
	d, ok := doc["dispatch"].(map[string]any)
	if !ok {
		t.Fatalf("a can.native=false CLI must carry a dispatch: rung; doc:\n%s", out)
	}
	if d["rung"] != "headless" {
		t.Errorf("dispatch.rung = %v, want headless (no tmux)", d["rung"])
	}
	if !strings.HasPrefix(d["command"].(string), "codex exec ") {
		t.Errorf("dispatch.command = %v, want the quoted codex run argv", d["command"])
	}
	if doc["skill_prefix"] != "$" {
		t.Errorf("skill_prefix = %v, want $", doc["skill_prefix"])
	}
}

func TestAgentYAML_HeadlessFlagComposesRunLine(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	out, _, err := runAgentCapture(t, "ship", "--headless", "-o", "yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := yamlKeys(t, out)
	if !strings.HasPrefix(doc["command"].(string), "claude -p ") {
		t.Errorf("command = %v, want the run argv", doc["command"])
	}
}

func TestAgentYAML_SourceEmptyWhenNoLayerSetsField(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	a := gigtest.ClaudeAnswer("session")
	a.Sources = nil
	fake.Who(t, "session", a)
	out, _, _ := runAgentCapture(t, "-o", "yaml")
	src := yamlKeys(t, out)["source"].(map[string]any)
	for _, k := range []string{"cli", "model", "effort"} {
		if src[k] != "" {
			t.Errorf("source.%s = %v, want empty", k, src[k])
		}
	}
}

func TestAgentYAML_TemplateEmptyWhenClisShowFails(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.Raw(t, "clis.claude", `{"schema":1,"error":{"code":"operational","message":"nope"}}`, "", 1)
	out, _, err := runAgentCapture(t, "-o", "yaml")
	if err != nil {
		t.Fatalf("a failing `gig clis show` must not fail -o yaml: %v", err)
	}
	if got := yamlKeys(t, out)["template"]; got != "" {
		t.Errorf("template = %#v, want empty", got)
	}
}

func TestAgentPrint_QuotedStartLineWithEnvAndPassthrough(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	a := gigtest.ClaudeAnswer("session")
	a.Command.Start = []string{"kimi", "--name", "a b", "--note", "it's"}
	a.Env = map[string]string{"MOONSHOT_API_KEY": "$MOONSHOT_API_KEY"}
	fake.Who(t, "session", a)

	out, err := runAgentPrint(t, "--", "-p", "do $HOME; rm")
	if err != nil {
		t.Fatal(err)
	}
	want := `MOONSHOT_API_KEY="$MOONSHOT_API_KEY" kimi --name 'a b' --note 'it'\''s' '-p' 'do $HOME; rm'` + "\n"
	if out != want {
		t.Errorf("--print = %q, want %q", out, want)
	}
}

func TestAgentPrint_HeadlessPrintsRunLine(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	out, err := runAgentPrint(t, "ship", "--headless")
	if err != nil {
		t.Fatal(err)
	}
	if want := "claude -p --permission-mode bypassPermissions --model opus --effort high\n"; out != want {
		t.Errorf("--print --headless = %q, want %q", out, want)
	}
}

func TestAgentTemplate_PrintsClisShowTemplate(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))

	out, _, err := runAgentCapture(t, "apply", "-t")
	if err != nil {
		t.Fatal(err)
	}
	want := "codex --dangerously-bypass-approvals-and-sandbox -m {model} -c model_reasoning_effort={effort}\n"
	if out != want {
		t.Errorf("-t = %q, want %q", out, want)
	}
	out, _, _ = runAgentCapture(t, "apply", "-t", "--headless")
	if !strings.HasPrefix(out, "codex exec ") {
		t.Errorf("-t --headless = %q, want the run template", out)
	}
}

func TestAgentFlagGuardsStay(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	for _, args := range [][]string{
		{"-t", "--model", "m"},
		{"-t", "--effort", "low"},
		{"-o", "yaml", "--print"},
		{"-o", "yaml", "-t"},
		{"-o", "json"},
	} {
		if _, _, err := runAgentCapture(t, args...); err == nil {
			t.Errorf("fab agent %v must be a usage error", args)
		}
	}
	if _, _, err := runAgentCapture(t, "a", "b"); err == nil {
		t.Error("two selectors must be a usage error")
	}
}

func TestAgentBareCLIResolvesSession(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	if _, _, err := runAgentCapture(t, "--cli", "codex", "-o", "yaml"); err != nil {
		t.Fatal(err)
	}
	calls := fake.WhoCalls(t)
	want := []string{"who", "session", "--cli", "codex", "--json"}
	if got := calls[len(calls)-1].Argv; !reflect.DeepEqual(got, want) {
		t.Errorf("bare --cli asked gig %q, want %q", got, want)
	}
}

func TestAgentBareCLIYAMLKindIsCLI(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.WhoCLI(t, "session", "codex", gigtest.CodexAnswer("session"))
	out, _, err := runAgentCapture(t, "--cli", "codex", "-o", "yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := yamlKeys(t, out)
	if doc["kind"] != "cli" || doc["role"] != "session" || doc["cli"] != "codex" {
		t.Errorf("bare --cli doc: kind=%v role=%v cli=%v", doc["kind"], doc["role"], doc["cli"])
	}
}

func TestAgentPresetForwardedVerbatim(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	for _, preset := range []string{"claude-codex", "none"} {
		if _, _, err := runAgentCapture(t, "apply", "--preset", preset, "-o", "yaml"); err != nil {
			t.Fatalf("--preset %s: %v", preset, err)
		}
		calls := fake.WhoCalls(t)
		want := []string{"who", "worker", "--preset", preset, "--json"}
		if got := calls[len(calls)-1].Argv; !reflect.DeepEqual(got, want) {
			t.Errorf("--preset %s asked gig %q, want %q", preset, got, want)
		}
	}
}

func TestAgentPresetWithBareCLIIsNoLongerAnError(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	if _, _, err := runAgentCapture(t, "--preset", "claude-codex", "--cli", "codex", "-o", "yaml"); err != nil {
		t.Fatalf("--preset with a bare --cli must now resolve session: %v", err)
	}
	calls := fake.WhoCalls(t)
	want := []string{"who", "session", "--preset", "claude-codex", "--cli", "codex", "--json"}
	if got := calls[len(calls)-1].Argv; !reflect.DeepEqual(got, want) {
		t.Errorf("asked gig %q, want %q", got, want)
	}
}

func TestAgentExplicitEmptyModelForwarded(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	if _, err := runAgentPrint(t, "--model="); err != nil {
		t.Fatal(err)
	}
	calls := fake.WhoCalls(t)
	want := []string{"who", "session", "--model=", "--json"}
	if got := calls[len(calls)-1].Argv; !reflect.DeepEqual(got, want) {
		t.Errorf("asked gig %q, want %q", got, want)
	}
}

func TestAgentWorkersFlagIsANoOpWithANotice(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	rec := stubExecAgent(t)

	_, stderr, err := runAgentCapture(t, "apply", "--workers", "codex")
	if err != nil {
		t.Fatalf("--workers must stay accepted: %v", err)
	}
	if !strings.Contains(stderr, "--workers has no effect") || !strings.Contains(stderr, "gig preset") {
		t.Errorf("stderr = %q, want the no-op notice naming gig preset", stderr)
	}
	for _, e := range rec.env {
		if strings.HasPrefix(e, "FAB_AGENT_WORKERS=") {
			t.Errorf("--workers must not set FAB_AGENT_WORKERS, env has %q", e)
		}
	}
	for _, c := range fake.WhoCalls(t) {
		if strings.Contains(strings.Join(c.Argv, " "), "codex") {
			t.Errorf("--workers value reached gig: %q", c.Argv)
		}
	}
}

func TestAgentGigExitOneIsFabsError(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.WhoError(t, "review", 1, "operational", `unknown CLI "nope" (known: agy, claude, codex, kimi)`)
	for _, args := range [][]string{{"review", "--cli", "nope", "-o", "yaml"}, {"review", "--cli", "nope", "--print"}} {
		_, _, err := runAgentCapture(t, args...)
		if err == nil || !strings.Contains(err.Error(), `unknown CLI "nope"`) {
			t.Errorf("fab agent %v: err = %v, want gig's message", args, err)
		}
	}
}

func TestAgentWarningsPassThrough(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.WhoStderr(t, "scribe", "warning: role \"scribe\" is not registered; resolving it as a worker\n")
	fake.Who(t, "scribe", gigtest.ClaudeAnswer("scribe"))
	_, stderr, err := runAgentCapture(t, "scribe", "--print")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, `role "scribe" is not registered`) {
		t.Errorf("stderr = %q, want gig's warning", stderr)
	}
}

func TestAgentOldKeysAreIgnoredWithOneNotice(t *testing.T) {
	_, fake := agentGigRepo(t, "agent:\n  workers: codex\n  session: codex\nclis:\n  codex:\n    native: true\n")
	t.Setenv("FAB_AGENT_PRESET", "codex-review")

	cmd := agentCmd()
	var out, errb strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	for _, sel := range []string{"apply", "review"} {
		cmd.SetArgs([]string{sel, "-o", "yaml"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("old keys must not be an error: %v", err)
		}
	}
	if !strings.Contains(out.String(), "cli: claude") {
		t.Errorf("gig's answer (claude) must win over agent.workers: %q", out.String())
	}
	for _, c := range fake.WhoCalls(t) {
		if strings.Contains(strings.Join(c.Argv, " "), "--preset") {
			t.Errorf("FAB_AGENT_PRESET must not be forwarded to gig: %q", c.Argv)
		}
	}
	notice := "fab: agent.*, agent_presets and clis in "
	if n := strings.Count(errb.String(), notice); n != 1 {
		t.Errorf("legacy-key notice printed %d times, want once; stderr=%q", n, errb.String())
	}
	for _, want := range []string{"fab/project/config.yaml", "environment", "gig now chooses agents"} {
		if !strings.Contains(errb.String(), want) {
			t.Errorf("notice must name %q; stderr=%q", want, errb.String())
		}
	}
}

func TestAgentNoLegacyKeysNoNotice(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\ndispatch:\n  mode: headless\n")
	_, stderr, err := runAgentCapture(t, "apply", "--print")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stderr, "are ignored") {
		t.Errorf("no legacy keys, yet stderr = %q", stderr)
	}
}

func TestAgentRunsOutsideAFabProject(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	out, err := runAgentPrint(t, "apply")
	if err != nil {
		t.Fatalf("fab agent outside a project: %v", err)
	}
	if !strings.HasPrefix(out, "claude ") {
		t.Errorf("out = %q", out)
	}
	if len(fake.WhoCalls(t)) == 0 {
		t.Error("gig was not consulted outside a project")
	}
}

// without returns keys minus drop.
func without(keys []string, drop string) []string {
	var out []string
	for _, k := range keys {
		if k != drop {
			out = append(out, k)
		}
	}
	return out
}

func TestAgent_ClisShowOnlyWhenTheTemplateIsNeeded(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	count := func(sub string) int {
		n := 0
		for _, c := range fake.Calls(t) {
			if len(c.Argv) > 0 && c.Argv[0] == sub {
				n++
			}
		}
		return n
	}

	if _, err := runAgentPrint(t, "apply"); err != nil {
		t.Fatal(err)
	}
	if _, err := runResolveAgentCmd(t, "apply"); err != nil {
		t.Fatal(err)
	}
	if got := count("clis"); got != 0 {
		t.Errorf("--print and resolve-agent spawned %d `gig clis show` calls, want none", got)
	}
	if got := count("who"); got != 2 {
		t.Errorf("who calls = %d, want one per resolution (2)", got)
	}

	for _, args := range [][]string{{"apply", "-o", "yaml"}, {"apply", "-t"}} {
		before := count("clis")
		if _, _, err := runAgentCapture(t, args...); err != nil {
			t.Fatal(err)
		}
		if got := count("clis") - before; got != 1 {
			t.Errorf("fab agent %v spawned %d `gig clis show` calls, want 1", args, got)
		}
	}
}

func TestAgentGigMissing_SuppliedOverridesAreReportedIgnored(t *testing.T) {
	agentTestRepo(t, "project:\n  name: test\n")
	gigtest.Missing(t)
	_, stderr, err := runAgentCapture(t, "worker", "--cli", "codex", "--effort", "low", "--print")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, "ignoring --cli, --effort") {
		t.Errorf("stderr = %q, want a note that the overrides were ignored", stderr)
	}
}
