package configref

import (
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
)

// TestDefaultsMap_ProjectsEveryDefaultBearingRow: the projection nests each
// non-nil row Default under its dotted key and merges the subtrees, so a
// top-level key documented by SEVERAL rows (dispatch: mode + column_width + ...)
// contributes all of them rather than stopping at the first.
func TestDefaultsMap_ProjectsEveryDefaultBearingRow(t *testing.T) {
	defaults, err := DefaultsMap()
	if err != nil {
		t.Fatalf("DefaultsMap: %v", err)
	}
	dispatchMap, ok := defaults["dispatch"].(map[string]any)
	if !ok {
		t.Fatalf("dispatch subtree missing: %#v", defaults["dispatch"])
	}
	if dispatchMap["mode"] != config.DefaultDispatchMode {
		t.Errorf("dispatch.mode default = %#v, want %q", dispatchMap["mode"], config.DefaultDispatchMode)
	}
	for _, leaf := range []string{"column_width", "min_cols", "min_rows", "reap_done"} {
		if _, ok := dispatchMap[leaf]; !ok {
			t.Errorf("dispatch.%s default missing from %#v", leaf, dispatchMap)
		}
	}
	// The retired agent rows contribute nothing: gig owns agent choice.
	for _, retired := range []string{"agent", "clis", "agent_presets"} {
		if _, present := defaults[retired]; present {
			t.Errorf("retired key %q must not appear in the defaults projection: %#v", retired, defaults[retired])
		}
	}
	// A row with no built-in default contributes nothing (the empty-default
	// convention — its rendered example is not a default).
	if _, present := defaults["source_paths"]; present {
		t.Errorf("source_paths has no built-in default and must not appear: %#v", defaults["source_paths"])
	}
}
