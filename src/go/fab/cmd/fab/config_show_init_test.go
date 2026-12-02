package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/configscope"
)

// setupConfigRepo creates a temp fab/ repo with the given project config.yaml
// content, chdirs into it (for resolve.FabRoot), and isolates HOME at an empty
// fake home so the system layer is absent unless the test writes one. Returns the
// repo root and the fake home dir.
func setupConfigRepo(t *testing.T, projectYAML string) (repo, home string) {
	t.Helper()
	repo = t.TempDir()
	projectDir := filepath.Join(repo, "fab", "project")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "config.yaml"), []byte(projectYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	home = t.TempDir()
	// chdirTestEnv restores cwd + env on cleanup; HOME isolates the system layer.
	env := map[string]string{"HOME": home}
	for _, key := range configscope.DottedKeys() {
		env["FAB_"+strings.ToUpper(strings.ReplaceAll(key, ".", "_"))] = ""
	}
	chdirTestEnv(t, repo, env)
	return repo, home
}

// writeSystemConfig writes the machine config at its current location,
// ~/.config/fab-kit/config.yaml.
func writeSystemConfig(t *testing.T, home, content string) {
	t.Helper()
	writeMachineConfig(t, home, content)
}

func runConfig(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := configCmd()
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

// TestConfigShow_PrintsEffectiveConfig: `fab config show` prints the fully
// composed effective config (defaults beneath project beneath system) as YAML
// and exits 0.
func TestConfigShow_PrintsEffectiveConfig(t *testing.T) {
	_, home := setupConfigRepo(t, `
dispatch:
  mode: project-session
`)
	writeSystemConfig(t, home, `
dispatch:
  column_width: 42
`)
	out, err := runConfig(t, "show")
	if err != nil {
		t.Fatalf("config show: %v", err)
	}
	// project value present, system-only leaf merged in.
	if !strings.Contains(out, "project-session") {
		t.Errorf("show output missing project value:\n%s", out)
	}
	if !strings.Contains(out, "column_width: 42") {
		t.Errorf("show output missing system-layer value:\n%s", out)
	}
}

func TestConfigShow_PrintsBuiltInDefaults(t *testing.T) {
	setupConfigRepo(t, "")
	out, err := runConfig(t, "show")
	if err != nil {
		t.Fatalf("config show: %v", err)
	}

	var effective map[string]any
	if err := yaml.Unmarshal([]byte(out), &effective); err != nil {
		t.Fatalf("config show output is not YAML: %v\n%s", err, out)
	}
	dispatch, ok := effective["dispatch"].(map[string]any)
	if !ok {
		t.Fatalf("config show output missing the built-in dispatch map:\n%s", out)
	}
	if got := dispatch["mode"]; got != "native" {
		t.Fatalf("dispatch.mode = %#v, want the pure built-in default %q\n%s", got, "native", out)
	}
}

// TestConfigShow_RejectsTooManyArgs: show accepts one key but rejects two.
func TestConfigShow_RejectsExtraArgs(t *testing.T) {
	setupConfigRepo(t, "dispatch:\n  mode: pane\n")
	if _, err := runConfig(t, "show", "dispatch.mode", "extra"); err == nil {
		t.Error("`config show` should reject more than one key")
	}
	if _, err := runConfig(t, "show", "--origin", "dispatch.mode", "extra"); err == nil {
		t.Error("`config show --origin` should reject more than one key")
	}
}

// TestConfigShow_KeyedValueOriginAndUnknown: a keyed show prints the raw effective
// value, and keyed --origin lists the key's FULL STACK — one line per tier that
// defines it, the winner marked. Unknown keys still fail naming the key.
func TestConfigShow_KeyedValueOriginAndUnknown(t *testing.T) {
	repo, _ := setupConfigRepo(t, "dispatch:\n    mode: pane\n")
	out, err := runConfig(t, "show", "dispatch.mode")
	if err != nil {
		t.Fatalf("keyed show: %v", err)
	}
	if out != "pane\n" {
		t.Fatalf("keyed scalar output = %q, want raw value", out)
	}
	out, err = runConfig(t, "show", "dispatch.mode", "--origin")
	if err != nil {
		t.Fatalf("keyed show --origin: %v", err)
	}
	projectPath := filepath.Join(repo, "fab", "project", "config.yaml")
	want := "dispatch.mode = pane    # project " + projectPath + "  (effective)\n" +
		"dispatch.mode = native  # default  (shadowed)\n"
	if out != want {
		t.Fatalf("keyed origin output = %q,\nwant %q", out, want)
	}
	for _, key := range []string{"dispatch.modez", "dispatch.#local.mode"} {
		if _, err := runConfig(t, "show", key); err == nil || !strings.Contains(err.Error(), key) {
			t.Fatalf("unknown/structurally invalid keyed show %q should name the key, got %v", key, err)
		}
	}
}

// TestConfigShowKey_FullStackListsEveryDefiningTier: the visibility fix — with
// the same key set at three tiers, the keyed listing shows all three in
// precedence order so a shadowed override is visible instead of inferred.
func TestConfigShowKey_FullStackListsEveryDefiningTier(t *testing.T) {
	repo, home := setupConfigRepo(t, "dispatch:\n    mode: project-worker\n")
	writeSystemConfig(t, home, "dispatch:\n    mode: system-worker\n")
	t.Setenv("FAB_DISPATCH_MODE", "env-worker")

	out, err := runConfig(t, "show", "dispatch.mode", "--origin")
	if err != nil {
		t.Fatalf("keyed show --origin: %v", err)
	}
	wantLines := []string{
		"dispatch.mode = env-worker      # env $FAB_DISPATCH_MODE  (effective)",
		"dispatch.mode = system-worker   # system " + filepath.Join(home, ".config", "fab-kit", "config.yaml") + "  (shadowed)",
		"dispatch.mode = project-worker  # project " + filepath.Join(repo, "fab", "project", "config.yaml") + "  (shadowed)",
		"dispatch.mode = native          # default  (shadowed)",
	}
	if got := strings.Split(strings.TrimRight(out, "\n"), "\n"); len(got) != len(wantLines) {
		t.Fatalf("full-stack listing = %d lines, want %d:\n%s", len(got), len(wantLines), out)
	}
	for i, line := range wantLines {
		if got := strings.Split(strings.TrimRight(out, "\n"), "\n")[i]; got != line {
			t.Errorf("line %d = %q, want %q", i, got, line)
		}
	}
}

// TestConfigShow_KeyedListOriginIsCompact: a list leaf renders in compact flow
// style in the stack listing (one readable line per tier).
func TestConfigShow_KeyedListOriginIsCompact(t *testing.T) {
	repo, _ := setupConfigRepo(t, "source_paths:\n    - src/\n    - scripts/\n")
	out, err := runConfig(t, "show", "source_paths", "--origin")
	if err != nil {
		t.Fatalf("keyed list show --origin: %v", err)
	}
	want := "source_paths = [src/, scripts/]  # project " + filepath.Join(repo, "fab", "project", "config.yaml") + "  (effective)\n"
	if out != want {
		t.Fatalf("keyed list origin output = %q, want compact flow value %q", out, want)
	}
}

func TestConfigSetUnset_ProjectRoundTripAndNoop(t *testing.T) {
	repo, _ := setupConfigRepo(t, "# owned\ndispatch:\n    mode: native # inline\n")
	path := filepath.Join(repo, "fab", "project", "config.yaml")
	out, err := runConfig(t, "set", "dispatch.mode", "pane")
	if err != nil {
		t.Fatalf("config set: %v", err)
	}
	if !strings.Contains(out, "Set dispatch.mode") {
		t.Fatalf("missing set confirmation: %q", out)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "mode: pane # inline") || !strings.Contains(string(data), "# owned") {
		t.Fatalf("set did not preserve comments\n%s", data)
	}
	if _, err := runConfig(t, "unset", "dispatch.mode"); err != nil {
		t.Fatalf("config unset: %v", err)
	}
	data, _ = os.ReadFile(path)
	live := strings.SplitN(string(data), "# >>> fab reference", 2)[0]
	if strings.Contains(live, "mode:") || !strings.Contains(live, "# inline") {
		t.Fatalf("unset did not remove only the live override\n%s", data)
	}
	out, err = runConfig(t, "unset", "dispatch.mode")
	if err != nil || !strings.Contains(out, "nothing to unset") {
		t.Fatalf("absent unset must be exit-zero with notice: out=%q err=%v", out, err)
	}
}

func TestConfigSetShow_LiteralDottedKeyDoesNotShadowNestedPath(t *testing.T) {
	const literal = "dispatch.mode: literal # unrelated dotted key"
	for _, tc := range []struct {
		name     string
		original string
	}{
		{"instead of nested block", literal + "\n"},
		{"alongside nested block", literal + "\ndispatch:\n    mode: native\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, _ := setupConfigRepo(t, tc.original)
			if _, err := runConfig(t, "set", "dispatch.mode", "pane"); err != nil {
				t.Fatalf("config set: %v", err)
			}
			out, err := runConfig(t, "show", "dispatch.mode")
			if err != nil {
				t.Fatalf("config show: %v", err)
			}
			if out != "pane\n" {
				t.Fatalf("keyed show = %q, want the nested value", out)
			}

			data, err := os.ReadFile(filepath.Join(repo, "fab", "project", "config.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(string(data), literal) != 1 {
				t.Fatalf("set changed the unrelated literal dotted key\n%s", data)
			}
		})
	}
}

func TestConfigUnset_LiteralDottedKeyDoesNotMatchNestedPath(t *testing.T) {
	const literal = "dispatch.mode: literal # unrelated dotted key"
	for _, tc := range []struct {
		name     string
		original string
		wantNoop bool
	}{
		{"instead of nested block", literal + "\n", true},
		{"alongside nested block", literal + "\ndispatch:\n    mode: pane\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, _ := setupConfigRepo(t, tc.original)
			out, err := runConfig(t, "unset", "dispatch.mode")
			if err != nil {
				t.Fatalf("config unset: %v", err)
			}
			if tc.wantNoop && !strings.Contains(out, "nothing to unset") {
				t.Fatalf("literal-only unset should be a no-op, got %q", out)
			}

			data, err := os.ReadFile(filepath.Join(repo, "fab", "project", "config.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(string(data), literal) != 1 {
				t.Fatalf("unset changed the unrelated literal dotted key\n%s", data)
			}
			if tc.wantNoop && string(data) != tc.original {
				t.Fatalf("literal-only unset changed bytes\n--- got ---\n%s\n--- want ---\n%s", data, tc.original)
			}

			shown, err := runConfig(t, "show", "dispatch.mode")
			if err != nil {
				t.Fatalf("config show after unset: %v", err)
			}
			if shown != "native\n" {
				t.Fatalf("keyed show after unset = %q, want inherited default", shown)
			}
		})
	}
}

func TestConfigSetUnset_ValidationAndSystemScope(t *testing.T) {
	_, home := setupConfigRepo(t, "dispatch:\n    mode: native\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"set", "dispatch.modez", "pane"}, "dispatch.modez"},
		{[]string{"set", "dispatch.mode", "{bad: kind}"}, "single-line YAML scalar"},
		{[]string{"set", "dispatch.mode", "pane # note"}, "must not contain a YAML comment"},
		{[]string{"set", "source_paths", "[src/]"}, "scalar leaf"},
		{[]string{"set", "source_paths", "[src/]", "--system"}, "project scope"},
		{[]string{"set", "dispatch.mode", ""}, "fab config unset dispatch.mode"},
		{[]string{"set", "dispatch.mode", "   "}, "empty value"},
	} {
		if _, err := runConfig(t, tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: want error containing %q, got %v", tc.args, tc.want, err)
		}
	}
	if _, err := runConfig(t, "set", "dispatch.mode", "pane", "--system"); err != nil {
		t.Fatalf("system set: %v", err)
	}
	systemPath := filepath.Join(home, ".config", "fab-kit", "config.yaml")
	data, err := os.ReadFile(systemPath)
	if err != nil || !strings.Contains(string(data), "\n  mode: pane") {
		t.Fatalf("system set did not create the expected file: err=%v\n%s", err, data)
	}
	if _, err := runConfig(t, "unset", "dispatch.mode", "--system"); err != nil {
		t.Fatalf("system unset: %v", err)
	}
}

// TestConfigSet_EmptyValueRefusedWithoutWriting: the refusal is a guard, not a
// post-write complaint — the file is untouched and the message names `unset`. It
// tests the PARSED value, not the argv string, so the QUOTED-empty YAML forms and
// an explicit null are refused too: each writes a leaf empty-skip can never honor.
func TestConfigSet_EmptyValueRefusedWithoutWriting(t *testing.T) {
	for _, rawValue := range []string{"", "   ", `""`, "''", "null", "~"} {
		t.Run("value "+rawValue, func(t *testing.T) {
			repo, _ := setupConfigRepo(t, "dispatch:\n    mode: native\n")
			path := filepath.Join(repo, "fab", "project", "config.yaml")
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			out, err := runConfig(t, "set", "dispatch.mode", rawValue)
			if err == nil {
				t.Fatalf("an empty value must be refused, got output %q", out)
			}
			if !strings.Contains(err.Error(), "fab config unset dispatch.mode") {
				t.Errorf("the refusal must name the intended verb: %v", err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Errorf("a refused set must not touch the file\n--- before ---\n%s\n--- after ---\n%s", before, after)
			}
		})
	}
}

// TestConfigLoaderWarningsAreNotDuplicated: every `fab config` invocation resolves
// the read model ONCE. The surfaces used to load it twice (LoadLayers, then a
// second LoadPath behind the defaults projection), which printed each fail-open
// loader warning twice — a scope-pruned system key looked like two distinct
// problems. The defaults projection now consumes the already-loaded layers.
func TestConfigLoaderWarningsAreNotDuplicated(t *testing.T) {
	const warning = "ignoring project-scoped field"
	for _, args := range [][]string{
		{"show"},
		{"show", "--origin"},
		{"show", "dispatch.mode", "--origin"},
		{"set", "dispatch.mode", "pane"},
		{"unset", "dispatch.column_width"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			_, home := setupConfigRepo(t, "")
			// A project-scoped key in the system file is pruned with a warning on
			// every load of the cascade — the cheapest observable load counter.
			writeSystemConfig(t, home, "test_paths:\n  - '**/*_test.go'\n")

			var err error
			stderr := captureStderr(t, func() { _, err = runConfig(t, args...) })
			if err != nil {
				t.Fatalf("config %v: %v", args, err)
			}
			if got := strings.Count(stderr, warning); got != 1 {
				t.Errorf("loader warning printed %d times, want exactly 1 (one read-model load per invocation):\n%s", got, stderr)
			}
		})
	}
}

// captureStderr redirects os.Stderr — where internal/config writes its fail-open
// loader warnings — for the duration of fn, and returns what was written there.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = prev }()
	fn()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestConfigSet_ShadowWarning: a write a higher tier shadows still succeeds
// (exit 0) but says so, naming the tier that wins. Writing --system while only the
// PROJECT file defines the key is not shadowed — the system tier outranks it.
func TestConfigSet_ShadowWarning(t *testing.T) {
	t.Run("project write shadowed by system", func(t *testing.T) {
		_, home := setupConfigRepo(t, "")
		systemPath := filepath.Join(home, ".config", "fab-kit", "config.yaml")
		writeSystemConfig(t, home, "dispatch:\n  mode: system-worker\n")

		out, err := runConfig(t, "set", "dispatch.mode", "pane")
		if err != nil {
			t.Fatalf("config set: %v", err)
		}
		if !strings.Contains(out, "Set dispatch.mode") {
			t.Errorf("the write itself must succeed: %q", out)
		}
		want := "fab: warning: dispatch.mode is shadowed by system " + systemPath
		if !strings.Contains(out, want) {
			t.Errorf("missing shadow warning %q in:\n%s", want, out)
		}
	})

	t.Run("project write shadowed by environment", func(t *testing.T) {
		setupConfigRepo(t, "")
		t.Setenv("FAB_DISPATCH_MODE", "env-worker")

		out, err := runConfig(t, "set", "dispatch.mode", "pane")
		if err != nil {
			t.Fatalf("config set: %v", err)
		}
		if !strings.Contains(out, "fab: warning: dispatch.mode is shadowed by env $FAB_DISPATCH_MODE") {
			t.Errorf("missing environment shadow warning:\n%s", out)
		}
	})

	t.Run("system write over a project value is not shadowed", func(t *testing.T) {
		setupConfigRepo(t, "dispatch:\n    mode: project-worker\n")

		out, err := runConfig(t, "set", "dispatch.mode", "pane", "--system")
		if err != nil {
			t.Fatalf("config set --system: %v", err)
		}
		if strings.Contains(out, "shadowed") {
			t.Errorf("the system tier outranks the project file — no warning expected:\n%s", out)
		}
	})

	t.Run("fail-open when the read model cannot be resolved", func(t *testing.T) {
		// A project file that does not parse makes LoadLayers fail. A --system write
		// does not touch it, so the write must still succeed — the notice is
		// best-effort and never fails a completed mutation.
		setupConfigRepo(t, "this: is: not: valid: yaml: [[[\n")

		out, err := runConfig(t, "set", "dispatch.mode", "pane", "--system")
		if err != nil {
			t.Fatalf("an unresolvable read model must not fail the write: %v", err)
		}
		if strings.Contains(out, "shadowed") {
			t.Errorf("no tier could be resolved, so no shadow warning is possible:\n%s", out)
		}
	})
}

// TestConfigUnset_NoopNamesTheLiveTier: unsetting a key the target file does not
// carry stays an exit-zero no-op, and the notice says where the key IS live plus
// the command that would remove it.
func TestConfigUnset_NoopNamesTheLiveTier(t *testing.T) {
	t.Run("live in the system file", func(t *testing.T) {
		_, home := setupConfigRepo(t, "")
		systemPath := filepath.Join(home, ".config", "fab-kit", "config.yaml")
		writeSystemConfig(t, home, "dispatch:\n  mode: system-worker\n")

		out, err := runConfig(t, "unset", "dispatch.mode")
		if err != nil {
			t.Fatalf("config unset: %v", err)
		}
		if !strings.Contains(out, "nothing to unset") {
			t.Errorf("the no-op notice must survive: %q", out)
		}
		if !strings.Contains(out, "live in system "+systemPath) ||
			!strings.Contains(out, "use: fab config unset dispatch.mode --system") {
			t.Errorf("missing live-tier notice:\n%s", out)
		}
	})

	t.Run("live in the environment", func(t *testing.T) {
		setupConfigRepo(t, "")
		t.Setenv("FAB_DISPATCH_MODE", "env-worker")

		out, err := runConfig(t, "unset", "dispatch.mode")
		if err != nil {
			t.Fatalf("config unset: %v", err)
		}
		if !strings.Contains(out, "live in env $FAB_DISPATCH_MODE") ||
			!strings.Contains(out, "unset cannot remove") {
			t.Errorf("missing environment live-tier notice:\n%s", out)
		}
	})

	t.Run("only the built-in default supplies it", func(t *testing.T) {
		setupConfigRepo(t, "")

		out, err := runConfig(t, "unset", "dispatch.mode")
		if err != nil {
			t.Fatalf("config unset: %v", err)
		}
		if strings.Contains(out, "live in") {
			t.Errorf("a default-only key needs no live-tier notice:\n%s", out)
		}
	})
}

func TestConfigSetUnset_ExactArgs(t *testing.T) {
	setupConfigRepo(t, "")
	for _, args := range [][]string{{"set", "dispatch.mode"}, {"set", "dispatch.mode", "pane", "extra"}, {"unset"}, {"unset", "dispatch.mode", "extra"}} {
		if _, err := runConfig(t, args...); err == nil {
			t.Errorf("%v should fail exact-argument validation", args)
		}
	}
}

// TestConfigShowOrigin_HigherLayerScalarReplacesSubtree: when a higher-precedence
// layer replaces a map with a scalar, --origin must honor config.MergeLayers precedence and
// render the node as a single leaf at that layer's origin — NOT recurse into the
// lower layers' map keys. Here the project sets `dispatch: oops` (a scalar) while
// the built-in default provides a `dispatch` MAP; the effective value is the
// project scalar, so --origin must show `dispatch = oops # <project>` and emit no
// `dispatch.*` leaves attributed to default. Regression for the flattenOrigin
// map-vs-scalar precedence bug.
func TestConfigShowOrigin_HigherLayerScalarReplacesSubtree(t *testing.T) {
	repo, _ := setupConfigRepo(t, "dispatch: oops\n")
	out, err := runConfig(t, "show", "--origin")
	if err != nil {
		t.Fatalf("config show --origin: %v", err)
	}
	projectPath := filepath.Join(repo, "fab", "project", "config.yaml")

	sawLeaf := false
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "dispatch.") {
			t.Errorf("scalar project override must not recurse into default map keys, got: %q\nfull:\n%s", line, out)
		}
		if strings.Contains(line, "dispatch = oops") {
			sawLeaf = true
			if !strings.Contains(line, "# "+projectPath) {
				t.Errorf("dispatch leaf should show the project origin, got: %q", line)
			}
		}
	}
	if !sawLeaf {
		t.Errorf("expected a single `dispatch = oops` leaf at the project origin:\n%s", out)
	}
}

// TestConfigShowOrigin_EnvironmentNullFallsThrough: an explicit environment null
// is EMPTY, so it neither wins nor blocks — the project value stays effective and
// the environment contributes no origin.
func TestConfigShowOrigin_EnvironmentNullFallsThrough(t *testing.T) {
	setupConfigRepo(t, "dispatch:\n  mode: project-worker\n")
	t.Setenv("FAB_DISPATCH_MODE", "null")

	plain, err := runConfig(t, "show")
	if err != nil {
		t.Fatalf("config show: %v", err)
	}
	if !strings.Contains(plain, "mode: project-worker") {
		t.Fatalf("an empty env override must fall through to the project value:\n%s", plain)
	}

	origin, err := runConfig(t, "show", "--origin")
	if err != nil {
		t.Fatalf("config show --origin: %v", err)
	}
	for _, line := range strings.Split(origin, "\n") {
		if strings.Contains(line, "dispatch.mode =") {
			if !strings.Contains(line, "dispatch.mode = project-worker") || strings.Contains(line, "$FAB_DISPATCH_MODE") {
				t.Fatalf("an empty env override must not shadow or claim provenance, got %q", line)
			}
			return
		}
	}
	t.Fatalf("origin output missing dispatch.mode:\n%s", origin)
}

// TestConfigShowKey_EmptyValuesFallThrough: the read model's empty-skip rule, on
// the keyed surface — a null environment value and an empty project list both
// fall through instead of resolving as the effective value.
func TestConfigShowKey_EmptyValuesFallThrough(t *testing.T) {
	t.Run("environment null", func(t *testing.T) {
		setupConfigRepo(t, "dispatch:\n  mode: project-worker\n")
		t.Setenv("FAB_DISPATCH_MODE", "null")

		plain, err := runConfig(t, "show", "dispatch.mode")
		if err != nil {
			t.Fatalf("config show dispatch.mode: %v", err)
		}
		if plain != "project-worker\n" {
			t.Fatalf("keyed show = %q, want the project value (the env null falls through)", plain)
		}

		origin, err := runConfig(t, "show", "dispatch.mode", "--origin")
		if err != nil {
			t.Fatalf("config show dispatch.mode --origin: %v", err)
		}
		if strings.Contains(origin, "FAB_DISPATCH_MODE") {
			t.Fatalf("an empty env value must define no tier in the stack listing: %q", origin)
		}
		if !strings.Contains(origin, "dispatch.mode = project-worker") || !strings.Contains(origin, "(effective)") {
			t.Fatalf("keyed stack lost the effective project value: %q", origin)
		}
	})

	t.Run("empty project sequence", func(t *testing.T) {
		setupConfigRepo(t, "source_paths: []\n")

		plain, err := runConfig(t, "show", "source_paths")
		if err != nil {
			t.Fatalf("config show source_paths: %v", err)
		}
		if plain != "null\n" {
			t.Fatalf("empty sequence = %q, want null (it defines nothing, and no lower tier does either)", plain)
		}

		origin, err := runConfig(t, "show", "source_paths", "--origin")
		if err != nil {
			t.Fatalf("config show source_paths --origin: %v", err)
		}
		if !strings.Contains(origin, "no tier defines this key") {
			t.Fatalf("empty sequence should report that no tier defines the key: %q", origin)
		}
	})

	t.Run("empty environment mapping", func(t *testing.T) {
		setupConfigRepo(t, "")
		t.Setenv("FAB_DISPATCH_MODE", "{}")

		plain, err := runConfig(t, "show", "dispatch.mode")
		if err != nil {
			t.Fatalf("config show empty mapping: %v", err)
		}
		if plain != "native\n" {
			t.Fatalf("empty mapping output = %q, want the built-in native (an empty override defines nothing)", plain)
		}
	})
}

// TestConfigShowKey_UsesNearestReplacedAncestorOrigin: a higher tier replacing a
// map ancestor with a scalar nulls the descendant, and the keyed listing reports
// the REPLACING tier — the provenance a user needs to understand the null.
func TestConfigShowKey_UsesNearestReplacedAncestorOrigin(t *testing.T) {
	repo, _ := setupConfigRepo(t, "dispatch: oops\n")

	plain, err := runConfig(t, "show", "dispatch.mode")
	if err != nil {
		t.Fatalf("config show descendant: %v", err)
	}
	if plain != "null\n" {
		t.Fatalf("ancestor replacement did not null the descendant: %q", plain)
	}

	origin, err := runConfig(t, "show", "dispatch.mode", "--origin")
	if err != nil {
		t.Fatalf("config show descendant --origin: %v", err)
	}
	want := "dispatch.mode = null  # project " + filepath.Join(repo, "fab", "project", "config.yaml") + "  (effective)\n"
	if origin != want {
		t.Fatalf("descendant lost the nearest replaced ancestor's provenance: got %q, want %q", origin, want)
	}
}

// TestConfigInitSystem_WritesScaffoldAndRefusesOverwrite: `fab config init
// --system` writes the ~/.config/fab-kit/config.yaml scaffold (only system/both fields,
// all commented → parses as inert), and a second run refuses to overwrite.
func TestConfigInitSystem_WritesScaffoldAndRefusesOverwrite(t *testing.T) {
	_, home := setupConfigRepo(t, "dispatch:\n  mode: pane\n")

	out, err := runConfig(t, "init", "--system")
	if err != nil {
		t.Fatalf("config init --system: %v", err)
	}
	if !strings.Contains(out, "Wrote system config scaffold") {
		t.Errorf("expected a write confirmation, got: %q", out)
	}
	path := filepath.Join(home, ".config", "fab-kit", "config.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("scaffold not written: %v", err)
	}
	scaffold := string(data)

	// The scaffold documents ONLY the system/both fields (dispatch.*) and none of
	// the project-scoped fields, and never the retired agent keys.
	for _, want := range []string{"dispatch.mode"} {
		if !strings.Contains(scaffold, want) {
			t.Errorf("scaffold must document the system-overridable field %q", want)
		}
	}
	for _, absent := range []string{"source_paths:", "test_paths:", "true_impact_exclude:", "fab_version:"} {
		if strings.Contains(scaffold, absent) {
			t.Errorf("scaffold must NOT document project-scoped field %q (only system/both)", absent)
		}
	}

	// The scaffold is fully commented → parses as an inert (empty) config: no live
	// CLIs, no live role profiles.
	tmp := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadPath(tmp)
	if err != nil {
		t.Fatalf("scaffold must parse cleanly (all-commented YAML): %v", err)
	}
	if cfg.Dispatch.Mode != "" {
		t.Error("scaffold must be fully commented — no live dispatch.mode should parse")
	}
	for _, retired := range []string{"agent.profiles", "agent.session", "clis"} {
		if strings.Contains(scaffold, retired) {
			t.Errorf("scaffold must not mention the retired key %q", retired)
		}
	}

	// A second run refuses to overwrite (non-zero exit, message names the path).
	out2, err := runConfig(t, "init", "--system")
	if err == nil {
		t.Fatal("second `init --system` must refuse to overwrite (non-zero exit)")
	}
	_ = out2
	if !strings.Contains(err.Error(), path) {
		t.Errorf("refusal message should name the path %q, got: %v", path, err)
	}
	// The existing file is not truncated/rewritten.
	after, _ := os.ReadFile(path)
	if string(after) != scaffold {
		t.Error("refused overwrite must leave the existing file byte-identical")
	}
}
