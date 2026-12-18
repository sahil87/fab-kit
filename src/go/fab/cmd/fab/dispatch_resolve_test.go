package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
)

// runFabCLI drives the whole fab CLI in-process through run() — the same entry
// main() uses — and returns stdout, stderr and the exit code. Tests built on it
// assert on the binary's surface (output and exit status), not on constructors.
func runFabCLI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	code = run(args, &out, &errb)
	return out.String(), errb.String(), code
}

// resolveYAML runs `fab dispatch resolve <args> -o yaml` and decodes the document.
func resolveYAML(t *testing.T, args ...string) (doc string, m map[string]any) {
	t.Helper()
	stdout, stderr, code := runFabCLI(t, append([]string{"dispatch", "resolve"}, append(args, "-o", "yaml")...)...)
	if code != 0 {
		t.Fatalf("fab dispatch resolve %v -o yaml exited %d\nstderr: %s", args, code, stderr)
	}
	return stdout, yamlKeys(t, stdout)
}

// lastWhoArgv is the argv of the most recent `gig who` the fake recorded.
func lastWhoArgv(t *testing.T, fake *gigtest.Fake) []string {
	t.Helper()
	calls := fake.WhoCalls(t)
	if len(calls) == 0 {
		t.Fatal("fab never asked gig who")
	}
	return calls[len(calls)-1].Argv
}

func TestDispatchResolve_EachStageAsksGigForItsMappedRole(t *testing.T) {
	for _, c := range []struct{ stage, role string }{
		{"intake", "session"},
		{"apply", "worker"},
		{"review", "review"},
		{"hydrate", "worker"},
		{"ship", "fast"},
		{"review-pr", "worker"},
	} {
		t.Run(c.stage, func(t *testing.T) {
			_, fake := agentGigRepo(t, "project:\n  name: test\n")
			_, doc := resolveYAML(t, c.stage)
			if got := lastWhoArgv(t, fake); got[0] != "who" || got[1] != c.role {
				t.Errorf("fab asked gig %q, want who %s", got, c.role)
			}
			if doc["selector"] != c.stage || doc["kind"] != "stage" || doc["role"] != c.role {
				t.Errorf("selector/kind/role = %v/%v/%v, want %s/stage/%s", doc["selector"], doc["kind"], doc["role"], c.stage, c.role)
			}
		})
	}
}

func TestDispatchResolve_ShippedRolesPassThroughAsRoles(t *testing.T) {
	for _, role := range []string{"session", "worker", "review", "fast"} {
		t.Run(role, func(t *testing.T) {
			_, fake := agentGigRepo(t, "project:\n  name: test\n")
			_, doc := resolveYAML(t, role)
			if got := lastWhoArgv(t, fake); got[1] != role {
				t.Errorf("fab asked gig %q, want who %s", got, role)
			}
			// `review` is both a stage and a shipped role; the stage name wins, so it
			// reports kind: stage (the same gig role either way).
			wantKind := "role"
			if role == "review" {
				wantKind = "stage"
			}
			if doc["selector"] != role || doc["kind"] != wantKind || doc["role"] != role {
				t.Errorf("selector/kind/role = %v/%v/%v, want %s/%s/%s", doc["selector"], doc["kind"], doc["role"], role, wantKind, role)
			}
		})
	}
}

func TestDispatchResolve_AliasesAndUnknownSelectorsExitTwo(t *testing.T) {
	for _, selector := range []string{"doing", "default", "operator", "quick", "nonsense", "Apply"} {
		t.Run(selector, func(t *testing.T) {
			_, fake := agentGigRepo(t, "project:\n  name: test\n")
			stdout, stderr, code := runFabCLI(t, "dispatch", "resolve", selector)
			if code != 2 {
				t.Fatalf("exit = %d, want 2 (usage error)\nstdout: %s\nstderr: %s", code, stdout, stderr)
			}
			for _, valid := range []string{"intake", "apply", "review", "hydrate", "ship", "review-pr", "session", "worker", "fast"} {
				if !strings.Contains(stderr, valid) {
					t.Errorf("stderr must name the valid selector %q: %s", valid, stderr)
				}
			}
			if n := len(fake.WhoCalls(t)); n != 0 {
				t.Errorf("an invalid selector must not reach gig, got %d who calls", n)
			}
		})
	}
}

func TestDispatchResolve_SelectorIsRequiredAndSingle(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	for _, args := range [][]string{
		{"dispatch", "resolve"},
		{"dispatch", "resolve", "apply", "review"},
	} {
		if _, _, code := runFabCLI(t, args...); code != 2 {
			t.Errorf("run(%v) = %d, want 2", args, code)
		}
	}
}

func TestDispatchResolve_OutputFormatMustBeYAML(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	if _, _, code := runFabCLI(t, "dispatch", "resolve", "apply", "-o", "json"); code != 2 {
		t.Errorf("-o json exit = %d, want 2", code)
	}
}

func TestDispatchResolve_YAMLShapeAndKeyOrder(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	a := gigtest.ClaudeAnswer("worker")
	a.Model, a.Effort = "claude-sonnet-5-5", "medium"
	fake.Who(t, "worker", a)

	doc, m := resolveYAML(t, "apply")
	if got, want := yamlKeyOrder(t, doc), []string{"selector", "kind", "role", "result", "model_alias"}; !reflect.DeepEqual(got, want) {
		t.Errorf("key order = %v, want %v (dispatch is absent for the native rung)", got, want)
	}
	if _, present := m["dispatch"]; present {
		t.Error("dispatch: must be ABSENT when the native rung resolves")
	}
	if m["model_alias"] != "sonnet" {
		t.Errorf("model_alias = %v, want sonnet", m["model_alias"])
	}

	// result is gig's `result` object verbatim: the same keys and values gig emits.
	want := map[string]any{}
	raw, _ := json.Marshal(a)
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	got, _ := m["result"].(map[string]any)
	gotJSON, _ := json.Marshal(got)
	var gotNormalized map[string]any
	if err := json.Unmarshal(gotJSON, &gotNormalized); err != nil {
		t.Fatalf("result did not round-trip: %v", err)
	}
	if !reflect.DeepEqual(gotNormalized, want) {
		t.Errorf("result is not gig's answer verbatim\n got: %v\nwant: %v", gotNormalized, want)
	}
	for _, key := range []string{"role", "registered", "preset", "cli", "model", "effort", "command", "env", "can", "skill_prefix"} {
		if _, ok := got[key]; !ok {
			t.Errorf("result lacks gig's key %q", key)
		}
	}
	for _, retired := range []string{"fill_mode", "template", "source", "provider", "cli", "model", "effort"} {
		if _, ok := m[retired]; ok {
			t.Errorf("top-level key %q belongs to the retired fab agent document (gig's fields live under result)", retired)
		}
	}
}

func TestDispatchResolve_OutputIsByteStable(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	first, _ := resolveYAML(t, "review")
	second, _ := resolveYAML(t, "review")
	if first != second {
		t.Errorf("the same gig answer must render the same bytes\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

func TestDispatchResolve_NativeRungForAnAliasableClaudeModel(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: native\n")
	a := gigtest.ClaudeAnswer("worker")
	a.Model = "claude-opus-5-5"
	fake.Who(t, "worker", a)
	_, m := resolveYAML(t, "apply")
	if _, present := m["dispatch"]; present {
		t.Errorf("native rung must omit dispatch, got %v", m["dispatch"])
	}
	if m["model_alias"] != "opus" {
		t.Errorf("model_alias = %v, want opus", m["model_alias"])
	}
}

func TestDispatchResolve_ModelAliasIsEmptyForANonClaudeModel(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: headless\n")
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))
	_, m := resolveYAML(t, "apply")
	if m["model_alias"] != "" {
		t.Errorf("model_alias = %q, want empty for gpt-6-astra", m["model_alias"])
	}
}

func dispatchBlock(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	d, ok := m["dispatch"].(map[string]any)
	if !ok {
		t.Fatalf("dispatch: block missing or not a mapping: %v", m["dispatch"])
	}
	return d
}

func TestDispatchResolve_PaneRungWhenTmuxAndPreferenceAllowIt(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: pane\n")
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")

	_, m := resolveYAML(t, "apply")
	d := dispatchBlock(t, m)
	if d["rung"] != "pane" {
		t.Errorf("rung = %v, want pane", d["rung"])
	}
	want := "codex --dangerously-bypass-approvals-and-sandbox -m gpt-6-astra -c model_reasoning_effort=high"
	if d["command"] != want {
		t.Errorf("command = %q, want gig's start line %q", d["command"], want)
	}
}

func TestDispatchResolve_DescendsToHeadlessWithoutTmux(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: pane\n")
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))
	t.Setenv("TMUX", "")

	_, m := resolveYAML(t, "apply")
	d := dispatchBlock(t, m)
	if d["rung"] != "headless" {
		t.Errorf("rung = %v, want headless (no tmux, codex is not native-capable)", d["rung"])
	}
	want := "codex exec --dangerously-bypass-approvals-and-sandbox -m gpt-6-astra -c model_reasoning_effort=high"
	if d["command"] != want {
		t.Errorf("command = %q, want gig's run line %q", d["command"], want)
	}
	if reason, _ := d["reason"].(string); reason == "" {
		t.Error("a descent must carry a reason")
	}
}

func TestDispatchResolve_NativePreferenceDescendsToHeadlessForANonNativeCLI(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: native\n")
	fake.Who(t, "review", gigtest.CodexAnswer("review"))
	_, m := resolveYAML(t, "review")
	if d := dispatchBlock(t, m); d["rung"] != "headless" {
		t.Errorf("rung = %v, want headless", d["rung"])
	}
}

func TestDispatchResolve_NoReachableRungExitsOneNamingGig(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: headless\n")
	a := gigtest.CodexAnswer("worker")
	a.Command.Run, a.Can.Run = nil, false
	fake.Who(t, "worker", a)

	_, stderr, code := runFabCLI(t, "dispatch", "resolve", "apply", "-o", "yaml")
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (operational)", code)
	}
	if !strings.Contains(stderr, "gig clis show codex") {
		t.Errorf("stderr must point at `gig clis show codex`: %s", stderr)
	}
	if strings.Contains(stderr, "clis.codex") {
		t.Errorf("stderr still names a retired fab config key: %s", stderr)
	}
}

func TestDispatchResolve_OverridesAreForwardedOnlyWhenSupplied(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")

	resolveYAML(t, "apply")
	if got, want := lastWhoArgv(t, fake), []string{"who", "worker", "--json"}; !reflect.DeepEqual(got, want) {
		t.Errorf("no flags: asked gig %q, want %q", got, want)
	}

	resolveYAML(t, "apply", "--cli", "codex", "--model", "m", "--effort", "low")
	want := []string{"who", "worker", "--cli", "codex", "--model", "m", "--effort", "low", "--json"}
	if got := lastWhoArgv(t, fake); !reflect.DeepEqual(got, want) {
		t.Errorf("all flags: asked gig %q, want %q", got, want)
	}

	resolveYAML(t, "apply", "--model=")
	if got, want := lastWhoArgv(t, fake), []string{"who", "worker", "--model=", "--json"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--model= must reach gig as an explicit clear: asked %q, want %q", got, want)
	}
}

func TestDispatchResolve_NoPresetFlag(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	if _, _, code := runFabCLI(t, "dispatch", "resolve", "apply", "--preset", "codex"); code != 2 {
		t.Errorf("--preset exit = %d, want 2: the preset is gig's to choose (gig preset use)", code)
	}
}

func TestDispatchResolve_GigErrorSurfacesWithGigsMessage(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.WhoError(t, "worker", 1, "operational", "unknown CLI \"void\"")
	_, stderr, code := runFabCLI(t, "dispatch", "resolve", "apply", "-o", "yaml")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr, `unknown CLI "void"`) {
		t.Errorf("stderr must carry gig's message: %s", stderr)
	}
}

func TestDispatchResolve_GigMissingGivesTheFallbackAndOneNotice(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	gigtest.Missing(t)

	stdout, stderr, code := runFabCLI(t, "dispatch", "resolve", "apply", "-o", "yaml")
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", code, stderr)
	}
	m := yamlKeys(t, stdout)
	result, _ := m["result"].(map[string]any)
	if result["cli"] != "claude" || result["model"] != "" || result["effort"] != "" {
		t.Errorf("result = %v, want the Claude fallback with no model or effort", result)
	}
	if _, present := m["dispatch"]; present {
		t.Errorf("the fallback is native-capable with an inherited model: dispatch must be absent, got %v", m["dispatch"])
	}
	if n := strings.Count(stderr, missingNotice); n != 1 {
		t.Errorf("missing-gig notice printed %d times, want exactly 1\nstderr: %s", n, stderr)
	}
}

func TestDispatchResolve_HumanFormIsKeyValueLines(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	stdout, _, code := runFabCLI(t, "dispatch", "resolve", "apply")
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	for _, want := range []string{"selector: apply", "role: worker", "cli: claude", "model: opus", "effort: high", "model_alias: opus", "rung: native"} {
		if !strings.Contains(stdout, want+"\n") {
			t.Errorf("human form lacks line %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "command:") {
		t.Errorf("the native rung has no command line:\n%s", stdout)
	}
}

func TestDispatchResolve_HumanFormShowsCommandAndReasonForADescent(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: pane\n")
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))
	t.Setenv("TMUX", "")
	stdout, _, code := runFabCLI(t, "dispatch", "resolve", "apply")
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	for _, want := range []string{"rung: headless", "command: codex exec ", "reason: "} {
		if !strings.Contains(stdout, want) {
			t.Errorf("human form lacks %q:\n%s", want, stdout)
		}
	}
}

func TestDispatchResolve_RunsOutsideAFabProject(t *testing.T) {
	fake := gigtest.Install(t)
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))
	chdirTestEnv(t, t.TempDir(), map[string]string{"TMUX": ""}) // no fab/ anywhere up the tree

	stdout, stderr, code := runFabCLI(t, "dispatch", "resolve", "apply", "-o", "yaml")
	if code != 0 {
		t.Fatalf("outside a project: exit = %d\nstderr: %s", code, stderr)
	}
	// dispatch.mode degrades to the project-free cascade (built-in native) and codex
	// is not native-capable, so it descends to headless.
	m := yamlKeys(t, stdout)
	if d := dispatchBlock(t, m); d["rung"] != "headless" {
		t.Errorf("rung = %v, want headless from the built-in dispatch.mode", d["rung"])
	}
}

func TestDispatchResolve_HonorsTheMachineDispatchMode(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeMachineConfig(t, home, "dispatch:\n  mode: pane\n")

	_, m := resolveYAML(t, "apply")
	if d := dispatchBlock(t, m); d["rung"] != "pane" {
		t.Errorf("rung = %v, want pane from ~/.config/fab-kit/config.yaml dispatch.mode", d["rung"])
	}
}

func TestDispatchResolve_DescendsWithoutCapableRK(t *testing.T) {
	_, fake := agentGigRepo(t, "dispatch:\n  mode: pane\n")
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")
	stubDispatchRKCapability(t, pane.RKNotFound)

	fake.Who(t, "worker", gigtest.ClaudeAnswer("worker"))
	_, native := resolveYAML(t, "apply")
	if _, present := native["dispatch"]; present {
		t.Errorf("expected native dispatch with hexokit missing: %v", native["dispatch"])
	}
	fake.Who(t, "worker", gigtest.CodexAnswer("worker"))
	_, headless := resolveYAML(t, "apply")
	landing := dispatchBlock(t, headless)
	if landing["rung"] != "headless" || landing["reason"] != "pane unavailable: hexokit not found; native unavailable" {
		t.Errorf("dispatch = %v, want headless with the missing hexokit reason", landing)
	}
}

func TestDispatchResolve_AcceptsBooleanToggleEnv(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	t.Setenv("TMUX", "")

	a := gigtest.CodexAnswer("session")
	a.CLI = "pi"
	a.Preset = "pi-gemini"
	a.Model = "google-vertex/gemini-4-neon"
	a.Command.Start = []string{"pi", "--model", "google-vertex/gemini-4-neon", "--thinking", "high"}
	a.Command.Run = []string{"pi", "-p", "--model", "google-vertex/gemini-4-neon", "--thinking", "high"}
	a.Env = map[string]string{"PI_CLIPBOARD_OSC52": "1", "API_TOKEN": "$SRC_TOKEN"}
	fake.Who(t, "session", a)

	_, doc := resolveYAML(t, "session")
	res, ok := doc["result"].(map[string]any)
	if !ok {
		t.Fatalf("result = %T, want map", doc["result"])
	}
	envMap, ok := res["env"].(map[string]any)
	if !ok {
		t.Fatalf("result.env = %T, want map", res["env"])
	}
	if envMap["PI_CLIPBOARD_OSC52"] != "1" || envMap["API_TOKEN"] != "$SRC_TOKEN" {
		t.Errorf("result.env = %#v, want string values 1 and $SRC_TOKEN", envMap)
	}
	d := dispatchBlock(t, doc)
	wantCmd := `API_TOKEN="$SRC_TOKEN" PI_CLIPBOARD_OSC52='1' pi -p --model google-vertex/gemini-4-neon --thinking high`
	if d["command"] != wantCmd {
		t.Errorf("dispatch.command = %q, want %q", d["command"], wantCmd)
	}
}

func TestDispatchResolve_RejectsArbitraryLiteralEnv(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	a := gigtest.CodexAnswer("session")
	a.Env = map[string]string{"API_KEY": "sk-live-secret"}
	fake.Who(t, "session", a)

	_, stderr, code := runFabCLI(t, "dispatch", "resolve", "session", "-o", "yaml")
	if code != 1 {
		t.Fatalf("exit = %d, want 1\nstderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "API_KEY") || !strings.Contains(stderr, "boolean toggle") {
		t.Errorf("stderr = %q, want key name and boolean toggle contract", stderr)
	}
	if strings.Contains(stderr, "sk-live-secret") {
		t.Errorf("stderr = %q must not echo rejected secret literal", stderr)
	}
}
