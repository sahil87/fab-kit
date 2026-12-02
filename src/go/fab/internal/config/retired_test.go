package config

import (
	"reflect"
	"testing"
)

// RetiredConfigKeys is the ONE list of top-level keys fab no longer has (gig owns
// agent choice): the legacy-key notice and `fab config upgrade`'s deletion both
// read it, so they cannot disagree about which keys are retired.
func TestRetiredConfigKeys(t *testing.T) {
	want := []string{"agent", "agent_presets", "clis", "providers"}
	if !reflect.DeepEqual(RetiredConfigKeys, want) {
		t.Errorf("RetiredConfigKeys = %v, want %v", RetiredConfigKeys, want)
	}
}
