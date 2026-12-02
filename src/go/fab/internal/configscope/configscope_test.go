package configscope

import "testing"

// TestScopeFor pins the decision-6 taxonomy (config-upgrade.md): dispatch
// is preference-class (`both`); every other top-level key is semantics-class
// (`project`); an unknown key reports (_, false). The cascade loader keys on this
// table to prune project-scoped fields out of the system layer, so the taxonomy
// is single-sourced here and this test guards it.
func TestScopeFor(t *testing.T) {
	want := map[string]Scope{
		"project":             ScopeProject,
		"source_paths":        ScopeProject,
		"test_paths":          ScopeProject,
		"true_impact_exclude": ScopeProject,
		"checklist":           ScopeProject,
		"consolidate":         ScopeProject,
		"dispatch":            ScopeBoth,
		"stage_hooks":         ScopeProject,
		"docs_index":          ScopeProject,
	}
	for key, wantScope := range want {
		got, ok := ScopeFor(key)
		if !ok {
			t.Errorf("ScopeFor(%q) reported unknown, want %q", key, wantScope)
			continue
		}
		if got != wantScope {
			t.Errorf("ScopeFor(%q) = %q, want %q", key, got, wantScope)
		}
	}

	// fab_version left config.yaml for the plain-text sibling fab/.fab-version
	// (260708-j0qm), so it is no longer a config key — ScopeFor reports it unknown.
	// A stale `fab_version:` in either config file is then an inert unknown key,
	// ignored silently like any other unrecognized key (Config.FabVersion is
	// tagged `yaml:"-"`, so nothing unmarshals it into the resolved version).
	// The retired agent keys are unknown too: gig owns agent choice.
	for _, retired := range []string{"agent", "agent_presets", "clis", "providers"} {
		if s, ok := ScopeFor(retired); ok {
			t.Errorf("ScopeFor(%q) = (%q, true), want unknown — the key is retired", retired, s)
		}
	}
	if s, ok := ScopeFor("fab_version"); ok {
		t.Errorf("ScopeFor(\"fab_version\") = (%q, true), want unknown after the .fab-version relocation", s)
	}
}

func TestDottedKeys(t *testing.T) {
	want := []string{
		"project.name",
		"project.description",
		"project.linear_workspace",
		"source_paths",
		"test_paths",
		"true_impact_exclude",
		"checklist.extra_categories",
		"consolidate.detectors",
		"dispatch.mode",
		"dispatch.column_width",
		"dispatch.min_cols",
		"dispatch.min_rows",
		"dispatch.reap_done",
		"docs_index.roots",
		"stage_hooks",
	}
	got := DottedKeys()
	if len(got) != len(want) {
		t.Fatalf("DottedKeys() has %d keys, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("DottedKeys()[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	got[0] = "mutated"
	if again := DottedKeys(); again[0] != want[0] {
		t.Errorf("DottedKeys returned mutable package state: first key = %q, want %q", again[0], want[0])
	}
}

// TestScopeFor_Unknown: an unrecognized top-level key reports (_, false). The
// loader treats such a key as ignored-silently (matching project-file behavior),
// so the bool — not a default scope — is what a caller keys on.
func TestScopeFor_Unknown(t *testing.T) {
	if s, ok := ScopeFor("no_such_key"); ok {
		t.Errorf("ScopeFor(unknown) = (%q, true), want (_, false)", s)
	}
}

// TestValid: Valid accepts exactly the three known scope values and rejects
// anything else (the configref registry lint relies on this).
func TestValid(t *testing.T) {
	for _, s := range []Scope{ScopeProject, ScopeSystem, ScopeBoth} {
		if !Valid(s) {
			t.Errorf("Valid(%q) = false, want true", s)
		}
	}
	for _, s := range []Scope{"", "Project", "user", "global"} {
		if Valid(s) {
			t.Errorf("Valid(%q) = true, want false", s)
		}
	}
}
