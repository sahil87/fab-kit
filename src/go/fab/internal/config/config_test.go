package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/configscope"
)

// isolateSystemConfig points HOME at an empty temp dir so a test never picks up
// the developer's real ~/.fab-kit/config.yaml. The cascade (added in lpb5) reads
// the system layer at every Load/LoadPath, so tests that assert on the
// project-only result MUST isolate the system layer first. os.UserHomeDir honors
// $HOME on unix, so t.Setenv is the seam. Returns the fake home for tests that
// want to WRITE a system config under it.
func isolateSystemConfig(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, key := range configscope.DottedKeys() {
		t.Setenv(envNameForKey(key), "")
	}
	return home
}

func TestLoad_WithStageHooks(t *testing.T) {
	isolateSystemConfig(t)
	dir := t.TempDir()
	projectDir := filepath.Join(dir, "project")
	os.MkdirAll(projectDir, 0o755)

	configYAML := `
project:
  name: "test"
stage_hooks:
  review:
    pre: "cargo test"
    post: "cargo clippy -- -D warnings"
  apply:
    pre: "./scripts/pre-apply.sh"
`
	os.WriteFile(filepath.Join(projectDir, "config.yaml"), []byte(configYAML), 0o644)

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if len(cfg.StageHooks) != 2 {
		t.Fatalf("expected 2 stage hooks, got %d", len(cfg.StageHooks))
	}

	review := cfg.GetStageHook("review")
	if review.Pre != "cargo test" {
		t.Errorf("review.pre = %q, want %q", review.Pre, "cargo test")
	}
	if review.Post != "cargo clippy -- -D warnings" {
		t.Errorf("review.post = %q, want %q", review.Post, "cargo clippy -- -D warnings")
	}

	apply := cfg.GetStageHook("apply")
	if apply.Pre != "./scripts/pre-apply.sh" {
		t.Errorf("apply.pre = %q, want %q", apply.Pre, "./scripts/pre-apply.sh")
	}
	if apply.Post != "" {
		t.Errorf("apply.post = %q, want empty", apply.Post)
	}
}

func TestLoad_NoStageHooks(t *testing.T) {
	isolateSystemConfig(t)
	dir := t.TempDir()
	projectDir := filepath.Join(dir, "project")
	os.MkdirAll(projectDir, 0o755)

	configYAML := `
project:
  name: "test"
`
	os.WriteFile(filepath.Join(projectDir, "config.yaml"), []byte(configYAML), 0o644)

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	hook := cfg.GetStageHook("review")
	if hook.Pre != "" || hook.Post != "" {
		t.Errorf("expected empty hook, got pre=%q post=%q", hook.Pre, hook.Post)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	isolateSystemConfig(t)
	dir := t.TempDir()

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load should not error on missing file: %v", err)
	}

	if len(cfg.StageHooks) != 0 {
		t.Errorf("expected empty stage hooks, got %d", len(cfg.StageHooks))
	}
}

func TestGetStageHook_NilConfig(t *testing.T) {
	var cfg *Config
	hook := cfg.GetStageHook("review")
	if hook.Pre != "" || hook.Post != "" {
		t.Errorf("expected empty hook from nil config")
	}
}

func TestLoad_WidenedKeys(t *testing.T) {
	isolateSystemConfig(t)
	dir := t.TempDir()
	fabRoot := filepath.Join(dir, "fab")
	os.MkdirAll(filepath.Join(fabRoot, "project"), 0o755)
	content := `dispatch:
  mode: pane
project:
  name: test
  linear_workspace: acme
`
	os.WriteFile(filepath.Join(fabRoot, "project", "config.yaml"), []byte(content), 0o644)
	// The version pin is the plain-text sibling (config.yaml fab_version: is no
	// longer parsed).
	os.WriteFile(filepath.Join(fabRoot, ".fab-version"), []byte("1.2.3\n"), 0o644)

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetFabVersion(); got != "1.2.3" {
		t.Errorf("GetFabVersion = %q, want %q", got, "1.2.3")
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("GetDispatchMode = %q, want pane", got)
	}
	if got := cfg.GetLinearWorkspace(); got != "acme" {
		t.Errorf("GetLinearWorkspace = %q, want %q", got, "acme")
	}
}

// TestLoad_FabVersionFromDotFile pins the 260708-j0qm relocation: Load reads
// fab_version from the plain-text sibling fab/.fab-version FIRST, and the value
// there wins over any (legacy) fab_version: key still in config.yaml.
func TestLoad_FabVersionFromDotFile(t *testing.T) {
	isolateSystemConfig(t)
	dir := t.TempDir()
	fabRoot := filepath.Join(dir, "fab")
	os.MkdirAll(filepath.Join(fabRoot, "project"), 0o755)
	// A stale fab_version in config.yaml AND a .fab-version sibling: .fab-version wins.
	os.WriteFile(filepath.Join(fabRoot, "project", "config.yaml"),
		[]byte("fab_version: 1.0.0\nproject:\n  name: t\n"), 0o644)
	os.WriteFile(filepath.Join(fabRoot, ".fab-version"), []byte("2.15.0\n"), 0o644)

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetFabVersion(); got != "2.15.0" {
		t.Errorf("GetFabVersion = %q, want %q (.fab-version wins over the config.yaml key)", got, "2.15.0")
	}
}

// TestLoad_FabVersionConfigKeyIgnored pins the sole-source behavior (260719-kq7v):
// with no fab/.fab-version, a stale fab_version: key in config.yaml is an inert
// unknown key — Config.FabVersion is tagged `yaml:"-"`, so GetFabVersion returns ""
// with no error (the config.yaml key is never parsed).
func TestLoad_FabVersionConfigKeyIgnored(t *testing.T) {
	isolateSystemConfig(t)
	dir := t.TempDir()
	fabRoot := filepath.Join(dir, "fab")
	os.MkdirAll(filepath.Join(fabRoot, "project"), 0o755)
	os.WriteFile(filepath.Join(fabRoot, "project", "config.yaml"),
		[]byte("fab_version: 2.14.0\nproject:\n  name: t\n"), 0o644)
	// No .fab-version file.

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetFabVersion(); got != "" {
		t.Errorf("GetFabVersion = %q, want \"\" (config.yaml fab_version: is no longer parsed)", got)
	}
}

func TestAccessors_NilConfig(t *testing.T) {
	var cfg *Config
	if cfg.GetFabVersion() != "" || cfg.GetLinearWorkspace() != "" {
		t.Error("nil-config accessors must all return empty strings")
	}
	if got := cfg.GetDispatchMode(); got != DefaultDispatchMode {
		t.Errorf("nil-config GetDispatchMode = %q, want the built-in %q", got, DefaultDispatchMode)
	}
}

func TestAccessors_EmptyConfig(t *testing.T) {
	cfg := &Config{}
	if cfg.GetFabVersion() != "" || cfg.GetLinearWorkspace() != "" {
		t.Error("empty-config accessors must all return empty strings")
	}
	if got := cfg.GetDispatchMode(); got != DefaultDispatchMode {
		t.Errorf("empty-config GetDispatchMode = %q, want the built-in %q", got, DefaultDispatchMode)
	}
}

func TestLoadPath_MissingFileReturnsEmptyConfig(t *testing.T) {
	isolateSystemConfig(t)
	cfg, err := LoadPath(filepath.Join(t.TempDir(), "nope", "config.yaml"))
	if err != nil {
		t.Fatalf("missing file must not error, got: %v", err)
	}
	if len(cfg.StageHooks) != 0 || cfg.GetDispatchMode() != DefaultDispatchMode {
		t.Error("missing file must yield an empty config (no hooks, built-in dispatch.mode)")
	}
}

// TestLoadPath_MalformedCoupledFailure records the deliberate coupled-failure
// semantic of the consolidated parser (260612-ye8r): a yaml type error on ANY
// modeled key fails the single Unmarshal, so every accessor falls back. The
// nil-safe accessors make this safe for callers that ignore the Load error.
func TestLoadPath_MalformedCoupledFailure(t *testing.T) {
	isolateSystemConfig(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	// test_paths has a type error (mapping where a sequence is expected);
	// dispatch is perfectly fine — but the single Unmarshal fails.
	content := `test_paths:
  oops: true
dispatch:
  mode: pane
`
	os.WriteFile(path, []byte(content), 0o644)

	cfg, err := LoadPath(path)
	if err == nil {
		t.Fatal("expected a parse error for the malformed key")
	}
	if cfg != nil {
		t.Fatal("malformed config must return nil *Config")
	}
	// Nil-safe accessors deliver the documented fallbacks.
	if got := cfg.GetDispatchMode(); got != DefaultDispatchMode {
		t.Errorf("nil-safe accessor must deliver the built-in %q, got %q", DefaultDispatchMode, got)
	}
}

// --- Cascade: system (~/.config/fab-kit/config.yaml) > project > defaults ---

// captureWarnings redirects the loader's warning writer for the duration of the
// test and returns a function yielding what was written. The fail-open scope +
// malformed-file warnings go through warnw (os.Stderr in production).
func captureWarnings(t *testing.T) func() string {
	t.Helper()
	var buf bytes.Buffer
	prev := warnw
	warnw = &buf
	t.Cleanup(func() { warnw = prev })
	return buf.String
}

// writeSystemConfig writes a ~/.config/fab-kit/config.yaml under the isolated fake
// home and returns its path.
func writeSystemConfig(t *testing.T, home, content string) string {
	t.Helper()
	dir := filepath.Join(home, ".config", "fab-kit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeProjectConfig writes a project fab/project/config.yaml under dir and
// returns the fabRoot (dir).
func writeProjectConfig(t *testing.T, content string) string {
	t.Helper()
	fabRoot := t.TempDir()
	projectDir := filepath.Join(fabRoot, "project")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "config.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return fabRoot
}

// TestCascade_MapsMergePerKey: the dispatch map merges per-key across the two
// files — a project leaf and a system leaf compose, SYSTEM wins on a conflicting
// leaf, and a system-only leaf survives alongside a project-only one.
func TestCascade_MapsMergePerKey(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, `
dispatch:
  mode: pane
  min_cols: 70
`)
	fabRoot := writeProjectConfig(t, `
dispatch:
  mode: headless
  column_width: 30
  min_rows: 25
`)

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("dispatch.mode = %q, want pane (system wins)", got)
	}
	if got := cfg.GetDispatchMinCols(); got != 70 {
		t.Errorf("dispatch.min_cols = %d, want 70 (system-only leaf survives the merge)", got)
	}
	if got := cfg.GetDispatchColumnWidth(); got != 30 {
		t.Errorf("dispatch.column_width = %d, want 30 (project-only leaf composes in)", got)
	}
	if got := cfg.GetDispatchMinRows(); got != 25 {
		t.Errorf("dispatch.min_rows = %d, want 25 (project-only leaf composes in)", got)
	}
}

// TestCascade_ScalarReplaceSystemWins: a scalar set in both layers takes the
// SYSTEM value — the machine-wide preference outranks the repo's committed
// suggestion (dispatch.mode is `both`-scoped, so it is a valid system-file
// override to exercise end-to-end). The list-replace rule is exercised separately
// in TestCascade_ListReplace (lists are project-scoped, so the generic rule is
// asserted on the merge helper directly).
func TestCascade_ScalarReplaceSystemWins(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, `
dispatch:
  mode: pane
`)
	fabRoot := writeProjectConfig(t, `
dispatch:
  mode: headless
`)

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("dispatch.mode = %q, want pane (scalar: system wins)", got)
	}
}

// TestCascade_ListReplace: a list present in BOTH layers is replaced wholesale by
// the higher layer (never concatenated). test_paths is project-scoped, so to
// exercise the generic list-replace merge rule we build the layers directly via
// MergeLayers (the rule is field-agnostic — it operates on decoded YAML values,
// before scope pruning or unmarshal).
func TestCascade_ListReplace(t *testing.T) {
	lower := map[string]any{"xs": []any{"a", "b", "c"}}
	higher := map[string]any{"xs": []any{"z"}}
	merged := MergeLayers(lower, higher)
	got, _ := merged["xs"].([]any)
	if len(got) != 1 || got[0] != "z" {
		t.Errorf("list merge = %v, want [z] (lists replace, never concatenate)", merged["xs"])
	}
}

// TestIsEmptyValue: the single emptiness predicate the merge and the provenance
// surfaces share. null / "" / [] / {} are empty (they fall through); `false` and
// `0` are REAL values that must survive a merge.
func TestIsEmptyValue(t *testing.T) {
	empty := []any{nil, "", []any{}, map[string]any{}, map[any]any{}}
	for _, v := range empty {
		if !IsEmptyValue(v) {
			t.Errorf("IsEmptyValue(%#v) = false, want true", v)
		}
	}
	real := []any{false, 0, 0.0, "x", []any{nil}, map[string]any{"k": nil}}
	for _, v := range real {
		if IsEmptyValue(v) {
			t.Errorf("IsEmptyValue(%#v) = true, want false", v)
		}
	}
}

// TestMergeLayers_EmptySkip: an empty leaf at ANY tier neither wins nor blocks —
// it falls through to the next tier down — while `false`/`0` override normally.
// The table is the merge rule's contract; the loader and the origin projection
// both resolve through it.
func TestMergeLayers_EmptySkip(t *testing.T) {
	cases := []struct {
		name   string
		lower  map[string]any
		higher map[string]any
		want   any
	}{
		{"null falls through", map[string]any{"k": "low"}, map[string]any{"k": nil}, "low"},
		{"empty string falls through", map[string]any{"k": "low"}, map[string]any{"k": ""}, "low"},
		{"empty list falls through", map[string]any{"k": "low"}, map[string]any{"k": []any{}}, "low"},
		{"empty map falls through", map[string]any{"k": "low"}, map[string]any{"k": map[string]any{}}, "low"},
		{"false is a real override", map[string]any{"k": true}, map[string]any{"k": false}, false},
		{"zero is a real override", map[string]any{"k": 42}, map[string]any{"k": 0}, 0},
		{"non-empty replaces", map[string]any{"k": "low"}, map[string]any{"k": "high"}, "high"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MergeLayers(tc.lower, tc.higher)["k"]; got != tc.want {
				t.Errorf("merged k = %#v, want %#v", got, tc.want)
			}
		})
	}

	t.Run("all-empty mapping defines nothing", func(t *testing.T) {
		merged := MergeLayers(
			map[string]any{"agent": map[string]any{"workers": "codex"}},
			map[string]any{"agent": map[string]any{"workers": nil}},
		)
		agent, _ := merged["agent"].(map[string]any)
		if agent["workers"] != "codex" {
			t.Errorf("agent.workers = %#v, want codex (an all-empty mapping falls through)", agent["workers"])
		}
	})
}

// TestCascade_EmptyProjectLeafFallsThrough: end-to-end through Load — an explicit
// null in the PROJECT file no longer shadows the system layer, while an explicit
// `false` in the SYSTEM file still overrides the project's `true` (false is a
// real value, never skipped).
func TestCascade_EmptyProjectLeafFallsThrough(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, `
dispatch:
  mode: pane
  reap_done: false
`)
	fabRoot := writeProjectConfig(t, `
dispatch:
  mode: null
  reap_done: true
`)
	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("dispatch.mode = %q, want pane (an explicit null falls through)", got)
	}
	if cfg.GetDispatchReapDone() {
		t.Error("dispatch.reap_done = true, want false (an explicit false is a real override)")
	}
}

// TestCascade_AbsentSystemFile: with no machine config file, Load returns a
// result byte-identical to the pre-cascade single-file parse (no error, no
// warning), and the project values are intact.
func TestCascade_AbsentSystemFile(t *testing.T) {
	isolateSystemConfig(t) // empty fake home ⇒ no system file
	warnings := captureWarnings(t)
	fabRoot := writeProjectConfig(t, `
true_impact_exclude:
  - docs/
dispatch:
  mode: headless
`)
	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.TrueImpactExclude) != 1 || cfg.TrueImpactExclude[0] != "docs/" {
		t.Errorf("true_impact_exclude = %v, want [docs/]", cfg.TrueImpactExclude)
	}
	if got := cfg.GetDispatchMode(); got != "headless" {
		t.Errorf("dispatch.mode = %q, want headless", got)
	}
	if w := warnings(); w != "" {
		t.Errorf("absent system file must emit no warning, got %q", w)
	}
}

// TestCascade_MalformedSystemFileFailsOpen: a malformed system file warns on
// stderr and is SKIPPED — the project-over-defaults result is returned with no
// error. Fail-open: a broken personal file must not brick the repo.
func TestCascade_MalformedSystemFileFailsOpen(t *testing.T) {
	home := isolateSystemConfig(t)
	warnings := captureWarnings(t)
	writeSystemConfig(t, home, "this: is: not: valid: yaml: [[[\n")
	fabRoot := writeProjectConfig(t, `
dispatch:
  mode: headless
`)
	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("malformed system file must be fail-open (no error), got: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "headless" {
		t.Errorf("project layer must survive a skipped system layer: dispatch.mode = %q", got)
	}
	if w := warnings(); !strings.Contains(w, "fab: warning:") || !strings.Contains(w, "malformed system config") {
		t.Errorf("expected a fail-open malformed-system warning, got %q", w)
	}
}

// TestCascade_MalformedProjectFileStillErrors: a malformed PROJECT file keeps
// today's error behavior — the parse error is returned (only the system layer is
// fail-open).
func TestCascade_MalformedProjectFileStillErrors(t *testing.T) {
	isolateSystemConfig(t)
	// A type error on a modeled key surfaces at the final unmarshal into Config.
	fabRoot := writeProjectConfig(t, "test_paths:\n  oops: true\n")
	if _, err := Load(fabRoot); err == nil {
		t.Fatal("a malformed project file must still return an error (not fail-open)")
	}
}

// TestCascade_ProjectAbsentSystemPresent: with no project file but a system file
// present, the system layer alone forms the effective config (the system layer is
// user-global and applies even where there is no project config).
func TestCascade_ProjectAbsentSystemPresent(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, `
dispatch:
  mode: pane
`)
	fabRoot := t.TempDir() // no project/config.yaml written
	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("system layer must apply with no project file: dispatch.mode = %q", got)
	}
}

// --- Environment override tier: env > system > project > defaults ---

func TestParseYAMLValue(t *testing.T) {
	t.Run("scalar", func(t *testing.T) {
		got, err := ParseYAMLValue("codex")
		if err != nil || got != "codex" {
			t.Fatalf("ParseYAMLValue scalar = %#v, %v; want codex, nil", got, err)
		}
	})
	t.Run("flow map", func(t *testing.T) {
		got, err := ParseYAMLValue("{review: {cli: codex}}")
		if err != nil {
			t.Fatalf("ParseYAMLValue flow map: %v", err)
		}
		outer, ok := got.(map[string]any)
		if !ok {
			t.Fatalf("flow map type = %T, want map[string]any", got)
		}
		review, _ := outer["review"].(map[string]any)
		if review["cli"] != "codex" {
			t.Errorf("flow map = %#v, want review.provider=codex", got)
		}
	})
	t.Run("invalid", func(t *testing.T) {
		if _, err := ParseYAMLValue("{not-closed"); err == nil {
			t.Fatal("invalid YAML must return an error")
		}
	})
}

func TestEnvNameForKey(t *testing.T) {
	for key, want := range map[string]string{
		"dispatch.mode":         "FAB_DISPATCH_MODE",
		"dispatch.column_width": "FAB_DISPATCH_COLUMN_WIDTH",
		"dispatch.min_cols":     "FAB_DISPATCH_MIN_COLS",
		"dispatch.min_rows":     "FAB_DISPATCH_MIN_ROWS",
	} {
		if got := envNameForKey(key); got != want {
			t.Errorf("envNameForKey(%q) = %q, want %q", key, got, want)
		}
	}
}

// TestEnvCascade_PrecedenceAndMapMerge covers the motivating path end-to-end:
// a scalar env override beats project/system, while the non-conflicting leaves of
// the same map from both file layers still compose beneath it.
func TestEnvCascade_PrecedenceAndMapMerge(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, `
dispatch:
  mode: headless
  min_cols: 70
`)
	fabRoot := writeProjectConfig(t, `
dispatch:
  mode: native
  column_width: 30
`)
	t.Setenv("FAB_DISPATCH_MODE", "pane")

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("dispatch.mode = %q, want pane (env wins)", got)
	}
	if got := cfg.GetDispatchMinCols(); got != 70 {
		t.Errorf("system-only dispatch.min_cols lost under env override: %d", got)
	}
	if got := cfg.GetDispatchColumnWidth(); got != 30 {
		t.Errorf("project-only dispatch.column_width lost under env override: %d", got)
	}
}

func TestEnvCascade_ProjectScopedWarnedAndUnknownIgnored(t *testing.T) {
	isolateSystemConfig(t)
	warnings := captureWarnings(t)
	fabRoot := writeProjectConfig(t, "source_paths:\n  - project-src/\n")
	t.Setenv("FAB_SOURCE_PATHS", "[private-src/]")
	t.Setenv("FAB_SOMETHING_UNKNOWN", "true")

	layers, err := LoadLayers(filepath.Join(fabRoot, "project", "config.yaml"))
	if err != nil {
		t.Fatalf("LoadLayers: %v", err)
	}
	if len(layers.Env) != 0 {
		t.Errorf("project-scoped env var must not enter env layer: %#v", layers.Env)
	}
	if got := layers.Effective["source_paths"]; fmt.Sprint(got) != "[project-src/]" {
		t.Errorf("effective source_paths = %v, want project value", got)
	}
	w := warnings()
	if !strings.Contains(w, "project-scoped environment override $FAB_SOURCE_PATHS") {
		t.Errorf("scope warning must name FAB_SOURCE_PATHS, got %q", w)
	}
	if strings.Contains(w, "FAB_SOMETHING_UNKNOWN") {
		t.Errorf("unknown FAB_* variables are not scanned and must not warn, got %q", w)
	}
}

func TestEnvCascade_MalformedFailsOpenAndEmptyIsUnset(t *testing.T) {
	isolateSystemConfig(t)
	warnings := captureWarnings(t)
	fabRoot := writeProjectConfig(t, "dispatch:\n  mode: native\n")

	t.Setenv("FAB_DISPATCH_MODE", "{not-closed")
	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("malformed env value must fail open, got: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "native" {
		t.Errorf("malformed env value must leave project value effective, got %q", got)
	}
	if w := warnings(); !strings.Contains(w, "malformed environment override $FAB_DISPATCH_MODE") {
		t.Errorf("malformed env warning missing variable name: %q", w)
	}

	// Empty is the shell-level unset convention: no warning and no null override.
	t.Setenv("FAB_DISPATCH_MODE", "")
	warnings = captureWarnings(t)
	cfg, err = Load(fabRoot)
	if err != nil {
		t.Fatalf("empty env value: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "native" {
		t.Errorf("empty env value must behave as unset, got %q", got)
	}
	if w := warnings(); w != "" {
		t.Errorf("empty env value must not warn, got %q", w)
	}
}

// TestEnvCascade_UnusableScalarWarnsAndSkips: a value that reaches the parser but
// cannot become a config value is skipped with a warning naming the variable —
// never silently. Whitespace-only text is distinct from a bare empty value (the
// shell's unset convention, which is silent), and a bare date resolves to the
// unsupported !!timestamp tag rather than to a string.
func TestEnvCascade_UnusableScalarWarnsAndSkips(t *testing.T) {
	for _, tt := range []struct{ name, envValue string }{
		{"whitespace only", "   "},
		{"timestamp-tagged scalar", "2026-01-01"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolateSystemConfig(t)
			warnings := captureWarnings(t)
			fabRoot := writeProjectConfig(t, "dispatch:\n  mode: native\n")
			t.Setenv("FAB_DISPATCH_MODE", tt.envValue)

			layers, err := LoadLayers(filepath.Join(fabRoot, "project", "config.yaml"))
			if err != nil {
				t.Fatalf("LoadLayers must fail open: %v", err)
			}
			if layers.Env != nil || layers.EnvOrigins != nil {
				t.Fatalf("unusable value must be skipped, got Env=%#v origins=%#v", layers.Env, layers.EnvOrigins)
			}

			cfg, err := Load(fabRoot)
			if err != nil {
				t.Fatalf("config loading must not error: %v", err)
			}
			if got := cfg.GetDispatchMode(); got != "native" {
				t.Errorf("unusable env value must leave project value effective, got %q", got)
			}
			if w := warnings(); !strings.Contains(w, "malformed environment override $FAB_DISPATCH_MODE") {
				t.Errorf("warning must name FAB_DISPATCH_MODE, got %q", w)
			}
		})
	}
}

func TestEnvCascade_TypeIncompatibleFailsOpen(t *testing.T) {
	tests := []struct {
		name        string
		envName     string
		envValue    string
		projectYAML string
		assertLower func(*testing.T, *Config)
	}{
		{
			name:        "boolean field rejects string",
			envName:     "FAB_DISPATCH_REAP_DONE",
			envValue:    "not-a-bool",
			projectYAML: "dispatch:\n  reap_done: false\n",
			assertLower: func(t *testing.T, cfg *Config) {
				t.Helper()
				if cfg.GetDispatchReapDone() {
					t.Error("invalid env bool must leave project reap_done=false effective")
				}
			},
		},
		{
			name:        "scalar field rejects map",
			envName:     "FAB_DISPATCH_MODE",
			envValue:    "{bogus: value}",
			projectYAML: "dispatch:\n  mode: native\n",
			assertLower: func(t *testing.T, cfg *Config) {
				t.Helper()
				if got := cfg.GetDispatchMode(); got != "native" {
					t.Errorf("invalid env map must leave the project dispatch.mode effective, got %q", got)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateSystemConfig(t)
			warnings := captureWarnings(t)
			fabRoot := writeProjectConfig(t, tt.projectYAML)
			t.Setenv(tt.envName, tt.envValue)

			layers, err := LoadLayers(filepath.Join(fabRoot, "project", "config.yaml"))
			if err != nil {
				t.Fatalf("LoadLayers must fail open: %v", err)
			}
			if layers.Env != nil || layers.EnvOrigins != nil {
				t.Fatalf("incompatible override must be skipped, got Env=%#v origins=%#v", layers.Env, layers.EnvOrigins)
			}

			cfg, err := Load(fabRoot)
			if err != nil {
				t.Fatalf("config loading must not error: %v", err)
			}
			tt.assertLower(t, cfg)
			if w := warnings(); !strings.Contains(w, "malformed environment override $"+tt.envName) {
				t.Errorf("warning must name %s, got %q", tt.envName, w)
			}
		})
	}
}

func TestEnvCascade_NoVariablesPreservesFileMerge(t *testing.T) {
	home := isolateSystemConfig(t)
	warnings := captureWarnings(t)
	writeSystemConfig(t, home, "dispatch:\n  mode: headless\n")
	fabRoot := writeProjectConfig(t, "dispatch:\n  column_width: 30\n")

	layers, err := LoadLayers(filepath.Join(fabRoot, "project", "config.yaml"))
	if err != nil {
		t.Fatalf("LoadLayers: %v", err)
	}
	if layers.Env != nil || layers.EnvOrigins != nil {
		t.Errorf("no variables set must yield nil env layer/provenance, got Env=%#v origins=%#v", layers.Env, layers.EnvOrigins)
	}
	dispatchMap, _ := layers.Effective["dispatch"].(map[string]any)
	if dispatchMap["column_width"] != 30 || dispatchMap["mode"] != "headless" {
		t.Errorf("no-env file merge changed: %#v", layers.Effective)
	}
	if w := warnings(); w != "" {
		t.Errorf("no env variables must emit no warning, got %q", w)
	}
}

// TestEnvCascade_ExplicitNullFallsThrough: an environment variable whose YAML
// parses to an empty value is UNSET at the environment tier, exactly as an empty
// leaf is at every other tier — it contributes neither an overlay leaf nor a
// provenance entry, and the layer below stays effective.
func TestEnvCascade_ExplicitNullFallsThrough(t *testing.T) {
	for _, tt := range []struct{ name, envValue string }{
		{"explicit null", "null"},
		{"empty flow list", "[]"},
		{"empty flow mapping", "{}"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolateSystemConfig(t)
			fabRoot := writeProjectConfig(t, "dispatch:\n  mode: headless\n")
			t.Setenv("FAB_DISPATCH_MODE", tt.envValue)

			layers, err := LoadLayers(filepath.Join(fabRoot, "project", "config.yaml"))
			if err != nil {
				t.Fatalf("LoadLayers: %v", err)
			}
			if _, present := layers.Env["dispatch"]; present {
				t.Fatalf("an empty environment value must contribute no overlay leaf: %#v", layers.Env)
			}
			if got := layers.EnvOrigins["dispatch.mode"]; got != "" {
				t.Fatalf("environment origin = %q, want none (the variable is unset)", got)
			}
			effective, ok := layers.Effective["dispatch"].(map[string]any)
			if !ok {
				t.Fatalf("effective dispatch layer missing: %#v", layers.Effective)
			}
			if effective["mode"] != "headless" {
				t.Fatalf("effective mode = %#v, want headless (the empty override falls through)", effective["mode"])
			}
		})
	}
}

// --- Scope enforcement (lpb5, decision 6) ---

// TestScope_PruneProjectScopedFromSystem: a project-scoped field placed in the
// system file is pruned (not applied) and a `fab: warning:` names it; a
// both-scoped field (dispatch.mode) is honored; an unknown key is ignored
// silently.
func TestScope_PruneProjectScopedFromSystem(t *testing.T) {
	home := isolateSystemConfig(t)
	warnings := captureWarnings(t)
	writeSystemConfig(t, home, `
source_paths:
  - system-only-src/
dispatch:
  mode: pane
totally_unknown_key: 42
`)
	fabRoot := writeProjectConfig(t, `
source_paths:
  - project-src/
`)
	projectPath := filepath.Join(fabRoot, "project", "config.yaml")

	// source_paths is skill-consumed (not modeled in Config), so assert on the
	// resolved LAYERS: the system layer must no longer carry source_paths after
	// pruning, and the effective source_paths must be the project's.
	layers, err := LoadLayers(projectPath)
	if err != nil {
		t.Fatalf("LoadLayers: %v", err)
	}
	if _, ok := layers.System["source_paths"]; ok {
		t.Error("source_paths (scope project) must be pruned out of the system layer")
	}
	effSrc, _ := layers.Effective["source_paths"].([]any)
	if len(effSrc) != 1 || effSrc[0] != "project-src/" {
		t.Errorf("effective source_paths = %v, want [project-src/] (project wins; system layer pruned)", layers.Effective["source_paths"])
	}

	// dispatch.mode (scope both) from the system file is honored end-to-end.
	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("both-scoped dispatch.mode must be honored from the system layer: %q", got)
	}

	w := warnings()
	wantWarn := `fab: warning: ignoring project-scoped field "source_paths"`
	if !strings.Contains(w, wantWarn) {
		t.Errorf("expected scope-pruning warning %q, got %q", wantWarn, w)
	}
	// The unknown key must NOT produce a warning (ignored silently).
	if strings.Contains(w, "totally_unknown_key") {
		t.Errorf("unknown system key must be ignored silently, but a warning mentioned it: %q", w)
	}
}

// TestScope_PruneAllProjectScopedFields walks every project-scoped top-level key
// through the pruner and asserts each is dropped with a NAMED warning, while the
// both-scoped key survives. The enumeration must track configscope.keyScopes:
// a project-scoped key added there without being added here is silently
// untested (consolidate, 4v91). fab_version is not a config key (it lives in
// fab/.fab-version, 260708-j0qm), so a stale system-file fab_version: is an inert
// unknown key — left in place SILENTLY like any other unknown key (nothing
// unmarshals it, so it can never bleed into a repo's resolved version).
func TestScope_PruneAllProjectScopedFields(t *testing.T) {
	warnings := captureWarnings(t)
	m := map[string]any{
		"project":             map[string]any{"name": "x"},
		"source_paths":        []any{"a"},
		"test_paths":          []any{"b"},
		"true_impact_exclude": []any{"c"},
		"checklist":           map[string]any{"extra_categories": []any{"d"}},
		"consolidate":         map[string]any{"detectors": []any{"jscpd {paths}"}},
		"stage_hooks":         map[string]any{"apply": map[string]any{"pre": "x"}},
		"fab_version":         "1.0.0", // not a config key — an inert unknown key
		"dispatch":            map[string]any{"mode": "pane"},
	}
	pruneProjectScoped(m, "/fake/system.yaml")

	for _, gone := range []string{"project", "source_paths", "test_paths", "true_impact_exclude", "checklist", "consolidate", "stage_hooks"} {
		if _, ok := m[gone]; ok {
			t.Errorf("project-scoped key %q must be pruned from the system layer", gone)
		}
		wantWarn := fmt.Sprintf("fab: warning: ignoring project-scoped field %q", gone)
		if !strings.Contains(warnings(), wantWarn) {
			t.Errorf("expected pruning warning %q, got %q", wantWarn, warnings())
		}
	}
	for _, kept := range []string{"dispatch"} {
		if _, ok := m[kept]; !ok {
			t.Errorf("both-scoped key %q must survive in the system layer", kept)
		}
	}
	// fab_version is an unknown key (not scoped): left in place silently, no warning.
	// It cannot bleed into the resolved version because Config.FabVersion is
	// tagged `yaml:"-"` and nothing unmarshals it.
	if _, ok := m["fab_version"]; !ok {
		t.Error("an unknown system-file key (fab_version) must be left in place, like any unrecognized key")
	}
	if strings.Contains(warnings(), "fab_version") {
		t.Errorf("an unknown key must be ignored silently (no warning), got %q", warnings())
	}
	if c := strings.Count(warnings(), "fab: warning:"); c != 7 {
		t.Errorf("expected 7 pruning warnings (one per project-scoped key), got %d", c)
	}
}

// TestScope_SystemFabVersionDoesNotBleedIntoResolvedConfig is the end-to-end guard
// that a fab_version in the system file never becomes the repo's Config.FabVersion:
// fab_version is not a config key (Config.FabVersion is `yaml:"-"`), so it is an
// inert unknown key that nothing unmarshals — the resolved version comes only from
// fab/.fab-version.
func TestScope_SystemFabVersionDoesNotBleedIntoResolvedConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sysDir := filepath.Join(home, ".config", "fab-kit")
	if err := os.MkdirAll(sysDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sysDir, "config.yaml"), []byte("fab_version: 9.9.9\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A project file with no fab_version and no fab/.fab-version sibling.
	fabRoot := filepath.Join(t.TempDir(), "fab")
	if err := os.MkdirAll(filepath.Join(fabRoot, "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fabRoot, "project", "config.yaml"), []byte("project:\n  name: t\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetFabVersion(); got != "" {
		t.Errorf("a system-file fab_version must not bleed into the resolved version, got %q", got)
	}
}

// ---------------------------------------------------------------------------
// dispatch.mode — the preferred descent-ladder rung (scope `both`).
// ---------------------------------------------------------------------------

// TestLoad_DispatchMode: valid values parse verbatim; absent resolves to native.
func TestLoad_DispatchMode(t *testing.T) {
	isolateSystemConfig(t)
	for _, mode := range []string{"pane", "native", "headless"} {
		fabRoot := writeProjectConfig(t, "dispatch:\n  mode: "+mode+"\n")
		cfg, err := Load(fabRoot)
		if err != nil {
			t.Fatalf("Load(%s): %v", mode, err)
		}
		if got := cfg.GetDispatchMode(); got != mode {
			t.Errorf("dispatch.mode %q resolved %q", mode, got)
		}
	}

	bareRoot := writeProjectConfig(t, "project:\n  name: t\n")
	bare, err := Load(bareRoot)
	if err != nil {
		t.Fatalf("Load (bare): %v", err)
	}
	if got := bare.GetDispatchMode(); got != DefaultDispatchMode {
		t.Errorf("absent dispatch.mode = %q, want %q", got, DefaultDispatchMode)
	}
}

// TestCascade_DispatchModeFromSystemLayer: `dispatch` is scope `both`, so a
// machine-wide preference set once in ~/.fab-kit/config.yaml reaches a repo whose
// project config never mentions it (the requirement the scope exists for — a
// project-scoped key would be PRUNED from the system layer with a warning).
func TestCascade_DispatchModeFromSystemLayer(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch:\n  mode: pane\n")
	fabRoot := writeProjectConfig(t, "project:\n  name: t\n")

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("system-layer dispatch.mode = %q, want pane", got)
	}
}

// TestCascade_DispatchModeSystemWins: the system layer beats the project layer —
// the machine-wide preference is what a preference-class key resolves to,
// whichever value the repo's file happens to set.
func TestCascade_DispatchModeSystemWins(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch:\n  mode: pane\n")
	root := writeProjectConfig(t, "dispatch:\n  mode: headless\n")
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("dispatch.mode = %q, want system pane over project headless", got)
	}
}

// TestGetDispatchMode_NilEmptyAndInvalid: the accessor is nil-safe and invalid
// values warn and fail open to the default.
func TestGetDispatchMode_NilEmptyAndInvalid(t *testing.T) {
	var nilCfg *Config
	if got := nilCfg.GetDispatchMode(); got != DefaultDispatchMode {
		t.Errorf("nil-config mode = %q, want %q", got, DefaultDispatchMode)
	}
	if got := (&Config{}).GetDispatchMode(); got != DefaultDispatchMode {
		t.Errorf("empty-config mode = %q, want %q", got, DefaultDispatchMode)
	}

	old := warnw
	var warnings bytes.Buffer
	warnw = &warnings
	t.Cleanup(func() { warnw = old })
	cfg := &Config{Dispatch: DispatchConfig{Mode: "sideways"}}
	if got := cfg.GetDispatchMode(); got != DefaultDispatchMode {
		t.Errorf("invalid mode = %q, want %q", got, DefaultDispatchMode)
	}
	want := "fab: warning: invalid dispatch.mode \"sideways\"; using \"native\"\n"
	if got := warnings.String(); got != want {
		t.Errorf("warning = %q, want %q", got, want)
	}
}

// TestGetDispatchMode_InvalidWithNilWriterDoesNotPanic: production leaves warnw
// nil (nil means os.Stderr, resolved at call time). The accessor's warning must go
// through warnf like every other site — a direct Fprintf to the nil writer was a
// nil-pointer panic on any machine with a bad dispatch.mode. Every other test in
// this package assigns warnw, which is how the regression went unseen.
func TestGetDispatchMode_InvalidWithNilWriterDoesNotPanic(t *testing.T) {
	prevWarnw, prevStderr := warnw, os.Stderr
	warnw = nil
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	t.Cleanup(func() { warnw, os.Stderr = prevWarnw, prevStderr })

	cfg := &Config{Dispatch: DispatchConfig{Mode: "weird"}}
	got := cfg.GetDispatchMode()
	w.Close()
	var captured bytes.Buffer
	if _, err := captured.ReadFrom(r); err != nil {
		t.Fatal(err)
	}
	if got != DefaultDispatchMode {
		t.Errorf("invalid mode = %q, want %q", got, DefaultDispatchMode)
	}
	want := "fab: warning: invalid dispatch.mode \"weird\"; using \"native\"\n"
	if captured.String() != want {
		t.Errorf("stderr = %q, want %q", captured.String(), want)
	}
}

// ---------------------------------------------------------------------------
// dispatch.column_width — the pane-worker column width (scope `both`).
// ---------------------------------------------------------------------------

// TestLoad_DispatchColumnWidth: an in-range value parses and is reported verbatim;
// every out-of-range value — including an ABSENT key, which yaml cannot distinguish
// from an explicit 0 — resolves to DefaultDispatchColumnWidth. 0 and 100 are the
// degenerate widths the fallback exists for (0 gives the worker nothing, 100 leaves
// the dispatching agent nothing).
func TestLoad_DispatchColumnWidth(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"in-range value parses", "dispatch:\n  column_width: 20\n", 20},
		{"absent key ⇒ default", "project:\n  name: t\n", DefaultDispatchColumnWidth},
		{"absent width beside a live mode ⇒ default", "dispatch:\n  mode: pane\n", DefaultDispatchColumnWidth},
		{"explicit 0 reads as unset ⇒ default", "dispatch:\n  column_width: 0\n", DefaultDispatchColumnWidth},
		{"negative ⇒ default", "dispatch:\n  column_width: -10\n", DefaultDispatchColumnWidth},
		{"100 leaves the dispatcher nothing ⇒ default", "dispatch:\n  column_width: 100\n", DefaultDispatchColumnWidth},
		{"over 100 ⇒ default", "dispatch:\n  column_width: 250\n", DefaultDispatchColumnWidth},
		{"1 is in range", "dispatch:\n  column_width: 1\n", 1},
		{"99 is in range", "dispatch:\n  column_width: 99\n", 99},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateSystemConfig(t)
			fabRoot := writeProjectConfig(t, tt.body)
			cfg, err := Load(fabRoot)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := cfg.GetDispatchColumnWidth(); got != tt.want {
				t.Errorf("GetDispatchColumnWidth() = %d, want %d (config %q)", got, tt.want, tt.body)
			}
		})
	}
}

// TestCascade_DispatchColumnWidthFromSystemLayer: `dispatch` is scope `both`, so a
// personal column width set once in ~/.fab-kit/config.yaml reaches every repo — the
// whole point of the scope (a project-scoped key would be PRUNED from the system
// layer with a warning). It also OUTRANKS a project-file value.
func TestCascade_DispatchColumnWidthFromSystemLayer(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch:\n  column_width: 25\n")
	fabRoot := writeProjectConfig(t, "project:\n  name: t\n")

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchColumnWidth(); got != 25 {
		t.Errorf("system-layer column_width = %d, want 25 (scope `both`, not pruned)", got)
	}

	home2 := isolateSystemConfig(t)
	writeSystemConfig(t, home2, "dispatch:\n  column_width: 25\n")
	projRoot := writeProjectConfig(t, "dispatch:\n  column_width: 35\n")
	cfg2, err := Load(projRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg2.GetDispatchColumnWidth(); got != 25 {
		t.Errorf("column_width = %d, want the system's 25 to beat the project's 35", got)
	}
}

// TestGetDispatchColumnWidth_NilAndEmptyConfig: the accessor is nil-safe and reports
// the built-in default for a zero Config — the value every caller falls back to when
// config could not be loaded at all.
func TestGetDispatchColumnWidth_NilAndEmptyConfig(t *testing.T) {
	var nilCfg *Config
	if got := nilCfg.GetDispatchColumnWidth(); got != DefaultDispatchColumnWidth {
		t.Errorf("nil-config GetDispatchColumnWidth() = %d, want %d", got, DefaultDispatchColumnWidth)
	}
	if got := (&Config{}).GetDispatchColumnWidth(); got != DefaultDispatchColumnWidth {
		t.Errorf("empty-config GetDispatchColumnWidth() = %d, want %d", got, DefaultDispatchColumnWidth)
	}
}

// ---------------------------------------------------------------------------
// dispatch.min_cols / dispatch.min_rows — the pane-split geometry floor (scope `both`).
// ---------------------------------------------------------------------------

// TestLoad_DispatchMinCols: a positive value parses and is reported verbatim; an
// ABSENT key, 0, or a negative resolves to DefaultDispatchMinCols (an absent yaml
// int is indistinguishable from an explicit 0). Unlike column_width there is NO
// upper bound — a floor larger than any window simply always demotes to the
// manually-sized window shape.
func TestLoad_DispatchMinCols(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"positive value parses", "dispatch:\n  min_cols: 100\n", 100},
		{"absent key ⇒ default", "project:\n  name: t\n", DefaultDispatchMinCols},
		{"absent width beside a live mode ⇒ default", "dispatch:\n  mode: pane\n", DefaultDispatchMinCols},
		{"explicit 0 reads as unset ⇒ default", "dispatch:\n  min_cols: 0\n", DefaultDispatchMinCols},
		{"negative ⇒ default", "dispatch:\n  min_cols: -10\n", DefaultDispatchMinCols},
		{"very large floor parses (no upper clamp)", "dispatch:\n  min_cols: 500\n", 500},
		{"1 is valid", "dispatch:\n  min_cols: 1\n", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateSystemConfig(t)
			fabRoot := writeProjectConfig(t, tt.body)
			cfg, err := Load(fabRoot)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := cfg.GetDispatchMinCols(); got != tt.want {
				t.Errorf("GetDispatchMinCols() = %d, want %d (config %q)", got, tt.want, tt.body)
			}
		})
	}
}

// TestLoad_DispatchMinRows: same validation posture as min_cols — positive values
// pass verbatim, absent/zero/negative resolve to DefaultDispatchMinRows.
func TestLoad_DispatchMinRows(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"positive value parses", "dispatch:\n  min_rows: 30\n", 30},
		{"absent key ⇒ default", "project:\n  name: t\n", DefaultDispatchMinRows},
		{"absent height beside a live sibling ⇒ default", "dispatch:\n  min_cols: 100\n", DefaultDispatchMinRows},
		{"explicit 0 reads as unset ⇒ default", "dispatch:\n  min_rows: 0\n", DefaultDispatchMinRows},
		{"negative ⇒ default", "dispatch:\n  min_rows: -5\n", DefaultDispatchMinRows},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateSystemConfig(t)
			fabRoot := writeProjectConfig(t, tt.body)
			cfg, err := Load(fabRoot)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := cfg.GetDispatchMinRows(); got != tt.want {
				t.Errorf("GetDispatchMinRows() = %d, want %d (config %q)", got, tt.want, tt.body)
			}
		})
	}
}

// TestGetDispatchMinColsRows_NilAndEmptyConfig: both accessors are nil-safe and
// report the built-in defaults for a zero Config — the values every caller falls
// back to when config could not be loaded at all.
func TestGetDispatchMinColsRows_NilAndEmptyConfig(t *testing.T) {
	var nilCfg *Config
	if got := nilCfg.GetDispatchMinCols(); got != DefaultDispatchMinCols {
		t.Errorf("nil-config GetDispatchMinCols() = %d, want %d", got, DefaultDispatchMinCols)
	}
	if got := nilCfg.GetDispatchMinRows(); got != DefaultDispatchMinRows {
		t.Errorf("nil-config GetDispatchMinRows() = %d, want %d", got, DefaultDispatchMinRows)
	}
	if got := (&Config{}).GetDispatchMinCols(); got != DefaultDispatchMinCols {
		t.Errorf("empty-config GetDispatchMinCols() = %d, want %d", got, DefaultDispatchMinCols)
	}
	if got := (&Config{}).GetDispatchMinRows(); got != DefaultDispatchMinRows {
		t.Errorf("empty-config GetDispatchMinRows() = %d, want %d", got, DefaultDispatchMinRows)
	}
}

// TestCascade_DispatchMinColsFromSystemLayer: `dispatch` is scope `both`, so a
// personal floor set once in ~/.fab-kit/config.yaml reaches every repo and OUTRANKS
// a project-file value (the TestCascade_DispatchColumnWidthFromSystemLayer
// precedent).
func TestCascade_DispatchMinColsFromSystemLayer(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch:\n  min_cols: 100\n  min_rows: 30\n")
	fabRoot := writeProjectConfig(t, "dispatch:\n  min_cols: 60\n")

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMinCols(); got != 100 {
		t.Errorf("system-layer min_cols = %d, want 100 (scope `both`, not pruned)", got)
	}
	if got := cfg.GetDispatchMinRows(); got != 30 {
		t.Errorf("system-layer min_rows = %d, want 30 (scope `both`, not pruned)", got)
	}
}

// ---------------------------------------------------------------------------
// dispatch.reap_done — done-worker pane reaping (scope `both`, default TRUE).
// ---------------------------------------------------------------------------

// TestLoad_DispatchReapDone: the default-TRUE knob is the one dispatch field whose
// Go zero value means the OPPOSITE of its default, which is why it is modeled as a
// *bool. The table pins the property that motivates the pointer: an absent key and
// an explicit `false` must NOT resolve alike.
func TestLoad_DispatchReapDone(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"absent dispatch block ⇒ default true", "project:\n  name: t\n", true},
		{"absent key beside a live sibling ⇒ default true", "dispatch:\n  mode: pane\n", true},
		{"explicit true parses", "dispatch:\n  reap_done: true\n", true},
		{"explicit false parses (NOT collapsed into absent)", "dispatch:\n  reap_done: false\n", false},
		{"explicit false beside the siblings", "dispatch:\n  mode: pane\n  column_width: 20\n  reap_done: false\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateSystemConfig(t)
			fabRoot := writeProjectConfig(t, tt.body)
			cfg, err := Load(fabRoot)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := cfg.GetDispatchReapDone(); got != tt.want {
				t.Errorf("GetDispatchReapDone() = %v, want %v (config %q)", got, tt.want, tt.body)
			}
		})
	}
}

// TestCascade_DispatchReapDoneFromSystemLayer: `dispatch` is scope `both`, so the
// opt-OUT set once in ~/.fab-kit/config.yaml reaches a repo whose project config
// never mentions it — the whole point of the scope for a preference this personal
// (a project-scoped key would be PRUNED from the system layer with a warning). It
// also OUTRANKS a project-file value, in both directions — `false` is a real value
// and is never skipped as "empty".
func TestCascade_DispatchReapDoneFromSystemLayer(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch:\n  reap_done: false\n")
	fabRoot := writeProjectConfig(t, "project:\n  name: t\n")

	cfg, err := Load(fabRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.GetDispatchReapDone() {
		t.Error("a system-layer dispatch.reap_done: false must be honored (scope `both`, not pruned)")
	}

	home2 := isolateSystemConfig(t)
	writeSystemConfig(t, home2, "dispatch:\n  reap_done: false\n")
	onRoot := writeProjectConfig(t, "dispatch:\n  reap_done: true\n")
	cfg2, err := Load(onRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg2.GetDispatchReapDone() {
		t.Error("a system `false` must beat a project `true`")
	}

	home3 := isolateSystemConfig(t)
	writeSystemConfig(t, home3, "dispatch:\n  reap_done: true\n")
	offRoot := writeProjectConfig(t, "dispatch:\n  reap_done: false\n")
	cfg3, err := Load(offRoot)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg3.GetDispatchReapDone() {
		t.Error("a system `true` must beat a project `false`")
	}
}

// TestGetDispatchReapDone_NilAndEmptyConfig: the accessor is nil-safe in BOTH senses
// — a nil *Config and a present Config whose ReapDone pointer is nil — and reports
// the built-in default for each. This is the case a plain bool would have gotten
// wrong (it would report false, the opposite of the default).
func TestGetDispatchReapDone_NilAndEmptyConfig(t *testing.T) {
	var nilCfg *Config
	if got := nilCfg.GetDispatchReapDone(); got != DefaultDispatchReapDone {
		t.Errorf("nil-config GetDispatchReapDone() = %v, want %v", got, DefaultDispatchReapDone)
	}
	if got := (&Config{}).GetDispatchReapDone(); got != DefaultDispatchReapDone {
		t.Errorf("empty-config GetDispatchReapDone() = %v, want %v", got, DefaultDispatchReapDone)
	}
	no := false
	if (&Config{Dispatch: DispatchConfig{ReapDone: &no}}).GetDispatchReapDone() {
		t.Error("an explicitly-false ReapDone pointer must report false")
	}
}

func TestLoad_LegacyAutopilotBlockIgnored(t *testing.T) {
	isolateSystemConfig(t)
	fabRoot := writeProjectConfig(t, "project:\n  name: t\nautopilot:\n  merge_mode: stacked-prs\n")
	if _, err := Load(fabRoot); err != nil {
		t.Fatalf("Load with legacy autopilot block: %v", err)
	}
}

// --- Project-free cascade (LoadNoProject / LoadLayersNoProject) ---------------
//
// A CONFIG-ONLY command (fab dispatch resolve, fab config show) run
// outside any fab/ project resolves env > system > built-in defaults. These pin
// that the upper tiers still apply with NO project tier — the whole point, since
// a machine-wide preference must not need a project to take effect.

// TestLoadNoProject_AppliesSystemLayer: the system file wins with no project.
func TestLoadNoProject_AppliesSystemLayer(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch:\n  mode: pane\n  column_width: 30\n")

	cfg := LoadNoProject()
	if got := cfg.Dispatch.Mode; got != "pane" {
		t.Errorf("dispatch.mode = %q, want the system layer's %q with no project tier", got, "pane")
	}
	if got := cfg.Dispatch.ColumnWidth; got != 30 {
		t.Errorf("dispatch.column_width = %d, want the system layer's 30 with no project tier", got)
	}
}

// TestLoadNoProject_EnvOutranksSystem: tier order is preserved without a project.
func TestLoadNoProject_EnvOutranksSystem(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch:\n  mode: pane\n")
	t.Setenv("FAB_DISPATCH_MODE", "headless")

	if got := LoadNoProject().Dispatch.Mode; got != "headless" {
		t.Errorf("dispatch.mode = %q, want the env layer's %q to outrank the system layer", got, "headless")
	}
}

// TestLoadNoProject_NoSystemFileIsZeroConfig: absent system file + absent project
// is the zero config, not an error — the built-in defaults tier then supplies
// every value at its point of use.
func TestLoadNoProject_NoSystemFileIsZeroConfig(t *testing.T) {
	isolateSystemConfig(t)

	cfg := LoadNoProject()
	if cfg == nil {
		t.Fatal("LoadNoProject() = nil, want a usable zero config")
	}
	if cfg.Dispatch.Mode != "" {
		t.Errorf("LoadNoProject() = %+v, want the zero config when no system file exists", cfg)
	}
	if cfg.StageHooks == nil {
		t.Error("StageHooks map is nil — the zero config must stay nil-safe for map writes")
	}
}

// TestLoadNoProject_LeavesFabVersionEmpty: .fab-version is a per-project pin, and
// there is no project here. Preflight's staleness check skips an empty value.
func TestLoadNoProject_LeavesFabVersionEmpty(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch:\n  mode: pane\n")

	if got := LoadNoProject().FabVersion; got != "" {
		t.Errorf("FabVersion = %q, want empty — there is no project to pin a version", got)
	}
}

// TestLoadLayersNoProject_HasNoProjectTier: the provenance surface reports an
// absent project layer (nil map, "" path) while still carrying system and env.
func TestLoadLayersNoProject_HasNoProjectTier(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch:\n  mode: pane\n")

	layers := LoadLayersNoProject()
	if layers.ProjectPath != "" || layers.Project != nil {
		t.Errorf("project tier = {%q, %v}, want absent", layers.ProjectPath, layers.Project)
	}
	if layers.System == nil {
		t.Error("system layer is nil — it must still load with no project")
	}
	if layers.Effective["dispatch"] == nil {
		t.Errorf("Effective = %v, want the system layer merged in", layers.Effective)
	}
}

// TestLoadNoProject_IncompatibleSystemLayerKeepsEnv: a system file that is valid
// YAML but Config-INCOMPATIBLE (a scalar where a map belongs) cannot be caught by
// loadSystemLayer, which decodes into map[string]any — it only surfaces at
// unmarshal. Per the loader's fail-open contract that must warn and drop the
// system layer, NOT discard valid FAB_* env overrides alongside it.
func TestLoadNoProject_IncompatibleSystemLayerKeepsEnv(t *testing.T) {
	home := isolateSystemConfig(t)
	writeSystemConfig(t, home, "dispatch: not-a-mapping\n")
	t.Setenv("FAB_DISPATCH_MODE", "headless")

	cfg := LoadNoProject()
	if cfg == nil {
		t.Fatal("LoadNoProject() = nil on an incompatible system layer — config must never brick")
	}
	if got := cfg.Dispatch.Mode; got != "headless" {
		t.Errorf("dispatch.mode = %q, want the env layer's %q to survive the bad system layer", got, "headless")
	}
}

// TestCascade_LegacySystemFileStillApplies: for one release the old
// ~/.fab-kit/config.yaml is still read when the new file is absent, scope pruning
// included (the read-cascade table itself is pinned in systempath_test.go).
func TestCascade_LegacySystemFileStillApplies(t *testing.T) {
	home := isolateSystemConfig(t)
	warnings := captureWarnings(t)
	ResetSystemNotices()
	legacyDir := filepath.Join(home, ".fab-kit")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "config.yaml"), []byte("dispatch:\n  mode: pane\nsource_paths:\n  - sys/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(writeProjectConfig(t, "dispatch:\n  mode: headless\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.GetDispatchMode(); got != "pane" {
		t.Errorf("dispatch.mode = %q, want the legacy system file's pane", got)
	}
	if w := warnings(); !strings.Contains(w, "ignoring project-scoped field \"source_paths\"") {
		t.Errorf("scope pruning must apply to the legacy file too, got %q", w)
	}
}
