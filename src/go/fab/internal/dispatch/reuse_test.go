package dispatch

import "testing"

func TestDecideReuse(t *testing.T) {
	tests := []struct {
		name          string
		found, isPane bool
		state         State
		alive         bool
		targetRunning bool
		want          ReuseVerdict
	}{
		{"ready", true, true, StateDone, true, false, ReusePane},
		{"missing", false, false, "", false, false, ReuseMissingSource},
		{"headless", true, false, StateDone, false, false, ReuseHeadlessSource},
		{"running source", true, true, StateRunning, true, false, ReuseSourceNotDone},
		{"orphaned source", true, true, StateOrphaned, false, false, ReuseSourceNotDone},
		{"dead completed source", true, true, StateDone, false, false, ReuseDeadPane},
		{"running target", true, true, StateDone, true, true, ReuseTargetRunning},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DecideReuse(tt.found, tt.isPane, tt.state, tt.alive, tt.targetRunning)
			if got != tt.want {
				t.Errorf("DecideReuse() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDecideReuseOnlyAcceptsLiveCompletedPaneWithAvailableTarget(t *testing.T) {
	bools := []bool{false, true}
	states := []State{StateRunning, StateDone, StateFailed, StateFailedNoResult, StateOrphaned}
	for _, found := range bools {
		for _, isPane := range bools {
			for _, state := range states {
				for _, alive := range bools {
					for _, targetRunning := range bools {
						got := DecideReuse(found, isPane, state, alive, targetRunning)
						wantReuse := found && isPane && state == StateDone && alive && !targetRunning
						if (got == ReusePane) != wantReuse {
							t.Errorf("DecideReuse(%t, %t, %q, %t, %t) = %q; expected reuse: %t",
								found, isPane, state, alive, targetRunning, got, wantReuse)
						}
					}
				}
			}
		}
	}
}
