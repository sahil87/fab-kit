package config

import (
	"testing"

	"gopkg.in/yaml.v3"

	fabroot "github.com/sahil87/fab-kit/src/go/fab"
)

// TestDefaultsFileHoldsOnlyDispatch: defaults.yaml carries the dispatch: block and
// nothing else. The agent:, agent_presets: and clis: blocks went with fab's agent
// config — gig owns agent choice now.
func TestDefaultsFileHoldsOnlyDispatch(t *testing.T) {
	var top map[string]any
	if err := yaml.Unmarshal(fabroot.DefaultsYAML, &top); err != nil {
		t.Fatalf("defaults.yaml does not parse: %v", err)
	}
	if len(top) != 1 || top["dispatch"] == nil {
		keys := make([]string, 0, len(top))
		for k := range top {
			keys = append(keys, k)
		}
		t.Errorf("defaults.yaml top-level keys = %v, want exactly [dispatch]", keys)
	}
}

// TestDefaultsFileDispatchBlockIsPinned pins the built-in dispatch values: the
// deliberate-change guard for the single value source.
func TestDefaultsFileDispatchBlockIsPinned(t *testing.T) {
	var defaults struct {
		Dispatch DispatchConfig `yaml:"dispatch"`
	}
	if err := yaml.Unmarshal(fabroot.DefaultsYAML, &defaults); err != nil {
		t.Fatal(err)
	}
	d := defaults.Dispatch
	if d.Mode != "native" || d.ColumnWidth != 45 || d.MinCols != 50 || d.MinRows != 20 {
		t.Errorf("dispatch defaults = %+v, want mode native, column_width 45, min_cols 50, min_rows 20", d)
	}
	if d.ReapDone == nil || !*d.ReapDone {
		t.Errorf("dispatch.reap_done = %v, want a non-nil true (an absent key must stay distinguishable from false)", d.ReapDone)
	}
}

// TestConfigDispatchDefaultsMatchDefaultsFile guards the wiring: the exported
// Default* vars carry no literal of their own and must equal the embedded file's
// values, so a broken init names itself here.
func TestConfigDispatchDefaultsMatchDefaultsFile(t *testing.T) {
	var defaults struct {
		Dispatch DispatchConfig `yaml:"dispatch"`
	}
	if err := yaml.Unmarshal(fabroot.DefaultsYAML, &defaults); err != nil {
		t.Fatal(err)
	}
	d := defaults.Dispatch
	if DefaultDispatchMode != d.Mode || DefaultDispatchColumnWidth != d.ColumnWidth ||
		DefaultDispatchMinCols != d.MinCols || DefaultDispatchMinRows != d.MinRows ||
		d.ReapDone == nil || DefaultDispatchReapDone != *d.ReapDone {
		t.Errorf("config.DefaultDispatch* = {%q %d %d %d %v}, want the defaults.yaml values %+v",
			DefaultDispatchMode, DefaultDispatchColumnWidth, DefaultDispatchMinCols, DefaultDispatchMinRows, DefaultDispatchReapDone, d)
	}
}
