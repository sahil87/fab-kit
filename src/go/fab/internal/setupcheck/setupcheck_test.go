package setupcheck

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// stubLookPath returns a LookPathFunc resolving exactly the given executables.
func stubLookPath(found ...string) LookPathFunc {
	set := make(map[string]bool, len(found))
	for _, name := range found {
		set[name] = true
	}
	return func(name string) (string, error) {
		if set[name] {
			return "/usr/local/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
}

func TestLeadingExecutable(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"claude --dangerously-skip-permissions -n \"$(basename \"$(pwd)\")\" --model {model}", "claude"},
		{"codex exec --dangerously-bypass-approvals-and-sandbox -m {model}", "codex"},
		// The nested-shell stdin idioms must resolve the CLI's binary, not sh.
		{`sh -c 'agy --dangerously-skip-permissions --print-timeout 120m --model {model} -p "$(cat)"'`, "agy"},
		{`sh -c 'kimi -m {model} -p "$(cat)"'`, "kimi"},
		{`bash -c "mytool --flag"`, "mytool"},
		{"env FOO=bar mytool run", "mytool"},
	}
	for _, c := range cases {
		if got := LeadingExecutable(c.in); got != c.want {
			t.Errorf("LeadingExecutable(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// gigRolesOn installs a fake gig answering the four shipped roles: worker on
// workerCLI, everything else on Claude. Returns the fake.
func gigRolesOn(t *testing.T, workerCLI string) *gigtest.Fake {
	t.Helper()
	fake := gigtest.Install(t)
	for _, role := range []string{"session", "review", "quick"} {
		fake.Who(t, role, gigtest.ClaudeAnswer(role))
	}
	worker := gigtest.ClaudeAnswer("worker")
	if workerCLI != "claude" {
		worker.CLI = workerCLI
		worker.Command.Start = []string{workerCLI, "--auto"}
		worker.Command.Run = []string{workerCLI, "run"}
	}
	fake.Who(t, "worker", worker)
	return fake
}

func TestProbeCLIs_MissingConfiguredCLIFails(t *testing.T) {
	gigRolesOn(t, "agy") // session stays Claude; the worker role plays on agy
	cfg := &config.Config{}
	probes, findings := ProbeCLIs(cfg, stubLookPath("claude", "kimi"))

	var agy CLIProbe
	seen := make(map[string]bool)
	for _, p := range probes {
		seen[p.Name] = true
		if p.Name == "agy" {
			agy = p
		}
	}
	for _, name := range []string{"claude", "codex", "agy", "kimi"} {
		if !seen[name] {
			t.Errorf("roster missing built-in CLI %q", name)
		}
	}
	if !agy.Configured {
		t.Error("agy probe should be Configured (gig resolves the worker role to it)")
	}
	if len(agy.Missing) != 1 || agy.Missing[0] != "agy" {
		t.Errorf("agy Missing = %v, want [agy] — the nested sh -c wrapper must resolve to agy", agy.Missing)
	}

	var failFound, infoFound bool
	for _, f := range findings {
		if f.Check != "clis" {
			continue
		}
		if f.Subject == "agy" && f.Severity == Fail && strings.Contains(f.Detail, "gig role(s): worker") {
			failFound = true
		}
		// codex is neither configured nor on PATH → informational only.
		if f.Subject == "codex" && f.Severity == Info {
			infoFound = true
		}
		// claude is configured (session knob) and present → OK finding.
		if f.Subject == "codex" && f.Severity == Fail {
			t.Error("unconfigured CLI absence must not be failure-severity")
		}
	}
	if !failFound {
		t.Error("expected a Fail finding for configured-but-missing agy")
	}
	if !infoFound {
		t.Error("expected an Info finding for unconfigured-and-missing codex")
	}
}

func TestProbeCLIs_GigOnlyCLIEntersRosterAndIsFlaggedWhenMissing(t *testing.T) {
	fake := gigRolesOn(t, "claude")
	worker := gigtest.ClaudeAnswer("worker")
	worker.CLI = "foo" // defined only in ~/.config/gig/clis/foo.yaml
	worker.Command.Start = []string{"foo-agent", "--auto"}
	worker.Command.Run = []string{"foo-agent", "run"}
	worker.Can.Native = false
	fake.Who(t, "worker", worker)

	probes, findings := ProbeCLIs(&config.Config{}, stubLookPath("claude"))
	var foo *CLIProbe
	for i := range probes {
		if probes[i].Name == "foo" {
			foo = &probes[i]
		}
	}
	if foo == nil {
		t.Fatalf("gig-resolved CLI missing from the roster: %+v", probes)
	}
	if !foo.Configured || !foo.Interactive || !foo.Headless || foo.Native {
		t.Errorf("foo probe = %+v, want configured with start+run, non-native", *foo)
	}
	if len(foo.Missing) != 1 || foo.Missing[0] != "foo-agent" {
		t.Errorf("foo Missing = %v, want [foo-agent]", foo.Missing)
	}
	var failed bool
	for _, f := range findings {
		if f.Subject == "foo" && f.Severity == Fail && strings.Contains(f.Detail, "gig role(s): worker") {
			failed = true
		}
	}
	if !failed {
		t.Errorf("expected a Fail finding for the missing gig-only CLI, got %+v", findings)
	}
}

func TestProbeCLIs_UserDefinedCLIInRoster(t *testing.T) {
	cfg := &config.Config{
		CLIs: map[string]config.CLIConfig{
			"mytool": {HeadlessCommand: "mytool run --batch"},
		},
	}
	probes, _ := ProbeCLIs(cfg, stubLookPath("claude", "mytool"))
	var found bool
	for _, p := range probes {
		if p.Name == "mytool" {
			found = true
			if !p.Headless || p.Interactive || p.Native {
				t.Errorf("mytool capabilities = interactive:%v headless:%v native:%v, want headless only",
					p.Interactive, p.Headless, p.Native)
			}
			if !p.Found() {
				t.Errorf("mytool should be found, Missing = %v", p.Missing)
			}
		}
	}
	if !found {
		t.Error("user-defined CLI missing from the roster")
	}
}

func TestProbeCLIs_ConfiguredNativeOnlyCLIOKDetail(t *testing.T) {
	// A configured CLI with no commands (native-only) has no executables
	// to resolve; its OK finding must say so rather than render an empty list
	// ("…:  on PATH").
	fake := gigRolesOn(t, "mytool")
	nativeOnly := gigtest.ClaudeAnswer("worker")
	nativeOnly.CLI = "mytool"
	nativeOnly.Command = gig.Command{}
	fake.Who(t, "worker", nativeOnly)
	cfg := &config.Config{
		CLIs: map[string]config.CLIConfig{
			"mytool": {Native: true},
		},
	}
	_, findings := ProbeCLIs(cfg, stubLookPath("claude"))
	var ok *Finding
	for i, f := range findings {
		if f.Subject == "mytool" && f.Check == "clis" {
			ok = &findings[i]
		}
	}
	if ok == nil || ok.Severity != OK {
		t.Fatalf("configured native-only CLI should earn an OK finding, got %+v", findings)
	}
	if !strings.Contains(ok.Detail, "no commands declared") || strings.Contains(ok.Detail, ":  on PATH") {
		t.Errorf("no-commands OK detail must not render an empty executable list, got %q", ok.Detail)
	}
}

func TestProbeEnvironment(t *testing.T) {
	findings := ProbeEnvironment(stubLookPath("gh"), "")

	bySubject := make(map[string]Finding)
	for _, f := range findings {
		bySubject[f.Subject] = f
	}
	if f := bySubject["tmux"]; f.Severity != Info || !strings.Contains(f.Detail, "no tmux") {
		t.Errorf("tmux finding = %+v, want Info naming the absent classification", f)
	}
	if f := bySubject["gh"]; f.Severity != OK {
		t.Errorf("gh finding = %+v, want OK (stubbed present)", f)
	}
	if f := bySubject["yq"]; f.Severity != Warn {
		t.Errorf("yq finding = %+v, want Warn", f)
	}
	if f := bySubject["rk"]; f.Severity != Info {
		t.Errorf("rk finding = %+v, want Info (fail-silent optional tooling)", f)
	}

	live := ProbeEnvironment(stubLookPath("gh", "yq", "rk"), "/tmp/tmux-1000/default,1,0")
	for _, f := range live {
		if f.Severity != OK {
			t.Errorf("with everything present and $TMUX set, want all OK; got %+v", f)
		}
	}
}

func TestProbeVersions(t *testing.T) {
	kitDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(kitDir, "VERSION"), []byte("2.19.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("aligned triplet is quiet", func(t *testing.T) {
		for _, f := range ProbeVersions("2.19.4", kitDir, "2.19.4") {
			if f.Severity > OK {
				t.Errorf("aligned triplet produced %+v, want OK-only", f)
			}
		}
	})

	t.Run("kit skew warns", func(t *testing.T) {
		staleKit := t.TempDir()
		if err := os.WriteFile(filepath.Join(staleKit, "VERSION"), []byte("2.18.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var warned bool
		for _, f := range ProbeVersions("2.19.4", staleKit, "") {
			if f.Severity == Warn && strings.Contains(f.Detail, "kit cache") {
				warned = true
			}
		}
		if !warned {
			t.Error("binary/kit mismatch should warn")
		}
	})

	t.Run("pin mismatch warns", func(t *testing.T) {
		var warned bool
		for _, f := range ProbeVersions("2.19.4", kitDir, "2.18.0") {
			if f.Severity == Warn && strings.Contains(f.Detail, "project pin") {
				warned = true
			}
		}
		if !warned {
			t.Error("binary/pin mismatch should warn")
		}
	})

	t.Run("dev binary never compares", func(t *testing.T) {
		for _, f := range ProbeVersions("dev", kitDir, "9.9.9") {
			if f.Severity == Warn {
				t.Errorf("dev build must not be compared, got %+v", f)
			}
		}
	})

	t.Run("unresolvable kit dir degrades to info", func(t *testing.T) {
		var info bool
		for _, f := range ProbeVersions("2.19.4", "", "2.19.4") {
			if f.Severity > Warn {
				t.Errorf("missing kit dir must not fail, got %+v", f)
			}
			if f.Severity == Info && f.Subject == "kit cache" {
				info = true
			}
		}
		if !info {
			t.Error("expected an Info finding for the unresolvable kit cache")
		}
	})
}

func TestProbeOverrideMasking(t *testing.T) {
	parse := func(yamlText string) map[string]any {
		t.Helper()
		dir := t.TempDir()
		path := filepath.Join(dir, "config.yaml")
		if err := os.WriteFile(path, []byte(yamlText), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.LoadPath(path)
		if err != nil {
			t.Fatalf("fixture config parse: %v", err)
		}
		// Rebuild the raw layer shape via the typed config (the probe consumes
		// layer maps; FromMap round-trips them, so marshal back for the test).
		_ = cfg
		layers, err := config.LoadLayers(path)
		if err != nil {
			t.Fatalf("fixture layers: %v", err)
		}
		return layers.Project
	}

	t.Run("override on a key the embedded defaults lack is load-bearing", func(t *testing.T) {
		// The #573 shape: agy's embedded defaults historically lacked
		// interactive_command; a system-tier override supplying one is
		// load-bearing against such a binary. kimi currently SHIPS an
		// interactive_command, so use a CLI+key the embedded table leaves
		// undefined regardless of fixture drift: agy.native.
		system := parse("clis:\n  agy:\n    native: true\n")
		findings := ProbeOverrideMasking(system, nil)
		var flagged bool
		for _, f := range findings {
			if f.Severity == Warn && f.Subject == "clis.agy.native" &&
				strings.Contains(f.Detail, "load-bearing") && strings.Contains(f.Detail, "system") {
				flagged = true
			}
		}
		if !flagged {
			t.Errorf("expected a load-bearing warning for clis.agy.native, got %+v", findings)
		}
	})

	t.Run("override matching the embedded default is not flagged", func(t *testing.T) {
		// claude's embedded defaults define interactive_command — overriding
		// its VALUE is ordinary configuration, not a mask.
		system := parse("clis:\n  claude:\n    interactive_command: 'claude --custom'\n")
		for _, f := range ProbeOverrideMasking(system, nil) {
			t.Errorf("unexpected finding for an embedded-defined key: %+v", f)
		}
	})

	t.Run("user-defined CLI is a definition, not a mask", func(t *testing.T) {
		system := parse("clis:\n  mytool:\n    interactive_command: 'mytool -i'\n")
		for _, f := range ProbeOverrideMasking(system, nil) {
			t.Errorf("user-defined CLI must be skipped, got %+v", f)
		}
	})
}

func TestProbeDispatchMode(t *testing.T) {
	t.Run("viable native default is OK", func(t *testing.T) {
		gigRolesOn(t, "claude")
		findings := ProbeDispatchMode(&config.Config{}, "")
		if len(findings) != 1 || findings[0].Severity != OK {
			t.Errorf("default native mode with a native-capable worker should be OK, got %+v", findings)
		}
	})

	t.Run("the probe asks gig for the worker role", func(t *testing.T) {
		fake := gigRolesOn(t, "claude")
		ProbeDispatchMode(&config.Config{}, "")
		calls := fake.WhoCalls(t)
		if len(calls) != 1 || calls[0].Argv[1] != "worker" {
			t.Errorf("who calls = %+v, want exactly one for the worker role", calls)
		}
	})

	t.Run("alias-less worker model warns with the native descent reason", func(t *testing.T) {
		fake := gigRolesOn(t, "claude")
		a := gigtest.ClaudeAnswer("worker")
		a.Model = "glm-latest[1m]"
		fake.Who(t, "worker", a)
		findings := ProbeDispatchMode(&config.Config{}, "")
		want := `dispatch.mode "native" would descend at dispatch time: mode: headless (descended: native unavailable: model has no native alias)`
		if len(findings) != 1 || findings[0].Severity != Warn || findings[0].Detail != want {
			t.Errorf("alias-less native descent = %+v, want one Warn with detail %q", findings, want)
		}
	})

	t.Run("pane without tmux warns with the ladder's own reason", func(t *testing.T) {
		gigRolesOn(t, "claude")
		cfg := &config.Config{Dispatch: config.DispatchConfig{Mode: "pane"}}
		findings := ProbeDispatchMode(cfg, "")
		if len(findings) != 1 || findings[0].Severity != Warn {
			t.Fatalf("pane mode without tmux should warn, got %+v", findings)
		}
		if !strings.Contains(findings[0].Detail, "pane unavailable: no tmux") {
			t.Errorf("descent reason must reuse SelectMode's exact string, got %q", findings[0].Detail)
		}
	})

	t.Run("no reachable rung fails", func(t *testing.T) {
		fake := gigRolesOn(t, "claude")
		a := gigtest.CodexAnswer("worker")
		a.Command.Start, a.Command.Run, a.Can.Run = nil, nil, false
		fake.Who(t, "worker", a)
		cfg := &config.Config{Dispatch: config.DispatchConfig{Mode: "headless"}}
		findings := ProbeDispatchMode(cfg, "")
		if len(findings) != 1 || findings[0].Severity != Fail {
			t.Errorf("a worker with no start and can.run=false should fail, got %+v", findings)
		}
	})

	t.Run("old agent keys do not choose the probed CLI", func(t *testing.T) {
		gigRolesOn(t, "claude")
		cfg := &config.Config{Agent: config.AgentConfig{Workers: "ghost"}}
		findings := ProbeDispatchMode(cfg, "")
		if len(findings) != 1 || findings[0].Severity != OK {
			t.Errorf("agent.workers is ignored; gig's claude worker is viable, got %+v", findings)
		}
	})

	t.Run("gig missing probes the Claude fallback", func(t *testing.T) {
		gigtest.Missing(t)
		findings := ProbeDispatchMode(&config.Config{}, "")
		if len(findings) != 1 || findings[0].Severity != OK {
			t.Errorf("fallback claude is native-capable, got %+v", findings)
		}
	})

	t.Run("gig failure is a Warn, not a crash", func(t *testing.T) {
		fake := gigRolesOn(t, "claude")
		fake.WhoError(t, "worker", 1, "operational", "preset \"x\" is not defined")
		findings := ProbeDispatchMode(&config.Config{}, "")
		if len(findings) != 1 || findings[0].Severity != Warn || !strings.Contains(findings[0].Detail, "preset") {
			t.Errorf("findings = %+v, want one Warn carrying gig's message", findings)
		}
	})
}

func TestRun_AggregatesAndDegradesOutsideRepo(t *testing.T) {
	// Isolate from the real ~/.fab-kit/config.yaml — Run honors the system
	// tier by design, and the developer machine's own config must not leak
	// into the fixture (config.homeDir honors $HOME on unix).
	t.Setenv("HOME", t.TempDir())
	report := Run(Input{
		BinaryVersion: "dev",
		TmuxEnv:       "",
		LookPath:      stubLookPath("claude", "gh", "yq"),
		KitDir:        t.TempDir(), // no VERSION file → Info, not failure
	})
	if report == nil || len(report.CLIs) == 0 {
		t.Fatal("Run outside a repo must still produce the CLI roster")
	}
	if report.HasFailures() {
		var fails []string
		for _, f := range report.Findings {
			if f.Severity == Fail {
				fails = append(fails, f.Subject+": "+f.Detail)
			}
		}
		t.Errorf("a clean default environment must not fail, got %v", fails)
	}
}

func TestProbeDeprecatedSpellings(t *testing.T) {
	uses := []config.DeprecatedUse{
		{Old: "agent.profiles.review.provider", New: "agent.profiles.review.cli"},
		{Old: "providers", New: "clis"},
	}
	env := func(set bool, v string) func(string) (string, bool) {
		return func(name string) (string, bool) {
			if name != "FAB_PROVIDERS" {
				return "", false
			}
			return v, set
		}
	}

	findings := ProbeDeprecatedSpellings("/repo/fab/project/config.yaml", uses[:1], uses[1:], "/home/u/.fab-kit/config.yaml", env(true, "{x: {}}"))
	if len(findings) != 3 {
		t.Fatalf("want three warnings (project key, system key, env var), got %+v", findings)
	}
	for _, f := range findings {
		if f.Severity != Warn || f.Check != "config" {
			t.Errorf("deprecated spellings are warnings in the config check, got %+v", f)
		}
	}
	for i, want := range []string{
		"agent.profiles.review.provider is deprecated; rename to agent.profiles.review.cli in /repo/fab/project/config.yaml (fab-setup migrations)",
		"providers is deprecated; rename to clis in /home/u/.fab-kit/config.yaml (fab-setup migrations)",
		"FAB_PROVIDERS is deprecated; rename the environment variable to FAB_CLIS",
	} {
		if findings[i].Detail != want {
			t.Errorf("finding %d detail = %q, want %q", i, findings[i].Detail, want)
		}
	}

	if got := ProbeDeprecatedSpellings("p", nil, nil, "s", env(false, "")); len(got) != 0 {
		t.Errorf("clean config must report nothing, got %+v", got)
	}
	if got := ProbeDeprecatedSpellings("p", nil, nil, "s", env(true, "")); len(got) != 0 {
		t.Errorf("an empty FAB_PROVIDERS is unset, got %+v", got)
	}
}

func TestRun_WarnsOnDeprecatedProjectSpelling(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("FAB_PROVIDERS", "")
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("providers:\n  mytool:\n    headless_command: mytool run\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	report := Run(Input{
		BinaryVersion:     "dev",
		ProjectConfigPath: cfgPath,
		LookPath:          stubLookPath("claude", "gh", "yq"),
		KitDir:            t.TempDir(),
	})
	var warned bool
	for _, f := range report.Findings {
		if f.Subject == "providers" && f.Severity == Warn && strings.Contains(f.Detail, "rename to clis") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("Run must warn on a live providers: key, findings = %+v", report.Findings)
	}
	if report.HasFailures() {
		t.Errorf("a deprecated spelling must warn, never fail: %+v", report.Findings)
	}
	var sawMyTool bool
	for _, p := range report.CLIs {
		if p.Name == "mytool" {
			sawMyTool = true
		}
	}
	if !sawMyTool {
		t.Errorf("the old-spelling table must still feed the CLI roster, got %+v", report.CLIs)
	}
}
