package config

import (
	"fmt"

	"gopkg.in/yaml.v3"

	fabroot "github.com/sahil87/fab-kit/src/go/fab"
)

// The built-in dispatch defaults are parsed from the module-root embedded
// defaults.yaml (its `dispatch:` block is the SINGLE VALUE SOURCE for all five) and
// assigned to the DefaultDispatch* vars at package initialization, so every binary
// that links this package sees them and no Go file holds a literal copy. The
// embed-over-kit-cache rationale lives on fabroot.DefaultsYAML.
//
// TestDefaultsFileDispatchBlockIsPinned pins the values.
func init() {
	var defaults struct {
		Dispatch DispatchConfig `yaml:"dispatch"`
	}
	if err := yaml.Unmarshal(fabroot.DefaultsYAML, &defaults); err != nil {
		// The bytes are compiled into the binary: a parse failure is a defective
		// build artifact, not a runtime condition a user can produce.
		panic(fmt.Sprintf("internal/config: embedded defaults.yaml is malformed: %v", err))
	}
	DefaultDispatchMode = defaults.Dispatch.Mode
	DefaultDispatchColumnWidth = defaults.Dispatch.ColumnWidth
	DefaultDispatchMinCols = defaults.Dispatch.MinCols
	DefaultDispatchMinRows = defaults.Dispatch.MinRows
	// ReapDone is a *bool (see DispatchConfig): defaults.yaml ships the value and
	// the pin test requires it non-nil, so a nil here means a hand-trimmed
	// embedded file — leave the var at its zero value rather than panic at init.
	if defaults.Dispatch.ReapDone != nil {
		DefaultDispatchReapDone = *defaults.Dispatch.ReapDone
	}
}
