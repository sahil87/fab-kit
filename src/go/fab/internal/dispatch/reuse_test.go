package dispatch

import "testing"

func TestDecideReuse(t *testing.T) {
	tests := []struct {
		name          string
		found, isPane bool
		state         State
		alive         bool
		targetRunning bool
		paneOccupied  bool
		want          ReuseVerdict
	}{
		{"ready", true, true, StateDone, true, false, false, ReusePane},
		{"missing", false, false, "", false, false, false, ReuseMissingSource},
		{"headless", true, false, StateDone, false, false, false, ReuseHeadlessSource},
		{"running source", true, true, StateRunning, true, false, false, ReuseSourceNotDone},
		{"orphaned source", true, true, StateOrphaned, false, false, false, ReuseSourceNotDone},
		{"dead completed source", true, true, StateDone, false, false, false, ReuseDeadPane},
		{"running target", true, true, StateDone, true, true, false, ReuseTargetRunning},
		{"occupied pane", true, true, StateDone, true, false, true, ReusePaneOccupied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DecideReuse(tt.found, tt.isPane, tt.state, tt.alive, tt.targetRunning, tt.paneOccupied)
			if got != tt.want {
				t.Errorf("DecideReuse() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDecideReuseOnlyAcceptsLiveCompletedPaneWithAvailableTarget(t *testing.T) {
	bools := []bool{false, true}
	states := []State{StateRunning, StateDone, StateFailed, StateFailedNoResult, StateOrphaned}
	occupancy := []struct{ targetRunning, paneOccupied bool }{
		{false, false}, {false, true}, {true, false}, {true, true},
	}
	for _, found := range bools {
		for _, isPane := range bools {
			for _, state := range states {
				for _, alive := range bools {
					for _, target := range occupancy {
						got := DecideReuse(found, isPane, state, alive, target.targetRunning, target.paneOccupied)
						wantReuse := found && isPane && state == StateDone && alive && !target.targetRunning && !target.paneOccupied
						if (got == ReusePane) != wantReuse {
							t.Errorf("DecideReuse(%t, %t, %q, %t, %t, %t) = %q; expected reuse: %t",
								found, isPane, state, alive, target.targetRunning, target.paneOccupied, got, wantReuse)
						}
					}
				}
			}
		}
	}
}
