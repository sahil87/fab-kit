package agent

import (
	"reflect"
	"sort"
	"testing"
)

// TestGigStageRoleMap pins the fixed stage → gig role map. The map is Go policy
// (not user-overridable); the spec table in docs/specs/stage-models.md still
// describes fab's retired roles and is rewritten by F2, so this guard covers
// the Go map alone.
func TestGigStageRoleMap(t *testing.T) {
	want := map[string]string{
		"intake":    "session",
		"apply":     "worker",
		"review-pr": "worker",
		"review":    "review",
		"hydrate":   "worker",
		"ship":      "quick",
	}
	for stage, role := range want {
		got, ok := GigRoleForStage(stage)
		if !ok || got != role {
			t.Errorf("GigRoleForStage(%q) = %q, %v; want %q", stage, got, ok, role)
		}
	}
	if _, ok := GigRoleForStage("nope"); ok {
		t.Error("GigRoleForStage(nope) reported ok")
	}
	names := StageNames()
	wantNames := make([]string, 0, len(want))
	for s := range want {
		wantNames = append(wantNames, s)
	}
	sort.Strings(wantNames)
	if !reflect.DeepEqual(names, wantNames) {
		t.Errorf("StageNames() = %v, want %v", names, wantNames)
	}
}

func TestGigRole_AliasesStagesAndPassthrough(t *testing.T) {
	cases := []struct {
		selector, role, kind string
	}{
		// bare selector → session
		{"", "session", "role"},
		// one-release aliases (role-alias first)
		{"default", "session", "role"},
		{"operator", "session", "role"},
		{"doing", "worker", "role"},
		{"fast", "quick", "role"},
		{"hydrate", "worker", "role"},
		// gig roles pass through unchanged
		{"session", "session", "role"},
		{"worker", "worker", "role"},
		{"review", "review", "role"},
		{"quick", "quick", "role"},
		// stages
		{"intake", "session", "stage"},
		{"apply", "worker", "stage"},
		{"review-pr", "worker", "stage"},
		{"ship", "quick", "stage"},
		// unknown names pass through; gig warns and resolves them as a worker
		{"scribe", "scribe", "role"},
	}
	for _, c := range cases {
		role, kind := GigRole(c.selector)
		if role != c.role || kind != c.kind {
			t.Errorf("GigRole(%q) = (%q, %q), want (%q, %q)", c.selector, role, kind, c.role, c.kind)
		}
	}
}
