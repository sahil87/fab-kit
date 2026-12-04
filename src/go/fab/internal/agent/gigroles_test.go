package agent

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// TestGigStageRoleMap pins the fixed stage → gig role map. The map is Go policy
// (not user-overridable); docs/specs/stage-models.md mirrors it and
// TestStageRoleTableMatchesSpec guards the mirror.
func TestGigStageRoleMap(t *testing.T) {
	want := map[string]string{
		"intake":    "session",
		"apply":     "worker",
		"review-pr": "worker",
		"review":    "review",
		"hydrate":   "worker",
		"ship":      "fast",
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

func TestGigRole_StagesAndShippedRolesOnly(t *testing.T) {
	cases := []struct {
		selector, role, kind string
	}{
		// the four gig roles fab uses pass through as themselves
		{"session", "session", "role"},
		{"worker", "worker", "role"},
		{"review", "review", "stage"}, // both a stage and a role, the same gig role either way; the stage name wins
		{"fast", "fast", "role"},
		// stages
		{"intake", "session", "stage"},
		{"apply", "worker", "stage"},
		{"review-pr", "worker", "stage"},
		{"hydrate", "worker", "stage"},
		{"ship", "fast", "stage"},
	}
	for _, c := range cases {
		role, kind, ok := GigRole(c.selector)
		if !ok || role != c.role || kind != c.kind {
			t.Errorf("GigRole(%q) = (%q, %q, %v), want (%q, %q, true)", c.selector, role, kind, ok, c.role, c.kind)
		}
	}
}

// TestGigRole_RetiredAliasesAndUnknownNamesAreNotSelectors: fab's retired role
// names (default, operator, doing) and anything else (quick included) are not
// selectors, so they can never reach gig as a role.
func TestGigRole_RetiredAliasesAndUnknownNamesAreNotSelectors(t *testing.T) {
	for _, selector := range []string{"", "default", "operator", "doing", "quick", "scribe", "Apply"} {
		if role, kind, ok := GigRole(selector); ok {
			t.Errorf("GigRole(%q) = (%q, %q, true), want not ok", selector, role, kind)
		}
	}
}

func TestSelectorHelpNamesEveryStageAndRole(t *testing.T) {
	help := SelectorHelp()
	for _, name := range append(StageNames(), GigRoleNames()...) {
		if !strings.Contains(help, name) {
			t.Errorf("SelectorHelp() = %q, missing %q", help, name)
		}
	}
}
