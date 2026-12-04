package dispatch

// ReuseVerdict reports whether a finished worker can take over a new stage.
type ReuseVerdict string

const (
	ReusePane           ReuseVerdict = "reuse"
	ReuseMissingSource  ReuseVerdict = "source record is missing"
	ReuseHeadlessSource ReuseVerdict = "source is headless"
	ReuseSourceNotDone  ReuseVerdict = "source dispatch is not done"
	ReuseDeadPane       ReuseVerdict = "source pane is dead, its identity changed, or its PID could not be verified"
	ReuseTargetRunning  ReuseVerdict = "target dispatch is already running"
	ReusePaneOccupied   ReuseVerdict = "source pane is occupied by running stage"
)

// DecideReuse evaluates the source and target observations without doing I/O.
// A result proves completion. Liveness is a separate requirement because a pane
// may have closed or changed identity since the source worker finished.
func DecideReuse(sourceFound, sourceIsPane bool, sourceState State, sourcePaneAlive, targetRunning, paneOccupied bool) ReuseVerdict {
	switch {
	case !sourceFound:
		return ReuseMissingSource
	case !sourceIsPane:
		return ReuseHeadlessSource
	case sourceState != StateDone:
		return ReuseSourceNotDone
	case !sourcePaneAlive:
		return ReuseDeadPane
	case targetRunning:
		return ReuseTargetRunning
	case paneOccupied:
		return ReusePaneOccupied
	default:
		return ReusePane
	}
}
