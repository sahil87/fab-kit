package gig_test

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

func newClient() (gig.Client, *bytes.Buffer) {
	var stderr bytes.Buffer
	return gig.Client{Stderr: &stderr}, &stderr
}

func TestWho_ParsesEnvelope(t *testing.T) {
	fake := gigtest.Install(t)
	fake.Who(t, "review", gigtest.CodexAnswer("review"))
	client, _ := newClient()

	a, err := client.Who(t.TempDir(), "review", gig.Overrides{})
	if err != nil {
		t.Fatalf("Who: %v", err)
	}
	if a.Role != "review" || a.CLI != "codex" || a.Model != "gpt-6-astra" || a.Effort != "high" || a.Preset != "claude-codex" {
		t.Errorf("answer identity = %+v", a)
	}
	if got := a.Command.Start[0]; got != "codex" {
		t.Errorf("start[0] = %q", got)
	}
	if a.Command.Prompt != "stdin" || !a.Can.Run || a.Can.Native || a.SkillPrefix != "$" {
		t.Errorf("answer capabilities = %+v", a)
	}
	if len(a.Sources) != 3 || a.Sources[1].Layer != "preset" {
		t.Errorf("sources = %+v", a.Sources)
	}
}

func TestWho_ArgvAndCwd(t *testing.T) {
	fake := gigtest.Install(t)
	fake.WhoAny(t, gigtest.ClaudeAnswer("worker"))
	client, _ := newClient()
	dir := t.TempDir()

	if _, err := client.Who(dir, "worker", gig.Overrides{}); err != nil {
		t.Fatal(err)
	}
	calls := fake.WhoCalls(t)
	if len(calls) != 1 {
		t.Fatalf("who calls = %d, want 1", len(calls))
	}
	if want := []string{"who", "worker", "--json"}; !reflect.DeepEqual(calls[0].Argv, want) {
		t.Errorf("argv = %q, want %q (no override flag unless supplied)", calls[0].Argv, want)
	}
	if got, _ := filepath.EvalSymlinks(calls[0].Cwd); got != mustEval(t, dir) {
		t.Errorf("cwd = %q, want %q", calls[0].Cwd, dir)
	}
}

func TestWho_ForwardsOnlySuppliedOverrides(t *testing.T) {
	fake := gigtest.Install(t)
	fake.WhoAny(t, gigtest.ClaudeAnswer("worker"))
	client, _ := newClient()

	cases := []struct {
		name string
		ov   gig.Overrides
		want []string
	}{
		{"preset+cli+model+effort", gig.Overrides{Preset: "p", PresetSet: true, CLI: "codex", CLISet: true, Model: "m1", ModelSet: true, Effort: "low", EffortSet: true},
			[]string{"who", "worker", "--preset", "p", "--cli", "codex", "--model", "m1", "--effort", "low", "--json"}},
		{"explicit empty model", gig.Overrides{Model: "", ModelSet: true},
			[]string{"who", "worker", "--model=", "--json"}},
		{"unsupplied empty is not forwarded", gig.Overrides{Model: "stale"},
			[]string{"who", "worker", "--json"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := len(fake.WhoCalls(t))
			if _, err := client.Who(t.TempDir(), "worker", c.ov); err != nil {
				t.Fatal(err)
			}
			calls := fake.WhoCalls(t)
			if got := calls[before].Argv; !reflect.DeepEqual(got, c.want) {
				t.Errorf("argv = %q, want %q", got, c.want)
			}
		})
	}
}

func TestWho_ExitErrorCarriesGigMessage(t *testing.T) {
	fake := gigtest.Install(t)
	fake.WhoError(t, "session", 1, "operational", `unknown CLI "nope" (known: agy, claude, codex, kimi)`)
	client, _ := newClient()

	_, err := client.Who(t.TempDir(), "session", gig.Overrides{CLI: "nope", CLISet: true})
	if err == nil || !strings.Contains(err.Error(), `unknown CLI "nope" (known: agy, claude, codex, kimi)`) {
		t.Fatalf("err = %v, want gig's message", err)
	}
}

func TestWho_ExitErrorFallsBackToStderr(t *testing.T) {
	fake := gigtest.Install(t)
	fake.Raw(t, "who.session", "not json at all", "gig: boom\n", 1)
	client, _ := newClient()

	_, err := client.Who(t.TempDir(), "session", gig.Overrides{})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want stderr text", err)
	}
}

func TestWho_RejectsOtherSchemas(t *testing.T) {
	fake := gigtest.Install(t)
	fake.Raw(t, "who.session", `{"schema":2,"result":{}}`, "", 0)
	client, _ := newClient()

	_, err := client.Who(t.TempDir(), "session", gig.Overrides{})
	if err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("err = %v, want an error naming the schema/version problem", err)
	}
}

func TestWho_UnparseableStdoutIsAVersionError(t *testing.T) {
	fake := gigtest.Install(t)
	fake.Raw(t, "who.session", "claude 5.5\n", "", 0)
	client, _ := newClient()

	_, err := client.Who(t.TempDir(), "session", gig.Overrides{})
	if err == nil || !strings.Contains(err.Error(), "gig") {
		t.Fatalf("err = %v, want an error naming gig", err)
	}
}

func TestWho_PassesWarningsThrough(t *testing.T) {
	fake := gigtest.Install(t)
	a := gigtest.ClaudeAnswer("x")
	a.Warnings = []string{`role "x" is not registered; resolving it as a worker`}
	fake.Who(t, "x", a)
	client, stderr := newClient()

	if _, err := client.Who(t.TempDir(), "x", gig.Overrides{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), `role "x" is not registered; resolving it as a worker`) {
		t.Errorf("stderr = %q, want the envelope warning", stderr.String())
	}
}

func TestWho_GigStderrWarningIsNotDuplicated(t *testing.T) {
	fake := gigtest.Install(t)
	a := gigtest.ClaudeAnswer("x")
	a.Warnings = []string{`role "x" is not registered; resolving it as a worker`}
	fake.Who(t, "x", a)
	fake.WhoStderr(t, "x", "warning: role \"x\" is not registered; resolving it as a worker\n")
	client, stderr := newClient()

	if _, err := client.Who(t.TempDir(), "x", gig.Overrides{}); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(stderr.String(), "is not registered"); n != 1 {
		t.Errorf("warning printed %d times, want once; stderr=%q", n, stderr.String())
	}
}

func TestMissing_FallbackAnswerAndOneNotice(t *testing.T) {
	gigtest.Missing(t)
	client, stderr := newClient()
	dir := filepath.Join(t.TempDir(), "myproj")

	for _, role := range []string{"session", "worker"} {
		a, err := client.Who(dir, role, gig.Overrides{})
		if err != nil {
			t.Fatalf("Who(%s): %v", role, err)
		}
		if a.CLI != "claude" || a.Model != "" || a.Effort != "" || a.Preset != "" || a.SkillPrefix != "/" {
			t.Errorf("fallback identity = %+v", a)
		}
		wantStart := []string{"claude", "--permission-mode", "bypassPermissions", "-n", "myproj"}
		if !reflect.DeepEqual(a.Command.Start, wantStart) {
			t.Errorf("fallback start = %q, want %q", a.Command.Start, wantStart)
		}
		wantRun := []string{"claude", "-p", "--permission-mode", "bypassPermissions"}
		if !reflect.DeepEqual(a.Command.Run, wantRun) || a.Command.Prompt != "stdin" {
			t.Errorf("fallback run = %q prompt=%q", a.Command.Run, a.Command.Prompt)
		}
		if !a.Can.Run || !a.Can.Native || a.Can.Resume {
			t.Errorf("fallback can = %+v", a.Can)
		}
	}
	const notice = "fab: gig is not installed; every agent role falls back to Claude Code with its default model (install gig to choose agents per role)"
	if n := strings.Count(stderr.String(), notice); n != 1 {
		t.Errorf("notice printed %d times, want exactly once; stderr=%q", n, stderr.String())
	}
}

func TestMissing_NoticeIsPerProcessNotPerClient(t *testing.T) {
	gigtest.Missing(t)
	c1, e1 := newClient()
	c2, e2 := newClient()
	_, _ = c1.Who(t.TempDir(), "session", gig.Overrides{})
	_, _ = c2.Who(t.TempDir(), "worker", gig.Overrides{})
	if e1.Len() == 0 || e2.Len() != 0 {
		t.Errorf("notice must print once per process: first=%q second=%q", e1.String(), e2.String())
	}
}

func TestInstalled(t *testing.T) {
	gigtest.Missing(t)
	if _, ok := gig.Installed(); ok {
		t.Fatal("Installed() = true with gig absent from PATH")
	}
	fake := gigtest.Install(t)
	if path, ok := gig.Installed(); !ok || path != fake.Path {
		t.Errorf("Installed() = %q, %v; want %q, true", path, ok, fake.Path)
	}
}

func TestCommandComposition(t *testing.T) {
	a := gig.Answer{
		Command: gig.Command{
			Start:  []string{"tool", "--name", "has space", "$HOME", "it's"},
			Run:    []string{"tool", "run"},
			Prompt: "stdin",
		},
		Env: map[string]string{"B_KEY": "$B", "A_KEY": "$A"},
	}
	if got, want := gig.StartLine(a, []string{"-p", "two words"}),
		`A_KEY="$A" B_KEY="$B" tool --name 'has space' '$HOME' 'it'\''s' '-p' 'two words'`; got != want {
		t.Errorf("StartLine = %q, want %q", got, want)
	}

	cases := []struct {
		prompt, want string
	}{
		{"stdin", `tool run`},
		{"argument", `tool run "$(cat)"`},
		{"flag:-p", `tool run -p "$(cat)"`},
		{"flag:--prompt", `tool run --prompt "$(cat)"`},
		{"", `tool run`},
	}
	for _, c := range cases {
		b := a
		b.Env = nil
		b.Command.Prompt = c.prompt
		if got := gig.RunLine(b, nil); got != c.want {
			t.Errorf("RunLine(prompt=%q) = %q, want %q", c.prompt, got, c.want)
		}
	}
}

func TestCommandComposition_EmptyStartIsEmptyLine(t *testing.T) {
	if got := gig.StartLine(gig.Answer{}, nil); got != "" {
		t.Errorf("StartLine(no start) = %q, want empty", got)
	}
	if got := gig.RunLine(gig.Answer{}, nil); got != "" {
		t.Errorf("RunLine(no run) = %q, want empty", got)
	}
}

func TestNoteLegacyConfig(t *testing.T) {
	gigtest.Missing(t) // fresh HOME + reset notices
	home := os.Getenv("HOME")
	project := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(project, []byte("project:\n  name: x\nagent:\n  workers: codex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".fab-kit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".fab-kit", "config.yaml"), []byte("clis:\n  x:\n    native: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAB_AGENT_PRESET", "codex-review")

	var stderr bytes.Buffer
	gig.NoteLegacyConfig(&stderr, project)
	gig.NoteLegacyConfig(&stderr, project)

	out := stderr.String()
	if n := strings.Count(out, "are ignored"); n != 1 {
		t.Fatalf("notice printed %d times, want once: %q", n, out)
	}
	for _, want := range []string{"fab: agent.*, agent_presets and clis in ", project, "~/.fab-kit/config.yaml", "environment", "gig now chooses agents", "`gig preset`", "`fab config upgrade --all`"} {
		if !strings.Contains(out, want) {
			t.Errorf("notice %q is missing %q", out, want)
		}
	}
}

// The machine-file probe follows the loader's path resolution: the new
// ~/.config/fab-kit/config.yaml is named when it holds a retired key, and with both
// files present only the new one (the one the loader reads) is inspected.
func TestNoteLegacyConfig_ProbesTheMachineFileTheLoaderReads(t *testing.T) {
	cases := []struct {
		name     string
		newBody  string
		oldBody  string
		want     string
		wantNone bool
	}{
		{"new file with a retired key", "agent:\n  workers: codex\n", "", "~/.config/fab-kit/config.yaml", false},
		{"providers is retired too", "providers:\n  x: {}\n", "", "~/.config/fab-kit/config.yaml", false},
		{"both present: the ignored old file is not inspected", "dispatch:\n  mode: pane\n", "agent:\n  workers: codex\n", "", true},
		{"dispatch-only machine config is silent", "dispatch:\n  mode: pane\n", "", "", true},
		{"empty retired block does not count", "agent: {}\nclis: null\n", "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gigtest.Missing(t) // fresh temp HOME + reset notices
			home := os.Getenv("HOME")
			write := func(path, body string) {
				if body == "" {
					return
				}
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write(filepath.Join(home, ".config", "fab-kit", "config.yaml"), tc.newBody)
			write(filepath.Join(home, ".fab-kit", "config.yaml"), tc.oldBody)

			var stderr bytes.Buffer
			gig.NoteLegacyConfig(&stderr, "")
			if tc.wantNone {
				if stderr.Len() != 0 {
					t.Errorf("expected no notice, got %q", stderr.String())
				}
				return
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Errorf("notice %q must name %q", stderr.String(), tc.want)
			}
		})
	}
}

func TestHasRetiredKey(t *testing.T) {
	for _, key := range config.RetiredConfigKeys {
		if !gig.HasRetiredKey(map[string]any{key: map[string]any{"x": 1}}) {
			t.Errorf("a live %q block must count as retired", key)
		}
	}
	for name, layer := range map[string]map[string]any{
		"nil":        nil,
		"dispatch":   {"dispatch": map[string]any{"mode": "pane"}},
		"empty map":  {"agent": map[string]any{}},
		"null value": {"clis": nil},
	} {
		if gig.HasRetiredKey(layer) {
			t.Errorf("%s must not count as a retired key", name)
		}
	}
	want := map[string]bool{"agent": true, "agent_presets": true, "clis": true, "providers": true}
	if len(config.RetiredConfigKeys) != len(want) {
		t.Errorf("RetiredConfigKeys = %v, want exactly %v", config.RetiredConfigKeys, want)
	}
	for _, key := range config.RetiredConfigKeys {
		if !want[key] {
			t.Errorf("unexpected retired key %q", key)
		}
	}
}

func TestNoteLegacyConfig_SilentWhenAbsent(t *testing.T) {
	gigtest.Missing(t)
	project := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(project, []byte("project:\n  name: x\ndispatch:\n  mode: headless\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// FAB_AGENTS is the unrelated `fab sync` target override, not a retired agent key.
	t.Setenv("FAB_AGENTS", "claude")
	var stderr bytes.Buffer
	gig.NoteLegacyConfig(&stderr, project)
	gig.NoteLegacyConfig(&stderr, "")
	if stderr.Len() != 0 {
		t.Errorf("no legacy keys, yet stderr = %q", stderr.String())
	}
}

func mustEval(t *testing.T, p string) string {
	t.Helper()
	got, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestWho_AcceptsBooleanToggleEnv(t *testing.T) {
	fake := gigtest.Install(t)
	a := gigtest.CodexAnswer("session")
	a.CLI = "pi"
	a.Env = map[string]string{
		"PI_CLIPBOARD_OSC52": "1",
		"OTHER_OFF":          "0",
		"FLAG_ON":            "true",
		"FLAG_OFF":           "false",
		"API_KEY":            "$MY_API_KEY",
	}
	fake.Who(t, "session", a)
	client, _ := newClient()

	got, err := client.Who(t.TempDir(), "session", gig.Overrides{})
	if err != nil {
		t.Fatalf("Who refused valid toggle env: %v", err)
	}
	if !reflect.DeepEqual(got.Env, a.Env) {
		t.Errorf("got.Env = %v, want %v", got.Env, a.Env)
	}
}

func TestWho_RefusesEnvThatIsNotAReference(t *testing.T) {
	cases := []struct {
		name, key, val string
	}{
		{"command substitution", "TOKEN", "$(touch pwned)"},
		{"arbitrary secret literal", "API_KEY", "sk-live-super-secret-value"},
		{"uppercase boolean", "FLAG", "TRUE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := gigtest.Install(t)
			a := gigtest.ClaudeAnswer("session")
			a.Env = map[string]string{tc.key: tc.val}
			fake.Who(t, "session", a)
			client, _ := newClient()

			_, err := client.Who(t.TempDir(), "session", gig.Overrides{})
			if err == nil {
				t.Fatalf("Who accepted invalid env %s=%q", tc.key, tc.val)
			}
			msg := err.Error()
			for _, want := range []string{tc.key, "$NAME reference", "boolean toggle"} {
				if !strings.Contains(msg, want) {
					t.Errorf("err = %q, want %q", msg, want)
				}
			}
			if strings.Contains(msg, tc.val) {
				t.Errorf("err = %q must not echo rejected value %q", msg, tc.val)
			}
		})
	}
}

func TestValidateEnv(t *testing.T) {
	valid := map[string]string{
		"A_1":                "$B_2",
		"_x":                 "$_y",
		"ZERO":               "0",
		"PI_CLIPBOARD_OSC52": "1",
		"ON":                 "true",
		"OFF":                "false",
	}
	if err := gig.ValidateEnv(valid); err != nil {
		t.Errorf("valid env refused: %v", err)
	}
	for _, env := range []map[string]string{
		{"A": "literal"},
		{"A": "sk-secret-123"},
		{"A": ""},
		{"A": "2"},
		{"A": "-1"},
		{"A": "yes"},
		{"A": "no"},
		{"A": "TRUE"},
		{"A": "True"},
		{"A": "FALSE"},
		{"A": "False"},
		{"A": "$"},
		{"A": "$1X"},
		{"A": "${B}"},
		{"A": "$B; rm"},
		{"A B": "$C"},
		{"1A": "$C"},
	} {
		if err := gig.ValidateEnv(env); err == nil {
			t.Errorf("ValidateEnv(%v) accepted an invalid env", env)
		}
	}
}

func TestEnvPrefix_RendersReferencesAndToggles(t *testing.T) {
	got := gig.EnvPrefix(map[string]string{
		"API_KEY":            "$SRC_KEY",
		"PI_CLIPBOARD_OSC52": "1",
		"FLAG_OFF":           "0",
		"DEBUG":              "true",
		"QUIET":              "false",
	})
	want := `API_KEY="$SRC_KEY" DEBUG='true' FLAG_OFF='0' PI_CLIPBOARD_OSC52='1' QUIET='false' `
	if got != want {
		t.Errorf("EnvPrefix = %q, want %q", got, want)
	}

	a := gig.Answer{
		Command: gig.Command{
			Start:  []string{"pi", "--model", "google-vertex/gemini-4-neon"},
			Run:    []string{"pi", "-p", "--model", "google-vertex/gemini-4-neon"},
			Prompt: "stdin",
		},
		Env: map[string]string{"PI_CLIPBOARD_OSC52": "1", "TOKEN": "$SRC"},
	}
	if got, want := gig.StartLine(a, nil), `PI_CLIPBOARD_OSC52='1' TOKEN="$SRC" pi --model google-vertex/gemini-4-neon`; got != want {
		t.Errorf("StartLine = %q, want %q", got, want)
	}
	if got, want := gig.RunLine(a, nil), `PI_CLIPBOARD_OSC52='1' TOKEN="$SRC" pi -p --model google-vertex/gemini-4-neon`; got != want {
		t.Errorf("RunLine = %q, want %q", got, want)
	}
}

func TestEnvPrefix_NeverExpandsANonReference(t *testing.T) {
	got := gig.EnvPrefix(map[string]string{"GOOD": "$REF", "BAD": "$(id)"})
	if want := `BAD='$(id)' GOOD="$REF" `; got != want {
		t.Errorf("EnvPrefix = %q, want %q", got, want)
	}
}

func TestMissing_SuppliedOverridesAreReportedAsIgnoredOnce(t *testing.T) {
	gigtest.Missing(t)
	client, stderr := newClient()
	ov := gig.Overrides{CLI: "codex", CLISet: true, Model: "m", ModelSet: true}
	_, _ = client.Who(t.TempDir(), "worker", ov)
	_, _ = client.Who(t.TempDir(), "worker", ov)
	out := stderr.String()
	if n := strings.Count(out, "ignoring --cli, --model"); n != 1 {
		t.Errorf("ignored-overrides note printed %d times, want once; stderr=%q", n, out)
	}
	if strings.Contains(out, "--effort") || strings.Contains(out, "--preset") {
		t.Errorf("note names flags that were not supplied: %q", out)
	}

	gigtest.Missing(t) // resets notices
	client, stderr = newClient()
	_, _ = client.Who(t.TempDir(), "worker", gig.Overrides{})
	if strings.Contains(stderr.String(), "ignoring") {
		t.Errorf("no overrides supplied, yet stderr = %q", stderr.String())
	}
}
